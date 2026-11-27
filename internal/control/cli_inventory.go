package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type cliInspection struct {
	EnvironmentID string               `json:"environment_id"`
	Execution     core.ExecutionConfig `json:"execution"`
	Commands      []core.CLICommand    `json:"commands"`
}

func (m *Manager) cliEnvironment(ctx context.Context, p core.Principal, id string) (cliInspection, error) {
	if !p.IsAdmin() || p.TenantID == "" {
		return cliInspection{}, core.Forbidden()
	}
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		return cliInspection{}, e
	}
	x, e := cfg.ExecutionProfile(p.TenantID, id)
	if e != nil || x == nil {
		return cliInspection{}, core.NotFound()
	}
	if !slices.Contains(cfg.Environment.EnabledDrivers, core.ExecutionDriver(x)) {
		return cliInspection{}, core.Conflict("EXECUTION_DRIVER_DISABLED", "execution driver is disabled")
	}
	x.CLIEnv = nil
	x.CLIAuth = nil
	out := cliInspection{EnvironmentID: id, Execution: *x, Commands: []core.CLICommand{}}
	for _, t := range cfg.Tenants {
		if t.ID != p.TenantID {
			continue
		}
		for _, cli := range t.CLIBindings {
			if cli.EnvironmentID != "" && cli.EnvironmentID != id {
				continue
			}
			out.Commands = append(out.Commands, core.CLICommand{ID: cli.ID, Command: cli.Command, VersionArgs: cli.VersionArgs})
			if out.Execution.CLIMounts == nil {
				out.Execution.CLIMounts = map[string]string{}
			}
			for mount, path := range cli.Mounts {
				if previous := out.Execution.CLIMounts[mount]; previous != "" && previous != path {
					return cliInspection{}, core.Conflict("CLI_MOUNT_CONFLICT", "software inspection has conflicting CLI mounts")
				}
				out.Execution.CLIMounts[mount] = path
			}
		}
	}
	return out, nil
}
func (m *Manager) CLIInventory(ctx context.Context, p core.Principal, id string) (core.CLIInventory, error) {
	in, e := m.cliEnvironment(ctx, p, id)
	if e != nil {
		return core.CLIInventory{}, e
	}
	return m.CLIMonitor.Cached(p.TenantID+"/"+id, in.Execution, in.Commands), nil
}
func (m *Manager) CreateCLICheck(ctx context.Context, p core.Principal, id, key string) (core.ManagementJob, bool, error) {
	if !p.IsAdmin() || p.TenantID == "" {
		return core.ManagementJob{}, false, core.Forbidden()
	}
	target := "/admin/v1/tenants/" + p.TenantID + "/environments/" + id + "/cli-checks"
	hash := sha256.Sum256(j(map[string]string{"environment_id": id}))
	cached, found, e := m.Store.LookupManagementJobRequest(ctx, p, "cli_check", target, key, hash[:])
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	if found {
		return cached, true, nil
	}
	in, e := m.cliEnvironment(ctx, p, id)
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	return m.Store.CreateManagementJobWithHash(ctx, p, "cli_check", target, j(in), key, hash[:])
}
func (m *Manager) checkCLIInventory(ctx context.Context, job core.ManagementJob, log func(string)) (map[string]any, error) {
	var in cliInspection
	if e := Decode(job.Request, &in); e != nil {
		return nil, e
	}
	// Re-read live environment access before starting the read-only software probes.
	current, e := m.cliEnvironment(ctx, job.InitiatedBy, in.EnvironmentID)
	if e != nil {
		return nil, e
	}
	a, _ := json.Marshal(in)
	b, _ := json.Marshal(current)
	if string(a) != string(b) {
		return nil, core.Conflict("CONFIGURATION_CHANGED", "software configuration changed; create a new check")
	}
	call, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	inv, e := m.CLIMonitor.Refresh(call, job.TenantID+"/"+in.EnvironmentID, in.Execution, in.Commands)
	if e != nil {
		return nil, e
	}
	log("CLI software inspection finished. Account authorization was not checked.\n")
	raw, _ := json.Marshal(inv)
	out := map[string]any{}
	json.Unmarshal(raw, &out)
	return out, nil
}
func (m *Manager) StartCLIInventory(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	// Only the default local software root is created automatically. Configured
	// external/container directories remain administrator-owned deployment inputs.
	root, e := m.DataRoot()
	if e == nil {
		for _, dir := range []string{"bin", "packages"} {
			_ = os.MkdirAll(filepath.Join(root, "tools", dir), 0700)
		}
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			m.refreshCLIInventory(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return cancel
}
func (m *Manager) refreshCLIInventory(ctx context.Context) {
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		return
	}
	for _, t := range cfg.Tenants {
		if t.Enabled != nil && !*t.Enabled {
			continue
		}
		ids := []string{}
		if t.Execution != nil {
			ids = append(ids, "default")
		}
		for _, env := range t.Environments {
			if !slices.Contains(ids, env.ID) {
				ids = append(ids, env.ID)
			}
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			p := core.Principal{TenantID: t.ID, SubjectType: "admin", SubjectID: "cli-monitor"}
			in, e := m.cliEnvironment(ctx, p, id)
			if e != nil {
				continue
			}
			call, cancel := context.WithTimeout(ctx, 45*time.Second)
			_, _ = m.CLIMonitor.Refresh(call, t.ID+"/"+id, in.Execution, in.Commands)
			cancel()
		}
	}
}

type SkillCLIDependency struct {
	Name                    string `json:"name"`
	Version                 string `json:"version,omitempty"`
	ActualVersion           string `json:"actual_version,omitempty"`
	BindingID               string `json:"binding_id,omitempty"`
	Status                  string `json:"status"`
	ErrorCode               string `json:"error_code,omitempty"`
	AuthorizationConfigured bool   `json:"authorization_configured"`
}

func (m *Manager) SkillDependencies(ctx context.Context, p core.Principal, id, env string) (map[string]any, error) {
	if !p.IsAdmin() {
		return nil, core.Forbidden()
	}
	resource, e := m.Get(ctx, p.TenantID, "skills", id)
	if e != nil {
		return nil, e
	}
	var source core.SkillSource
	var body struct {
		ID string `json:"id"`
		core.SkillSource
	}
	if e = Decode(resource.Body, &body); e != nil {
		return nil, e
	}
	source = body.SkillSource
	root, e := m.DataRoot()
	if e != nil {
		return nil, e
	}
	reg, e := skills.NewRegistry(root)
	if e != nil {
		return nil, e
	}
	packages, e := reg.Snapshot(nil, []core.SkillSource{source})
	if e != nil || len(packages) != 1 {
		return nil, core.Conflict("INVALID_SKILL", "Skill requirements could not be loaded")
	}
	items := []SkillCLIDependency{}
	pack := packages[0]
	if pack.Requires != nil {
		for _, r := range pack.Requires.CLI {
			items = append(items, SkillCLIDependency{Name: r.Name, Version: r.Version, Status: "environment_required"})
		}
	}
	response := map[string]any{"skill_id": id, "content_version": pack.Version, "environment_id": env, "items": items}
	if env == "" {
		return response, nil
	}
	in, e := m.cliEnvironment(ctx, p, env)
	if e != nil {
		return nil, e
	}
	inventory := m.CLIMonitor.Cached(p.TenantID+"/"+env, in.Execution, in.Commands)
	response["node_id"] = inventory.NodeID
	if inventory.CheckedAt != nil {
		response["checked_at"] = inventory.CheckedAt
	}
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		return nil, e
	}
	commands, e := cfg.SkillCLICommands(p.TenantID, env, packages)
	if e != nil {
		return nil, e
	}
	for i := range items {
		item := &items[i]
		item.Status = "unchecked"
		if inventory.Status == "check_failed" {
			item.Status = "check_failed"
			item.ErrorCode = inventory.ErrorCode
		}
		for _, c := range commands {
			if c.Name != item.Name {
				continue
			}
			item.BindingID = c.ID
			if c.DependencyError != "" {
				item.Status = "unavailable"
				item.ErrorCode = c.DependencyError
				continue
			}
			for _, t := range cfg.Tenants {
				if t.ID == p.TenantID {
					for _, b := range t.CLIBindings {
						if b.ID == c.ID {
							item.AuthorizationConfigured = b.Auth != nil
						}
					}
				}
			}
			matched := false
			for _, status := range inventory.Items {
				if status.ID == c.ID || len(c.Command) > 0 && len(status.Command) > 0 && (c.Command[0] == status.Command[0] || c.Command[0] == status.ResolvedPath) {
					matched = true
					item.Status = status.Status
					item.ErrorCode = status.ErrorCode
					item.ActualVersion = status.Version
					if item.Version != "" && (status.Status == "available" || status.Status == "version_unknown") {
						if status.Version == "" {
							item.Status = "version_unknown"
							item.ErrorCode = "CLI_VERSION_UNKNOWN"
						} else if !cliversion.Matches(status.Version, item.Version) {
							item.Status = "version_mismatch"
							item.ErrorCode = "CLI_VERSION_MISMATCH"
						}
					}
					break
				}
			}
			if !matched && inventory.Status == "checked" {
				item.Status = "not_installed"
				item.ErrorCode = "CLI_DEPENDENCY_MISSING"
			}
		}
	}
	response["items"] = items
	return response, nil
}
