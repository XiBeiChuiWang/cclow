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
}
type Resolver struct{ entries []entry }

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
		r.entries = append(r.entries, entry{digest, core.Principal{TenantID: k.TenantID, SubjectType: "application", SubjectID: k.SubjectID, AllowedAgentIDs: slices.Clone(k.AllowedAgentIDs), AllowedBindingIDs: slices.Clone(k.AllowedBindingIDs)}})
	}
	if len(r.entries) == 0 {
		return nil, fmt.Errorf("at least one access credential is required")
	}
	return r, nil
}
func (r *Resolver) Resolve(ctx context.Context, key string) (core.Principal, error) {
	if err := ctx.Err(); err != nil {
		return core.Principal{}, err
	}
	digest := sha256.Sum256([]byte(key))
	var result core.Principal
	found := 0
	for _, e := range r.entries {
		match := subtle.ConstantTimeCompare(digest[:], e.digest[:])
		if match == 1 {
			result = e.principal
		}
		found |= match
	}
	if found == 0 || key == "" {
		return core.Principal{}, core.Unauthorized()
	}
	result.AllowedAgentIDs = slices.Clone(result.AllowedAgentIDs)
	result.AllowedBindingIDs = slices.Clone(result.AllowedBindingIDs)
	return result, nil
}
