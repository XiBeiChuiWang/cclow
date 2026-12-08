package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/model"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type probeStore struct {
	application.Store
	saved domain.Resource
}

func (s probeStore) GetResource(_ context.Context, tenant, kind, id string, _ int64) (domain.Resource, error) {
	if tenant == s.saved.Tenant && kind == s.saved.Kind && id == s.saved.ID {
		return s.saved, nil
	}
	return domain.Resource{}, domain.ErrNotFound
}

type probeModel func(context.Context, domain.ModelRequest) (domain.ModelResponse, error)

func (m probeModel) Generate(ctx context.Context, request domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
	return m(ctx, request)
}

func TestModelConnectivityUsesOnlyCredentialsForTheTestedEndpoint(t *testing.T) {
	const route = "/admin/v1/models/test"
	const storedKey = "stored-fixture-credential"
	const replacementKey = "draft-fixture-credential"
	t.Setenv("AGENT_PROVIDER_SECRET_PROBE_TEST", storedKey)
	store := probeStore{saved: domain.Resource{
		ID: "sol", Kind: "model", Enabled: true, Version: 3,
		Data: json.RawMessage(`{"model":"sol","provider":"openai","endpoint":"https://example.test/v1","secret_ref":"env:AGENT_PROVIDER_SECRET_PROBE_TEST"}`),
	}}
	secrets, err := application.NewSecrets(store, strings.Repeat("12", 32))
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	var last domain.ModelRequest
	client := probeModel(func(ctx context.Context, request domain.ModelRequest) (domain.ModelResponse, error) {
		calls++
		last = request
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 15*time.Second {
			t.Error("model probe requires a short deadline")
		}
		switch request.Config.Model {
		case "unreachable":
			return domain.ModelResponse{}, &model.Error{Code: "transport_error"}
		case "timeout":
			return domain.ModelResponse{}, context.DeadlineExceeded
		case "denied":
			return domain.ModelResponse{}, &model.Error{Status: 401, Message: "refused " + replacementKey}
		default:
			return domain.ModelResponse{Text: "OK"}, nil
		}
	})
	engine := server.New()
	(&API{Store: store, Model: client, Secrets: secrets}).Register(engine, "tester", "fixture-password", false)
	post := func(path, payload string, extra ...ut.Header) *ut.ResponseRecorder {
		headers := append([]ut.Header{{Key: "Content-Type", Value: "application/json"}}, extra...)
		body := &ut.Body{Body: bytes.NewBufferString(payload), Len: len(payload)}
		return ut.PerformRequest(engine.Engine, http.MethodPost, path, body, headers...)
	}
	if response := post(route, `{"id":"sol"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous probe returned HTTP %d", response.Code)
	}
	login := post("/admin/v1/session", `{"username":"tester","password":"fixture-password"}`)
	cookie, err := http.ParseSetCookie(string(login.Result().Header.Peek("Set-Cookie")))
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	send := func(body, code, usedKey string, wantCalls int) {
		t.Helper()
		response := post(route, body, ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value},
			ut.Header{Key: "X-CSRF-Token", Value: session.CSRF})
		var result struct {
			OK   bool   `json:"ok"`
			Code string `json:"code"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil ||
			result.OK != (code == "") || result.Code != code {
			t.Fatalf("unexpected probe status %d: %s", response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), storedKey) || strings.Contains(response.Body.String(), replacementKey) {
			t.Fatal("credential returned in probe result")
		}
		if calls != wantCalls || (usedKey != "" && last.Credential != usedKey) {
			t.Fatalf("unexpected number of model requests or selected credential, got %d calls", calls)
		}
	}
	send(`{"id":"sol"}`, "", storedKey, 1)
	send(`{"id":"sol","version":3,"config":{"model":"new-sol","provider":"openai","endpoint":"https://example.test/v1"}}`, "", storedKey, 2)
	send(`{"id":"sol","version":3,"config":{"model":"sol","provider":"openai","endpoint":"https://different.test/v1"}}`,
		"credential_required", "", 2)
	send(`{"id":"sol","version":3,"api_key":"draft-fixture-credential","config":{"model":"denied","provider":"openai","endpoint":"https://different.test/v1"}}`,
		"authentication", replacementKey, 3)
	send(`{"config":{"model":"unreachable","provider":"custom","endpoint":"https://example.test/v1"}}`, "transport_error", "", 4)
	send(`{"config":{"model":"timeout","provider":"custom","endpoint":"https://example.test/v1"}}`, "timeout", "", 5)
}
