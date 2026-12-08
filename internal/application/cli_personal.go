package application

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

// PersonalCLIDriver performs provider consent and token refresh. It receives the
// trusted task identity after the application has selected the account.
type PersonalCLIDriver interface {
	AuthorizeToken(context.Context, domain.Principal, func(CLIAuthNotice) error) ([]byte, string, error)
	ResolveToken(context.Context, domain.Principal, []byte) (credentials CLICredentials, updated []byte, err error)
	Arguments([]string) ([]string, error)
}

// ScopedPersonalCLIDriver validates the trusted run before its CLI can use a
// personal grant. Related CLI drivers may use the same registered provider key.
type ScopedPersonalCLIDriver interface {
	PersonalCLIDriver
	AccountProvider() string
	CheckRun(context.Context, domain.Run) error
}

func (a *PersonalCLIAccounts) CheckCLIInvocation(ctx context.Context, run domain.Run, call domain.ToolCall) error {
	tool := call.Definition
	key := tool.Scope + ":" + tool.ResourceID
	driver, ok := a.Drivers[key].(ScopedPersonalCLIDriver)
	if !ok {
		return nil
	}
	if !personalCLI(tool) {
		return errors.New("该受管 CLI 必须绑定个人账号")
	}
	if _, err := a.accountProvider(key, driver); err != nil {
		return err
	}
	if err := driver.CheckRun(ctx, run); err != nil {
		return err
	}
	var input struct {
		Args []string `json:"args"`
	}
	if err := json.Unmarshal(call.Arguments, &input); err != nil {
		return err
	}
	_, err := driver.Arguments(input.Args)
	return err
}

func (a *PersonalCLIAccounts) accountProvider(toolID string, driver PersonalCLIDriver) (string, error) {
	scoped, ok := driver.(ScopedPersonalCLIDriver)
	if !ok {
		return toolID, nil
	}
	provider := scoped.AccountProvider()
	if provider == "" {
		return toolID, nil
	}
	canonical, ok := a.Drivers[provider].(ScopedPersonalCLIDriver)
	if !ok || canonical.AccountProvider() != provider {
		return "", errors.New("共享的 CLI 授权提供方未注册")
	}
	return provider, nil
}

// PersonalAccountProvider identifies the grant a personal schedule depends on.
func (a *PersonalCLIAccounts) PersonalAccountProvider(tool domain.ToolDefinition) (string, error) {
	key := tool.Scope + ":" + tool.ResourceID
	return a.accountProvider(key, a.Drivers[key])
}

type cliFailureClassifier interface {
	FailedWithoutEffect([]string, int, []byte) bool
}

type CLIAuthNotice struct {
	Text string
	URL  string
	Code string
}

type cliAuthNotifier func(context.Context, CLIAuthNotice) error

type pendingCLIAuth struct {
	requestID string
	notify    cliAuthNotifier
	prompt    CLIAuthNotice
}

type PersonalCLIAccounts struct {
	Catalog     Catalog
	Secrets     domain.CredentialResolver
	Drivers     map[string]PersonalCLIDriver
	Credentials ManagedCLICredentials
	Users       *UserService
	mu          sync.Mutex
	pending     map[string]*pendingCLIAuth
}

func (a *PersonalCLIAccounts) ResolveCLIAccount(ctx context.Context, p domain.Principal, tool domain.ToolDefinition) (CLICredentials, error) {
	base := CatalogCLIAccounts{Catalog: a.Catalog, Secrets: a.Secrets}
	provider := tool.Scope + ":" + tool.ResourceID
	driver := a.Drivers[provider]
	base.serviceDriver, _ = driver.(cliServiceDriver)
	if _, scoped := driver.(ScopedPersonalCLIDriver); scoped && !personalCLI(tool) {
		return CLICredentials{}, errors.New("该受管 CLI 必须绑定个人账号")
	}
	if !personalCLI(tool) || driver == nil {
		credential, err := base.ResolveCLIAccount(ctx, p, tool)
		if classifier, ok := driver.(cliFailureClassifier); ok {
			credential.FailedWithoutEffect = classifier.FailedWithoutEffect
		}
		return credential, err
	}
	if err := a.Users.RequireEnabled(ctx, p.Tenant, p.ProjectUserID); err != nil {
		return CLICredentials{}, err
	}
	provider, err := a.accountProvider(provider, driver)
	if err != nil {
		return CLICredentials{}, err
	}
	resource, account, err := base.personalResource(ctx, p, provider)
	if err != nil {
		return CLICredentials{}, err
	}
	if !account.Managed || account.ExpiresAt != nil && !time.Now().Before(*account.ExpiresAt) {
		return CLICredentials{}, ErrCLIAuthRequired
	}
	if a.Credentials == nil {
		return CLICredentials{}, errors.New("个人 CLI 凭证库不可用")
	}
	data, finish, err := a.Credentials.Open(ctx, resource, account.Profile)
	if errors.Is(err, domain.ErrNotFound) {
		return CLICredentials{}, ErrCLIAuthRequired
	}
	if err != nil {
		return CLICredentials{}, err
	}
	probe, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	credential, updated, resolveErr := driver.ResolveToken(probe, p, data)
	if credential.Input != nil {
		input := *credential.Input
		defer clear(input.Secret)
		// The original bytes can alias a checked-out grant, which finish clears.
		input.Secret = bytes.Clone(input.Secret)
		credential.Input = &input
	}
	saveErr := finish(updated)
	if (saveErr != nil || resolveErr != nil) && credential.Input != nil {
		clear(credential.Input.Secret)
	}
	if saveErr != nil {
		if errors.Is(saveErr, domain.ErrConflict) || errors.Is(saveErr, domain.ErrNotFound) {
			return CLICredentials{}, ErrCLIAuthRequired
		}
		slog.Warn("save or close CLI credential checkout", "error", saveErr)
		return CLICredentials{}, errors.New("暂时无法保存个人 CLI 凭证")
	}
	if resolveErr != nil {
		return CLICredentials{}, resolveErr
	}
	credential.Arguments = driver.Arguments
	if classifier, ok := driver.(cliFailureClassifier); ok {
		credential.FailedWithoutEffect = classifier.FailedWithoutEffect
	}
	return credential, nil
}

func personalCLI(tool domain.ToolDefinition) bool {
	return tool.Mode == "personal"
}

// Begin starts a short-lived provider session without holding the Run lease.
func (a *PersonalCLIAccounts) Begin(ctx context.Context, p domain.Principal, tool domain.ToolDefinition, requestID string, notify func(context.Context, CLIAuthNotice) error) bool {
	provider := tool.Scope + ":" + tool.ResourceID
	driver := a.Drivers[provider]
	if a.Credentials == nil || driver == nil || !personalCLI(tool) || p.ProjectUserID == "" || p.UserIssuer == "" || p.User == "" || p.Tenant == "" || p.App == "" || ctx.Err() != nil {
		return false
	}
	if err := a.Users.RequireEnabled(ctx, p.Tenant, p.ProjectUserID); err != nil {
		return false
	}
	provider, err := a.accountProvider(provider, driver)
	if err != nil {
		return false
	}
	key := p.Tenant + "\x00" + p.ProjectUserID + "\x00" + provider
	if _, scoped := driver.(ScopedPersonalCLIDriver); scoped {
		key += "\x00" + p.UserIssuer + "\x00" + p.App + "\x00" + p.User
	}
	sum := sha256.Sum256([]byte(key))
	id := "cli-" + hex.EncodeToString(sum[:16])
	a.mu.Lock()
	if a.pending == nil {
		a.pending = make(map[string]*pendingCLIAuth)
	}
	if pending := a.pending[id]; pending != nil {
		if pending.requestID == requestID {
			a.mu.Unlock()
			return true
		}
		pending.requestID, pending.notify = requestID, notify
		prompt := pending.prompt
		a.mu.Unlock()
		if prompt.URL != "" {
			go sendCLIAuthNotice(ctx, notify, prompt)
		}
		return true
	}
	if len(a.pending) >= 32 {
		a.mu.Unlock()
		return false
	}
	pending := &pendingCLIAuth{requestID: requestID, notify: notify}
	a.pending[id] = pending
	a.mu.Unlock()
	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.pending, id)
			a.mu.Unlock()
		}()
		work, cancel := context.WithTimeout(ctx, 15*time.Minute)
		defer cancel()
		send := func(notice CLIAuthNotice) error {
			a.mu.Lock()
			pending.prompt = CLIAuthNotice{}
			if notice.URL != "" {
				pending.prompt = notice
			}
			target := pending.notify
			a.mu.Unlock()
			return sendCLIAuthNotice(ctx, target, notice)
		}
		account, err := a.accountForConsent(work, p, provider, id)
		if err != nil {
			_ = send(CLIAuthNotice{Text: "无法开始个人授权，请检查 CLI 账号配置后再试。"})
			return
		}
		data, note, err := driver.AuthorizeToken(work, p, send)
		defer clear(data)
		if err != nil {
			if ctx.Err() == nil {
				_ = send(CLIAuthNotice{Text: "个人授权未完成：" + err.Error() + "。请重新发送原请求以重新授权。"})
			}
			return
		}
		if err := a.save(work, account, p, provider, driver, data); err != nil {
			slog.Warn("publish personal CLI authorization", "provider", provider, "error", err)
			_ = send(CLIAuthNotice{Text: "无法保存个人授权。请重新发送原请求。"})
			return
		}
		_ = send(CLIAuthNotice{Text: "个人授权已完成。请重新发送刚才的请求。" + note})
	}()
	return true
}

func sendCLIAuthNotice(ctx context.Context, notify cliAuthNotifier, notice CLIAuthNotice) error {
	delivery, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	err := notify(delivery, notice)
	if err != nil && delivery.Err() == nil {
		slog.Warn("deliver personal CLI authorization notice", "contains_link", notice.URL != "")
	}
	return err
}

func (a *PersonalCLIAccounts) accountForConsent(ctx context.Context, principal domain.Principal, provider, id string) (domain.Resource, error) {
	owner := principal.App + "/" + principal.User
	rows, err := a.Catalog.ListResources(ctx, principal.Tenant, "account")
	if err != nil {
		return domain.Resource{}, err
	}
	r := domain.Resource{Tenant: principal.Tenant, Kind: "account", ID: id, Name: "个人授权 · " + provider, Enabled: true}
	for _, row := range rows {
		var acc domain.Account
		if json.Unmarshal(row.Data, &acc) != nil || acc.Provider != provider || acc.Owner != owner || !acc.Managed || !personalAccountMatches(acc, principal) {
			continue
		}
		if r.Version != 0 || !row.Enabled {
			return domain.Resource{}, domain.ErrConflict
		}
		r = row
	}
	if r.Version == 0 {
		r.Version, err = a.Credentials.ProfileVersion(ctx, r.Tenant, r.ID)
		// An account created between ListResources and ProfileVersion must
		// be observed explicitly before this consent can replace it.
		if err == nil && r.Version != 0 {
			if _, lookup := a.Catalog.GetResource(ctx, r.Tenant, r.Kind, r.ID, 0); !errors.Is(lookup, domain.ErrNotFound) {
				return domain.Resource{}, domain.ErrConflict
			}
		}
	}
	return r, err
}

func (a *PersonalCLIAccounts) save(ctx context.Context, r domain.Resource, principal domain.Principal, provider string, driver PersonalCLIDriver, data []byte) error {
	r.Enabled = true
	profileID := "cli-" + rand.Text()
	now := time.Now().UTC()
	account := domain.Account{Provider: provider, Owner: principal.App + "/" + principal.User, Profile: profileID, Managed: true,
		ProjectUserID: principal.ProjectUserID, UserIssuer: principal.UserIssuer, AuthorizedAt: &now}
	if parser, ok := driver.(cliMetadataReader); ok {
		metadata, err := parser.AccountMetadata(principal, data)
		if err != nil {
			return err
		}
		account.Metadata = &metadata
	}
	var err error
	r.Data, err = json.Marshal(account)
	if err != nil {
		return err
	}
	if err := a.Credentials.Publish(ctx, r, profileID, data); err != nil {
		return err
	}
	if a.Users != nil && provider == "platform:lark-cli" && account.Metadata != nil && account.Metadata.DisplayName != "" && principal.UserIssuer != "" {
		_, _ = a.Users.Observe(ctx, principal, "feishu", principal.UserIssuer, account.Metadata.DisplayName)
	}
	return nil
}
