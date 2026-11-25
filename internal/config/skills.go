package config

import (
	"fmt"
	"slices"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

func (c *Config) PrepareSkills() error {
	registry, e := skills.NewRegistry(c.Environment.DataRoot)
	if e != nil {
		return e
	}
	for i := range c.Tenants {
		tenant := &c.Tenants[i]
		packages, e := registry.Snapshot(c.BuiltinSkills, tenant.Skills)
		if e != nil {
			return e
		}
		tenant.SkillPackages = packages
		for _, a := range tenant.Agents {
			for _, name := range a.SkillNames {
				if !slices.ContainsFunc(packages, func(p core.SkillPackage) bool { return p.Name == name }) {
					return fmt.Errorf("Agent references an unknown Skill")
				}
			}
		}
	}
	c.skillsPrepared = true
	return nil
}
func (c *Config) resolveSkills(t Tenant, a Agent) ([]core.SkillPackage, error) {
	if !c.skillsPrepared && (len(c.BuiltinSkills) > 0 || len(t.Skills) > 0) {
		return nil, fmt.Errorf("Skill snapshots must be prepared before resolving Agent configuration")
	}
	// Resolve into local immutable snapshots: concurrent submissions must not
	// mutate the shared configuration, and existing Runs retain their version.
	packages := t.SkillPackages
	if len(c.BuiltinSkills)+len(t.Skills) > 0 {
		registry, e := skills.NewRegistry(c.Environment.DataRoot)
		if e != nil {
			return nil, e
		}
		packages, e = registry.Snapshot(c.BuiltinSkills, t.Skills)
		if e != nil {
			return nil, e
		}
	}
	for _, name := range a.SkillNames {
		if !slices.ContainsFunc(packages, func(p core.SkillPackage) bool { return p.Name == name }) {
			return nil, fmt.Errorf("Agent references an unknown Skill")
		}
	}
	out := []core.SkillPackage{}
	for _, p := range packages {
		if a.SkillNames == nil || slices.Contains(a.SkillNames, p.Name) {
			out = append(out, p)
		}
	}
	return out, nil
}
