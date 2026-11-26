package control

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"time"
)

func checkEnvironment(ctx context.Context, executor *environment.Executor, j core.CheckJob) (map[string]any, error) {
	cfg := j.Config
	if cfg.Execution == nil {
		return nil, core.Invalid("ENVIRONMENT_REQUIRED", "execution profile unavailable")
	}
	x := *cfg.Execution
	x.CLIEnv = nil
	x.TimeoutSeconds = min(x.TimeoutSeconds, 15)
	cfg.Execution = &x
	driver := core.ExecutionDriver(&x)
	command := `python3 -c 'import os; assert os.getuid()!=0; assert not os.access("/",os.W_OK); print("OK")'`
	if driver == "local" {
		command = "printf 'OK\\n'"
	} else {
		x.Network = "none"
		x.CLIMounts = nil
	}
	encoded, _ := json.Marshal(map[string]string{"command": command})
	args := string(encoded)
	v := core.ToolInvocation{ID: core.NewID("check"), TenantID: j.Resource.TenantID, ConversationID: j.Operation.ID, RunID: j.Operation.ID, CreatedAt: time.Now().UTC(), ToolCall: core.ToolCall{Name: "shell", Arguments: args}}
	if e := executor.Prepare(ctx, v, cfg); e != nil {
		return nil, e
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		executor.Cancel(cleanup, v, cfg)
		executor.RemoveTask(cleanup, v, cfg)
	}()
	out, e := executor.Execute(ctx, v, cfg)
	if e != nil {
		return nil, e
	}
	if out.Error != nil {
		return nil, out.Error
	}
	if out.ExitCode != 0 || out.TimedOut {
		return nil, core.Invalid("ENVIRONMENT_CHECK_FAILED", "execution probe failed")
	}
	isolated := driver == "docker"
	return map[string]any{"driver": driver, "isolated_execution": isolated, "cli_policy_validated": true, "cli_business_invoked": false, "limits": map[string]bool{"timeout": true, "output": true, "memory": isolated, "cpu": isolated, "pids": isolated, "network": isolated}}, nil
}
