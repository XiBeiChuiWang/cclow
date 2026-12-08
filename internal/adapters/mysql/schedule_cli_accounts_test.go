package mysql

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

type cliAccountResolverFunc func(context.Context, domain.Principal, domain.ToolDefinition) (application.CLICredentials, error)

func (f cliAccountResolverFunc) ResolveCLIAccount(ctx context.Context, p domain.Principal, tool domain.ToolDefinition) (application.CLICredentials, error) {
	return f(ctx, p, tool)
}

func TestManagedCLIStatusSettlesWithoutLaunchingCLI(t *testing.T) {
	store, ctx := openTestStore(t)
	p := fixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, p.Tenant, domain.Policy{})
	_, err := store.PutResource(ctx, domain.Resource{Tenant: p.Tenant, Kind: "cli", ID: "managed-status", Enabled: true,
		Data: json.RawMessage(`{"entry":"fixture/1.0/bin/fixture","software_version":"1.0"}`)}, 0)
	check(t, err)
	var config domain.Agent
	check(t, json.Unmarshal(agent.Data, &config))
	config.CLI = []domain.Binding{{Ref: domain.Ref{Scope: "project", ID: "managed-status"}, Mode: "service", Account: "managed-account"}}
	agent.Data = storeJSON(t, config)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	conv := create(t, store, ctx, p, "check-status")
	run := submit(t, store, ctx, p, conv, "auth-status", "check account status")
	worker := &runtime.Worker{
		Store: store,
		Accounts: cliAccountResolverFunc(func(_ context.Context, _ domain.Principal, tool domain.ToolDefinition) (application.CLICredentials, error) {
			if tool.Mode != "service" || tool.Account != "managed-account" {
				t.Fatalf("wrong CLI authorization: %+v", tool)
			}
			return application.CLICredentials{ReadOnlyCommand: func(args []string) (string, bool) {
				return `{"authorized":true}`, len(args) == 2 && args[0] == "auth" && args[1] == "status"
			}}, nil
		}),
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			for _, message := range req.Messages {
				if message.Role == "tool" {
					return domain.ModelResponse{Text: "checked"}, nil
				}
			}
			return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "call_status", Name: "cli_managed-status",
				Arguments: json.RawMessage(`{"args":["auth","status"]}`)}}}, nil
		}),
	}
	check(t, worker.ProcessNext(ctx, "status-worker"))
	result := requireRunStatus(t, ctx, store, p, run.ID, "succeeded")
	if len(result.Tools) != 1 || result.Tools[0].State != "succeeded" || result.Tools[0].Result != `{"authorized":true}` {
		t.Fatalf("managed result was not settled without a local executor: %+v", result.Tools)
	}
}

func TestAdminScheduleSelectsServiceAccountWithoutChangingPersonalCLI(t *testing.T) {
	p := setUpPersonalPlan(t, scheduleGrant{Access: "personal-access", Expires: time.Now().Add(time.Hour)})
	store, ctx := p.store, p.ctx
	admin := domain.Principal{Tenant: p.owner.Tenant}
	secret, err := p.accounts.Secrets.(*application.Secrets).Seal(admin.Tenant, "service-secret", "service-access")
	check(t, err)
	_, err = store.PutResource(ctx, domain.Resource{Tenant: admin.Tenant, Kind: "secret", ID: "service-secret", Enabled: true,
		Data: storeJSON(t, map[string]string{"ciphertext": secret})}, 0)
	check(t, err)
	account, err := store.PutResource(ctx, domain.Resource{Tenant: admin.Tenant, Kind: "account", ID: "scheduled-service", Enabled: true,
		Data: json.RawMessage(`{"provider":"project:personal-tool","secret_env":{"TEST_ACCESS":"service-secret"}}`)}, 0)
	check(t, err)
	agent, err := store.GetResource(ctx, admin.Tenant, "agent", "agent", 0)
	check(t, err)
	var data map[string]json.RawMessage
	check(t, json.Unmarshal(agent.Data, &data))
	data["cli"] = json.RawMessage(`[{"ref":{"scope":"project","id":"personal-tool"},"mode":"personal","background_account":"scheduled-service"}]`)
	agent.Data = storeJSON(t, data)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)

	var checked []domain.Invocation
	worker := p.worker(func(_ context.Context, in domain.Invocation) domain.ToolResult {
		checked = append(checked, in)
		return domain.ToolResult{State: "succeeded", Text: "ok"}
	})
	process := func(runID, wantMode, wantAccount string) domain.ToolCall {
		t.Helper()
		checked = nil
		check(t, worker.ProcessNext(ctx, "split-cli-identity"))
		run := requireRunStatus(t, ctx, store, admin, runID, "succeeded")
		if len(run.Tools) != 1 || run.Tools[0].Definition.Mode != wantMode || run.Tools[0].Definition.Account != wantAccount {
			t.Fatalf("run %s has wrong CLI identity, want %s/%s, tools=%+v", runID, wantMode, wantAccount, run.Tools)
		}
		return run.Tools[0]
	}
	verifyPersonal := func(runID string) {
		t.Helper()
		if call := process(runID, "personal", ""); call.State != "succeeded" || len(checked) != 1 ||
			checked[0].Env["TEST_ACCESS"] != "personal-access" {
			t.Fatalf("run %s did not use the creator's personal grant: %+v", runID, call)
		}
	}
	verifyService := func(runID string) {
		t.Helper()
		if call := process(runID, "service", account.ID); call.State != "succeeded" || len(checked) != 1 ||
			checked[0].Env["TEST_ACCESS"] != "service-access" {
			t.Fatalf("run %s did not use the scheduled service grant: %+v", runID, call)
		}
	}

	draft := domain.Schedule{Tenant: admin.Tenant, AgentID: "agent", Name: "后台日报", Instructions: "生成日报", Cron: "0 9 * * *", Enabled: true}
	schedules := application.ScheduleService{Repository: store}
	plan, err := schedules.Save(ctx, draft, "admin")
	check(t, err)
	trial, err := store.TrialSchedule(ctx, admin.Tenant, plan.ID, "configured-trial")
	check(t, err)
	verifyService(trial.RunID)

	now, err := dbTime(ctx, store.db)
	check(t, err)
	slot := now.Truncate(time.Minute)
	moveScheduleSlot(t, ctx, store, plan, slot)
	check(t, store.WithScheduleLeadership(ctx, func(d application.ScheduleDispatcher) error {
		dispatchSchedule(t, ctx, d, slot, true)
		return nil
	}))
	firings, err := store.ScheduleFirings(ctx, admin.Tenant, plan.ID, 10)
	check(t, err)
	var scheduledRunID string
	for _, firing := range firings {
		if firing.Trigger == "scheduled" {
			scheduledRunID = firing.RunID
		}
	}
	if len(firings) != 2 || scheduledRunID == "" {
		t.Fatalf("missing automatic firing: %+v", firings)
	}
	verifyService(scheduledRunID)

	conv := create(t, store, ctx, p.owner, "interactive-cli")
	chat := submit(t, store, ctx, p.owner, conv, "request-cli", "读取我的资源")
	verifyPersonal(chat.ID)
	verifyPersonal(p.fire(t).RunID)

	// A user's chat-created plan has no authority to select the admin account.
	draft.CreatedBy, draft.CreatorUserID = "feishu:someone", p.owner.ProjectUserID
	draft.Delivery = &domain.DeliveryTarget{BindingID: "bot", AppID: "cli_original", RecipientType: "chat_id", RecipientID: "oc_group"}
	fromChat, err := schedules.CreateFromChat(ctx, draft, "created-in-group")
	check(t, err)
	groupTrial, err := store.TrialSchedule(ctx, admin.Tenant, fromChat.ID, "group-trial")
	check(t, err)
	if call := process(groupTrial.RunID, "personal", ""); call.State != "failed" || len(checked) != 0 {
		t.Fatalf("chat-created plan gained a service account: %+v", call)
	}

	grants, err := p.accounts.ListUserAuthorizations(ctx, admin.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if len(grants) != 1 {
		t.Fatalf("unexpected number of personal grants: %d", len(grants))
	}
	check(t, p.accounts.RevokeUserAuthorization(ctx, admin.Tenant, p.owner.ProjectUserID, grants[0].ID, "admin"))
	trial, err = store.TrialSchedule(ctx, admin.Tenant, plan.ID, "after-revoking-personal")
	check(t, err)
	verifyService(trial.RunID)
	conv = create(t, store, ctx, p.owner, "interactive-cli-revoked")
	chat = submit(t, store, ctx, p.owner, conv, "request-cli", "读取我的资源")
	if call := process(chat.ID, "personal", ""); call.State != "failed" || len(checked) != 0 {
		t.Fatalf("revoked personal grant fell back to the service account: %+v", call)
	}

	expect(t, store.RetireResource(ctx, admin.Tenant, "account", account.ID, account.Version, "admin"), domain.ErrConflict)
	account.Enabled = false
	_, err = store.PutResource(ctx, account, account.Version)
	check(t, err)
	trial, err = store.TrialSchedule(ctx, admin.Tenant, plan.ID, "after-disabling-account")
	check(t, err)
	if call := process(trial.RunID, "service", account.ID); call.State != "failed" || len(checked) != 0 ||
		!strings.Contains(call.Result, "service account is unavailable") {
		t.Fatalf("disabled service account did not block execution: %+v", call)
	}
}
