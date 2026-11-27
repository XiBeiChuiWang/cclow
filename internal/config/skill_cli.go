package config

import (
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"path/filepath"
	"slices"
)

func (c *Config) ExecutionProfile(tenant, id string) (*core.ExecutionConfig, error) {
	for _, t := range c.Tenants {
		if t.ID == tenant {
			a := Agent{}
			if id != "default" {
				a.EnvironmentID = id
			}
			return c.resolveExecution(t, a)
		}
	}
	return nil, core.NotFound()
}
func (c *Config) skillCLI(t Tenant, a Agent, packages []core.SkillPackage) (Agent, []core.CLICommand) {
	explicit := slices.Clone(a.CLIBindingIDs)
	a.CLIBindingIDs = slices.Clone(explicit)
	env := a.EnvironmentID
	if env == "" {
		env = "default"
	}
	x, _ := c.resolveExecution(t, a)
	commands := resolveCLICommands(t, a)
	add := func(command core.CLICommand, skill, version string) {
		for i := range commands {
			if commands[i].ID == command.ID && commands[i].Name == command.Name {
				if !slices.Contains(commands[i].RequiredBy, skill) {
					commands[i].RequiredBy = append(commands[i].RequiredBy, skill)
				}
				if version != "" && !slices.Contains(commands[i].Constraints, version) {
					commands[i].Constraints = append(commands[i].Constraints, version)
				}
				return
			}
		}
		command.RequiredBy = []string{skill}
		if version != "" {
			command.Constraints = append(command.Constraints, version)
		}
		commands = append(commands, command)
	}
	for _, p := range packages {
		if p.Requires == nil {
			continue
		}
		for _, r := range p.Requires.CLI {
			candidates := []CLIBinding{}
			selected := []CLIBinding{}
			for _, b := range t.CLIBindings {
				if b.EnvironmentID != "" && b.EnvironmentID != env {
					continue
				}
				if b.ID == r.Name || slices.Contains(b.Provides, r.Name) ||
					len(b.Provides) == 0 && len(b.Command) > 0 && filepath.Base(b.Command[0]) == r.Name {
					candidates = append(candidates, b)
					if slices.Contains(explicit, b.ID) {
						selected = append(selected, b)
					}
				}
			}
			if len(selected) > 0 {
				candidates = selected
			}
			command := core.CLICommand{ID: r.Name, Name: r.Name}
			switch len(candidates) {
			case 0:
				if x != nil && x.CLIRoot != "" {
					command.Command = []string{filepath.Join(x.CLIRoot, "bin", r.Name)}
					command.FromRoot = true
				} else {
					command.DependencyError = "CLI_DEPENDENCY_MISSING"
				}
			case 1:
				b := candidates[0]
				command.ID = b.ID
				command.Command = slices.Clone(b.Command)
				command.VersionArgs = slices.Clone(b.VersionArgs)
				if b.VersionConstraint != "" {
					command.Constraints = []string{b.VersionConstraint}
				}
				if !slices.Contains(a.CLIBindingIDs, b.ID) {
					a.CLIBindingIDs = append(a.CLIBindingIDs, b.ID)
				}
			default:
				command.DependencyError = "CLI_DEPENDENCY_AMBIGUOUS"
			}
			// Add dependency data onto an explicitly selected command rather than exposing a duplicate entry.
			for i := range commands {
				if commands[i].ID == command.ID && commands[i].Name == "" {
					commands[i].Name = r.Name
				}
			}
			add(command, p.Name, r.Version)
		}
	}
	return a, commands
}

func (c *Config) SkillCLICommands(tenant, env string, packages []core.SkillPackage) ([]core.CLICommand, error) {
	for _, t := range c.Tenants {
		if t.ID == tenant {
			a := Agent{EnvironmentID: env}
			if env == "default" {
				a.EnvironmentID = ""
			}
			_, commands := c.skillCLI(t, a, packages)
			return commands, nil
		}
	}
	return nil, core.NotFound()
}
