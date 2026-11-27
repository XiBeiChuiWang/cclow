package httpapi_test

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/artifact"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/delivery"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type authBoundaryTool struct {
	manager atomic.Pointer[control.Manager]
}

func (a *authBoundaryTool) Definitions(core.AgentConfig) []core.ToolDefinition {
	return []core.ToolDefinition{{Name: "account_read", Description: "Read personal account", Parameters: json.RawMessage(`{"type":"object","properties":{}}`)}}
}
func (a *authBoundaryTool) Prepare(context.Context, core.ToolInvocation, core.AgentConfig) error {
	return nil
}
func (a *authBoundaryTool) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	_, e := a.manager.Load().ResolveCLIAuth(ctx, v.TenantID, v.RunID, core.CLIAuthBinding{ProviderID: "personal", Mode: "user"})
	if e != nil {
		return core.ToolResult{ExitCode: 1, Stderr: core.AsError(e).Message, Error: core.AsError(e)}, nil
	}
	return core.ToolResult{Stdout: "private-personal-data"}, nil
}
func (a *authBoundaryTool) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true}, nil
}
func TestCLIAuthFeishuPrivateLinkAndGroupGuidanceReachFinalReply(t *testing.T) {
	replies := make(chan string, 4)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "tenant_access_token") {
			w.Write([]byte(`{"code":0,"tenant_access_token":"fixture-token","expire":7200}`))
			return
		}
		if strings.Contains(r.URL.Path, "/reactions") {
			w.Write([]byte(`{"code":0,"data":{"reaction_id":"typing-id"}}`))
			return
		}
		var in struct {
			Content string `json:"content"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		replies <- in.Content
		w.Write([]byte(`{"code":0,"data":{"message_id":"fixture-reply"}}`))
	}))
	defer host.Close()
	t.Setenv("FS_VERIFY", "verification-token")
	t.Setenv("FS_SECRET", "application-secret")
	tool := &authBoundaryTool{}
	model := provider(func(ctx context.Context, r core.ModelRequest, _ func(core.Delta)) (core.ModelResponse, error) {
		for _, message := range r.Messages {
			if message.Role == "tool" {
				return core.ModelResponse{Text: message.Content, FinishReason: "stop"}, nil
			}
		}
		return core.ModelResponse{ToolCalls: []core.ToolCall{{ID: "call", Name: "account_read", Arguments: `{}`}}, FinishReason: "tool_calls"}, nil
	})
	f := setupConfigured(t, model, func(cfg *config.Config) {
		cfg.PublicURL = "https://auth.example"
		cfg.Tenants[0].Bindings = append(cfg.Tenants[0].Bindings, config.Binding{ID: "feishu-auth", Kind: "feishu", AgentID: "agent", Feishu: &core.FeishuConfig{AppID: "app", AppSecretEnv: "FS_SECRET", VerificationTokenEnv: "FS_VERIFY", BotOpenID: "bot", GroupPolicy: "mentions", APIBase: host.URL}})
	}, func(*artifact.Local) core.ToolExecutor { return tool })
	m, e := control.New(context.Background(), f.store, f.cfg)
	if e != nil {
		t.Fatal(e)
	}
	tool.manager.Store(m)
	_, e = m.CreateCLIAuthProvider(context.Background(), core.Principal{TenantID: "a", SubjectType: "admin"}, core.CLIAuthProvider{ID: "personal", Kind: "feishu_oauth", FeishuBindingID: "feishu-auth"})
	if e != nil {
		t.Fatal(e)
	}
	worker := delivery.NewWorker(f.store, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	worker.Start(context.Background())
	feedback := delivery.NewFeishuFeedbackWorker(f.store, delivery.NewSender(nil), delivery.Options{PollInterval: 10 * time.Millisecond})
	feedback.Start(context.Background())
	defer feedback.Close(context.Background())
	defer worker.Close(context.Background())
	for _, tc := range []struct{ kind, want string }{{"p2p", "https://auth.example/connect/v1/sessions/"}, {"group", "个人账号工具只能在私聊中使用"}} {
		res, body := postFeishu(t, f, "feishu-auth", feishuEvent("event-"+tc.kind, "message-"+tc.kind, "chat-"+tc.kind, tc.kind, "", "user", "bot"), false, nil)
		expect(t, res, body, 200)
		select {
		case reply := <-replies:
			if !strings.Contains(reply, tc.want) || strings.Contains(reply, "private-personal-data") {
				t.Fatal("unsafe or missing final guidance", reply)
			}
			if tc.kind == "group" && strings.Contains(reply, "/connect/") {
				t.Fatal("personal capability disclosed in group")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("authorization guidance never delivered")
		}
	}
}
