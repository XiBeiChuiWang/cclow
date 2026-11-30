package control

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

// migrateModelReferences updates configuration records only. Queued Run snapshots,
// tool invocations and delivery state remain unchanged.
func (m *Manager) migrateModelReferences(ctx context.Context) error {
	projects, _, e := m.Store.ConfigurationSnapshot(ctx)
	if e != nil {
		return e
	}
	for tenant, records := range projects {
		defaultModel := ""
		for _, r := range records {
			if r.Kind == "tenant" {
				var meta struct {
					Default string `json:"default_model_profile_id"`
				}
				json.Unmarshal(r.Body, &meta)
				defaultModel = meta.Default
			}
		}
		for _, r := range records {
			if r.Retired {
				continue
			}
			var body map[string]json.RawMessage
			if e = json.Unmarshal(r.Body, &body); e != nil {
				return e
			}
			changed := false
			if r.Kind == "agents" {
				for _, names := range [][2]string{{"model_profile_id", "model_ref"}, {"summary_model_profile_id", "summary_model_ref"}} {
					var id string
					json.Unmarshal(body[names[0]], &id)
					if names[0] == "model_profile_id" && id == "" && len(body[names[1]]) == 0 {
						id = defaultModel
					}
					if id != "" && len(body[names[1]]) == 0 {
						body[names[1]] = j(core.ModelRef{Scope: core.ScopeProject, ID: id})
						changed = true
					}
					if _, ok := body[names[0]]; ok {
						delete(body, names[0])
						changed = true
					}
				}
			}
			if r.Kind == "model-profiles" {
				var legacy string
				json.Unmarshal(body["api_key_env"], &legacy)
				if ref, ok := core.ParseSecretReference(legacy); ok && len(body["credential_ref"]) == 0 {
					body["credential_ref"] = j(ref)
					delete(body, "api_key_env")
					changed = true
				}
			}
			if changed {
				_, _, e = m.Store.MutateResource(ctx, core.Principal{TenantID: tenant, SubjectType: "admin", SubjectID: "migration"}, core.ResourceMutation{Kind: r.Kind, ID: r.ID, Body: j(body), ExpectedVersion: r.Version, Key: "model-ref-v1"})
				if e != nil {
					return e
				}
			}
		}
	}
	return nil
}
