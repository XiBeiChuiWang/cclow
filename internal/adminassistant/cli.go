package adminassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type publicBinding struct {
	ProjectID     string `json:"project_id"`
	ToolID        string `json:"tool_id"`
	BindingID     string `json:"binding_id,omitempty"`
	EnvironmentID string `json:"environment_id,omitempty"`
}

func (a *Assistant) registerCLIActions() {
	register(a, "install_public_cli", "安装公共 CLI", "安装或复用公共目录中的官方飞书 lark-cli。版本可以省略或填写精确版本。软件可用于本地执行环境。", map[string]any{"id": schemaString, "version": schemaString}, []string{"id"}, a.installCLI)
	register(a, "bind_public_cli", "绑定公共 CLI", "为项目本地执行环境登记公共 CLI 的固定版本。tool_id 使用公共能力列表返回的 ID，现有账号授权会保留。绑定后可在 configure_agent 中启用。", map[string]any{"project_id": schemaString, "tool_id": schemaString, "binding_id": schemaString, "environment_id": schemaString}, []string{"project_id", "tool_id"}, a.bindCLI)
	a.registerFeishuAction()
}

func (a *Assistant) installCLI(ctx context.Context, state *actionContext, in control.SharedCLIInstallationRequest) (result, error) {
	job, _, err := a.manager.CreateSharedCLIInstallation(ctx, state.admin, in, state.key)
	if err != nil {
		return result{}, err
	}
	job, err = a.awaitJob(ctx, state, job)
	if err != nil {
		return result{}, err
	}
	verb := "已安装"
	if job.Result["reused"] == true {
		verb = "已复用"
	}
	version, _ := job.Result["actual_version"].(string)
	executable, _ := job.Result["executable"].(string)
	// Match the installed file so a version request cannot silently bind the
	// default alias for a different release.
	inv, _ := a.manager.SharedCLIInventory(ctx, true)
	toolID := ""
	for _, tool := range inv.Items {
		if tool.Name == in.ID && tool.Version == version && tool.ResolvedPath == executable && tool.Status == "available" {
			toolID = tool.ID
			if toolID != in.ID {
				break
			}
		}
	}
	return result{data: map[string]any{"job_id": job.ID, "id": in.ID, "tool_id": toolID, "actual_version": version, "reused": job.Result["reused"]}, message: fmt.Sprintf("%s公共 CLI %s %s", verb, in.ID, version)}, nil
}

func (a *Assistant) bindCLI(ctx context.Context, state *actionContext, in publicBinding) (result, error) {
	p, err := a.project(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	if in.ToolID == "" || len(in.ToolID) > 256 {
		return result{}, core.Invalid("INVALID_CLI_ID", "select an installed public tool ID")
	}
	inv, err := a.manager.SharedCLIInventory(ctx, true)
	if err != nil {
		return result{}, err
	}
	var selected core.CLIToolStatus
	for _, tool := range inv.Items {
		if tool.ID == in.ToolID {
			selected = tool
			break
		}
	}
	if selected.Status != "available" || selected.ResolvedPath == "" || selected.Version == "" {
		return result{}, core.Conflict("PUBLIC_CLI_UNAVAILABLE", "请先安装或检查公共 CLI，确保已识别出可执行路径和版本")
	}
	if in.BindingID == "" {
		in.BindingID = selected.Name
	}
	if !config.ValidID(in.BindingID) {
		return result{}, core.Invalid("INVALID_CLI_ID", "a valid CLI binding ID is required")
	}
	r, binding, err := a.cliBinding(ctx, p, in.BindingID)
	if err != nil && core.AsError(err).HTTPStatus != 404 {
		return result{}, err
	}
	if binding.ID == "" {
		binding.ID = in.BindingID
	}
	if in.EnvironmentID == "" {
		in.EnvironmentID = binding.EnvironmentID
	}
	if in.EnvironmentID == "" {
		in.EnvironmentID = "default"
	}
	cfg, err := a.manager.Snapshot(ctx)
	if err != nil {
		return result{}, err
	}
	x, err := cfg.ExecutionProfile(p.TenantID, in.EnvironmentID)
	if err != nil {
		return result{}, err
	}
	if x == nil || core.ExecutionDriver(x) != "local" || !slices.Contains(cfg.Environment.EnabledDrivers, "local") {
		return result{}, core.Conflict("LOCAL_ENVIRONMENT_REQUIRED", "公共软件使用服务端 local 目录，请选择启用的 local 执行环境")
	}
	binding.EnvironmentID = in.EnvironmentID
	binding.Command = []string{selected.ResolvedPath}
	if len(selected.Command) > 1 {
		binding.Command = append(binding.Command, selected.Command[1:]...)
	}
	binding.VersionConstraint = "= " + selected.Version
	binding.VersionArgs = nil
	binding.InstallationID = ""
	binding.Mounts = nil
	if !slices.Contains(binding.Provides, selected.Name) {
		binding.Provides = append(binding.Provides, selected.Name)
	}
	saved, err := a.save(ctx, state, p, "cli-bindings", binding.ID, binding, r.Version)
	if err != nil {
		return result{}, err
	}
	return result{data: fields(saved, "environment_id", "provides", "version_constraint", "auth"), message: "已为项目 " + p.TenantID + " 绑定 " + selected.Name + " " + selected.Version}, nil
}

func (a *Assistant) cliBinding(ctx context.Context, p core.Principal, id string) (core.ControlResource, config.CLIBinding, error) {
	r, err := a.manager.Get(ctx, p.TenantID, "cli-bindings", id)
	var binding config.CLIBinding
	if err == nil {
		err = json.Unmarshal(r.Body, &binding)
	}
	return r, binding, err
}
