package config

import (
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type EnvironmentProfile struct {
	ID string `json:"id"`
	core.ExecutionConfig
}
type CLIBinding struct {
	ID            string            `json:"id"`
	EnvironmentID string            `json:"environment_id"`
	Command       []string          `json:"command"`
	EnvRefs       map[string]string `json:"env_refs,omitempty"`
	Mounts        map[string]string `json:"mounts,omitempty"`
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
			if cli.EnvironmentID != "" && cli.EnvironmentID != a.EnvironmentID {
				return nil, fmt.Errorf("CLI binding environment mismatch")
			}
			for k, v := range cli.EnvRefs {
				copy.CLIEnv[k] = v
			}
			for k, v := range cli.Mounts {
				copy.CLIMounts[k] = v
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown CLI binding reference")
		}
	}
	return copy, nil
}
