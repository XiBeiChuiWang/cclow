package control

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
)

const (
	sharedCLIInstallKind = "cli_install_shared"
	sharedCLIInstallPath = "/admin/v1/cli-installations"
	larkCLI              = "lark-cli"
	larkCLIPackage       = "@larksuite/cli"
)

var errSharedCLIPublished = errors.New("shared CLI installation has already been completed")

type SharedCLIInstallationRequest struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
}

func normalizeSharedCLIInstallation(request SharedCLIInstallationRequest) (SharedCLIInstallationRequest, error) {
	if request.ID != larkCLI {
		return request, core.Invalid("UNSUPPORTED_SHARED_CLI", "supported public CLI is lark-cli")
	}
	if request.Version != "" {
		version, err := semver.StrictNewVersion(strings.TrimPrefix(request.Version, "v"))
		if err != nil || len(request.Version) > 128 {
			return request, core.Invalid("INVALID_CLI_VERSION", "version must be an exact semantic version")
		}
		request.Version = version.String()
	}
	return request, nil
}

func (m *Manager) CreateSharedCLIInstallation(ctx context.Context, p core.Principal, request SharedCLIInstallationRequest, key string) (core.ManagementJob, bool, error) {
	if !p.IsAdmin() {
		return core.ManagementJob{}, false, core.Forbidden()
	}
	request, err := normalizeSharedCLIInstallation(request)
	if err != nil {
		return core.ManagementJob{}, false, err
	}
	p.TenantID = ""
	return m.CreateManagementJob(ctx, p, sharedCLIInstallKind, sharedCLIInstallPath, j(request), key)
}

func (m *Manager) installSharedCLI(ctx context.Context, job core.ManagementJob, log func(string)) (map[string]any, error) {
	var request SharedCLIInstallationRequest
	if err := Decode(job.Request, &request); err != nil {
		return nil, err
	}
	request, err := normalizeSharedCLIInstallation(request)
	if err != nil {
		return nil, err
	}
	x, enabled, err := m.sharedCLIExecution()
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, core.Conflict("EXECUTION_DRIVER_DISABLED", "shared CLI installation requires the local execution driver")
	}
	result := func(executable, actualVersion string, reused bool) map[string]any {
		return map[string]any{"id": request.ID, "version": request.Version, "actual_version": actualVersion, "executable": executable, "reused": reused}
	}
	inventory, err := m.SharedCLIInventory(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, item := range inventory.Items {
		if item.Name == request.ID && item.Status == "available" && (item.Version == request.Version || request.Version == "" && item.ID == request.ID) {
			log("Using an existing verified installation.\n")
			return result(item.ResolvedPath, item.Version, true), nil
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(x.CLIRoot, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(x.CLIRoot)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, dir := range []string{"packages", "bin"} {
		if err = root.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		if info, err := root.Lstat(dir); err != nil || !info.IsDir() {
			return nil, core.Conflict("CLI_DIRECTORY_UNAVAILABLE", "shared CLI bin and packages paths must be directories inside the CLI root")
		}
	}
	stage := filepath.Join("packages", "."+job.ID)
	if err = root.Mkdir(stage, 0700); err != nil {
		return nil, err
	}
	defer root.RemoveAll(stage)
	npmRoot := filepath.Join(stage, "npm")
	if err = root.Mkdir(npmRoot, 0700); err != nil {
		return nil, err
	}
	// npm 12 blocks dependency lifecycle scripts by default. Permit the
	// official package's download and checksum verification in this staging directory.
	if err = root.WriteFile(filepath.Join(npmRoot, "package.json"), []byte(`{"private":true,"allowScripts":{"@larksuite/cli":true}}`), 0600); err != nil {
		return nil, err
	}
	if err = root.WriteFile(filepath.Join(npmRoot, ".npmrc"), []byte("registry=https://registry.npmjs.org/\n@larksuite:registry=https://registry.npmjs.org/\n"), 0600); err != nil {
		return nil, err
	}
	nativeExecutable := filepath.Join("node_modules", larkCLIPackage, "bin", larkCLI)
	installed, err := environment.InstallCLI(ctx, filepath.Join(root.Name(), npmRoot), job.ID, environment.CLIInstallSpec{
		Kind: "npm", Package: larkCLIPackage, Version: request.Version, Executable: nativeExecutable,
	}, x, environment.Options{}, log)
	if err != nil {
		return nil, err
	}
	actualVersion := cliversion.Parse(installed.Version)
	if actualVersion == "" || request.Version != "" && request.Version != actualVersion {
		return nil, core.Conflict("CLI_VERSION_MISMATCH", "installed lark-cli did not report the expected version")
	}
	binary := filepath.Join(npmRoot, nativeExecutable)
	if info, err := root.Lstat(binary); err != nil || !info.Mode().IsRegular() {
		return nil, core.Invalid("INVALID_EXECUTABLE", "installed lark-cli must be a standalone executable")
	}
	release := filepath.Join(stage, "release")
	if err = root.MkdirAll(filepath.Join(release, "bin"), 0700); err != nil {
		return nil, err
	}
	if err = root.Rename(binary, filepath.Join(release, "bin", larkCLI)); err != nil {
		return nil, err
	}
	versionDir := filepath.Join("packages", larkCLI+"-"+actualVersion)
	executable := filepath.Join(versionDir, "bin", larkCLI)
	resolvedRoot, err := filepath.EvalSymlinks(x.CLIRoot)
	if err != nil {
		return nil, err
	}
	log("Publishing the verified lark-cli release.\n")
	completed := result(filepath.Join(resolvedRoot, executable), actualVersion, false)
	if err = m.Store.CompleteManagementPublication(ctx, job, completed, func() error {
		return publishSharedCLI(root, job.ID, release, versionDir, executable)
	}); err != nil {
		return nil, err
	}
	return nil, errSharedCLIPublished
}

func publishSharedCLI(root *os.Root, jobID, release, versionDir, executable string) error {
	if _, err := root.Lstat(versionDir); err == nil {
		return core.Conflict("CLI_INSTALLATION_EXISTS", "the shared CLI version directory already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	alias := filepath.Join("bin", larkCLI)
	info, err := root.Lstat(alias)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && info.Mode().IsRegular() {
		// Existing bindings can point directly at a deployment-owned binary.
		return root.Rename(release, versionDir)
	}
	tempAlias := filepath.Join("bin", "."+jobID)
	if err = root.Symlink(filepath.Join("..", executable), tempAlias); err != nil {
		return err
	}
	defer root.Remove(tempAlias)
	if err = root.Rename(release, versionDir); err != nil {
		return err
	}
	if err = root.Rename(tempAlias, alias); err != nil {
		return errors.Join(err, root.Rename(versionDir, release))
	}
	return nil
}

func sharedCLIVersionCommands(root string) []core.CLICommand {
	entries, err := os.ReadDir(filepath.Join(root, "packages"))
	if err != nil {
		return nil
	}
	versions := []core.CLICommand{}
	for _, entry := range entries {
		version, ok := strings.CutPrefix(entry.Name(), larkCLI+"-")
		if !entry.IsDir() || !ok {
			continue
		}
		if _, err := semver.StrictNewVersion(version); err != nil {
			continue
		}
		path := filepath.Join(root, "packages", entry.Name(), "bin", larkCLI)
		versions = append(versions, core.CLICommand{ID: entry.Name(), Name: larkCLI, Command: []string{path}, FromRoot: true})
		if len(versions) == 127 {
			break
		}
	}
	if len(versions) > 0 {
		path := filepath.Join(root, "bin", larkCLI)
		if info, err := os.Lstat(path); err == nil && !info.IsDir() {
			alias := core.CLICommand{ID: larkCLI, Name: larkCLI, Command: []string{path}, FromRoot: true}
			versions = append([]core.CLICommand{alias}, versions...)
		}
	}
	return versions
}
