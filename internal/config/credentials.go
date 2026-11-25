package config

func (c *Config) deploymentReferences() map[string]bool {
	out := map[string]bool{}
	for _, ref := range []string{c.Database.DSNEnv, c.PlatformKeyEnv, c.MasterKeyEnv} {
		if ref != "" {
			out[ref] = true
		}
	}
	for _, key := range c.AccessKeys {
		out[key.KeyEnv] = true
	}
	return out
}
