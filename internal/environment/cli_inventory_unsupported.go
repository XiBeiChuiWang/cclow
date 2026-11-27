//go:build !linux && !darwin

package environment

import (
	"context"
	"fmt"
)

func runLocalVersion(context.Context, []string, string, []string) (string, error) {
	return "", fmt.Errorf("local CLI probes require Linux or macOS")
}
