package application

import (
	"context"
	"encoding/json"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type cliMetadataReader interface {
	AccountMetadata(domain.Principal, []byte) (domain.CLIAccountMetadata, error)
}

func (a *PersonalCLIAccounts) cliRevisions(ctx context.Context, tenant string) ([]domain.Resource, error) {
	if store, ok := a.Catalog.(interface {
		ListCLIAccountRevisions(context.Context, string) ([]domain.Resource, error)
	}); ok {
		return store.ListCLIAccountRevisions(ctx, tenant)
	}
	return a.Catalog.ListResources(ctx, tenant, "account")
}

func grantPrincipal(user domain.ProjectUser, account domain.Account) (domain.Principal, bool) {
	if account.ProjectUserID != user.ID || account.UserIssuer == "" {
		return domain.Principal{}, false
	}
	for _, identity := range user.Identities {
		if identity.Issuer == account.UserIssuer && identity.Application+"/"+identity.Subject == account.Owner {
			return domain.Principal{Tenant: user.Tenant, App: identity.Application, User: identity.Subject,
				ProjectUserID: user.ID, UserIssuer: identity.Issuer}, true
		}
	}
	return domain.Principal{}, false
}

func (a *PersonalCLIAccounts) readGrantMetadata(ctx context.Context, p domain.Principal, row domain.Resource, account domain.Account) (*domain.CLIAccountMetadata, error) {
	reader, ok := a.Credentials.(interface {
		ReadCLIProfile(context.Context, domain.Resource, string) ([]byte, error)
	})
	driver, driverOK := a.Drivers[account.Provider].(cliMetadataReader)
	if !ok || !driverOK {
		return account.Metadata, nil
	}
	data, err := reader.ReadCLIProfile(ctx, row, account.Profile)
	defer clear(data)
	if err != nil {
		return account.Metadata, err
	}
	metadata, err := driver.AccountMetadata(p, data)
	if err != nil {
		return account.Metadata, err
	}
	return &metadata, nil
}

func authorizationStatus(enabled bool, metadata *domain.CLIAccountMetadata, available bool, now time.Time) string {
	if !enabled {
		return "revoked"
	}
	if !available {
		return "unavailable"
	}
	if metadata != nil && metadata.ExpiresAt != nil && !now.Before(*metadata.ExpiresAt) {
		if metadata.RefreshAvailable && (metadata.RefreshExpiresAt == nil || now.Before(*metadata.RefreshExpiresAt)) {
			return "refreshable"
		}
		return "expired"
	}
	return "active"
}

func (a *PersonalCLIAccounts) ListUserAuthorizations(ctx context.Context, tenant, id string) ([]domain.UserAuthorization, error) {
	if a == nil || a.Users == nil {
		return nil, domain.ErrNotFound
	}
	user, err := a.Users.Repository.GetProjectUser(ctx, tenant, id)
	if err != nil {
		return nil, err
	}
	rows, err := a.cliRevisions(ctx, tenant)
	if err != nil {
		return nil, err
	}
	out := make([]domain.UserAuthorization, 0)
	now := time.Now()
	for _, row := range rows {
		var account domain.Account
		if json.Unmarshal(row.Data, &account) != nil || !account.Managed {
			continue
		}
		p, ok := grantPrincipal(user, account)
		if !ok {
			continue
		}
		metadata, available := account.Metadata, true
		if row.Enabled {
			metadata, err = a.readGrantMetadata(ctx, p, row, account)
			available = err == nil
		}
		if account.Provider == "platform:lark-cli" && metadata != nil && metadata.Issuer != p.UserIssuer {
			continue
		}
		out = append(out, domain.UserAuthorization{ID: row.ID, Provider: account.Provider, Metadata: metadata,
			AuthorizedAt: account.AuthorizedAt, Status: authorizationStatus(row.Enabled, metadata, available, now)})
	}
	return out, nil
}

func (a *PersonalCLIAccounts) RevokeUserAuthorization(ctx context.Context, tenant, userID, accountID, administrator string) error {
	if a == nil || a.Users == nil {
		return domain.ErrNotFound
	}
	user, err := a.Users.Repository.GetProjectUser(ctx, tenant, userID)
	if err != nil {
		return err
	}
	rows, err := a.cliRevisions(ctx, tenant)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID != accountID {
			continue
		}
		var account domain.Account
		if json.Unmarshal(row.Data, &account) != nil || !account.Managed {
			return domain.ErrNotFound
		}
		_, ok := grantPrincipal(user, account)
		if !ok {
			return domain.ErrNotFound
		}
		if !row.Enabled {
			return nil
		}
		return a.Catalog.RetireResource(ctx, tenant, "account", accountID, row.Version, administrator)
	}
	return domain.ErrNotFound
}
