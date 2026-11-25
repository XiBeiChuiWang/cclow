package secret

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"strings"
)

type Repository interface {
	GetPrivateResource(context.Context, string, string, string) (core.ControlResource, []byte, error)
}
type Resolver struct {
	repository Repository
	vault      *Vault
	allowEnv   func(string, string, string) bool
}

func NewResolver(r Repository, v *Vault, allowEnv func(string, string, string) bool) *Resolver {
	return &Resolver{r, v, allowEnv}
}
func (r *Resolver) ResolveSecret(ctx context.Context, tenant, purpose, reference string) (value core.SecretValue, err error) {
	defer func() {
		scope := core.CurrentCallScope(ctx)
		if err == nil && (scope.RunID != "" || scope.OperationID != "" || scope.DeliveryID != "") {
			if recorder, ok := r.repository.(interface {
				RecordSecretUse(context.Context, core.SecretUse) error
			}); ok {
				if e := recorder.RecordSecretUse(ctx, core.SecretUse{TenantID: tenant, Purpose: purpose, Reference: reference, Version: value.Version, Scope: scope}); e != nil {
					value = core.SecretValue{}
					err = unavailable()
				}
			}
		}
	}()

	if status, ok := r.repository.(interface {
		TenantEnabled(context.Context, string) (bool, error)
	}); ok {
		enabled, e := status.TenantEnabled(ctx, tenant)
		if e != nil || !enabled {
			return core.SecretValue{}, unavailable()
		}
	}
	if strings.HasPrefix(reference, "secret:") {
		if r.vault == nil {
			return core.SecretValue{}, unavailable()
		}
		id := strings.TrimPrefix(reference, "secret:")
		record, cipher, e := r.repository.GetPrivateResource(ctx, tenant, "secrets", id)
		if e != nil {
			return core.SecretValue{}, unavailable()
		}
		var meta struct {
			Purpose  string `json:"purpose"`
			Disabled bool   `json:"disabled"`
		}
		if json.Unmarshal(record.Body, &meta) != nil || meta.Purpose != purpose || meta.Disabled || record.Retired {
			return core.SecretValue{}, unavailable()
		}
		value, e := r.vault.Open(tenant, id, record.Version, purpose, cipher)
		if e != nil {
			return core.SecretValue{}, unavailable()
		}
		return core.SecretValue{Value: string(value), Version: record.RevisionID}, nil
	}
	if r.allowEnv == nil || !r.allowEnv(tenant, purpose, reference) {
		return core.SecretValue{}, unavailable()
	}
	return Environment(ctx, reference)
}
func unavailable() *core.Error {
	return &core.Error{Code: "SECRET_UNAVAILABLE", Message: "secret is unavailable for this tenant and purpose", HTTPStatus: 503, Stage: "credentials"}
}
func Environment(ctx context.Context, reference string) (core.SecretValue, error) {
	if e := ctx.Err(); e != nil {
		return core.SecretValue{}, e
	}
	if strings.HasPrefix(reference, "secret:") {
		return core.SecretValue{}, unavailable()
	}
	v := os.Getenv(reference)
	if v == "" {
		return core.SecretValue{}, unavailable()
	}
	return core.SecretValue{Value: v, Version: "environment"}, nil
}
func Resolve(ctx context.Context, r core.SecretResolver, tenant, purpose, reference string) (core.SecretValue, error) {
	if r != nil {
		return r.ResolveSecret(ctx, tenant, purpose, reference)
	}
	return Environment(ctx, reference)
}
