package skills_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

func source(t *testing.T, name, body string) string {
	t.Helper()
	p := t.TempDir()
	os.Mkdir(filepath.Join(p, "references"), 0700)
	if e := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: |\n  useful method\n---\n"+body), 0600); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(p, "references", "guide.md"), []byte("original reference"), 0600)
	return p
}
func TestSkillSnapshotLazyReadsAndTenantBoundaries(t *testing.T) {
	r, e := skills.NewRegistry(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	dir := source(t, "reports", "body should be lazy")
	packages, e := r.Snapshot(nil, []core.SkillSource{{Path: dir}})
	if e != nil || len(packages) != 1 {
		t.Fatal(packages, e)
	}
	if strings.Contains(skills.Index(packages), "body should be lazy") {
		t.Fatal("eagerly exposed whole body")
	}
	cfg := core.AgentConfig{Skills: packages}
	os.WriteFile(filepath.Join(dir, "references", "guide.md"), []byte("changed after snapshot"), 0600)
	call := core.ToolInvocation{ToolCall: core.ToolCall{Name: "skill_read", Arguments: `{"skill":"reports","path":"references/guide.md"}`}}
	result, e := r.Execute(context.Background(), call, cfg)
	if e != nil || result.Stdout != "original reference" {
		t.Fatal("version not pinned", result, e)
	}
	call.StartAuthorized = true
	if _, e = r.Execute(context.Background(), call, cfg); e != nil {
		t.Fatal("read-only recovery failed", e)
	}
	for _, args := range []string{`{"skill":"reports","path":"../outside"}`, `{"skill":"reports","path":"/etc/passwd"}`, `{"skill":"other"}`} {
		call.ToolCall.Arguments = args
		if _, e = r.Execute(context.Background(), call, cfg); e == nil {
			t.Fatal("unauthorized resource accepted", args)
		}
	}
	call.ToolCall.Arguments = `{"skill":"reports"}`
	if _, e = r.Execute(context.Background(), call, core.AgentConfig{}); e == nil {
		t.Fatal("another tenant accessed package")
	}
}
func TestSkillDuplicateNamesRequireExplicitOverride(t *testing.T) {
	r, e := skills.NewRegistry(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	a, b := source(t, "reports", "platform"), source(t, "reports", "tenant")
	if _, e = r.Snapshot([]core.SkillSource{{Path: a}}, []core.SkillSource{{Path: b}}); e == nil {
		t.Fatal("implicit override")
	}
	p, e := r.Snapshot([]core.SkillSource{{Path: a}}, []core.SkillSource{{Path: b, Override: true}})
	if e != nil || len(p) != 1 {
		t.Fatal(p, e)
	}
	p, e = r.Snapshot([]core.SkillSource{{Path: a}}, []core.SkillSource{{Path: b, Alias: "tenant-reports"}})
	if e != nil || len(p) != 2 {
		t.Fatal(p, e)
	}
	os.Symlink("/etc/passwd", filepath.Join(b, "escape"))
	if _, e = r.Snapshot(nil, []core.SkillSource{{Path: b}}); e == nil {
		t.Fatal("symlink copied into snapshot")
	}
}

func TestUTF8ResourcePaginationAlwaysAdvances(t *testing.T) {
	dir := source(t, "reports", "body")
	os.WriteFile(filepath.Join(dir, "references", "guide.md"), []byte("中文"), 0600)
	r, e := skills.NewRegistry(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	packages, e := r.Snapshot(nil, []core.SkillSource{{Path: dir}})
	if e != nil {
		t.Fatal(e)
	}
	result, e := r.Execute(context.Background(), core.ToolInvocation{ToolCall: core.ToolCall{Name: "skill_read", Arguments: `{"skill":"reports","path":"references/guide.md","limit":1}`}}, core.AgentConfig{Skills: packages})
	if e != nil || result.Stdout != "中" {
		t.Fatal("UTF-8 pagination failed to advance", result, e)
	}
}
