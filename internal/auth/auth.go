package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"os"
	"slices"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type entry struct {
	digest    [32]byte
	principal core.Principal
	purpose   string
}
type Resolver struct {
	entries        []entry
	repository     core.CredentialRepository
	platformDigest [32]byte
	hasPlatform    bool
}

func New(keys []config.AccessKey) (*Resolver, error) {
	r := &Resolver{}
	seen := map[[32]byte]bool{}
	for _, k := range keys {
		secret := os.Getenv(k.KeyEnv)
		if secret == "" || k.TenantID == "" || k.SubjectID == "" {
			return nil, fmt.Errorf("access key reference or identity is missing")
		}
		digest := sha256.Sum256([]byte(secret))
		if seen[digest] {
			return nil, fmt.Errorf("access credentials must be unique")
		}
		seen[digest] = true
		purpose := k.Purpose
		if purpose == "" {
			purpose = core.PurposeAppRuntime
		}
		if purpose != core.PurposeAppRuntime || k.AllowedBindingIDs != nil {
			return nil, fmt.Errorf("credential requires migration: only app_runtime without Binding grants is accepted")
		}
		r.entries = append(r.entries, entry{digest: digest, purpose: purpose, principal: core.Principal{TenantID: k.TenantID, SubjectType: "application", SubjectID: k.SubjectID, AllowedAgentIDs: slices.Clone(k.AllowedAgentIDs)}})
	}

	return r, nil
}
func (r *Resolver) Resolve(ctx context.Context, key string) (core.Principal, error) {
	p, _, e := r.ResolveCredential(ctx, key)
	return p, e
}
func (r *Resolver) ResolveCredential(ctx context.Context, key string) (core.Principal, string, error) {
	if err := ctx.Err(); err != nil {
		return core.Principal{}, "", err
	}
	digest := sha256.Sum256([]byte(key))
	if r.hasPlatform && subtle.ConstantTimeCompare(digest[:], r.platformDigest[:]) == 1 && key != "" {
		return core.Principal{SubjectType: "admin", SubjectID: "admin"}, core.PurposeAdmin, nil
	}
	if r.repository != nil {
		k, e := r.repository.ResolveCredentialDigest(ctx, digest[:])
		if e != nil {
			return core.Principal{}, "", e
		}
		if k.Purpose != core.PurposeAppRuntime || k.AllowedBindingIDs != nil {
			return core.Principal{}, "", &core.Error{Code: "CREDENTIAL_MIGRATION_REQUIRED", Message: "credential requires administrator migration", HTTPStatus: 401}
		}
		return k.Principal(), core.PurposeAppRuntime, nil
	}
	var result core.Principal
	purpose := ""
	found := 0
	for _, e := range r.entries {
		match := subtle.ConstantTimeCompare(digest[:], e.digest[:])
		if match == 1 {
			result = e.principal
			purpose = e.purpose
		}
		found |= match
	}
	if found == 0 || key == "" {
		return core.Principal{}, "", core.Unauthorized()
	}
	result.AllowedAgentIDs = slices.Clone(result.AllowedAgentIDs)
	result.AllowedBindingIDs = slices.Clone(result.AllowedBindingIDs)
	return result, purpose, nil
}

func (r *Resolver) UseRepository(repo core.CredentialRepository) { r.repository = repo }

// SetPlatformKey is the deployment-config compatibility alias for SetAdminKey.
func (r *Resolver) SetPlatformKey(value string) error { return r.SetAdminKey(value) }
func (r *Resolver) SetAdminKey(value string) error {
	if value == "" {
		return fmt.Errorf("administrator key reference is unset")
	}
	candidate := sha256.Sum256([]byte(value))
	for _, e := range r.entries {
		if e.digest == candidate {
			return fmt.Errorf("administrator and application credentials must differ")
		}
	}
	// Publish the replacement only after validation, preserving the current identity on failure.
	r.platformDigest = candidate
	r.hasPlatform = true
	return nil
}
func (r *Resolver) BootstrapCredentials() []core.AccessCredential {
	out := []core.AccessCredential{}
	for _, e := range r.entries {
		out = append(out, core.AccessCredential{ID: fmt.Sprintf("bootstrap_%x", e.digest[:16]), TenantID: e.principal.TenantID, SubjectID: e.principal.SubjectID, Purpose: e.purpose, AllowedAgentIDs: e.principal.AllowedAgentIDs, AllowedBindingIDs: e.principal.AllowedBindingIDs, Digest: e.digest[:]})
	}
	return out
}
