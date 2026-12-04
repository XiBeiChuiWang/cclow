package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

// CLIAccountResolver chooses the credential for one authorized tool invocation.
type CLIAccountResolver interface {
	ResolveCLIAccount(context.Context, domain.Principal, domain.ToolDefinition) (CLICredentials, error)
}

type CLICredentials struct {
	Profile string
	Env     map[string]string
}

type CatalogCLIAccounts struct {
	Catalog interface {
		GetResource(context.Context, string, string, string, int64) (domain.Resource, error)
		ListResources(context.Context, string, string) ([]domain.Resource, error)
	}
	Secrets domain.CredentialResolver
}

func (a CatalogCLIAccounts) ResolveCLIAccount(ctx context.Context, p domain.Principal, tool domain.ToolDefinition) (CLICredentials, error) {
	var credentials CLICredentials
	var account domain.Account
	var err error
	provider := tool.Scope + ":" + tool.ResourceID
	switch tool.Mode {
	case "", "none":
		return credentials, nil
	case "service", "app":
		account, err = a.service(ctx, p.Tenant, provider, tool.Account)
	case "personal", "user":
		account, err = a.personal(ctx, p, provider)
	default:
		err = errors.New("CLI_AUTH_REQUIRED: unsupported CLI account mode")
	}
	if err != nil {
		return credentials, err
	}
	if account.ExpiresAt != nil && !time.Now().Before(*account.ExpiresAt) {
		return credentials, errors.New("CLI_AUTH_REQUIRED: account authorization expired")
	}
	credentials = CLICredentials{Profile: account.Profile, Env: make(map[string]string, len(account.SecretEnv))}
	for name, ref := range account.SecretEnv {
		if a.Secrets == nil {
			return CLICredentials{}, errors.New("CLI_AUTH_REQUIRED: credential unavailable")
		}
		value, err := a.Secrets.Secret(ctx, p.Tenant, ref)
		if err != nil {
			return CLICredentials{}, errors.New("CLI_AUTH_REQUIRED: credential unavailable")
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
	var account domain.Account
	if p.User == "" {
		return account, errors.New("CLI_AUTH_REQUIRED: no verified task user")
	}
	rows, err := a.Catalog.ListResources(ctx, p.Tenant, "account")
	if err != nil {
		return account, err
	}
	found := false
	for _, row := range rows {
		var candidate domain.Account
		if !row.Enabled || json.Unmarshal(row.Data, &candidate) != nil || candidate.Owner != p.App+"/"+p.User || candidate.Provider != provider {
			continue
		}
		if found {
			return domain.Account{}, errors.New("CLI_AUTH_REQUIRED: more than one personal account matches")
		}
		found, account = true, candidate
	}
	if !found {
		return account, errors.New("CLI_AUTH_REQUIRED: personal account authorization is missing")
	}
	return account, nil
}
