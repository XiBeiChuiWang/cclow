package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"os"
	"path/filepath"
)

type CLIInstallationRequest struct {
	ID              string   `json:"id"`
	EnvironmentID   string   `json:"environment_id"`
	Kind            string   `json:"kind"`
	Package         string   `json:"package,omitempty"`
	Version         string   `json:"version,omitempty"`
	InstallCommand  []string `json:"install_command,omitempty"`
	Executable      string   `json:"executable"`
	ExpectedVersion int64    `json:"expected_version,omitempty"`
}
type cliInstallSnapshot struct {
	Request      CLIInstallationRequest
	Environment  core.ExecutionConfig
	DockerSocket string
	Previous     json.RawMessage
}

func (m *Manager) CreateCLIInstallation(ctx context.Context, p core.Principal, r CLIInstallationRequest, key string) (core.ManagementJob, bool, error) {
	if !config.ValidID(r.ID) || r.EnvironmentID == "" || r.Executable == "" || r.Kind != "npm" && r.Kind != "pip" && r.Kind != "command" || r.Kind == "command" && len(r.InstallCommand) == 0 || r.Kind != "command" && r.Package == "" {
		return core.ManagementJob{}, false, core.Invalid("INVALID_INSTALLATION", "id, environment, installer and executable are required")
	}
	// Resolve an idempotent request before validating the live version, which may
	// already have advanced after this exact job finished.
	raw := j(r)
	sum := sha256.Sum256(raw)
	target := "/admin/v1/tenants/" + p.TenantID + "/cli-bindings/" + r.ID
	cached, found, e := m.Store.LookupManagementJobRequest(ctx, p, "cli_install", target, key, sum[:])
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	if found {
		return cached, true, nil
	}
	snapshot, e := m.Snapshot(ctx)
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	var selected *core.ExecutionConfig
	for _, t := range snapshot.Tenants {
		if t.ID != p.TenantID {
			continue
		}
		for _, env := range t.Environments {
			if env.ID == r.EnvironmentID {
				x := env.ExecutionConfig
				selected = &x
			}
		}
		if r.EnvironmentID == "default" && selected == nil {
			selected = t.Execution
		}
	}
	if selected == nil {
		return core.ManagementJob{}, false, core.NotFound()
	}
	var old json.RawMessage
	existing, e := m.Get(ctx, p.TenantID, "cli-bindings", r.ID)
	if e == nil {
		if r.ExpectedVersion == 0 || r.ExpectedVersion != existing.Version {
			return core.ManagementJob{}, false, core.Conflict("VERSION_CONFLICT", "expected_version must match current binding")
		}
		old = existing.Body
	} else if core.AsError(e).HTTPStatus != 404 {
		return core.ManagementJob{}, false, e
	} else if r.ExpectedVersion != 0 {
		return core.ManagementJob{}, false, core.Conflict("VERSION_CONFLICT", "binding does not exist")
	}
	req := cliInstallSnapshot{Request: r, Environment: *selected, DockerSocket: snapshot.Environment.DockerSocket, Previous: old}
	return m.Store.CreateManagementJobWithHash(ctx, p, "cli_install", target, j(req), key, sum[:])
}
func (m *Manager) installCLI(ctx context.Context, job core.ManagementJob, log func(string)) (map[string]any, error) {
	var snap cliInstallSnapshot
	if e := json.Unmarshal(job.Request, &snap); e != nil {
		return nil, core.Invalid("INVALID_INSTALLATION", "invalid private installation snapshot")
	}
	r := snap.Request
	root, e := m.DataRoot()
	if e != nil {
		return nil, e
	}
	hash := sha256.Sum256([]byte(job.TenantID))
	installationID := job.ID
	relative := filepath.Join("installations", r.EnvironmentID, installationID)
	directory := filepath.Join(root, "cli", hex.EncodeToString(hash[:]), relative)
	if e = os.MkdirAll(filepath.Dir(directory), 0700); e != nil {
		return nil, e
	}
	if e = os.Mkdir(directory, 0700); e != nil {
		return nil, core.Conflict("INSTALLATION_EXISTS", "installation directory already exists; inspect previous task")
	}
	result, e := environment.InstallCLI(ctx, directory, installationID, environment.CLIInstallSpec{Kind: r.Kind, Package: r.Package, Version: r.Version, Executable: r.Executable, Command: r.InstallCommand}, snap.Environment, environment.Options{DataRoot: root, Socket: snap.DockerSocket}, log)
	if e != nil {
		return nil, e
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	canceled, e := m.Store.RenewManagementJob(ctx, job, 15e9)
	if e != nil {
		return nil, e
	}
	if canceled {
		return nil, context.Canceled
	}
	binding := map[string]any{}
	if len(snap.Previous) > 0 {
		if e = json.Unmarshal(snap.Previous, &binding); e != nil {
			return nil, e
		}
	}
	if binding == nil {
		binding = map[string]any{}
	}
	binding["id"] = r.ID
	binding["environment_id"] = r.EnvironmentID
	binding["installation_id"] = installationID
	binding["command"] = []string{result.Executable}
	if core.ExecutionDriver(&snap.Environment) == "docker" {
		binding["mounts"] = map[string]string{installationID: filepath.ToSlash(relative)}
	}
	e = m.Store.WithManagementPublication(ctx, job, func() error {
		_, _, err := m.Mutate(ctx, job.InitiatedBy, "cli-bindings", r.ID, j(binding), r.ExpectedVersion, false, "install-publish:"+job.ID, nil)
		return err
	})
	if e != nil {
		return nil, e
	}
	return map[string]any{"installation_id": installationID, "binding_id": r.ID, "environment_id": r.EnvironmentID, "kind": r.Kind, "package": r.Package, "version": r.Version, "actual_version": result.Version, "executable": result.Executable}, nil
}
