package environment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"strings"
	"sync"
	"time"
)

type CLIMonitor struct {
	options     Options
	node        string
	mu          sync.Mutex
	entries     map[string]core.CLIToolStatus
	inventories map[string]core.CLIInventory
	flights     map[string]chan struct{}
	slots       chan struct{}
}

func NewCLIMonitor(o Options) *CLIMonitor {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte(host + "\x00" + o.DataRoot))
	return &CLIMonitor{options: o, node: hex.EncodeToString(sum[:8]), entries: map[string]core.CLIToolStatus{}, inventories: map[string]core.CLIInventory{}, flights: map[string]chan struct{}{}, slots: make(chan struct{}, 4)}
}
func cleanCLIExecution(x core.ExecutionConfig) core.ExecutionConfig {
	x.CLIEnv = nil
	x.CLIAuth = nil
	return x
}
func cliKey(tenant string, x core.ExecutionConfig, c core.CLICommand) string {
	x = cleanCLIExecution(x)
	x.Network = ""
	x.TimeoutSeconds = 0
	mounts := map[string]string{}
	for id, value := range x.CLIMounts {
		prefix := "/cli/" + id + "/"
		for _, arg := range c.Command {
			if strings.HasPrefix(arg, prefix) {
				mounts[id] = value
			}
		}
		if strings.HasPrefix(x.CLIRoot, prefix) {
			mounts[id] = value
		}
	}
	x.CLIMounts = mounts
	if len(x.CLIMounts) == 0 {
		tenant = ""
	}
	raw, _ := json.Marshal(struct {
		Tenant      string
		Execution   core.ExecutionConfig
		Command     []string
		VersionArgs []string
		FromRoot    bool
	}{tenant, x, c.Command, c.VersionArgs, c.FromRoot})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func inventoryKey(scope string, x core.ExecutionConfig, commands []core.CLICommand) string {
	raw, _ := json.Marshal(struct {
		Scope     string
		Execution core.ExecutionConfig
		Commands  []core.CLICommand
	}{scope, cleanCLIExecution(x), commands})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (m *CLIMonitor) Cached(scope string, x core.ExecutionConfig, commands []core.CLICommand) core.CLIInventory {
	m.mu.Lock()
	defer m.mu.Unlock()
	if found, ok := m.inventories[inventoryKey(scope, x, commands)]; ok {
		return found
	}
	parts := strings.SplitN(scope, "/", 2)
	id := "default"
	if len(parts) == 2 {
		id = parts[1]
	}
	return core.CLIInventory{NodeID: m.node, EnvironmentID: id, Driver: core.ExecutionDriver(&x), CLIRoot: x.CLIRoot, Status: "unchecked", Items: []core.CLIToolStatus{}}
}
func (m *CLIMonitor) remember(tenant string, x core.ExecutionConfig, c core.CLICommand, status core.CLIToolStatus) {
	if len(m.entries) >= 4096 {
		m.entries = map[string]core.CLIToolStatus{}
	}
	m.entries[cliKey(tenant, x, c)] = status
	if status.ResolvedPath != "" && len(c.Command) > 0 {
		c.Command = append([]string{status.ResolvedPath}, c.Command[1:]...)
		m.entries[cliKey(tenant, x, c)] = status
	}
}
func (m *CLIMonitor) Refresh(ctx context.Context, scope string, x core.ExecutionConfig, commands []core.CLICommand) (core.CLIInventory, error) {
	x = cleanCLIExecution(x)
	o := m.options
	o.TenantID = strings.SplitN(scope, "/", 2)[0]
	items, e := ProbeCLIs(ctx, x, commands, o)
	inv := m.Cached(scope, x, commands)
	now := time.Now().UTC()
	inv.CheckedAt = &now
	inv.Status = "checked"
	inv.ErrorCode = ""
	inv.Items = items
	if e != nil {
		inv.Status = "check_failed"
		inv.ErrorCode = core.AsError(e).Code
		inv.Items = []core.CLIToolStatus{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.inventories) >= 512 {
		m.inventories = map[string]core.CLIInventory{}
	}
	m.inventories[inventoryKey(scope, x, commands)] = inv
	for _, item := range items {
		command := core.CLICommand{ID: item.ID, Name: item.Name, Command: item.Command, FromRoot: item.FromRoot}
		for _, candidate := range commands {
			if candidate.ID == item.ID {
				command.VersionArgs = candidate.VersionArgs
				break
			}
		}
		m.remember(o.TenantID, x, command, item)
	}
	return inv, e
}
func (m *CLIMonitor) Pin(cfg *core.AgentConfig) {
	if cfg.Execution == nil {
		return
	}
	for i, command := range cfg.CLICommands {
		if command.DependencyError != "" {
			continue
		}
		if core.ExecutionDriver(cfg.Execution) == "local" {
			command = PinLocalCLI(*cfg.Execution, command)
		} else {
			m.mu.Lock()
			status, ok := m.entries[cliKey(cfg.TenantID, *cfg.Execution, command)]
			m.mu.Unlock()
			if !ok || time.Since(status.CheckedAt) > time.Minute {
				command.DependencyError = "CLI_CHECK_REQUIRED"
			} else if status.Status != "available" && status.Status != "version_unknown" {
				command.DependencyError = status.ErrorCode
			} else if len(command.Command) > 0 {
				command.Command = append([]string{status.ResolvedPath}, command.Command[1:]...)
				command.Fingerprint = status.Fingerprint
				command.SoftwareVersion = status.Version
			}
		}
		cfg.CLICommands[i] = command
	}
}
func (m *CLIMonitor) checked(ctx context.Context, tenant string, x core.ExecutionConfig, c core.CLICommand) (core.CLIToolStatus, error) {
	key := cliKey(tenant, x, c)
	for {
		m.mu.Lock()
		known, ok := m.entries[key]
		if ok && time.Since(known.CheckedAt) < time.Minute {
			m.mu.Unlock()
			return known, nil
		}
		if flight := m.flights[key]; flight != nil {
			m.mu.Unlock()
			select {
			case <-flight:
				continue
			case <-ctx.Done():
				return core.CLIToolStatus{}, ctx.Err()
			}
		}
		flight := make(chan struct{})
		m.flights[key] = flight
		m.mu.Unlock()
		var result core.CLIToolStatus
		var e error
		select {
		case m.slots <- struct{}{}:
			if core.ExecutionDriver(&x) == "local" {
				result = probeLocalCLI(ctx, x, c)
			} else {
				o := m.options
				o.TenantID = tenant
				var items []core.CLIToolStatus
				items, e = probeDockerCLIs(ctx, cleanCLIExecution(x), []core.CLICommand{c}, o, false)
				if e == nil && len(items) == 1 {
					result = items[0]
				} else if e == nil {
					e = core.Invalid("CLI_PROBE_FAILED", "CLI check did not return the requested executable")
				}
			}
			<-m.slots
		case <-ctx.Done():
			e = ctx.Err()
		}
		m.mu.Lock()
		if e == nil && ctx.Err() == nil {
			m.remember(tenant, x, c, result)
		}
		delete(m.flights, key)
		close(flight)
		m.mu.Unlock()
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, e
	}
}
func (m *CLIMonitor) Validate(ctx context.Context, cfg core.AgentConfig) error {
	if len(cfg.CLICommands) == 0 {
		return nil
	}
	if cfg.Execution == nil {
		return core.Conflict("CLI_ENVIRONMENT_REQUIRED", "Skill CLI dependencies require an execution environment")
	}
	var dockerIdentities []core.CLIToolStatus
	if core.ExecutionDriver(cfg.Execution) == "docker" {
		for _, command := range cfg.CLICommands {
			if command.DependencyError != "" {
				return core.Conflict(command.DependencyError, "CLI "+command.ID+" dependency is unavailable")
			}
		}
		select {
		case m.slots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		call, cancel := context.WithTimeout(ctx, 10*time.Second)
		o := m.options
		o.TenantID = cfg.TenantID
		identities, e := probeDockerCLIState(call, cleanCLIExecution(*cfg.Execution), cfg.CLICommands, o, false, true)
		cancel()
		<-m.slots
		if e != nil {
			return e
		}
		if len(identities) != len(cfg.CLICommands) {
			return core.Conflict("CLI_PROBE_FAILED", "runtime identity check returned an incomplete inventory")
		}
		dockerIdentities = identities
	}
	for i, command := range cfg.CLICommands {
		if dockerIdentities != nil {
			identity := dockerIdentities[i]
			if identity.Status != "available" || command.Fingerprint != "" && identity.Fingerprint != command.Fingerprint {
				code := identity.ErrorCode
				if code == "" {
					code = "CLI_SOFTWARE_CHANGED"
				}
				return core.Conflict(code, "CLI "+command.ID+" is unavailable or changed; check software and submit a new task")
			}
		}
		if command.DependencyError != "" {
			return core.Conflict(command.DependencyError, "CLI "+command.ID+" is unavailable; inspect the Skill dependencies and software inventory")
		}
		if core.ExecutionDriver(cfg.Execution) == "local" {
			identity := cliIdentity(*cfg.Execution, command)
			if identity.Status != "available" {
				return core.Conflict(identity.ErrorCode, "CLI "+command.ID+" is unavailable or changed; check software and submit a new task")
			}
		}
		status, e := m.checked(ctx, cfg.TenantID, *cfg.Execution, command)
		if e != nil {
			return e
		}
		if command.Fingerprint != "" && status.Fingerprint != command.Fingerprint {
			return core.Conflict("CLI_SOFTWARE_CHANGED", "CLI executable changed after this Run was configured")
		}
		if status.Status != "available" && status.Status != "version_unknown" {
			code := status.ErrorCode
			if code == "" {
				code = "CLI_PROBE_FAILED"
			}
			return core.Conflict(code, "CLI "+command.ID+" did not pass its software check")
		}
		for _, constraint := range command.Constraints {
			if status.Version == "" {
				return core.Conflict("CLI_VERSION_UNKNOWN", "CLI "+command.ID+" must report a version to satisfy "+constraint)
			}
			if !cliversion.Matches(status.Version, constraint) {
				return core.Conflict("CLI_VERSION_MISMATCH", "CLI "+command.ID+" version "+status.Version+" does not satisfy "+constraint)
			}
		}
	}
	return nil
}
