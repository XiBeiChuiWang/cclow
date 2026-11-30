package config

import "fmt"

func (c *Config) deploymentReferences() map[string]bool {
	out := map[string]bool{}
	for _, ref := range []string{c.Database.DSNEnv, c.AdminKeyEnv, c.PlatformKeyEnv, c.MasterKeyEnv} {
		if ref != "" {
			out[ref] = true
		}
	}
	for _, key := range c.AccessKeys {
		out[key.KeyEnv] = true
	}
	return out
}

// AdminKeyReference validates the single administrator identity and its legacy alias.
func (c *Config) AdminKeyReference() (string, error) {
	if c.AdminKeyEnv != "" && c.PlatformKeyEnv != "" && c.AdminKeyEnv != c.PlatformKeyEnv {
		return "", fmt.Errorf("admin_key_env and platform_key_env must reference the same administrator key")
	}
	if c.AdminKeyEnv != "" {
		return c.AdminKeyEnv, nil
	}
	return c.PlatformKeyEnv, nil
}

// IsDeploymentReference prevents credential import from laundering a reserved
// database/admin/master/application environment value into a model secret.
func (c *Config) IsDeploymentReference(ref string) bool { return c.deploymentReferences()[ref] }
