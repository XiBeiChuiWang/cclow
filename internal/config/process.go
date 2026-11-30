package config

import (
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	"github.com/XiBeiChuiWang/cclow/internal/tooldefinition"
	"slices"
	"strings"
)

func environmentProfile(t Tenant, id string) (*core.ExecutionConfig, error) {
	for _, e := range t.Environments {
		if e.ID == id {
			x := e.ExecutionConfig
			return &x, nil
		}
	}
	if id == "default" && t.Execution != nil {
		return t.Execution, nil
	}
	return nil, fmt.Errorf("unknown execution environment")
}
func (c *Config) validateProcesses() error {
	for _, t := range c.Tenants {
		ids := map[string]bool{}
		if len(t.ProcessTools) > 128 || len(t.Environments) > 32 || len(t.CLIBindings) > 128 {
			return fmt.Errorf("process, environment or CLI configuration exceeds limit")
		}
		envs := map[string]bool{}
		for _, e := range t.Environments {
			if !validID(e.ID) || envs[e.ID] {
				return fmt.Errorf("invalid or duplicate environment ID")
			}
			envs[e.ID] = true
		}
		for _, tool := range t.ProcessTools {
			if !validID(tool.ID) || ids[tool.ID] {
				return fmt.Errorf("invalid or duplicate process tool ID")
			}
			ids[tool.ID] = true
			if e := tooldefinition.ValidateProcess(tool); e != nil {
				return e
			}
			if _, e := environmentProfile(t, tool.EnvironmentID); e != nil {
				return e
			}
		}
		cliIDs := map[string]bool{}
		for _, cli := range t.CLIBindings {
			if !validID(cli.ID) || cliIDs[cli.ID] {
				return fmt.Errorf("invalid or duplicate CLI binding ID")
			}
			cliIDs[cli.ID] = true
			reqs := []core.CLIRequirement{}
			for _, name := range cli.Provides {
				reqs = append(reqs, core.CLIRequirement{Name: name})
			}
			if e := skills.ValidateCLIRequirements(reqs); e != nil {
				return e
			}
			if len(cli.VersionArgs) > 8 {
				return fmt.Errorf("too many CLI version arguments")
			}
			for _, arg := range cli.VersionArgs {
				if len(arg) > 4096 || strings.ContainsRune(arg, 0) {
					return fmt.Errorf("invalid CLI version argument")
				}
			}
			if _, e := environmentProfile(t, cli.EnvironmentID); e != nil {
				return e
			}
		}
		for _, a := range t.Agents {
			for _, id := range a.ProcessToolIDs {
				if !ids[id] {
					return fmt.Errorf("unknown process tool reference")
				}
			}
		}
	}
	return nil
}
func resolveProcesses(t Tenant, a Agent) ([]core.BoundProcessTool, error) {
	out := []core.BoundProcessTool{}
	for _, tool := range t.ProcessTools {
		if a.ProcessToolIDs != nil && !slices.Contains(a.ProcessToolIDs, tool.ID) {
			continue
		}
		x, e := environmentProfile(t, tool.EnvironmentID)
		if e != nil {
			return nil, e
		}
		out = append(out, core.BoundProcessTool{Tool: tool, Execution: *x})
	}
	return out, nil
}
func resolveCLICommands(t Tenant, a Agent) []core.CLICommand {
	out := []core.CLICommand{}
	for _, id := range a.CLIBindingIDs {
		for _, cli := range t.CLIBindings {
			if cli.ID == id {
				command := core.CLICommand{ID: cli.ID, Command: cli.Command, VersionArgs: cli.VersionArgs}
				if cli.VersionConstraint != "" {
					command.Constraints = []string{cli.VersionConstraint}
				}
				out = append(out, command)
			}
		}
	}
	return out
}
