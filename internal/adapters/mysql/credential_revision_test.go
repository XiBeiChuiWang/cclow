package mysql

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

type rotateAfterModelRead struct {
	*Store
	rotate func(domain.Resource)
}

func (s *rotateAfterModelRead) GetResource(ctx context.Context, tenant, kind, id string, version int64) (domain.Resource, error) {
	r, err := s.Store.GetResource(ctx, tenant, kind, id, version)
	if err == nil && kind == "model" && id == "first" && s.rotate != nil {
		rotate := s.rotate
		s.rotate = nil
		rotate(r)
	}
	return r, err
}

func TestModelAttemptKeepsEndpointAndOwnedCredentialTogether(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	original, err := store.GetResource(ctx, p.Tenant, "model", "first", 0)
	check(t, err)
	publish := func(resource domain.Resource, endpoint, credential string) {
		resource.Data = storeJSON(t, domain.ModelConfig{Model: "first", Endpoint: endpoint})
		check(t, secrets.BindResource(ctx, &resource, application.ResourceCredentials{Value: &credential}))
		_, err := store.PutResource(ctx, resource, resource.Version)
		check(t, err)
	}
	publish(original, "https://original.invalid", "older-fixture")
	view := &rotateAfterModelRead{Store: store, rotate: func(old domain.Resource) {
		publish(old, "https://replacement.invalid", "replacement-fixture")
	}}
	conv := create(t, store, ctx, p, "pinned-model-credential")
	run := submit(t, store, ctx, p, conv, "first", "read pinned model")
	worker := &runtime.Worker{Store: view, Secrets: secrets, Model: modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		if request.Config.Endpoint != "https://original.invalid" || request.Credential != "older-fixture" {
			t.Error("model attempt mixed a credential and endpoint from different revisions")
		}
		return domain.ModelResponse{Text: "resolved"}, nil
	})}
	check(t, worker.ProcessNext(ctx, "pinned-model"))
	requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
}

func TestMCPInvocationUsesOwnedCredentialFromRecordedRevision(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	def := domain.ToolDefinition{Name: "lookup", RemoteName: "lookup", Schema: json.RawMessage(`{"type":"object"}`)}
	cfg := domain.MCPConfig{Mode: "http", Endpoint: "https://original.invalid", Tools: []domain.ToolDefinition{def}}
	service := domain.Resource{Tenant: p.Tenant, Kind: "mcp", ID: "bound-mcp", Enabled: true, Data: storeJSON(t, cfg)}
	oldKey, newKey := "older-fixture", "replacement-fixture"
	check(t, secrets.BindResource(ctx, &service, application.ResourceCredentials{Value: &oldKey, Env: map[string]string{"FIXTURE": "older-env"}}))
	service, err = store.PutResource(ctx, service, 0)
	check(t, err)
	agent.Data = storeJSON(t, domain.Agent{Model: domain.Ref{ID: "first"}, MCP: []domain.Binding{{Ref: domain.Ref{ID: service.ID}, Tools: []string{def.Name}}}})
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conv := create(t, store, ctx, p, "pinned-mcp-credential")
	run := submit(t, store, ctx, p, conv, "first", "perform bound call")
	dispatched := 0
	issued := false
	worker := &runtime.Worker{Store: store, Secrets: secrets,
		Model: modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			if issued {
				return domain.ModelResponse{Text: "resolved"}, nil
			}
			for _, advertised := range request.Tools {
				if advertised.Kind != "mcp" {
					continue
				}
				issued = true
				cfg.Endpoint = "https://replacement.invalid"
				service.Data = storeJSON(t, cfg)
				check(t, secrets.BindResource(ctx, &service, application.ResourceCredentials{Value: &newKey, Env: map[string]string{"FIXTURE": "replacement-env"}}))
				_, err := store.PutResource(ctx, service, service.Version)
				check(t, err)
				return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "bound-call", Name: advertised.Name, Arguments: json.RawMessage(`{}`)}}}, nil
			}
			t.Fatal("MCP was omitted from available tools")
			return domain.ModelResponse{}, nil
		}),
		MCP: testExecutor{execute: func(_ context.Context, in domain.Invocation) domain.ToolResult {
			dispatched++
			var selected domain.MCPConfig
			check(t, json.Unmarshal(in.Resource.Data, &selected))
			if in.Resource.Version != 1 || selected.Endpoint != "https://original.invalid" || in.Credential != oldKey || in.Env["FIXTURE"] != "older-env" {
				t.Error("MCP call mixed an endpoint and credentials from different revisions")
			}
			return domain.ToolResult{State: "succeeded", Text: "fixture completed"}
		}},
	}
	check(t, worker.ProcessNext(ctx, "pinned-mcp"))
	requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if dispatched != 1 {
		t.Fatalf("expected one MCP call, got %d", dispatched)
	}
}

func TestAdminModelCheckKeepsEndpointAndOwnedCredentialTogether(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	resource, err := store.GetResource(ctx, p.Tenant, "model", "first", 0)
	check(t, err)
	publish := func(model domain.Resource, endpoint, credential string) {
		model.Data = storeJSON(t, domain.ModelConfig{Model: "first", Endpoint: endpoint})
		check(t, secrets.BindResource(ctx, &model, application.ResourceCredentials{Value: &credential}))
		_, err := store.PutResource(ctx, model, model.Version)
		check(t, err)
	}
	publish(resource, "https://original.invalid", "older-fixture")
	view := &rotateAfterModelRead{Store: store, rotate: func(old domain.Resource) {
		publish(old, "https://replacement.invalid", "replacement-fixture")
	}}

	engine := server.New()
	api := &httpapi.API{Store: view, Secrets: secrets, Model: modelFunc(func(_ context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
		if request.Config.Endpoint != "https://original.invalid" || request.Credential != "older-fixture" {
			t.Error("management check mixed a credential and endpoint from different revisions")
		}
		return domain.ModelResponse{Text: "OK"}, nil
	})}
	api.Register(engine, "test-admin", "test-password", false)
	request := func(path string, data []byte, headers ...ut.Header) *ut.ResponseRecorder {
		return ut.PerformRequest(engine.Engine, http.MethodPost, path, &ut.Body{Body: bytes.NewReader(data), Len: len(data)},
			append([]ut.Header{{Key: "Content-Type", Value: "application/json"}}, headers...)...)
	}
	login := request("/admin/v1/session", []byte(`{"username":"test-admin","password":"test-password"}`))
	requireCapabilityHTTPStatus(t, login, http.StatusOK)
	cookie, err := http.ParseSetCookie(string(login.Result().Header.Peek("Set-Cookie")))
	check(t, err)
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	check(t, json.Unmarshal(login.Body.Bytes(), &session))
	response := request("/admin/v1/check", storeJSON(t, map[string]string{"tenant_id": p.Tenant, "kind": "model", "id": "first"}),
		ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value},
		ut.Header{Key: "X-CSRF-Token", Value: session.CSRF})
	requireCapabilityHTTPStatus(t, response, http.StatusOK)
}
