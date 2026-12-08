package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/adapters/feishu"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

const scheduleCLI = "project:personal-tool"

type scheduleGrant struct {
	Access    string
	Expires   time.Time
	Refresh   bool
	ExpiresAt time.Time
}

type scheduleGrantDriver struct {
	grant        scheduleGrant
	duringRead   func(context.Context) error
	expectedUser string
}

func (d scheduleGrantDriver) AuthorizeToken(context.Context, domain.Principal, func(application.CLIAuthNotice) error) ([]byte, string, error) {
	raw, err := json.Marshal(d.grant)
	return raw, "", err
}

func (d scheduleGrantDriver) ResolveToken(ctx context.Context, p domain.Principal, raw []byte) (application.CLICredentials, []byte, error) {
	if d.expectedUser != p.ProjectUserID || p.App != "feishu:bot" || p.User != "ou_alice" || p.UserIssuer != "cli_original" {
		return application.CLICredentials{}, nil, fmt.Errorf("wrong delegated identity: %+v", p)
	}
	var grant scheduleGrant
	if err := json.Unmarshal(raw, &grant); err != nil {
		return application.CLICredentials{}, nil, err
	}
	if d.duringRead != nil {
		if err := d.duringRead(ctx); err != nil {
			return application.CLICredentials{}, nil, err
		}
	}
	if time.Now().Before(grant.Expires) {
		return application.CLICredentials{Env: map[string]string{"TEST_ACCESS": grant.Access}}, nil, nil
	}
	if !grant.Refresh || !time.Now().Before(grant.ExpiresAt) {
		return application.CLICredentials{}, nil, application.ErrCLIAuthRequired
	}
	grant.Access, grant.Expires = "renewed-access", time.Now().Add(time.Hour)
	next, err := json.Marshal(grant)
	return application.CLICredentials{Env: map[string]string{"TEST_ACCESS": grant.Access}}, next, err
}

func (d scheduleGrantDriver) AccountMetadata(_ domain.Principal, raw []byte) (domain.CLIAccountMetadata, error) {
	var grant scheduleGrant
	err := json.Unmarshal(raw, &grant)
	meta := domain.CLIAccountMetadata{ProviderAccountID: "external-42", Login: "verified-owner", ExpiresAt: &grant.Expires,
		RefreshAvailable: grant.Refresh}
	if grant.Refresh {
		meta.RefreshExpiresAt = &grant.ExpiresAt
	}
	return meta, err
}

func (scheduleGrantDriver) Arguments(args []string) ([]string, error) { return args, nil }

type sharedScheduleGrantDriver struct {
	scheduleGrantDriver
	provider string
}

func (d sharedScheduleGrantDriver) AccountProvider() string { return d.provider }
func (sharedScheduleGrantDriver) CheckRun(_ context.Context, run domain.Run) error {
	if run.Schedule == nil || run.Schedule.Personal == nil {
		return domain.ErrUnauthorized
	}
	return nil
}
func (sharedScheduleGrantDriver) Arguments([]string) ([]string, error) { return nil, nil }

type personalPlanFixture struct {
	store    *Store
	ctx      context.Context
	owner    domain.Principal
	plan     domain.Schedule
	accounts *application.PersonalCLIAccounts
}

func setUpPersonalPlan(t *testing.T, grant scheduleGrant) personalPlanFixture {
	t.Helper()
	return setUpPersonalPlanWithProvider(t, grant, "")
}

func setUpPersonalPlanWithProvider(t *testing.T, grant scheduleGrant, provider string) personalPlanFixture {
	t.Helper()
	store, ctx := openTestStore(t)
	plan := scheduleFixture(t, store, ctx)
	agent := configuredAgent(t, ctx, store, plan.Tenant, domain.Policy{})
	_, err := store.PutResource(ctx, domain.Resource{Tenant: plan.Tenant, Kind: "cli", ID: "personal-tool", Enabled: true,
		Data: json.RawMessage(`{"entry":"fixture/1.0/bin/fixture","software_version":"1.0"}`)}, 0)
	check(t, err)
	var config domain.Agent
	check(t, json.Unmarshal(agent.Data, &config))
	config.CLI = []domain.Binding{{Ref: domain.Ref{Scope: "project", ID: "personal-tool"}, Mode: "personal"}}
	agent.Data = storeJSON(t, config)
	_, err = store.PutResource(ctx, agent, agent.Version)
	check(t, err)
	users := &application.UserService{Repository: store}
	owner, err := users.Observe(ctx, domain.Principal{Tenant: plan.Tenant, App: "feishu:bot", User: "ou_alice"}, "feishu", "cli_original", "Alice")
	check(t, err)
	plan = createPrivatePlanFromChat(t, ctx, store, users, owner)
	secrets, err := application.NewSecrets(store, strings.Repeat("1", 64))
	check(t, err)
	driver := scheduleGrantDriver{grant: grant, expectedUser: owner.ProjectUserID}
	drivers := map[string]application.PersonalCLIDriver{scheduleCLI: driver}
	if provider != "" {
		scoped := sharedScheduleGrantDriver{scheduleGrantDriver: driver, provider: provider}
		drivers[scheduleCLI], drivers[provider] = scoped, scoped
	}
	accounts := &application.PersonalCLIAccounts{Catalog: store, Secrets: secrets, Users: users,
		Credentials: application.EncryptedCLICredentials{Repository: store, Secrets: secrets}, Drivers: drivers}
	notices := make(chan string, 1)
	if !accounts.Begin(ctx, owner, domain.ToolDefinition{Scope: "project", ResourceID: "personal-tool", Mode: "personal"}, "consent",
		func(_ context.Context, n application.CLIAuthNotice) error { notices <- n.Text; return nil }) {
		t.Fatal("could not start authorization")
	}
	select {
	case text := <-notices:
		if !strings.Contains(text, "已完成") {
			t.Fatalf("authorization failed: %s", text)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return personalPlanFixture{store: store, ctx: ctx, owner: owner, plan: plan, accounts: accounts}
}

func createPrivatePlanFromChat(t *testing.T, ctx context.Context, store *Store, users *application.UserService, owner domain.Principal) domain.Schedule {
	t.Helper()
	event := application.Inbox{Tenant: owner.Tenant, BindingID: "bot", MessageID: "om_plan", ChatID: "p2p:oc_private",
		Sender: owner.User, Kind: "text", Text: "每天在这里发周报", Payload: `{"app_id":"cli_original"}`}
	_, err := store.PutInbox(ctx, event)
	check(t, err)
	conversation, err := store.ChannelConversation(ctx, event, "agent", false)
	check(t, err)
	run, err := store.Submit(ctx, owner, conversation.ID, domain.Input{Text: event.Text}, "chat", "create-from-private",
		&domain.Origin{BindingID: event.BindingID, MessageID: event.MessageID, ChatID: event.ChatID})
	check(t, err)
	bot := feishu.New(store, nil, nil)
	worker := &runtime.Worker{Store: store, Users: users,
		ScheduleTools: bot.ScheduleTools(&application.ScheduleService{Repository: store}),
		Model: modelFunc(func(_ context.Context, _ domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "call_create_private", Name: "schedule_create",
				Arguments: json.RawMessage(`{"name":"周报","instructions":"汇总周报","cron":"0 9 * * *"}`)}}}, nil
		})}
	check(t, worker.ProcessNext(ctx, "private-chat"))
	confirmation := requireRunStatus(t, ctx, store, owner, run.ID, "succeeded")
	plans, err := store.ListSchedules(ctx, owner.Tenant)
	check(t, err)
	if len(plans) != 1 || plans[0].Personal == nil || !plans[0].PersonalExecution || plans[0].CreatorUserID != owner.ProjectUserID ||
		plans[0].Personal.UserID != owner.ProjectUserID || plans[0].Personal.AppID != owner.UserIssuer || plans[0].Personal.OpenID != owner.User ||
		plans[0].Delivery == nil || plans[0].Delivery.RecipientType != "open_id" || plans[0].Delivery.RecipientID != owner.User ||
		confirmation.Result == nil || !strings.Contains(confirmation.Result.Text, "个人 CLI 将使用你的授权") {
		t.Fatalf("private chat did not pin the creator and delivery target: plans=%+v, result=%+v", plans, confirmation.Result)
	}
	return plans[0]
}

func (p personalPlanFixture) fire(t *testing.T) domain.ScheduleFiring {
	t.Helper()
	now, err := dbTime(p.ctx, p.store.db)
	check(t, err)
	slot := now.Truncate(time.Minute)
	moveScheduleSlot(t, p.ctx, p.store, p.plan, slot)
	check(t, p.store.WithScheduleLeadership(p.ctx, func(d application.ScheduleDispatcher) error {
		dispatchSchedule(t, p.ctx, d, slot, true)
		return nil
	}))
	firings, err := p.store.ScheduleFirings(p.ctx, p.owner.Tenant, p.plan.ID, 10)
	check(t, err)
	if len(firings) != 1 || firings[0].RunID == "" {
		t.Fatalf("missing private scheduled run: %+v", firings)
	}
	return firings[0]
}

func (p personalPlanFixture) worker(execute func(context.Context, domain.Invocation) domain.ToolResult) *runtime.Worker {
	return &runtime.Worker{Store: p.store, Accounts: p.accounts, Users: p.accounts.Users, Local: testExecutor{execute: execute},
		Model: modelFunc(func(_ context.Context, req domain.ModelRequest, _ func(string)) (domain.ModelResponse, error) {
			for _, msg := range req.Messages {
				if msg.Role == "tool" {
					return domain.ModelResponse{Text: "done"}, nil
				}
			}
			return domain.ModelResponse{Calls: []domain.ToolCall{{ID: "call_private", Name: "cli_personal-tool",
				Arguments: json.RawMessage(`{"args":["safe-test"]}`)}}}, nil
		})}
}

func TestPrivateScheduleRefreshesExpiredCreatorGrantAndProjectsCurrentAccount(t *testing.T) {
	p := setUpPersonalPlan(t, scheduleGrant{Access: "old-access", Expires: time.Now().Add(-time.Minute),
		Refresh: true, ExpiresAt: time.Now().Add(time.Hour)})
	grants, err := p.accounts.ListUserAuthorizations(p.ctx, p.owner.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if len(grants) != 1 || grants[0].Status != "refreshable" || grants[0].Metadata.Login != "verified-owner" {
		t.Fatalf("wrong authorization for the project user: %+v", grants)
	}
	fire := p.fire(t)
	var used string
	worker := p.worker(func(_ context.Context, in domain.Invocation) domain.ToolResult {
		used = in.Env["TEST_ACCESS"]
		return domain.ToolResult{State: "succeeded", Text: "ok"}
	})
	check(t, worker.ProcessNext(p.ctx, "refresh-worker"))
	r := requireRunStatus(t, p.ctx, p.store, domain.Principal{Tenant: p.owner.Tenant}, fire.RunID, "succeeded")
	grants, err = p.accounts.ListUserAuthorizations(p.ctx, p.owner.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if used != "renewed-access" || r.User != "" || len(grants) != 1 || grants[0].Status != "active" {
		t.Fatalf("expired grant not refreshed through the personal worker, status=%+v", grants)
	}
}

func TestRevokingSharedGrantPausesItsPersonalSchedule(t *testing.T) {
	provider := "project:shared-provider"
	p := setUpPersonalPlanWithProvider(t, scheduleGrant{Access: "access", Expires: time.Now().Add(time.Hour)}, provider)
	fire := p.fire(t)
	worker := p.worker(func(_ context.Context, in domain.Invocation) domain.ToolResult {
		if in.CLIArgs == nil || len(in.CLIArgs) != 0 {
			t.Error("driver did not override the model's arguments with an empty list")
		}
		return domain.ToolResult{State: "succeeded", Text: "ok"}
	})
	check(t, worker.ProcessNext(p.ctx, "shared-grant-worker"))
	requireRunStatus(t, p.ctx, p.store, domain.Principal{Tenant: p.owner.Tenant}, fire.RunID, "succeeded")

	grants, err := p.accounts.ListUserAuthorizations(p.ctx, p.owner.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if len(grants) != 1 || grants[0].Provider != provider {
		t.Fatalf("wrong grant provider: %+v", grants)
	}
	check(t, p.accounts.RevokeUserAuthorization(p.ctx, p.owner.Tenant, p.owner.ProjectUserID, grants[0].ID, "admin"))
	plans, err := p.store.ListSchedules(p.ctx, p.owner.Tenant)
	check(t, err)
	if len(plans) != 1 || plans[0].Enabled || plans[0].PauseReason != "authorization_revoked" {
		t.Fatalf("revocation did not pause the dependent plan: %+v", plans)
	}
}

func TestPrivateSchedulePausesWhenOwnerGrantCannotBeRefreshed(t *testing.T) {
	p := setUpPersonalPlan(t, scheduleGrant{Access: "old-access", Expires: time.Now().Add(-time.Hour),
		Refresh: true, ExpiresAt: time.Now().Add(-time.Minute)})
	fire := p.fire(t)
	worker := p.worker(func(_ context.Context, _ domain.Invocation) domain.ToolResult {
		t.Error("expired grant reached the tool")
		return domain.ToolResult{State: "succeeded"}
	})
	check(t, worker.ProcessNext(p.ctx, "expired-worker"))
	r := requireRunStatus(t, p.ctx, p.store, domain.Principal{Tenant: p.owner.Tenant}, fire.RunID, "failed")
	plans, err := p.store.ListSchedules(p.ctx, p.owner.Tenant)
	check(t, err)
	delivery, err := p.store.LookupDelivery(p.ctx, p.owner.Tenant, scheduledDeliveryPrefix+r.ID)
	check(t, err)
	if r.ErrorCode != "PERSONAL_SCHEDULE_AUTH_REQUIRED" || len(plans) != 1 || plans[0].Enabled ||
		plans[0].PauseReason != "authorization_required" || delivery.Target.RecipientID != p.owner.User ||
		!strings.Contains(delivery.Text, "重新授权") {
		t.Fatalf("expired grant didn't pause and notify the owner: %+v %+v %+v", r, plans, delivery)
	}
}

func TestRevocationDuringCredentialReadPreventsScheduledToolStart(t *testing.T) {
	p := setUpPersonalPlan(t, scheduleGrant{Access: "still-valid", Expires: time.Now().Add(time.Hour)})
	fire := p.fire(t)
	grants, err := p.accounts.ListUserAuthorizations(p.ctx, p.owner.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if len(grants) != 1 {
		t.Fatalf("no authorization: %+v", grants)
	}
	inRead, released := make(chan struct{}), make(chan struct{})
	defer closeAfterTest(released)
	p.accounts.Drivers[scheduleCLI] = scheduleGrantDriver{expectedUser: p.owner.ProjectUserID, duringRead: func(ctx context.Context) error {
		close(inRead)
		select {
		case <-released:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}}
	var starts atomic.Int32
	worker := p.worker(func(_ context.Context, _ domain.Invocation) domain.ToolResult {
		starts.Add(1)
		return domain.ToolResult{State: "succeeded"}
	})
	finished := make(chan error, 1)
	go func() { finished <- worker.ProcessNext(p.ctx, "revocation-worker") }()
	select {
	case <-inRead:
	case err := <-finished:
		t.Fatalf("task never reached credential checkout: %v", err)
	case <-p.ctx.Done():
		t.Fatal(p.ctx.Err())
	}
	check(t, p.accounts.RevokeUserAuthorization(p.ctx, p.owner.Tenant, p.owner.ProjectUserID, grants[0].ID, "admin"))
	close(released)
	check(t, <-finished)
	r := requireRunStatus(t, p.ctx, p.store, domain.Principal{Tenant: p.owner.Tenant}, fire.RunID, "failed")
	plans, err := p.store.ListSchedules(p.ctx, p.owner.Tenant)
	check(t, err)
	grants, err = p.accounts.ListUserAuthorizations(p.ctx, p.owner.Tenant, p.owner.ProjectUserID)
	check(t, err)
	if starts.Load() != 0 || r.ErrorCode != "PERSONAL_SCHEDULE_AUTH_REQUIRED" || len(plans) != 1 ||
		plans[0].Enabled || plans[0].PauseReason != "authorization_revoked" || len(grants) != 1 || grants[0].Status != "revoked" {
		t.Fatalf("revocation did not fence execution: starts=%d plans=%+v grants=%+v", starts.Load(), plans, grants)
	}
	tool := domain.ToolDefinition{Scope: "project", ResourceID: "personal-tool", Mode: "personal"}
	if _, err := p.accounts.ResolveCLIAccount(p.ctx, p.owner, tool); !errors.Is(err, application.ErrCLIAuthRequired) {
		t.Fatalf("revoked credentials remained available: %v", err)
	}
}

func closeAfterTest(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}
