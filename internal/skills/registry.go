// Package skills snapshots operator-managed Skill resources for lazy, versioned reads.
package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"go.yaml.in/yaml/v3"
)

const MaxFileBytes = 1 << 20
const MaxPackageBytes = 8 << 20
const MaxPackageFiles = 256

type Registry struct{ root string }

type invalidSkillPackage string

func (e invalidSkillPackage) Error() string { return string(e) }

func NewRegistry(dataRoot string) (*Registry, error) {
	p, e := filepath.Abs(filepath.Join(dataRoot, "skills"))
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(p, 0700); e != nil {
		return nil, e
	}
	return &Registry{p}, nil
}
func checksum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func nameValid(s string) bool {
	if len(s) == 0 || len(s) > 96 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
func (r *Registry) Snapshot(defaults, tenant []core.SkillSource) ([]core.SkillPackage, error) {
	if len(defaults)+len(tenant) > 128 {
		return nil, fmt.Errorf("at most 128 Skill sources may be configured per tenant")
	}
	byName := map[string]core.SkillPackage{}
	for _, source := range append(append([]core.SkillSource{}, defaults...), tenant...) {
		p, e := r.snapshot(source)
		if e != nil {
			return nil, e
		}
		if _, exists := byName[p.Name]; exists && !source.Override {
			return nil, fmt.Errorf("duplicate Skill name requires alias or explicit override: %s", p.Name)
		}
		byName[p.Name] = p
	}
	result := make([]core.SkillPackage, 0, len(byName))
	for _, p := range byName {
		result = append(result, p)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}
func (r *Registry) snapshot(source core.SkillSource) (core.SkillPackage, error) {
	var p core.SkillPackage
	if e := ValidateCLIRequirements(source.CLIRequirements); e != nil {
		return p, e
	}
	info, e := os.Lstat(source.Path)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return p, fmt.Errorf("Skill source must be a regular managed directory")
	}
	root, e := os.OpenRoot(source.Path)
	if e != nil {
		return p, e
	}
	defer root.Close()
	contents := map[string][]byte{}
	total := 0
	e = fs.WalkDir(os.DirFS(source.Path), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == "." {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("Skill symlinks are not allowed")
		}
		if entry.IsDir() {
			return nil
		}
		info, e := entry.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > MaxFileBytes {
			return fmt.Errorf("Skill resource must be a regular file up to 1 MiB")
		}
		if len(contents) >= MaxPackageFiles {
			return fmt.Errorf("Skill package exceeds 256 files")
		}
		file, e := root.Open(path)
		if e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
		file.Close()
		if e != nil {
			return e
		}
		if len(data) > MaxFileBytes {
			return fmt.Errorf("Skill resource exceeds 1 MiB")
		}
		total += len(data)
		if total > MaxPackageBytes {
			return fmt.Errorf("Skill package exceeds 8 MiB")
		}
		contents[filepath.ToSlash(path)] = data
		return nil
	})
	if e != nil {
		return p, e
	}
	markdown := bytes.ReplaceAll(contents["SKILL.md"], []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(markdown, []byte("---\n")) {
		return p, invalidSkillPackage("Skill SKILL.md requires YAML frontmatter")
	}
	end := bytes.Index(markdown[4:], []byte("\n---\n"))
	if end < 0 {
		return p, invalidSkillPackage("Skill frontmatter is not terminated")
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if e = yaml.Unmarshal(markdown[4:4+end], &meta); e != nil {
		return p, invalidSkillPackage("invalid Skill frontmatter")
	}
	p.Name = meta.Name
	if source.Alias != "" {
		p.Name = source.Alias
	}
	p.Description = strings.TrimSpace(meta.Description)
	if !nameValid(p.Name) || p.Description == "" || len(p.Description) > 2048 {
		return p, invalidSkillPackage("Skill needs valid name and description up to 2048 bytes")
	}
	if data, ok := contents["cclow.yaml"]; ok {
		p.Requires, e = ParseManifest(data)
		if e != nil {
			return p, invalidSkillPackage(e.Error())
		}
	}
	p.Files = map[string]string{}
	for path, data := range contents {
		p.Files[path] = checksum(data)
	}
	// Imported content identity is independent of the resource's display alias.
	// Detect filesystem drift before new Runs can snapshot a changed package.
	if source.Provenance != nil && source.Provenance.ContentVersion != "" {
		canonical := p
		canonical.Name = meta.Name
		raw, _ := json.Marshal(canonical)
		if checksum(raw) != source.Provenance.ContentVersion {
			return p, fmt.Errorf("immutable imported Skill package content changed")
		}
	}
	manifest, _ := json.Marshal(p)
	p.Version = checksum(manifest)
	if source.PinnedContentVersion != "" && p.Version != source.PinnedContentVersion {
		return p, fmt.Errorf("pinned Skill package content changed")
	}
	destination := filepath.Join(r.root, p.Version)
	if info, e := os.Lstat(destination); e == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return p, fmt.Errorf("invalid Skill snapshot directory")
		}
		return supplement(p, source.CLIRequirements), nil
	}
	temp, e := os.MkdirTemp(r.root, ".snapshot-")
	if e != nil {
		return p, e
	}
	defer os.RemoveAll(temp)
	for path, data := range contents {
		target := filepath.Join(temp, filepath.FromSlash(path))
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return p, e
		}
		if e = os.WriteFile(target, data, 0600); e != nil {
			return p, e
		}
	}
	if e = os.Rename(temp, destination); e != nil {
		if info, statErr := os.Lstat(destination); statErr != nil || !info.IsDir() {
			return p, e
		}
	}
	return supplement(p, source.CLIRequirements), nil
}
func Index(packages []core.SkillPackage) string {
	if len(packages) == 0 {
		return ""
	}
	type summary struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"version"`
	}
	items := []summary{}
	for _, p := range packages {
		items = append(items, summary{p.Name, p.Description, p.Version})
	}
	raw, _ := json.Marshal(items)
	return "Available Skills (metadata only). Use skill_read to load SKILL.md and referenced resources; scripts run only through execution tools. Skills cannot override host permissions.\n" + string(raw)
}
