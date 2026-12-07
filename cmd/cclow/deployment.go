package main

import (
	"fmt"
	"os"
	"path/filepath"
)

type deploymentPaths struct {
	data string
	cli  string
	web  string
}

func resolveDeployment(envFile string) (deploymentPaths, error) {
	base := os.Getenv("AGENT_DEPLOY_ROOT")
	if envFile != "" {
		envDir := filepath.Dir(envFile)
		if !filepath.IsAbs(base) {
			base = filepath.Join(envDir, base)
		}
	} else if base != "" && !filepath.IsAbs(base) {
		return deploymentPaths{}, fmt.Errorf("AGENT_DEPLOY_ROOT must be absolute when no environment file is loaded")
	}
	var paths deploymentPaths
	for _, setting := range []struct {
		name, fallback string
		path           *string
	}{
		{"AGENT_DATA_DIR", ".local/data", &paths.data},
		{"AGENT_CLI_ROOT", ".local/cli", &paths.cli},
		{"AGENT_WEB_ROOT", "web/dist", &paths.web},
	} {
		value := env(setting.name, setting.fallback)
		if !filepath.IsAbs(value) {
			if base == "" {
				return deploymentPaths{}, fmt.Errorf("configure an absolute %s or AGENT_DEPLOY_ROOT when no environment file is loaded", setting.name)
			}
			value = filepath.Join(base, value)
		}
		*setting.path = filepath.Clean(value)
	}
	return paths, nil
}

func (p deploymentPaths) checkConsole() error {
	index := filepath.Join(p.web, "index.html")
	info, err := os.Stat(index)
	if err != nil {
		return fmt.Errorf("management console unavailable at %s: %w", index, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("management console index must be a regular file: %s", index)
	}
	f, err := os.Open(index)
	if err != nil {
		return fmt.Errorf("management console unavailable at %s: %w", index, err)
	}
	return f.Close()
}

func (p deploymentPaths) prepareDirectories() error {
	for _, dir := range []string{p.data, p.cli} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("prepare deployment directory %s: %w", dir, err)
		}
	}
	probe, err := os.CreateTemp(p.data, ".startup-")
	if err != nil {
		return fmt.Errorf("data directory is unavailable for writes: %w", err)
	}
	closeErr := probe.Close()
	removeErr := os.Remove(probe.Name())
	if closeErr != nil {
		return fmt.Errorf("close data directory write check: %w", closeErr)
	}
	if removeErr != nil {
		return fmt.Errorf("clean up data directory write check: %w", removeErr)
	}
	return nil
}
