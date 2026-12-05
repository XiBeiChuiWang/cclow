package mysql

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gitlab.yosein.com/shawn/cclow/internal/adapters/httpapi"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestResourceRetirementPreservesHistoryAndScope(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	other := fixture(t, store, ctx)
	model, err := store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "model", ID: "private-model", Enabled: true, Data: json.RawMessage(`{"model":"original"}`)}, 0)
	check(t, err)
	agent, err := store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	check(t, err)
	agent.Data = json.RawMessage(`{"model":{"id":"private-model"}}`)
	agent, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)

	epoch, err := store.ConfigurationVersion(ctx)
	check(t, err)
	err = store.RetireResource(ctx, p.Tenant, model.Kind, model.ID, model.Version, "admin")
	expect(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "agent") || !strings.Contains(err.Error(), p.Tenant) {
		t.Fatalf("conflict did not identify the enabled reference: %v", err)
	}
	still, err := store.ConfigurationVersion(ctx)
	check(t, err)
	if still != epoch {
		t.Fatalf("blocked deletion advanced the configuration epoch")
	}
	expect(t, store.RetireResource(ctx, other.Tenant, model.Kind, model.ID, model.Version, "admin"), domain.ErrNotFound)
	expect(t, store.RetireResource(ctx, p.Tenant, model.Kind, model.ID, model.Version+1, "admin"), domain.ErrConflict)

	agent.Enabled = false
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	check(t, store.RetireResource(ctx, p.Tenant, model.Kind, model.ID, model.Version, "admin"))
	_, err = store.GetResource(ctx, p.Tenant, model.Kind, model.ID, 0)
	expect(t, err, domain.ErrNotFound)
	current, err := store.ListResources(ctx, p.Tenant, model.Kind)
	check(t, err)
	if len(current) != 0 {
		t.Fatalf("retired resource visible in list: %#v", current)
	}
	revision, err := store.GetResource(ctx, p.Tenant, model.Kind, model.ID, model.Version)
	check(t, err)
	if !revision.Enabled || !strings.Contains(string(revision.Data), `"original"`) {
		t.Fatalf("historical model changed: %#v", revision)
	}
	tombstone, err := store.GetResource(ctx, p.Tenant, model.Kind, model.ID, model.Version+1)
	check(t, err)
	if tombstone.Enabled {
		t.Fatalf("retirement revision is enabled")
	}
	for _, version := range []int64{0, model.Version, tombstone.Version} {
		_, err := store.PutResource(ctx, model, version)
		expect(t, err, domain.ErrConflict)
	}
	var actor string
	err = store.db.QueryRowContext(ctx, `SELECT actor FROM audit_log WHERE tenant_id=? AND target=? AND action='retired'`,
		p.Tenant, "model:"+model.ID).Scan(&actor)
	check(t, err)
	if actor != "admin" {
		t.Fatalf("retirement audit lost its actor: %q", actor)
	}
}

func TestResourceRetirementChecksEnabledDependencyKinds(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	cases := []struct{ target, source, data string }{
		{"agent", "feishu", `{"agent_id":"agent"}`},
		{"model", "agent", `{"summary_model":{"id":"model"}}`},
		{"skill", "cli", `{"skill":{"id":"skill"}}`},
		{"cli", "skill", `{"requires_cli":[{"id":"cli"}]}`},
		{"cli", "account", `{"provider":"project:cli"}`},
		{"mcp", "skill", `{"requires_mcp":[{"id":"mcp"}]}`},
		{"account", "agent", `{"cli":[{"ref":{"id":"unused"},"mode":"service","account":"account"}]}`},
		{"secret", "model", `{"secret_ref":"secret"}`},
		{"secret", "mcp", `{"env":{"LOCAL_TOKEN":"secret"}}`},
		{"secret", "account", `{"secret_env":{"LOCAL_TOKEN":"secret"}}`},
		{"secret", "feishu", `{"secret_ref":"secret"}`},
	}
	for _, scenario := range cases {
		t.Run(scenario.target+"/"+scenario.source, func(t *testing.T) {
			target, err := store.GetResource(ctx, p.Tenant, scenario.target, scenario.target, 0)
			if err != nil {
				expect(t, err, domain.ErrNotFound)
				target, err = store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: scenario.target, ID: scenario.target, Enabled: true}, 0)
				check(t, err)
			}
			source, err := store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: scenario.source, ID: "dependent-" + scenario.target, Enabled: true, Data: json.RawMessage(scenario.data)}, 0)
			check(t, err)
			err = store.RetireResource(ctx, p.Tenant, scenario.target, target.ID, target.Version, "admin")
			expect(t, err, domain.ErrConflict)
			if !strings.Contains(err.Error(), "/"+scenario.source+"/"+source.ID) {
				t.Fatalf("conflict omitted the active %s reference: %v", scenario.source, err)
			}
			source.Enabled = false
			_, err = store.PutResource(ctx, source, source.Version)
			check(t, err)
		})
	}
}

func TestProjectRetirementRevokesAuthorityWithoutDeletingHistory(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	project, err := store.PutResource(ctx, domain.Resource{Kind: "tenant", ID: p.Tenant, Enabled: true}, 0)
	check(t, err)
	t.Cleanup(func() {
		for _, table := range []string{"resource_revisions", "resources"} {
			_, err := store.db.ExecContext(context.Background(), "DELETE FROM "+table+" WHERE tenant_id='' AND kind='tenant' AND id=?", p.Tenant)
			check(t, err)
		}
	})
	key, err := store.NewKey(ctx, p.Tenant, p.App)
	check(t, err)
	conversation := create(t, store, ctx, p, "project-retirement")
	first := submit(t, store, ctx, p, conversation, "first", "existing user message")
	lease, running := claim(t, store, ctx, "worker", first)
	call := domain.ToolCall{ID: "call-1", Name: "tool", State: "pending"}
	running.Tools = []domain.ToolCall{call}
	running, err = store.Step(ctx, lease, running, nil, nil, nil)
	check(t, err)
	second := submit(t, store, ctx, p, conversation, "second", "queued input")
	check(t, store.RetireResource(ctx, "", "tenant", p.Tenant, project.Version, "admin"))

	_, err = store.Authenticate(ctx, key)
	expect(t, err, domain.ErrUnauthorized)
	_, err = store.NewKey(ctx, p.Tenant, "replacement")
	expect(t, err, domain.ErrNotFound)
	_, _, err = store.CreateConversation(ctx, p, "agent", "", "after-retirement")
	expect(t, err, domain.ErrNotFound)
	_, err = store.Submit(ctx, p, conversation.ID, domain.Input{Text: "must not enqueue"}, "chat", "late", nil)
	expect(t, err, domain.ErrNotFound)
	current, err := store.GetResource(ctx, "", "tenant", p.Tenant, 0)
	check(t, err)
	if current.Enabled {
		t.Fatalf("retired project appeared enabled")
	}
	projects, err := store.ListResources(ctx, "", "tenant")
	check(t, err)
	for _, listed := range projects {
		if listed.ID == p.Tenant {
			t.Fatal("retired project visible in project list")
		}
	}
	_, err = store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	expect(t, err, domain.ErrNotFound)
	_, err = store.GetResource(ctx, p.Tenant, "agent", "agent", 1)
	check(t, err)

	epoch, err := store.ConfigurationVersion(ctx)
	check(t, err)
	proposed := running
	call.State = "executing"
	proposed.Tools = []domain.ToolCall{call}
	_, err = store.GrantTool(ctx, lease, proposed, domain.Event{Type: "tool.status_changed"}, epoch)
	expect(t, err, domain.ErrConflict)
	running.Status = "failed"
	_, err = store.Step(ctx, lease, running, nil, nil, nil)
	check(t, err)
	_, _, err = store.Claim(ctx, "worker", time.Minute)
	expect(t, err, domain.ErrNotFound)
	stopped, err := store.GetRun(ctx, domain.Principal{Tenant: p.Tenant}, second.ID)
	check(t, err)
	if stopped.Status != "failed" || stopped.UserMessageID != "" || stopped.ErrorCode != "PROJECT_RETIRED" {
		t.Fatalf("retired project admitted queued input: %#v", stopped)
	}
	records, _, err := store.History(ctx, p.Tenant, conversation.ID)
	check(t, err)
	if len(records) != 1 || records[0].Text != "existing user message" {
		t.Fatalf("retired project did not retain prior history: %#v", records)
	}
}

func TestPlatformRetirementRespectsReferenceScope(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	other := fixture(t, store, ctx)
	global, err := store.PutResource(ctx, domain.Resource{Kind: "model", ID: newID("model"), Enabled: true}, 0)
	check(t, err)
	project, err := store.PutResource(ctx, domain.Resource{Kind: "tenant", ID: p.Tenant, Enabled: false}, 0)
	check(t, err)
	t.Cleanup(func() {
		for _, resource := range []domain.Resource{global, project} {
			for _, table := range []string{"resource_revisions", "resources"} {
				_, err := store.db.ExecContext(context.Background(), "DELETE FROM "+table+" WHERE tenant_id='' AND kind=? AND id=?", resource.Kind, resource.ID)
				check(t, err)
			}
		}
	})

	for _, paired := range []struct {
		Tenant, Scope string
	}{{p.Tenant, "public"}, {other.Tenant, "project"}} {
		local := global
		local.Tenant = paired.Tenant
		_, err := store.PutResource(ctx, local, 0)
		check(t, err)
		agent, err := store.GetResource(ctx, paired.Tenant, "agent", "agent", 0)
		check(t, err)
		agent.Data = json.RawMessage(fmt.Sprintf(`{"model":{"scope":%q,"id":%q}}`, paired.Scope, global.ID))
		_, err = store.PutResource(ctx, agent, agent.Version)
		check(t, err)
	}
	// A disabled project can be re-enabled, so its enabled saved references
	// still block removal. The same-name private model has a separate scope.
	check(t, store.RetireResource(ctx, p.Tenant, "model", global.ID, 1, "admin"))
	expect(t, store.RetireResource(ctx, "", "model", global.ID, 1, "admin"), domain.ErrConflict)
	check(t, store.RetireResource(ctx, "", "tenant", p.Tenant, project.Version, "admin"))
	check(t, store.RetireResource(ctx, "", "model", global.ID, 1, "admin"))
}

func TestAdminDeleteResourceRequiresSessionCSRFAndVersion(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	engine := server.New()
	api := &httpapi.API{Store: store}
	api.Register(engine, "administrator", "test-password", false)
	request := func(method, path, body string, extra ...ut.Header) *ut.ResponseRecorder {
		return ut.PerformRequest(engine.Engine, method, path, &ut.Body{Body: strings.NewReader(body), Len: len(body)},
			append([]ut.Header{{Key: "Content-Type", Value: "application/json"}}, extra...)...)
	}
	assertStatus := func(resp *ut.ResponseRecorder, status int) {
		t.Helper()
		if resp.Code != status {
			t.Fatalf("got HTTP %d, want %d, body %s", resp.Code, status, resp.Body.String())
		}
	}

	const resources = "/admin/v1/resources"
	body := fmt.Sprintf(`{"tenant_id":%q,"kind":"agent","id":"agent","version":1}`, p.Tenant)
	assertStatus(request(http.MethodDelete, resources, body), http.StatusUnauthorized)
	login := request(http.MethodPost, "/admin/v1/session", `{"username":"administrator","password":"test-password"}`)
	assertStatus(login, http.StatusOK)
	cookie, err := http.ParseSetCookie(string(login.Result().Header.Peek("Set-Cookie")))
	check(t, err)
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	check(t, json.Unmarshal(login.Body.Bytes(), &session))
	header := ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value}
	csrf := ut.Header{Key: "X-CSRF-Token", Value: session.CSRF}
	assertStatus(request(http.MethodDelete, resources, body, header), http.StatusForbidden)
	assertStatus(request(http.MethodDelete, resources, strings.Replace(body, `"version":1`, `"version":0`, 1), header, csrf), http.StatusBadRequest)
	assertStatus(request(http.MethodDelete, resources, strings.Replace(body, `"version":1`, `"version":2`, 1), header, csrf), http.StatusConflict)
	removed := request(http.MethodDelete, resources, body, header, csrf)
	assertStatus(removed, http.StatusNoContent)
	if removed.Body.Len() != 0 {
		t.Fatalf("204 response has a body: %s", removed.Body.String())
	}
	_, err = store.GetResource(ctx, p.Tenant, "agent", "agent", 0)
	expect(t, err, domain.ErrNotFound)
}
