package skills

import (
	"bytes"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/cliversion"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"go.yaml.in/yaml/v3"
	"io"
	"regexp"
)

var cliName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

func ValidateCLIRequirements(items []core.CLIRequirement) error {
	if len(items) > 32 {
		return fmt.Errorf("at most 32 CLI requirements are supported")
	}
	seen := map[string]bool{}
	for _, item := range items {
		if !cliName.MatchString(item.Name) || seen[item.Name] {
			return fmt.Errorf("invalid or duplicate CLI dependency name")
		}
		seen[item.Name] = true
		if e := cliversion.Validate(item.Version); e != nil {
			return fmt.Errorf("invalid CLI version range for %s", item.Name)
		}
	}
	return nil
}
func ParseManifest(data []byte) (*core.SkillRequirements, error) {
	if len(data) == 0 || len(data) > 64<<10 {
		return nil, fmt.Errorf("cclow.yaml must contain 1–65536 bytes")
	}
	var node yaml.Node
	if e := yaml.Unmarshal(data, &node); e != nil {
		return nil, fmt.Errorf("invalid cclow.yaml: %w", e)
	}
	var check func(*yaml.Node) error
	check = func(n *yaml.Node) error {
		if n.Kind == yaml.AliasNode || n.Anchor != "" {
			return fmt.Errorf("YAML anchors and aliases are not supported")
		}
		for _, child := range n.Content {
			if e := check(child); e != nil {
				return e
			}
		}
		return nil
	}
	if e := check(&node); e != nil {
		return nil, e
	}
	var manifest struct {
		SchemaVersion int                     `yaml:"schema_version"`
		Requires      *core.SkillRequirements `yaml:"requires"`
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if e := d.Decode(&manifest); e != nil {
		return nil, fmt.Errorf("invalid cclow.yaml: %w", e)
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return nil, fmt.Errorf("cclow.yaml must have one YAML document")
	}
	if manifest.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported cclow.yaml schema_version; expected 1")
	}
	if manifest.Requires != nil {
		if e := ValidateCLIRequirements(manifest.Requires.CLI); e != nil {
			return nil, e
		}
	}
	return manifest.Requires, nil
}
func supplement(p core.SkillPackage, items []core.CLIRequirement) core.SkillPackage {
	if len(items) == 0 {
		return p
	}
	copy := core.SkillRequirements{}
	if p.Requires != nil {
		copy.CLI = append(copy.CLI, p.Requires.CLI...)
	}
	copy.CLI = append(copy.CLI, items...)
	p.Requires = &copy
	return p
}
