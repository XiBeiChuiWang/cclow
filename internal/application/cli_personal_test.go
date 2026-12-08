package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type personalTestCatalog struct {
	Catalog
	account domain.Resource
}

func (s *personalTestCatalog) ListResources(context.Context, string, string) ([]domain.Resource, error) {
	return []domain.Resource{s.account}, nil
}
func (s *personalTestCatalog) GetResource(_ context.Context, _, kind, id string, _ int64) (domain.Resource, error) {
	if kind == "cli" {
		return domain.Resource{ID: id, Enabled: true, Data: json.RawMessage(`{"entry":"fixture/1/bin/fixture","software_version":"1"}`)}, nil
	}
	return domain.Resource{}, domain.ErrNotFound
}

type personalTestDriver struct {
	PersonalCLIDriver
	err error
	got string
}

func (d *personalTestDriver) ResolveToken(_ context.Context, _ domain.Principal, _ []byte) (CLICredentials, []byte, error) {
	d.got = "resolved"
	return CLICredentials{Env: map[string]string{"TOKEN": "fixture"}}, nil, d.err
}
func (d *personalTestDriver) Arguments(args []string) ([]string, error) { return args, nil }

func TestManagedPersonalCLIUsesOwnerProfileAndRequestsReauthorization(t *testing.T) {
	driver := &personalTestDriver{}
	catalog := &personalTestCatalog{account: domain.Resource{ID: "account", Enabled: true,
		Data: json.RawMessage(`{"provider":"platform:gh","owner":"feishu:bot/alice","profile":"managed-profile","managed":true,"project_user_id":"user_alice","user_issuer":"cli_fixture"}`)}}
	profiles := &personalTestCredentials{}
	accounts := &PersonalCLIAccounts{Catalog: catalog, Credentials: profiles, Drivers: map[string]PersonalCLIDriver{"platform:gh": driver}}
	user := domain.Principal{Tenant: "tenant", App: "feishu:bot", User: "alice", ProjectUserID: "user_alice", UserIssuer: "cli_fixture"}
	tool := domain.ToolDefinition{ResourceID: "gh", Scope: "platform", Mode: "personal"}
	credential, err := accounts.ResolveCLIAccount(context.Background(), user, tool)
	if err != nil || driver.got != "resolved" || credential.Env["TOKEN"] != "fixture" {
		t.Fatalf("expected the authorized profile, got %q, %q, %v", driver.got, credential.Env["TOKEN"], err)
	}
	user.User = "bob"
	if _, err = accounts.ResolveCLIAccount(context.Background(), user, tool); !errors.Is(err, ErrCLIAuthRequired) {
		t.Fatalf("different user should require authorization: %v", err)
	}
	user.User = "alice"
	driver.err = ErrCLIAuthRequired
	if _, err = accounts.ResolveCLIAccount(context.Background(), user, tool); !errors.Is(err, ErrCLIAuthRequired) {
		t.Fatalf("invalid provider credentials should require authorization: %v", err)
	}
	driver.got = ""
	profiles.openErr = domain.ErrNotFound
	if _, err = accounts.ResolveCLIAccount(context.Background(), user, tool); !errors.Is(err, ErrCLIAuthRequired) || driver.got != "" {
		t.Fatalf("legacy account with no stored credentials reached the CLI: %q, %v", driver.got, err)
	}
}

type authorizingDriver struct {
	personalTestDriver
	allow <-chan struct{}
}

func (d authorizingDriver) AuthorizeToken(ctx context.Context, _ domain.Principal, notify func(CLIAuthNotice) error) ([]byte, string, error) {
	if err := notify(CLIAuthNotice{Text: "consent link", URL: "https://github.com/login/device"}); err != nil {
		return nil, "", err
	}
	select {
	case <-d.allow:
		return []byte("fixture"), "", nil
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
}

type personalTestCredentials struct {
	saved   chan domain.Resource
	openErr error
}

func (*personalTestCredentials) ProfileVersion(context.Context, string, string) (int64, error) {
	return 0, nil
}

func (v *personalTestCredentials) Publish(_ context.Context, resource domain.Resource, _ string, _ []byte) error {
	v.saved <- resource
	return nil
}

func (v *personalTestCredentials) Open(_ context.Context, _ domain.Resource, _ string) ([]byte, func([]byte) error, error) {
	if v.openErr != nil {
		return nil, nil, v.openErr
	}
	return []byte("fixture"), func([]byte) error { return nil }, nil
}

func TestPersonalCLIOnlyPublishesAfterConsentAndDeduplicatesPendingRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	saved := make(chan domain.Resource, 1)
	allow := make(chan struct{})
	notify := make(chan string, 3)
	accounts := &PersonalCLIAccounts{Catalog: &personalTestCatalog{}, Credentials: &personalTestCredentials{saved: saved}, Drivers: map[string]PersonalCLIDriver{"platform:gh": &authorizingDriver{allow: allow}}}
	p := domain.Principal{Tenant: "tenant", App: "feishu:bot", User: "alice", ProjectUserID: "user_alice", UserIssuer: "cli_fixture"}
	tool := domain.ToolDefinition{ResourceID: "gh", Scope: "platform", Mode: "personal"}
	send := func(ctx context.Context, notice CLIAuthNotice) error {
		select {
		case notify <- notice.Text:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for i := 0; i < 2; i++ {
		if !accounts.Begin(ctx, p, tool, "same-request", send) {
			t.Fatal("expected personal authorization to be queued")
		}
	}
	select {
	case prompt := <-notify:
		if prompt != "consent link" {
			t.Fatalf("unexpected first prompt: %q", prompt)
		}
	case <-ctx.Done():
		t.Fatal("personal authorization did not prompt")
	}
	select {
	case <-saved:
		t.Fatal("saved an account before the user consented")
	default:
	}
	close(allow)
	select {
	case row := <-saved:
		var account domain.Account
		if err := json.Unmarshal(row.Data, &account); err != nil || account.Owner != "feishu:bot/alice" ||
			account.Profile == "" || !account.Managed || row.Tenant != p.Tenant {
			t.Fatalf("consented account has wrong scope: %+v, %v", account, err)
		}
	case <-ctx.Done():
		t.Fatal("consented account was not stored")
	}
	select {
	case notice := <-notify:
		if !strings.Contains(notice, "个人授权已完成") {
			t.Fatalf("expected one completion, got %q", notice)
		}
	case <-ctx.Done():
		t.Fatal("authorization completion was not delivered")
	}
}

func TestPendingPersonalAuthorizationReturnsLinkToNewRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	allow := make(chan struct{})
	defer close(allow)
	accounts := &PersonalCLIAccounts{
		Catalog:     &personalTestCatalog{},
		Credentials: &personalTestCredentials{saved: make(chan domain.Resource, 1)},
		Drivers:     map[string]PersonalCLIDriver{"platform:gh": &authorizingDriver{allow: allow}},
	}
	p := domain.Principal{Tenant: "tenant", App: "feishu:bot", User: "alice", ProjectUserID: "user_alice", UserIssuer: "cli_fixture"}
	tool := domain.ToolDefinition{ResourceID: "gh", Scope: "platform", Mode: "personal"}
	first, second := make(chan string, 2), make(chan string, 2)
	for i, inbox := range []chan string{first, second} {
		if !accounts.Begin(ctx, p, tool, string(rune('a'+i)), func(_ context.Context, notice CLIAuthNotice) error {
			inbox <- notice.Text
			return nil
		}) {
			t.Fatal("expected authorization to be available")
		}
		select {
		case text := <-inbox:
			if text != "consent link" {
				t.Fatalf("expected the existing consent link, got %q", text)
			}
		case <-ctx.Done():
			t.Fatal("the request did not get an authorization link")
		}
	}
}
