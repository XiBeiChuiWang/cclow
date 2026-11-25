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
			purpose = core.PurposeTenantConfig
		}
		if purpose != core.PurposeTenantConfig && purpose != core.PurposeAppRuntime {
			return nil, fmt.Errorf("invalid access credential purpose")
		}
		r.entries = append(r.entries, entry{digest: digest, purpose: purpose, principal: core.Principal{TenantID: k.TenantID, SubjectType: "application", SubjectID: k.SubjectID, AllowedAgentIDs: slices.Clone(k.AllowedAgentIDs), AllowedBindingIDs: slices.Clone(k.AllowedBindingIDs)}})
	}
	if len(r.entries) == 0 {
		return nil, fmt.Errorf("at least one access credential is required")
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
		return core.Principal{SubjectType: "platform", SubjectID: "platform"}, core.PurposePlatform, nil
	}
	if r.repository != nil {
		k, e := r.repository.ResolveCredentialDigest(ctx, digest[:])
		if e != nil {
			return core.Principal{}, "", e
		}
		return k.Principal(), k.Purpose, nil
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
func (r *Resolver) SetPlatformKey(value string) error {
	if value == "" {
		return fmt.Errorf("platform key reference is unset")
	}
	r.platformDigest = sha256.Sum256([]byte(value))
	r.hasPlatform = true
	for _, e := range r.entries {
		if e.digest == r.platformDigest {
			return fmt.Errorf("platform and tenant credentials must differ")
		}
	}
	return nil
}
func (r *Resolver) BootstrapCredentials() []core.AccessCredential {
	out := []core.AccessCredential{}
	for _, e := range r.entries {
		out = append(out, core.AccessCredential{ID: fmt.Sprintf("bootstrap_%x", e.digest[:16]), TenantID: e.principal.TenantID, SubjectID: e.principal.SubjectID, Purpose: e.purpose, AllowedAgentIDs: e.principal.AllowedAgentIDs, AllowedBindingIDs: e.principal.AllowedBindingIDs, Digest: e.digest[:]})
	}
	return out
}
