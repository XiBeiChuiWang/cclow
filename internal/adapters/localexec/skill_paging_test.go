package localexec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestInstalledSkillCanIncludeFullPrimaryDirectory(t *testing.T) {
	cliRoot := t.TempDir()
	dir := filepath.Join(cliRoot, "skills", "fixture-cli")
	if err := os.MkdirAll(filepath.Join(dir, "references"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# fixture-cli\n"+strings.Repeat("reference\n", maxToolText/5)), 0600); err != nil {
		t.Fatal(err)
	}
	for i := range maxSkillFiles {
		name := filepath.Join(dir, "references", time.Unix(int64(i), 0).UTC().Format("150405")+".md")
		if err := os.WriteFile(name, []byte("reference"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if skill, err := New(t.TempDir(), cliRoot).InstalledCLISkill(t.Context(), "fixture-cli"); err != nil || !skill.CLIOnly || skill.Bundle == "" {
		t.Fatalf("complete installed skill not available: %+v %v", skill, err)
	}
}

func TestInstalledSkillSupportsPagingThroughUTF8(t *testing.T) {
	limit := domain.ToolResultContextBytes
	prefix := strings.Repeat("a", limit-len(skillContinuation(int64(limit)))-1)
	tail := "你好" + strings.Repeat("b", 64)
	content := prefix + tail
	first := skillPage(strings.NewReader(content), int64(len(content)), 0)
	second := skillPage(strings.NewReader(content), int64(len(content)), int64(len(prefix)))
	if first.State != "succeeded" || len(first.Text) > limit || first.Text != prefix+skillContinuation(int64(len(prefix))) ||
		second.State != "succeeded" || second.Text != tail {
		t.Fatal("paging skipped or split characters at the page boundary")
	}
}
