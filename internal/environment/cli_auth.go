package environment

import (
	"context"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (d *Docker) cliAuthMaterial(ctx context.Context, tenant, runID string, x *core.ExecutionConfig) (core.CLIAuthMaterial, error) {
	out := core.CLIAuthMaterial{Env: map[string]string{}}
	if len(x.CLIAuth) == 0 {
		return out, nil
	}
	if d.cliAuth == nil {
		return out, core.Invalid("CLI_AUTH_UNAVAILABLE", "CLI authorization resolver is unavailable")
	}
	for _, b := range x.CLIAuth {
		v, e := d.cliAuth.ResolveCLIAuth(ctx, tenant, runID, b)
		if e != nil {
			return out, e
		}
		for k, value := range v.Env {
			if k == "" || strings.ContainsAny(k, "=\x00") || k == "HOME" || k == "PATH" || k == "TMPDIR" || k == "TMP" || k == "TEMP" || strings.HasPrefix(k, "XDG_") {
				return out, core.Invalid("INVALID_CLI_ENV", "reserved authorization environment name")
			}
			if _, ok := x.CLIEnv[k]; ok {
				return out, core.Invalid("CLI_AUTH_CONFLICT", "authorization environment overlaps static CLI binding")
			}
			if old, ok := out.Env[k]; ok && old != value {
				return out, core.Invalid("CLI_AUTH_CONFLICT", "multiple authorizations set the same environment name")
			}
			out.Env[k] = value
		}
		if v.Profile != "" {
			if out.Profile != "" && out.Profile != v.Profile {
				return out, core.Invalid("CLI_AUTH_CONFLICT", "only one isolated HOME profile may be bound per execution environment")
			}
			out.Profile = v.Profile
			out.ProfileEnv = v.ProfileEnv
		}
	}
	return out, nil
}
func authEnvironment(env []string, material core.CLIAuthMaterial, home string) ([]string, []string) {
	values := []string{}
	if material.Profile != "" {
		filtered := env[:0]
		for _, item := range env {
			k, _, _ := strings.Cut(item, "=")
			if k != "HOME" && !strings.HasPrefix(k, "XDG_") {
				filtered = append(filtered, item)
			}
		}
		env = filtered
		env = append(env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_CACHE_HOME="+filepath.Join(home, ".cache"), "XDG_DATA_HOME="+filepath.Join(home, ".local", "share"))
		switch material.ProfileEnv {
		case "", "TMPDIR", "TMP", "TEMP":
			// Older providers may have used a reserved temp alias.
		default:
			env = append(env, material.ProfileEnv+"="+home)
		}
	}
	for k, value := range material.Env {
		env = append(env, k+"="+value)
		if value != "" {
			values = append(values, value)
		}
	}
	return env, values
}

// ProfileCredentialValues inspects private credential files for output redaction.
// Collect recognized
// credential fields as well as opaque small credential files for redaction.
func ProfileCredentialValues(path string) ([]string, error) {
	root, e := os.OpenRoot(path)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	values := []string{}
	files, total := 0, int64(0)
	e = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".cache" || entry.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, e := entry.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		files++
		total += info.Size()
		if files > 512 || total > 8<<20 || info.Size() > 1<<20 {
			return core.Invalid("CLI_PROFILE_TOO_LARGE", "authorization profile exceeds credential inspection limits")
		}
		raw, e := root.ReadFile(name)
		if e != nil {
			return e
		}
		trimmed := strings.TrimSpace(string(raw))
		if len(trimmed) > 3 && len(trimmed) <= 16384 {
			values = append(values, trimmed)
		}
		sensitive := func(k string) bool {
			k = strings.ToLower(k)
			return strings.Contains(k, "token") || strings.Contains(k, "secret") || strings.Contains(k, "password") || strings.Contains(k, "api_key") || strings.Contains(k, "apikey") || strings.Contains(k, "private_key")
		}
		var doc any
		if json.Unmarshal(raw, &doc) == nil {
			var walk func(any, bool)
			walk = func(v any, private bool) {
				switch x := v.(type) {
				case map[string]any:
					for k, value := range x {
						walk(value, private || sensitive(k))
					}
				case []any:
					for _, value := range x {
						walk(value, private)
					}
				case string:
					if private && x != "" {
						values = append(values, x)
					}
				}
			}
			walk(doc, false)
		} else {
			for _, line := range strings.Split(trimmed, "\n") {
				key, value, ok := strings.Cut(line, "=")
				if !ok {
					key, value, ok = strings.Cut(line, ":")
				}
				if ok && sensitive(key) {
					value = strings.Trim(strings.TrimSpace(value), "\"'")
					if value != "" {
						values = append(values, value)
					}
				}
			}
		}
		return nil
	})
	return values, e
}

// CLIProfileIdentity keeps private bind-mounted profiles accessible to both Core
// and the container. An unprivileged Core cannot chown to the configured Docker
// identity; use its non-root UID/GID consistently for login and runtime instead.
func CLIProfileIdentity(uid, gid int) (int, int) {
	if os.Geteuid() != 0 {
		return os.Geteuid(), os.Getegid()
	}
	return uid, gid
}
