package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

// CLIAccountResolver chooses the credential for one authorized tool invocation.
type CLIAccountResolver interface {
	ResolveCLIAccount(context.Context, domain.Principal, domain.ToolDefinition) (CLICredentials, error)
}

type cliServiceDriver interface {
	ResolveServiceCLI(ctx context.Context, tenant, binding string) (CLICredentials, error)
}

type CLICredentials struct {
	Env                 map[string]string
	Input               *domain.CLIInput
	Arguments           func([]string) ([]string, error)
	ReadOnlyCommand     func([]string) (string, bool)
	FailedWithoutEffect func([]string, int, []byte) bool
}

var ErrCLIAuthRequired = errors.New("CLI_AUTH_REQUIRED")

type CatalogCLIAccounts struct {
	Catalog interface {
		GetResource(context.Context, string, string, string, int64) (domain.Resource, error)
		ListResources(context.Context, string, string) ([]domain.Resource, error)
	}
	Secrets       domain.CredentialResolver
	serviceDriver cliServiceDriver
}

func (a CatalogCLIAccounts) ResolveCLIAccount(ctx context.Context, p domain.Principal, tool domain.ToolDefinition) (CLICredentials, error) {
	var credentials CLICredentials
	var account domain.Account
	var err error
	provider := tool.Scope + ":" + tool.ResourceID
	switch tool.Mode {
	case "", "none":
		return credentials, nil
	case "service":
		account, err = a.service(ctx, p.Tenant, provider, tool.Account)
	case "personal":
		account, err = a.personal(ctx, p, provider)
	default:
		err = errors.New("CLI_AUTH_REQUIRED: unsupported CLI account mode")
	}
	if err != nil {
		return credentials, err
	}
	if account.ExpiresAt != nil && !time.Now().Before(*account.ExpiresAt) {
		return credentials, fmt.Errorf("%w: account authorization expired", ErrCLIAuthRequired)
	}
	return a.credentials(ctx, p.Tenant, account)
}

func (a CatalogCLIAccounts) credentials(ctx context.Context, tenant string, account domain.Account) (CLICredentials, error) {
	if account.FeishuBindingID != "" {
		if a.serviceDriver == nil || account.Owner != "" {
			return CLICredentials{}, fmt.Errorf("%w: 飞书应用账号不可用", ErrCLIAuthRequired)
		}
		return a.serviceDriver.ResolveServiceCLI(ctx, tenant, account.FeishuBindingID)
	}
	if account.Managed {
		return CLICredentials{}, errors.New("个人 CLI 凭证库不可用")
	}
	if account.Profile != "" {
		return CLICredentials{}, ErrCLIAuthRequired
	}
	credentials := CLICredentials{Env: make(map[string]string, len(account.SecretEnv))}
	for name, ref := range account.SecretEnv {
		if a.Secrets == nil {
			return CLICredentials{}, fmt.Errorf("%w: credential unavailable", ErrCLIAuthRequired)
		}
		value, err := a.Secrets.Secret(ctx, tenant, ref)
		if err != nil {
			return CLICredentials{}, fmt.Errorf("%w: credential unavailable", ErrCLIAuthRequired)
		}
		credentials.Env[name] = value
	}
	return credentials, nil
}

func (a CatalogCLIAccounts) service(ctx context.Context, tenant, provider, id string) (domain.Account, error) {
	var account domain.Account
	resource, err := a.Catalog.GetResource(ctx, tenant, "account", id, 0)
	if err != nil || !resource.Enabled {
		return account, errors.New("CLI_AUTH_REQUIRED: service account is unavailable")
	}
	if err = json.Unmarshal(resource.Data, &account); err != nil || account.Owner != "" || account.Provider != provider {
		return domain.Account{}, errors.New("CLI_AUTH_REQUIRED: service account binding is invalid")
	}
	return account, nil
}

func (a CatalogCLIAccounts) personal(ctx context.Context, p domain.Principal, provider string) (domain.Account, error) {
	_, account, err := a.personalResource(ctx, p, provider)
	return account, err
}

func (a CatalogCLIAccounts) personalResource(ctx context.Context, p domain.Principal, provider string) (domain.Resource, domain.Account, error) {
	var resource domain.Resource
	var account domain.Account
	if p.User == "" {
		return resource, account, errors.New("CLI_AUTH_REQUIRED: no verified task user")
	}
	rows, err := a.Catalog.ListResources(ctx, p.Tenant, "account")
	if err != nil {
		return resource, account, err
	}
	found := false
	for _, row := range rows {
		var candidate domain.Account
		if !row.Enabled || json.Unmarshal(row.Data, &candidate) != nil || candidate.Owner != p.App+"/"+p.User || candidate.Provider != provider ||
			!personalAccountMatches(candidate, p) {
			continue
		}
		if found {
			return domain.Resource{}, domain.Account{}, errors.New("CLI_AUTH_REQUIRED: more than one personal account matches")
		}
		found, resource, account = true, row, candidate
	}
	if !found {
		return resource, account, fmt.Errorf("%w: personal account authorization is missing", ErrCLIAuthRequired)
	}
	return resource, account, nil
}

func personalAccountMatches(a domain.Account, p domain.Principal) bool {
	if !a.Managed {
		return a.ProjectUserID == "" && a.UserIssuer == ""
	}
	return p.ProjectUserID != "" && p.UserIssuer != "" && a.ProjectUserID == p.ProjectUserID && a.UserIssuer == p.UserIssuer
}
