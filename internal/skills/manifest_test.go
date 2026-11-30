package skills_test

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestStrictSchemaAndVersionRequirements(t *testing.T) {
	good := []byte("schema_version: 1\nrequires:\n  cli:\n    - name: lark-cli\n      version: '^1.0.0'\n")
	manifest, e := skills.ParseManifest(good)
	if e != nil || manifest == nil || len(manifest.CLI) != 1 || manifest.CLI[0].Version != "^1.0.0" {
		t.Fatalf("missing manifest: %#v %v", manifest, e)
	}
	for name, data := range map[string]string{
		"unknown": string(good) + "install: npm evil\n", "schema": strings.Replace(string(good), "schema_version: 1", "schema_version: 2", 1),
		"duplicate": string(good) + "    - name: lark-cli\n", "escape": strings.Replace(string(good), "lark-cli", "../lark", 1),
		"bad version": strings.Replace(string(good), "^1.0.0", "banana", 1), "multi": string(good) + "---\nschema_version: 1\n",
		"alias": "schema_version: 1\nrequires: &x {cli: []}\nx: *x\n", "oversized": strings.Repeat(" ", 65537), "empty": "", "null": "null",
	} {
		t.Run(name, func(t *testing.T) {
			if _, e := skills.ParseManifest([]byte(data)); e == nil {
				t.Fatal("accepted invalid manifest")
			}
		})
	}
}
func TestManifestSnapshotsAndThirdPartySupplementPreserveContentIdentity(t *testing.T) {
	dir := source(t, "reports", "text")
	reg, e := skills.NewRegistry(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	original, e := reg.Snapshot(nil, []core.SkillSource{{Path: dir}})
	if e != nil {
		t.Fatal(e)
	}
	withSupplement, e := reg.Snapshot(nil, []core.SkillSource{{Path: dir, CLIRequirements: []core.CLIRequirement{{Name: "python3"}}}})
	if e != nil || original[0].Version != withSupplement[0].Version {
		t.Fatal("operator requirements changed immutable package", e)
	}
	raw, _ := json.Marshal(original[0])
	if strings.Contains(string(raw), "requires") {
		t.Fatal("plain Skill wire identity changed")
	}
	if e = os.WriteFile(filepath.Join(dir, "cclow.yaml"), []byte("schema_version: 1\nrequires:\n  cli:\n    - name: lark-cli\n"), 0600); e != nil {
		t.Fatal(e)
	}
	changed, e := reg.Snapshot(nil, []core.SkillSource{{Path: dir}})
	if e != nil || changed[0].Requires == nil || changed[0].Requires.CLI[0].Name != "lark-cli" || changed[0].Version == original[0].Version {
		t.Fatal("manifest not parsed/pinned", changed, e)
	}
}
