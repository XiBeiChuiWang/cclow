package mysql

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

func TestTwoProjectsRunThroughHTTPAndScopePublishedArtifact(t *testing.T) {
	store, ctx := openTestStore(t)
	first, second := fixture(t, store, ctx), fixture(t, store, ctx)
	for _, p := range []domain.Principal{first, second} {
		configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	}
	key1, err := store.NewKey(ctx, first.Tenant, first.App)
	check(t, err)
	key2, err := store.NewKey(ctx, second.Tenant, second.App)
	check(t, err)

	files := localexec.New(t.TempDir(), t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	h := server.New(server.WithListener(listener))
	(&httpapi.API{Store: store, Files: files}).Register(h, "test", "fixture-password", false)
	end := make(chan error, 1)
	go func() { end <- h.Run() }()
	t.Cleanup(func() {
		_ = h.Close()
		<-end
	})
	base := "http://" + listener.Addr().String()
	client := &http.Client{Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)

	request := func(method, path, key, user, idem string, body any, want int) []byte {
		t.Helper()
		var payload io.Reader
		if body != nil {
			payload = bytes.NewReader(storeJSON(t, body))
		}
		req, err := http.NewRequestWithContext(ctx, method, base+path, payload)
		check(t, err)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("X-User-ID", user)
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		check(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		check(t, err)
		if res.StatusCode != want {
			t.Fatalf("%s %s = HTTP %d, want %d: %s", method, path, res.StatusCode, want, data)
		}
		return data
	}
	submit := func(key, text string) string {
		t.Helper()
		var conversation domain.Conversation
		check(t, json.Unmarshal(request("POST", "/v1/conversations", key, "alice", "create-one", map[string]string{"agent_id": "agent"}, 201), &conversation))
		var receipt domain.Run
		check(t, json.Unmarshal(request("POST", "/v1/conversations/"+conversation.ID+"/runs", key, "alice", "run-one", map[string]any{"input": domain.Input{Text: text}}, 202), &receipt))
		return receipt.ID
	}
	w := &runtime.Worker{
		Store: store, Local: files, Files: files,
		Model: modelFunc(func(_ context.Context, r domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			if len(r.Messages) == 1 && r.Messages[0].Text == "publish a file" {
				return domain.ModelResponse{Calls: []domain.ToolCall{
					{ID: "write", Name: "file_write", Arguments: json.RawMessage(`{"path":"report.txt","content":"artifact proof"}`)},
					{ID: "publish", Name: "file_publish", Arguments: json.RawMessage(`{"path":"report.txt"}`)},
				}}, nil
			}
			return domain.ModelResponse{Text: "completed"}, nil
		}),
	}
	id1 := submit(key1, "publish a file")
	check(t, w.ProcessNext(ctx, "first-project"))
	id2 := submit(key2, "answer only")
	check(t, w.ProcessNext(ctx, "second-project"))
	for _, run := range []struct{ id, key string }{{id1, key1}, {id2, key2}} {
		var view domain.Run
		check(t, json.Unmarshal(request("GET", "/v1/runs/"+run.id, run.key, "alice", "", nil, 200), &view))
		if view.Status != "succeeded" || view.Result == nil || view.Result.Text != "completed" {
			t.Fatalf("run did not finish: %+v", view)
		}
		if run.id == id1 {
			if len(view.Files) != 1 {
				t.Fatalf("published artifact missing: %+v", view.Files)
			}
			path := "/v1/files/" + view.Files[0].ID + "/content"
			if got := request("GET", path, key1, "alice", "", nil, 200); string(got) != "artifact proof" {
				t.Fatalf("unexpected artifact contents %q", got)
			}
			request("GET", path, key1, "bob", "", nil, 404)
			request("GET", path, key2, "alice", "", nil, 404)
		}
	}
}

func TestWorkspaceAttachmentIsReadableOnFollowingRunWithoutEarlierTool(t *testing.T) {
	store, ctx := openTestStore(t)
	principal := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, principal.Tenant, domain.Policy{})
	conversation := create(t, store, ctx, principal, "archive-file-test")
	files := localexec.New(t.TempDir(), t.TempDir())
	storedFile, err := files.PutFile(ctx, principal.Tenant, conversation.ID, "note.txt", "text/plain", "input", bytes.NewBufferString("earlier file proof"))
	check(t, err)
	uploadRun, err := store.Submit(ctx, principal, conversation.ID,
		domain.Input{Text: "Remember this upload", Attachments: []domain.Attachment{{FileID: storedFile.ID, Mode: "workspace"}}},
		"chat", "upload", nil)
	check(t, err)

	w := &runtime.Worker{Store: store, Local: files, Files: files, Model: modelFunc(func(_ context.Context, r domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		switch len(r.Messages) {
		case 1:
			return domain.ModelResponse{Text: "Upload acknowledged without tools"}, nil
		case 3:
			data := storeJSON(t, map[string]string{"path": storedFile.WorkspaceInputPath(uploadRun.ID)})
			return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "read-history", Name: "file_read", Arguments: data}}}, nil
		default:
			tool := r.Messages[len(r.Messages)-1]
			if tool.Role != "tool" {
				t.Fatalf("expected historical file tool output, got %+v", tool)
			}
			return domain.ModelResponse{Text: tool.Text}, nil
		}
	})}
	check(t, w.ProcessNext(ctx, "first-turn"))
	run := submit(t, store, ctx, principal, conversation, "follow-up", "Read the file from the previous turn")
	check(t, w.ProcessNext(ctx, "second-turn"))
	view := requireRunStatus(t, ctx, store, principal, run.ID, "succeeded")
	if view.Result == nil || view.Result.Text != "earlier file proof" {
		t.Fatalf("the prior upload was not available in the shared workspace: %+v", view.Result)
	}
}

func TestTwoFeishuBindingsKeepSharedAgentConversationsAndRepliesSeparate(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	w := &runtime.Worker{Store: store, Model: modelFunc(func(_ context.Context, input domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		if len(input.Messages) != 1 {
			t.Fatalf("different bindings leaked conversation history: %+v", input.Messages)
		}
		return domain.ModelResponse{Text: input.Messages[0].Text}, nil
	})}
	conversations := map[string]bool{}
	for _, id := range []string{"left", "right"} {
		receipt := application.Inbox{Tenant: p.Tenant, BindingID: id, MessageID: "same_external_id",
			ChatID: "p2p:shared-fixture", Sender: "alice", Kind: "text", Text: id}
		fresh, err := store.PutInbox(ctx, receipt)
		check(t, err)
		if !fresh {
			t.Fatal("same external message ID from another bot was incorrectly deduplicated")
		}
		conv, err := store.ChannelConversation(ctx, receipt, "agent", false)
		check(t, err)
		if conversations[conv.ID] {
			t.Fatal("two bot bindings shared a conversation")
		}
		conversations[conv.ID] = true
		user := domain.Principal{Tenant: p.Tenant, App: "feishu:" + id, User: "alice"}
		task, err := store.Submit(ctx, user, conv.ID, domain.Input{Text: id}, "chat", "same_request_id",
			&domain.Origin{BindingID: id, MessageID: receipt.MessageID, ChatID: receipt.ChatID})
		check(t, err)
		check(t, w.ProcessNext(ctx, id))
		requireRunStatus(t, ctx, store, domain.Principal{Tenant: p.Tenant}, task.ID, "succeeded")
	}
	deliveries, err := store.ListDeliveries(ctx, p.Tenant, 20)
	check(t, err)
	replies := map[string]string{}
	for _, d := range deliveries {
		if d.Kind == "final" {
			replies[d.BindingID] = d.Text
		}
	}
	if len(replies) != 2 || replies["left"] != "left" || replies["right"] != "right" {
		t.Fatalf("replies did not keep bot binding identity: %v", replies)
	}
}
