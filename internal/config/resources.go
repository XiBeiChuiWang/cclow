package config

import (
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"path/filepath"
)

type EnvironmentProfile struct {
	ID string `json:"id"`
	core.ExecutionConfig
}
type CLIBinding struct {
	VersionConstraint string               `json:"version_constraint,omitempty"`
	Provides          []string             `json:"provides,omitempty"`
	VersionArgs       []string             `json:"version_args,omitempty"`
	Auth              *core.CLIAuthBinding `json:"auth,omitempty"`
	InstallationID    string               `json:"installation_id,omitempty"`
	ID                string               `json:"id"`
	EnvironmentID     string               `json:"environment_id"`
	Command           []string             `json:"command"`
	EnvRefs           map[string]string    `json:"env_refs,omitempty"`
	Mounts            map[string]string    `json:"mounts,omitempty"`
}

func (c *Config) resolveExecution(t Tenant, a Agent) (*core.ExecutionConfig, error) {
	var x *core.ExecutionConfig
	if a.EnvironmentID != "" {
		for _, p := range t.Environments {
			if p.ID == a.EnvironmentID {
				copy := p.ExecutionConfig
				x = &copy
			}
		}
		if x == nil {
			return nil, fmt.Errorf("unknown environment reference")
		}
	} else {
		x = t.Execution
	}
	if x != nil {
		raw, _ := json.Marshal(x)
		var cloned core.ExecutionConfig
		json.Unmarshal(raw, &cloned)
		x = &cloned
		if core.ExecutionDriver(x) == "local" && x.CLIRoot == "" {
			x.CLIRoot = c.Environment.CLIRoot
			if x.CLIRoot == "" {
				x.CLIRoot, _ = filepath.Abs(filepath.Join(c.Environment.DataRoot, "tools"))
			}
		}
	}
	if len(a.CLIBindingIDs) == 0 {
		return x, nil
	}
	if x == nil {
		return nil, fmt.Errorf("CLI binding requires execution environment")
	}
	raw, _ := json.Marshal(x)
	copy := new(core.ExecutionConfig)
	json.Unmarshal(raw, copy)
	if copy.CLIEnv == nil {
		copy.CLIEnv = map[string]string{}
	}
	if copy.CLIMounts == nil {
		copy.CLIMounts = map[string]string{}
	}
	for _, id := range a.CLIBindingIDs {
		found := false
		for _, cli := range t.CLIBindings {
			if cli.ID != id {
				continue
			}
			found = true
			if cli.Auth != nil {
				if e := cli.Auth.Validate(); e != nil {
					return nil, e
				}
				copy.CLIAuth = append(copy.CLIAuth, *cli.Auth)
			}
			expectedEnvironment := a.EnvironmentID
			if expectedEnvironment == "" {
				expectedEnvironment = "default"
			}
			if cli.EnvironmentID != "" && cli.EnvironmentID != expectedEnvironment {
				return nil, fmt.Errorf("CLI binding environment mismatch")
			}
			for k, v := range cli.EnvRefs {
				if previous, ok := copy.CLIEnv[k]; ok && previous != v {
					return nil, fmt.Errorf("conflicting CLI secret environment names")
				}
				copy.CLIEnv[k] = v
			}
			for k, v := range cli.Mounts {
				if previous, ok := copy.CLIMounts[k]; ok && previous != v {
					return nil, fmt.Errorf("conflicting CLI mount targets")
				}
				copy.CLIMounts[k] = v
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown CLI binding reference")
		}
	}
	return copy, nil
}
