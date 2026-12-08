package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type sharedManagedCLIDriver struct {
	consents atomic.Int32
}

func (*sharedManagedCLIDriver) AccountProvider() string { return "platform:fixture-provider" }
func (*sharedManagedCLIDriver) CheckRun(_ context.Context, run domain.Run) error {
	if run.Origin == nil {
		return domain.ErrUnauthorized
	}
	return nil
}
func (*sharedManagedCLIDriver) Arguments(args []string) ([]string, error) { return args, nil }

func (d *sharedManagedCLIDriver) AuthorizeToken(_ context.Context, p domain.Principal, _ func(application.CLIAuthNotice) error) ([]byte, string, error) {
	d.consents.Add(1)
	return []byte("fixture-grant:" + p.User), "", nil
}

func (*sharedManagedCLIDriver) ResolveToken(_ context.Context, p domain.Principal, grant []byte) (application.CLICredentials, []byte, error) {
	if string(grant) != "fixture-grant:"+p.User {
		return application.CLICredentials{}, nil, domain.ErrUnauthorized
	}
	return application.CLICredentials{Input: &domain.CLIInput{
		Secret: grant, ExpiresAt: time.Now().Add(time.Minute),
	}}, nil, nil
}

func TestTwoManagedCLIResourcesShareOneRevocablePersonalAccount(t *testing.T) {
	store, ctx := openTestStore(t)
	base := fixture(t, store, ctx)
	users := &application.UserService{Repository: store}
	observe := func(user string) domain.Principal {
		p, err := users.Observe(ctx, domain.Principal{Tenant: base.Tenant, App: "feishu:bot", User: user}, "feishu", "app-id", user)
		check(t, err)
		return p
	}
	alice, bob := observe("ou_alice"), observe("ou_bob")
	secrets, err := application.NewSecrets(store, strings.Repeat("42", 32))
	check(t, err)
	driver := &sharedManagedCLIDriver{}
	accounts := &application.PersonalCLIAccounts{
		Catalog: store, Secrets: secrets, Users: users,
		Credentials: application.EncryptedCLICredentials{Repository: store, Secrets: secrets},
		Drivers: map[string]application.PersonalCLIDriver{
			"platform:fixture-first": driver, "platform:fixture-second": driver, driver.AccountProvider(): driver,
		},
	}
	first := domain.ToolDefinition{Kind: "cli", Mode: "personal", Scope: "platform", ResourceID: "fixture-first"}
	second := domain.ToolDefinition{Kind: "cli", Mode: "personal", Scope: "platform", ResourceID: "fixture-second"}
	ready := make(chan string, 1)
	if !accounts.Begin(ctx, alice, first, "fixture-request", func(_ context.Context, notice application.CLIAuthNotice) error {
		ready <- notice.Text
		return nil
	}) {
		t.Fatal("personal consent did not begin")
	}
	select {
	case text := <-ready:
		if !strings.Contains(text, "个人授权已完成") {
			t.Fatalf("unexpected consent result %q", text)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	for _, tool := range []domain.ToolDefinition{first, second} {
		resolved, err := accounts.ResolveCLIAccount(ctx, alice, tool)
		check(t, err)
		if resolved.Input == nil || string(resolved.Input.Secret) != "fixture-grant:ou_alice" || len(resolved.Env) != 0 {
			t.Fatalf("missing invocation material for %s", tool.ResourceID)
		}
		if _, err := accounts.ResolveCLIAccount(ctx, bob, tool); !errors.Is(err, application.ErrCLIAuthRequired) {
			t.Fatalf("other user could use the grant: %v", err)
		}
	}
	call := domain.ToolCall{Definition: first, Arguments: json.RawMessage(`{"args":["list"]}`)}
	run := domain.Run{Kind: "chat", App: alice.App, User: alice.User}
	if err := accounts.CheckCLIInvocation(ctx, run, call); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("accepted an invocation without trusted origin: %v", err)
	}
	for _, chat := range []string{"p2p:oc_private", "group:oc_group", "group:oc_group:thread:omt_topic"} {
		run.Origin = &domain.Origin{BindingID: "bot", MessageID: "om_message", ChatID: chat}
		check(t, accounts.CheckCLIInvocation(ctx, run, call))
	}
	auth, err := accounts.ListUserAuthorizations(ctx, alice.Tenant, alice.ProjectUserID)
	check(t, err)
	if len(auth) != 1 || auth[0].Provider != driver.AccountProvider() || driver.consents.Load() != 1 {
		t.Fatalf("expected one shared authorization, got %+v", auth)
	}
	check(t, accounts.RevokeUserAuthorization(ctx, alice.Tenant, alice.ProjectUserID, auth[0].ID, "admin"))
	for _, tool := range []domain.ToolDefinition{first, second} {
		if _, err := accounts.ResolveCLIAccount(ctx, alice, tool); !errors.Is(err, application.ErrCLIAuthRequired) {
			t.Fatalf("revoked grant usable for %s: %v", tool.ResourceID, err)
		}
	}
}
