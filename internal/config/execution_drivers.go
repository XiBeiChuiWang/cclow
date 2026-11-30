package config

import (
	"encoding/hex"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func (c *Config) validateDrivers() error {
	if c.Environment.EnabledDrivers == nil {
		c.Environment.EnabledDrivers = []string{"docker"}
	}
	if len(c.Environment.EnabledDrivers) == 0 || len(c.Environment.EnabledDrivers) > 2 {
		return fmt.Errorf("enabled_drivers must contain local and/or docker")
	}
	seen := map[string]bool{}
	for _, d := range c.Environment.EnabledDrivers {
		if (d != "local" && d != "docker") || seen[d] {
			return fmt.Errorf("invalid or duplicate execution driver")
		}
		seen[d] = true
		if d == "local" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			return fmt.Errorf("local execution supports Linux and macOS only")
		}
	}
	return nil
}
func reservedLocalEnv(name string) bool {
	return name == "HOME" || name == "PATH" || name == "TMPDIR" || name == "TMP" || name == "TEMP" || strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "CCLOW_")
}
func (c *Config) normalizeExecution(x *core.ExecutionConfig, limits core.RuntimeLimits) error {
	if x.CLIRoot != "" && (!filepath.IsAbs(x.CLIRoot) || filepath.Clean(x.CLIRoot) == "/" || strings.ContainsRune(x.CLIRoot, 0)) {
		return fmt.Errorf("CLI root must be an absolute software directory")
	}
	x.Driver = core.ExecutionDriver(x)
	if !slices.Contains(c.Environment.EnabledDrivers, x.Driver) {
		return fmt.Errorf("execution driver %q is not enabled by deployment", x.Driver)
	}
	if x.TimeoutSeconds == 0 {
		x.TimeoutSeconds = 120
	}
	if x.TimeoutSeconds < 1 || x.TimeoutSeconds > 86400 {
		return fmt.Errorf("invalid execution timeout")
	}
	if x.Driver == "local" {
		if x.Image != "" || x.Network != "" || x.UID != 0 || x.GID != 0 || x.MemoryMiB != 0 || x.CPUMillis != 0 || x.PIDs != 0 || len(x.CLIMounts) > 0 {
			return fmt.Errorf("local execution does not support container image, network, user, resource or mount settings")
		}
	} else {
		_, digest, ok := strings.Cut(x.Image, "@sha256:")
		decoded, err := hex.DecodeString(digest)
		if !ok || err != nil || len(decoded) != 32 || strings.ContainsAny(x.Image, " \t\r\n") {
			return fmt.Errorf("execution image must be pinned by sha256 digest")
		}
		if x.Network == "" {
			x.Network = "none"
		}
		if x.Network == "host" || !validID(x.Network) {
			return fmt.Errorf("execution network must be none, bridge or an isolated named network")
		}
		if x.UID == 0 {
			x.UID = os.Getuid()
			if x.UID == 0 {
				x.UID = 1000
			}
		}
		if x.GID == 0 {
			x.GID = os.Getgid()
		}
		if x.MemoryMiB == 0 {
			x.MemoryMiB = 256
		}
		if x.CPUMillis == 0 {
			x.CPUMillis = 1000
		}
		if x.PIDs == 0 {
			x.PIDs = 64
		}
		if x.UID < 1 || x.GID < 0 || x.MemoryMiB < 32 || x.MemoryMiB > 65536 || x.CPUMillis < 100 || x.CPUMillis > 64000 || x.PIDs < 8 || x.PIDs > 4096 {
			return fmt.Errorf("invalid execution resource limits")
		}
	}
	if !limits.AllowsEnvironment(x) {
		return fmt.Errorf("environment exceeds tenant resource ceiling")
	}
	return nil
}
