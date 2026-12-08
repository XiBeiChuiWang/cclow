package mysql

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/localexec"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

type modelFunc func(context.Context, domain.ModelRequest, func(string)) (domain.ModelResponse, error)

func (f modelFunc) Generate(ctx context.Context, r domain.ModelRequest, emit func(string)) (domain.ModelResponse, error) {
	return f(ctx, r, emit)
}

type testExecutor struct {
	execute func(context.Context, domain.Invocation) domain.ToolResult
	inspect func(context.Context, domain.Invocation) (domain.ToolResult, bool)
}

func (f testExecutor) Execute(ctx context.Context, in domain.Invocation) domain.ToolResult {
	return f.execute(ctx, in)
}

func (f testExecutor) Inspect(ctx context.Context, in domain.Invocation) (domain.ToolResult, bool) {
	return f.inspect(ctx, in)
}

func storeJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	p, err := json.Marshal(v)
	check(t, err)
	return p
}

func configuredAgent(t *testing.T, ctx context.Context, store *Store, tenant string, policy domain.Policy) domain.Resource {
	t.Helper()
	for _, id := range []string{"first", "second"} {
		_, err := store.PutResource(ctx, domain.Resource{Tenant: tenant, Kind: "model", ID: id, Enabled: true,
			Data: storeJSON(t, domain.ModelConfig{Model: id, ContextWindow: 32768})}, 0)
		check(t, err)
	}
	v, err := store.GetResource(ctx, tenant, "agent", "agent", 0)
	check(t, err)
	v.Data = storeJSON(t, domain.Agent{Prompt: "first prompt", Model: domain.Ref{Scope: "project", ID: "first"}, Policy: policy})
	v, err = store.PutResource(ctx, v, v.Version)
	check(t, err)
	return v
}

func requireRunStatus(t *testing.T, ctx context.Context, store *Store, p domain.Principal, id, want string) domain.Run {
	t.Helper()
	r, err := store.GetRun(ctx, p, id)
	check(t, err)
	if r.Status != want {
		t.Fatalf("run %s = %s, want %s; code=%s error=%s", r.ID, r.Status, want, r.ErrorCode, r.Error)
	}
	return r
}

func TestWorkerResolvesCurrentModelPerCallAndCompactsPersistedHistory(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	a := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	conv := create(t, store, ctx, p, "runtime-config")
	first := submit(t, store, ctx, p, conv, "first", "first task")
	execCount := 0
	var requests []domain.ModelRequest
	w := &runtime.Worker{
		Store: store,
		Model: modelFunc(func(_ context.Context, r domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			requests = append(requests, r)
			if strings.HasPrefix(r.Prompt, "Summarize ") {
				return domain.ModelResponse{Text: "Saved summary"}, nil
			}
			if len(requests) == 1 {
				return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "call_1", Name: "file_read", Arguments: json.RawMessage(`{"path":"example.txt"}`)}}}, nil
			}
			return domain.ModelResponse{Text: "Answer from " + r.Config.Model}, nil
		}),
		Local: testExecutor{execute: func(_ context.Context, _ domain.Invocation) domain.ToolResult {
			execCount++
			a.Data = storeJSON(t, domain.Agent{Prompt: "new prompt", Model: domain.Ref{Scope: "project", ID: "second"}})
			_, err := store.PutResource(ctx, a, a.Version)
			check(t, err)
			return domain.ToolResult{State: "succeeded", Text: "file content"}
		}},
	}
	check(t, w.ProcessNext(ctx, "first-worker"))
	r := requireRunStatus(t, ctx, store, p, first.ID, "succeeded")
	if len(requests) != 2 || requests[0].Prompt != "first prompt" || requests[1].Prompt != "new prompt" || requests[1].Config.Model != "second" || execCount != 1 {
		t.Fatalf("model/prompt revisions or execution count incorrect: %d model calls, %d tool calls", len(requests), execCount)
	}
	if len(r.Attempts) != 2 || r.Attempts[0].AgentVersion == r.Attempts[1].AgentVersion || r.Result.Text != "Answer from second" {
		t.Fatalf("incorrect persisted attempt revisions or result: %+v", r)
	}
	second := submit(t, store, ctx, p, conv, "second", "second task")
	check(t, w.ProcessNext(ctx, "second-worker"))
	requireRunStatus(t, ctx, store, p, second.ID, "succeeded")
	compact, err := store.Submit(ctx, p, conv.ID, domain.Input{Text: "keep identifiers"}, "compaction", "compact", nil)
	check(t, err)
	check(t, w.ProcessNext(ctx, "compactor"))
	r = requireRunStatus(t, ctx, store, p, compact.ID, "succeeded")
	messages, summary, err := store.History(ctx, p.Tenant, conv.ID)
	check(t, err)
	if r.Compactions != 1 || summary.Text != "Saved summary" || len(messages) != 6 || summary.Through != messages[3].Seq || messages[2].Role != "tool" || messages[2].ToolID != "call_1" {
		t.Fatalf("compaction changed raw history or separated a tool from its call: %+v, %+v", messages, summary)
	}
	third := submit(t, store, ctx, p, conv, "third", "third task")
	check(t, w.ProcessNext(ctx, "third-worker"))
	requireRunStatus(t, ctx, store, p, third.ID, "succeeded")
	last := requests[len(requests)-1]
	if !strings.Contains(last.Prompt, summary.Text) || len(last.Messages) != 3 || execCount != 1 {
		t.Fatalf("summary was not used or previous tool was repeated: %+v", last)
	}
}

func TestWorkerRecoversToolUsingDurableEvidenceWithoutCallingItAgain(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	conv := create(t, store, ctx, p, "recovery")
	created := submit(t, store, ctx, p, conv, "recover", "run it")
	lease, r, err := store.Claim(ctx, "before-process-exit", 120*time.Millisecond)
	check(t, err)
	call := domain.ToolCall{ID: "tool-recovery", Name: "file_read", State: "executing",
		Arguments: json.RawMessage(`{"path":"report.txt"}`), Definition: domain.ToolDefinition{Kind: "file_read", Name: "file_read"}}
	r.Tools = []domain.ToolCall{call}
	_, err = store.Step(ctx, lease, r, []domain.Message{{ID: runtime.NewID("msg"), RunID: r.ID, Role: "assistant", Tools: []domain.ToolCall{call}}}, nil, nil)
	check(t, err)
	time.Sleep(150 * time.Millisecond)
	w := &runtime.Worker{Store: store, Local: testExecutor{
		execute: func(context.Context, domain.Invocation) domain.ToolResult {
			t.Error("an already-started tool was executed twice")
			return domain.ToolResult{}
		},
		inspect: func(_ context.Context, in domain.Invocation) (domain.ToolResult, bool) {
			if in.Call.ID != call.ID {
				t.Errorf("inspection looked up %s, want %s", in.Call.ID, call.ID)
			}
			return domain.ToolResult{State: "succeeded", Text: "durable fixture result"}, true
		},
	}, Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		last := req.Messages[len(req.Messages)-1]
		if last.Role != "tool" || last.Text != "durable fixture result" || last.ToolID != call.ID {
			t.Errorf("invalid resumed model input %+v", last)
		}
		return domain.ModelResponse{Text: "resumed"}, nil
	})}
	check(t, w.ProcessNext(ctx, "after-process-exit"))
	got := requireRunStatus(t, ctx, store, p, created.ID, "succeeded")
	if len(got.Tools) != 1 || got.Tools[0].State != "succeeded" || got.Result.Text != "resumed" {
		t.Fatalf("invalid recovered run %+v", got)
	}
}

func TestHertzSessionIsolationFilesAndSSEReconnection(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	foreign := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	key, err := store.NewKey(ctx, p.Tenant, p.App)
	check(t, err)
	foreignKey, err := store.NewKey(ctx, foreign.Tenant, foreign.App)
	check(t, err)
	otherApplication, err := store.NewKey(ctx, p.Tenant, "other-app")
	check(t, err)
	files := localexec.New(t.TempDir(), t.TempDir())
	bus := &runtime.Bus{}
	provider := modelFunc(func(ctx context.Context, req domain.ModelRequest, emit func(string)) (domain.ModelResponse, error) {
		emit("temporary preview")
		select {
		case <-ctx.Done():
			return domain.ModelResponse{}, ctx.Err()
		case <-time.After(50 * time.Millisecond):
			return domain.ModelResponse{Text: "persisted answer"}, nil
		}
	})
	api := &httpapi.API{Store: store, Files: files, Bus: bus, Model: provider, Ready: store.PingContext}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	h := server.New(server.WithListener(listener), server.WithSenseClientDisconnection(true), server.WithMaxRequestBodySize(12<<20))
	api.Register(h, "administrator", "test-password", false)
	end := make(chan error, 1)
	go func() { end <- h.Run() }()
	t.Cleanup(func() {
		_ = h.Close()
		select {
		case <-end:
		case <-time.After(time.Second):
			t.Error("Hertz did not exit")
		}
	})
	base := "http://" + listener.Addr().String()
	client := &http.Client{Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	request := func(method, path, token, user, idempotency, contentType string, body io.Reader) *http.Response {
		t.Helper()
		r, e := http.NewRequestWithContext(ctx, method, base+path, body)
		check(t, e)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if user != "" {
			r.Header.Set("X-User-ID", user)
		}
		if idempotency != "" {
			r.Header.Set("Idempotency-Key", idempotency)
		}
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		resp, e := client.Do(r)
		check(t, e)
		return resp
	}
	jsonBody := func(resp *http.Response, status int, dst any) {
		t.Helper()
		defer resp.Body.Close()
		if resp.StatusCode != status {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s %s: status %d, want %d, body %s", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, status, b)
		}
		if dst != nil {
			check(t, json.NewDecoder(resp.Body).Decode(dst))
		}
	}
	jsonBody(request("GET", "/admin/v1/resources?kind=tenant", key, p.User, "", "", nil), 401, nil)
	login := request("POST", "/admin/v1/session", "", "", "", "application/json", strings.NewReader(`{"username":"administrator","password":"test-password"}`))
	cookies := login.Cookies()
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	jsonBody(login, 200, &session)
	if len(cookies) != 1 || !cookies[0].HttpOnly || session.CSRF == "" {
		t.Fatal("admin login did not create a protected session")
	}
	adminTestProject := newID("test_project")
	save := func(token string) *http.Response {
		body := fmt.Sprintf(`{"id":%q,"kind":"tenant","enabled":true,"data":{}}`, adminTestProject)
		req, e := http.NewRequestWithContext(ctx, "POST", base+"/admin/v1/resources", strings.NewReader(body))
		check(t, e)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookies[0])
		if token != "" {
			req.Header.Set("X-CSRF-Token", token)
		}
		resp, e := client.Do(req)
		check(t, e)
		return resp
	}
	jsonBody(save(""), 403, nil)
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_, err := store.db.ExecContext(cleanup, "DELETE FROM resource_revisions WHERE tenant_id='' AND kind='tenant' AND id=?", adminTestProject)
		check(t, err)
		_, err = store.db.ExecContext(cleanup, "DELETE FROM resources WHERE tenant_id='' AND kind='tenant' AND id=?", adminTestProject)
		check(t, err)
	})
	jsonBody(save(session.CSRF), 201, nil)
	jsonBody(save(session.CSRF), 409, nil)

	var created struct {
		ID     string `json:"conversation_id"`
		Cursor string `json:"event_cursor"`
	}
	jsonBody(request("POST", "/v1/conversations", key, p.User, "create", "application/json", strings.NewReader(`{"agent_id":"agent"}`)), 201, &created)
	conversationPath := "/v1/conversations/" + created.ID
	for _, peer := range [][2]string{{key, "bob"}, {key, ""}, {foreignKey, p.User}, {otherApplication, p.User}} {
		jsonBody(request("GET", conversationPath, peer[0], peer[1], "", "", nil), 404, nil)
	}
	var upload bytes.Buffer
	mw := multipart.NewWriter(&upload)
	file, err := mw.CreateFormFile("file", "report.txt")
	check(t, err)
	_, err = io.WriteString(file, "private report")
	check(t, err)
	check(t, mw.Close())
	var attachment domain.File
	jsonBody(request("POST", conversationPath+"/files", key, p.User, "", mw.FormDataContentType(), &upload), 201, &attachment)
	jsonBody(request("GET", "/v1/files/"+attachment.ID+"/content", key, "bob", "", "", nil), 404, nil)
	resp := request("GET", "/v1/files/"+attachment.ID+"/content", key, p.User, "", "", nil)
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	check(t, err)
	if resp.StatusCode != 200 || string(got) != "private report" {
		t.Fatalf("invalid download: HTTP %d, %q", resp.StatusCode, got)
	}

	resp = request("GET", conversationPath+"/events?after_event_id="+created.Cursor, key, p.User, "", "", nil)
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("invalid SSE response HTTP %d, %s", resp.StatusCode, b)
	}
	sc := bufio.NewScanner(resp.Body)
	readEvent(t, sc, "stream.ready")
	message := fmt.Sprintf(`{"input":{"text":"analyze","attachments":[{"file_id":%q,"mode":"workspace"}]}}`, attachment.ID)
	var admitted struct {
		ID string `json:"run_id"`
	}
	jsonBody(request("POST", conversationPath+"/runs", key, p.User, "run", "application/json", strings.NewReader(message)), 202, &admitted)
	var replay struct {
		ID string `json:"run_id"`
	}
	jsonBody(request("POST", conversationPath+"/runs", key, p.User, "run", "application/json", strings.NewReader(message)), 202, &replay)
	if replay.ID == "" || replay.ID != admitted.ID {
		t.Fatalf("run idempotency returned %s, want %s", replay.ID, admitted.ID)
	}
	w := &runtime.Worker{Store: store, Files: files, Model: provider, Bus: bus}
	finished := make(chan error, 1)
	go func() { finished <- w.ProcessNext(ctx, "http-worker") }()
	delta := readEvent(t, sc, "assistant.text_delta")
	if strings.Contains(delta, "id:") || !strings.Contains(delta, "temporary preview") {
		t.Fatalf("temporary delta carried an SSE cursor or lacks payload: %s", delta)
	}
	check(t, resp.Body.Close())
	check(t, <-finished)
	var bounded struct {
		Items []domain.Message `json:"items"`
	}
	jsonBody(request("GET", conversationPath+"/messages?through_seq=0", key, p.User, "", "", nil), 200, &bounded)
	if len(bounded.Items) != 0 {
		t.Fatalf("snapshot at sequence 0 included %d later messages", len(bounded.Items))
	}
	requireRunStatus(t, ctx, store, p, admitted.ID, "succeeded")
	req, err := http.NewRequestWithContext(ctx, "GET", base+conversationPath+"/events", nil)
	check(t, err)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-User-ID", p.User)
	req.Header.Set("Last-Event-ID", created.Cursor)
	resp, err = client.Do(req)
	check(t, err)
	defer resp.Body.Close()
	sc = bufio.NewScanner(resp.Body)
	replayed := readEvent(t, sc, "message.committed")
	if !strings.Contains(replayed, "id: "+created.ID+":") && !strings.Contains(replayed, "id:"+created.ID+":") {
		t.Fatalf("persisted event has no cursor: %s", replayed)
	}
	var result domain.Run
	jsonBody(request("GET", "/v1/runs/"+admitted.ID, key, p.User, "", "", nil), 200, &result)
	if result.Result == nil || result.Result.Text != "persisted answer" || len(result.Attempts) != 0 {
		t.Fatalf("public result exposes diagnostics or lacks durable answer: %+v", result)
	}

	// Open a stream at the current head, rotate app credentials, and assert that
	// the old connection cannot receive future tasks for the stable application.
	rotationStream := request("GET", conversationPath+"/events", key, p.User, "", "", nil)
	defer rotationStream.Body.Close()
	rotationScan := bufio.NewScanner(rotationStream.Body)
	readEvent(t, rotationScan, "stream.ready")
	rotated, err := store.NewKey(ctx, p.Tenant, p.App)
	check(t, err)
	keyID, _, _ := strings.Cut(key, ".")
	check(t, store.RevokeKey(ctx, p.Tenant, keyID))
	jsonBody(request("POST", conversationPath+"/runs", rotated, p.User, "after-rotation", "application/json", strings.NewReader(`{"input":{"text":"after rotation"}}`)), 202, nil)
	if errorEvent := readEvent(t, rotationScan, "stream.error"); !strings.Contains(errorEvent, "UNAUTHORIZED") || strings.Contains(errorEvent, "run.status_changed") {
		t.Fatalf("revoked SSE connection was not closed: %s", errorEvent)
	}
	check(t, w.ProcessNext(ctx, "rotated-worker"))
}

func readEvent(t *testing.T, scanner *bufio.Scanner, name string) string {
	t.Helper()
	var event string
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" {
			event += line + "\n"
			continue
		}
		if strings.Contains(event, "event:"+name+"\n") || strings.Contains(event, "event: "+name+"\n") {
			return event
		}
		event = ""
	}
	t.Fatalf("SSE stopped before %s: %v", name, scanner.Err())
	return ""
}

type changeBeforePermit struct {
	*Store
	change func()
}

func (s *changeBeforePermit) GrantTool(ctx context.Context, lease domain.Lease, next domain.Run, event domain.Event, expectedConfig int64) (domain.Run, error) {
	if s.change != nil {
		change := s.change
		s.change = nil
		change()
	}
	return s.Store.GrantTool(ctx, lease, next, event, expectedConfig)
}

func TestWorkerRefusesToolRevokedBetweenValidationAndPermit(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	var config domain.Agent
	check(t, json.Unmarshal(agent.Data, &config))
	config.Shell = true
	agent.Data = storeJSON(t, config)
	agent, err := store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	run := submit(t, store, ctx, p, create(t, store, ctx, p, "revocation"), "run", "use shell")
	guarded := &changeBeforePermit{Store: store, change: func() {
		config.Shell = false
		agent.Data = storeJSON(t, config)
		_, e := store.PutResource(ctx, agent, agent.Version)
		check(t, e)
	}}
	calls := 0
	w := &runtime.Worker{Store: guarded,
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			calls++
			if calls == 1 {
				return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "revoked", Name: "shell", Arguments: json.RawMessage(`{"command":"printf ok"}`)}}}, nil
			}
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || !strings.Contains(last.Text, "authorization") {
				t.Errorf("model did not receive the denial: %+v", last)
			}
			return domain.ModelResponse{Text: "Tool was denied"}, nil
		}),
		Local: testExecutor{execute: func(context.Context, domain.Invocation) domain.ToolResult {
			t.Error("revoked tool received an execution permit")
			return domain.ToolResult{State: "succeeded"}
		}},
	}
	check(t, w.ProcessNext(ctx, "authorized-worker"))
	got := requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if calls != 2 || len(got.Tools) != 1 || got.Tools[0].State != "failed" {
		t.Fatalf("unexpected persisted tool state: %+v", got.Tools)
	}
}

func TestOverflowCompactionReadsLatestModelAndStaysWithinAttemptBudget(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	policy := domain.Policy{MaxModelCalls: 2}
	agent := configuredAgent(t, ctx, store, p.Tenant, policy)
	conv := create(t, store, ctx, p, "overflow")
	submit(t, store, ctx, p, conv, "history", "retain earlier objective")
	var calls []string
	w := &runtime.Worker{Store: store, Model: modelFunc(func(_ context.Context, r domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		calls = append(calls, r.Config.Model)
		switch len(calls) {
		case 1:
			return domain.ModelResponse{Text: "stable first answer"}, nil
		case 2:
			agent.Data = storeJSON(t, domain.Agent{Prompt: "latest prompt", Model: domain.Ref{ID: "second"}, Policy: policy})
			_, err := store.PutResource(ctx, agent, agent.Version)
			check(t, err)
			return domain.ModelResponse{}, fmt.Errorf("context_length_exceeded")
		case 3:
			if !strings.HasPrefix(r.Prompt, "Summarize ") || !strings.Contains(r.Messages[0].Text, "retain earlier objective") {
				t.Errorf("overflow summary got unexpected request: %+v", r)
			}
			return domain.ModelResponse{Text: "retained objective"}, nil
		default:
			if !strings.HasPrefix(r.Prompt, "latest prompt") || !strings.Contains(r.Prompt, "retained objective") {
				t.Errorf("post-summary main call got prompt %q", r.Prompt)
			}
			return domain.ModelResponse{Text: "fit after compaction"}, nil
		}
	})}
	check(t, w.ProcessNext(ctx, "history-worker"))
	run := submit(t, store, ctx, p, conv, "overflow", "new question")
	check(t, w.ProcessNext(ctx, "overflow-worker"))
	finished := requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if strings.Join(calls, " ") != "first first second second" || len(finished.Attempts) != 3 || finished.Compactions != 1 {
		t.Fatalf("unexpected model calls %v, attempts %+v", calls, finished.Attempts)
	}
}

type retryableFixtureError struct{}

func (retryableFixtureError) Error() string   { return "temporary model failure" }
func (retryableFixtureError) Retryable() bool { return true }

func TestRetryableModelFailuresConsumeAgentBudgetAcrossRepeatedAttempts(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{MaxModelCalls: 2})
	run := submit(t, store, ctx, p, create(t, store, ctx, p, "model-budget"), "run", "hello")
	calls := 0
	w := &runtime.Worker{Store: store, Model: modelFunc(func(_ context.Context, _ domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		calls++
		return domain.ModelResponse{}, retryableFixtureError{}
	})}
	check(t, w.ProcessNext(ctx, "bounded-retries"))
	finished := requireRunStatus(t, ctx, store, p, run.ID, "failed")
	if calls != 2 || len(finished.Attempts) != 2 || finished.Attempts[0].State != "failed" || finished.Attempts[1].State != "failed" {
		t.Fatalf("incorrect retry budget: %d attempts, %+v", calls, finished.Attempts)
	}
}

func TestCLIAccountModeIsIndependentOfChannelAndExpiredPersonalNeverFallsBack(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	missing := fixture(t, store, ctx)
	past := time.Now().Add(-time.Minute)
	secrets, err := application.NewSecrets(store, strings.Repeat("1", 64))
	check(t, err)
	cases := []struct {
		id    string
		value domain.Account
	}{
		{"service", domain.Account{Provider: "platform:lark", SecretEnv: map[string]string{"TOKEN": "service"}}},
		{"alice", domain.Account{Provider: "platform:lark", Owner: "app/alice", SecretEnv: map[string]string{"TOKEN": "alice"}}},
		{"feishu", domain.Account{Provider: "platform:lark", Owner: "feishu:bot/alice", SecretEnv: map[string]string{"TOKEN": "feishu"}}},
		{"expired", domain.Account{Provider: "platform:lark", Owner: "app/bob", SecretEnv: map[string]string{"TOKEN": "expired"}, ExpiresAt: &past}},
	}
	for _, account := range cases {
		sealed, err := secrets.Seal(p.Tenant, account.id, account.id)
		check(t, err)
		_, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "secret", ID: account.id, Enabled: true,
			Data: storeJSON(t, map[string]string{"ciphertext": sealed})}, 0)
		check(t, err)
		_, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "account", ID: account.id, Enabled: true, Data: storeJSON(t, account.value)}, 0)
		check(t, err)
	}
	resolver := application.CatalogCLIAccounts{Catalog: store, Secrets: secrets}
	binding := domain.ToolDefinition{Scope: "platform", ResourceID: "lark", Account: "service", Mode: "service"}
	for _, principal := range []domain.Principal{p, {Tenant: p.Tenant, App: "feishu:bot", User: "alice"}, {Tenant: p.Tenant, App: "debug:admin"}} {
		credentials, err := resolver.ResolveCLIAccount(ctx, principal, binding)
		check(t, err)
		if credentials.Env["TOKEN"] != "service" {
			t.Fatalf("wrong credentials for %s: %+v", principal.App, credentials)
		}
	}

	binding.Mode = "personal"
	for _, want := range []struct {
		app   string
		token string
	}{{"app", "alice"}, {"feishu:bot", "feishu"}} {
		credentials, err := resolver.ResolveCLIAccount(ctx, domain.Principal{Tenant: p.Tenant, App: want.app, User: "alice"}, binding)
		check(t, err)
		if credentials.Env["TOKEN"] != want.token {
			t.Fatalf("wrong app-scoped account for %s: %+v", want.app, credentials)
		}
	}
	for _, principal := range []domain.Principal{missing, {Tenant: p.Tenant, App: "app", User: "bob"}, {Tenant: p.Tenant, App: "debug:admin"}} {
		credentials, err := resolver.ResolveCLIAccount(ctx, principal, binding)
		if err == nil || len(credentials.Env) != 0 || !strings.Contains(err.Error(), "CLI_AUTH_REQUIRED") {
			t.Fatalf("invalid personal account fell back: %+v, %v", credentials, err)
		}
	}
}
