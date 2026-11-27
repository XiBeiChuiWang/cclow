//go:build linux || darwin

package environment

import (
	"context"
	"syscall"
)

func runLocalVersion(ctx context.Context, argv []string, home string, env []string) (string, error) {
	cmd := localCommand(ctx, argv, home, env)
	out := &managementOutput{}
	cmd.Stdout = out
	cmd.Stderr = out
	e := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return out.String(), e
}
