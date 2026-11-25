package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type publisher struct{ files *artifact.Local }

func (*publisher) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: "publish", Parameters: json.RawMessage(`{"type":"object"}`)}}
}
func (*publisher) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error { return nil }
func (p *publisher) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	a, e := p.files.Put(ctx, core.Artifact{TenantID: v.TenantID, ConversationID: v.ConversationID, RunID: v.RunID, InvocationID: v.ID, AgentID: cfg.AgentID, BindingID: cfg.BindingID, Filename: "report.txt", Kind: "published"}, strings.NewReader("original artifact"))
	return core.ToolResult{ArtifactIDs: []string{a.ID}, Artifacts: []core.Artifact{a}}, e
}
func (*publisher) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true}, nil
}
func TestAuthenticatedArtifactDownloadAndRange(t *testing.T) {
	p := provider(func(_ context.Context, q core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		if q.Messages[len(q.Messages)-1].Role == "tool" {
			return answer(context.Background(), q, nil)
		}
		return core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "publish1", Name: "publish", Arguments: `{}`}}, FinishReason: "tool_calls"}, nil
	})
	f := setup(t, p, func(local *artifact.Local) core.ToolExecutor { return &publisher{local} })
	c := f.conversation(t, "key-a", "binding", "")
	r := f.submit(t, c, "key-a", "publish")
	done := f.terminal(t, r.ID)
	if done.Status != "succeeded" || len(done.ArtifactIDs) != 1 {
		t.Fatal(done)
	}
	id := done.ArtifactIDs[0]
	res, b := f.request(t, "GET", "/v1/artifacts/"+id, "key-a", "", nil)
	expect(t, res, b, 200)
	if strings.Contains(string(b), "/Users/") || strings.Contains(string(b), "data_root") {
		t.Fatal("host paths leaked", string(b))
	}
	res, b = f.request(t, "GET", "/v1/artifacts/"+id+"/content", "key-a", "", nil)
	expect(t, res, b, 200)
	if string(b) != "original artifact" || res.Header.Get("Content-Disposition") == "" {
		t.Fatal(string(b), res.Header)
	}
	for _, path := range []string{"/v1/artifacts/" + id, "/v1/artifacts/" + id + "/content"} {
		res, b = f.request(t, "GET", path, "key-b", "", nil)
		expect(t, res, b, 404)
	}
	res, b = f.request(t, "GET", "/v1/artifacts", "denied", "", nil)
	expect(t, res, b, 200)
	if len(decode[core.Page[core.Artifact]](t, b).Items) != 0 {
		t.Fatal("artifact list leaked")
	}
	req, _ := http.NewRequest("GET", f.url+"/v1/artifacts/"+id+"/content", nil)
	req.Header.Set("Authorization", "Bearer key-a")
	req.Header.Set("Range", "bytes=0-7")
	part, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer part.Body.Close()
	raw, _ := io.ReadAll(part.Body)
	if part.StatusCode != 206 || string(raw) != "original" || part.Header.Get("Content-Range") != "bytes 0-7/17" {
		t.Fatal(part.Status, string(raw), part.Header)
	}
}
