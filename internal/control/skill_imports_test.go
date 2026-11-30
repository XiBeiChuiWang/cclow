package control_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

func skillImportManager(t *testing.T, roots ...string) (*control.Manager, *storemysql.Store, string) {
	t.Helper()
	ctx := t.Context()
	s, e := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("IMPORT_MASTER", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	t.Setenv("IMPORT_MODEL", "fixture")
	t.Setenv("IMPORT_ADMIN", "admin-fixture")
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if len(roots) > 0 {
		root = roots[0]
	}
	cfg := &config.Config{AdminKeyEnv: "IMPORT_ADMIN", MasterKeyEnv: "IMPORT_MASTER", Database: config.Database{DSNEnv: "DB"}, Environment: config.Environment{DataRoot: root}, Tenants: []config.Tenant{{ID: "a", Models: []core.ModelConfig{{ID: "model", Protocol: "openai_chat", Endpoint: "https://model.invalid", ModelID: "fixture", APIKeyEnv: "IMPORT_MODEL"}}, Agents: []config.Agent{{ID: "agent", ModelRef: &core.ModelRef{Scope: "project", ID: "model"}}}, Bindings: []config.Binding{{ID: "api", Kind: "api", AgentID: "agent"}}}, {ID: "b"}}}
	m, e := control.New(ctx, s, cfg)
	if e != nil {
		t.Fatal(e)
	}
	return m, s, root
}
func importMarkdown(body string) []byte {
	return []byte("---\nname: example\ndescription: imported fixture\n---\n" + body)
}
func runSkillImport(t *testing.T, m *control.Manager, s *storemysql.Store, j core.ManagementJob) core.ManagementJob {
	t.Helper()
	claimed, e := s.ClaimManagementJob(t.Context(), "fixture", time.Minute)
	if e != nil || claimed == nil || claimed.ID != j.ID {
		t.Fatal(claimed, e)
	}
	result, e := m.RunSkillImport(t.Context(), *claimed, func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.CompleteManagementJob(t.Context(), *claimed, result, nil); e != nil {
		t.Fatal(e)
	}
	out, e := s.GetManagementJob(t.Context(), j.TenantID, j.ID)
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func TestSkillImportApplyUpdateRestoreAndPinnedReads(t *testing.T) {
	m, s, root := skillImportManager(t)
	ctx := t.Context()
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	first, dup, e := m.CreateSkillUploadImport(ctx, p, "SKILL.md", importMarkdown("first body"), "upload-first")
	if e != nil || dup || first.ID == "" {
		t.Fatal(first, e)
	}
	again, dup, e := m.CreateSkillUploadImport(ctx, p, "SKILL.md", importMarkdown("first body"), "upload-first")
	if e != nil || !dup || again.ID != first.ID {
		t.Fatal(again, dup, e)
	}
	if _, _, e = m.CreateSkillUploadImport(ctx, p, "SKILL.md", importMarkdown("different"), "upload-first"); core.AsError(e).HTTPStatus != 409 {
		t.Fatal("idempotency payload not bound", e)
	}
	if _, _, e = m.ApplySkillImport(ctx, p, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "premature"); e == nil {
		t.Fatal("uncompleted import applied")
	}
	first = runSkillImport(t, m, s, first)
	raw, _ := json.Marshal(first)
	if bytes.Contains(raw, []byte(root)) {
		t.Fatal("server staging path leaked")
	}
	other := p
	other.TenantID = "b"
	if _, _, e = m.ApplySkillImport(ctx, other, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "cross-project"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("cross-project stage accepted", e)
	}
	if _, _, e = m.ApplySkillImport(ctx, p, first.ID, control.SkillApplyRequest{Path: "../escape", ID: "example"}, "bad-path"); e == nil {
		t.Fatal("unlisted stage accepted")
	}
	one, dup, e := m.ApplySkillImport(ctx, p, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "apply-first")
	if e != nil || dup || one.Version != 1 {
		t.Fatal(one, e)
	}
	if _, dup, e = m.ApplySkillImport(ctx, p, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "apply-first"); e != nil || !dup {
		t.Fatal("apply replay", dup, e)
	}
	cfg, e := m.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	pinned, e := cfg.Resolve("a", "api", "")
	if e != nil || len(pinned.Skills) != 1 {
		t.Fatal(pinned, e)
	}
	second, _, e := m.CreateSkillUploadImport(ctx, p, "SKILL.md", importMarkdown("second body"), "upload-second")
	if e != nil {
		t.Fatal(e)
	}
	second = runSkillImport(t, m, s, second)
	if _, _, e = m.ApplySkillImport(ctx, p, second.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "missing-cas"); e == nil {
		t.Fatal("overwrite without CAS")
	}
	unchanged, e := m.Get(ctx, p.TenantID, "skills", "example")
	if e != nil || unchanged.RevisionID != one.RevisionID {
		t.Fatal("failed update changed active Skill", e)
	}
	two, _, e := m.ApplySkillImport(ctx, p, second.ID, control.SkillApplyRequest{Path: ".", ID: "example", ExpectedVersion: one.Version}, "apply-second")
	if e != nil || two.Version != 2 {
		t.Fatal(two, e)
	}
	reg, e := skills.NewRegistry(root)
	if e != nil {
		t.Fatal(e)
	}
	read, e := reg.Execute(ctx, core.ToolInvocation{ToolCall: core.ToolCall{Name: "skill_read", Arguments: `{"skill":"example"}`}}, pinned)
	if e != nil || !strings.Contains(read.Stdout, "first body") {
		t.Fatal("pinned Run changed", read, e)
	}
	if _, _, e = m.RestoreSkill(ctx, p, "example", control.SkillRestoreRequest{RevisionID: one.RevisionID, ExpectedVersion: one.Version}, "stale-restore"); core.AsError(e).HTTPStatus != 412 {
		t.Fatal("restore bypassed CAS", e)
	}
	restored, _, e := m.RestoreSkill(ctx, p, "example", control.SkillRestoreRequest{RevisionID: one.RevisionID, ExpectedVersion: two.Version}, "restore")
	if e != nil || restored.Version != 3 || restored.RevisionID == one.RevisionID {
		t.Fatal(restored, e)
	}
	fresh, e := m.Snapshot(ctx)
	if e != nil {
		t.Fatal(e)
	}
	resolved, e := fresh.Resolve("a", "api", "")
	if e != nil || resolved.Skills[0].Version != pinned.Skills[0].Version {
		t.Fatal("restore content mismatch", e)
	}
	if _, _, e = m.RestoreSkill(ctx, other, "example", control.SkillRestoreRequest{RevisionID: one.RevisionID, ExpectedVersion: 3}, "cross-restore"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("cross-project revision accepted", e)
	}
}
func TestSkillImportCannotPublishTamperedOrForeignStaging(t *testing.T) {
	m, s, _ := skillImportManager(t)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	f, _ := zw.Create("pkg/SKILL.md")
	f.Write(importMarkdown("zip body"))
	zw.Close()
	j, _, e := m.CreateSkillUploadImport(t.Context(), p, "skills.zip", b.Bytes(), "zip")
	if e != nil {
		t.Fatal(e)
	}
	j = runSkillImport(t, m, s, j)
	// The job's preview controls candidate selection; no caller-selected server path is accepted.
	if _, _, e = m.ApplySkillImport(t.Context(), p, j.ID, control.SkillApplyRequest{Path: "/etc", ID: "example"}, "absolute"); e == nil {
		t.Fatal("server path accepted")
	}
	resource, _, e := m.ApplySkillImport(t.Context(), p, j.ID, control.SkillApplyRequest{Path: "pkg", ID: "example"}, "zip-apply")
	if e != nil {
		t.Fatal(e)
	}
	var src core.SkillSource
	json.Unmarshal(resource.Body, &src)
	if e = os.WriteFile(filepath.Join(src.Path, "SKILL.md"), importMarkdown("tampered"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = m.RestoreSkill(t.Context(), p, "example", control.SkillRestoreRequest{RevisionID: resource.RevisionID, ExpectedVersion: resource.Version}, "tampered-restore"); e == nil {
		t.Fatal("tampered historical package restored")
	}
}
func TestSkillImportRejectsRawPrivateTokenAndRuntimePrincipal(t *testing.T) {
	m, _, _ := skillImportManager(t)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	if _, _, e := m.CreateSkillGitHubImport(t.Context(), p, skills.GitHubImportRequest{Repository: "acme/skills", CredentialRef: "raw-private-token"}, "bad-token"); e == nil || strings.Contains(e.Error(), "raw-private-token") {
		t.Fatal("raw token accepted or disclosed", e)
	}
	p.SubjectType = "application"
	if _, _, e := m.CreateSkillUploadImport(context.Background(), p, "SKILL.md", importMarkdown("body"), "runtime"); core.AsError(e).HTTPStatus != 403 {
		t.Fatal("runtime principal import allowed", e)
	}
}

func TestSkillImportUpdatePreservesResourceAliasAndOverride(t *testing.T) {
	m, s, _ := skillImportManager(t)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	first, _, e := m.CreateSkillUploadImport(t.Context(), p, "SKILL.md", importMarkdown("first"), "first")
	if e != nil {
		t.Fatal(e)
	}
	first = runSkillImport(t, m, s, first)
	resource, _, e := m.ApplySkillImport(t.Context(), p, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "apply-first")
	if e != nil {
		t.Fatal(e)
	}
	var src core.SkillSource
	json.Unmarshal(resource.Body, &src)
	src.Alias = "renamed"
	src.Override = true
	src.CLIRequirements = []core.CLIRequirement{{Name: "tool", Version: "^1.0.0"}}
	raw, _ := json.Marshal(src)
	resource, _, e = m.Mutate(t.Context(), p, "skills", "example", raw, resource.Version, false, "rename", nil)
	if e != nil {
		t.Fatal(e)
	}
	second, _, e := m.CreateSkillUploadImport(t.Context(), p, "SKILL.md", importMarkdown("second"), "second")
	if e != nil {
		t.Fatal(e)
	}
	second = runSkillImport(t, m, s, second)
	resource, _, e = m.ApplySkillImport(t.Context(), p, second.ID, control.SkillApplyRequest{Path: ".", ID: "example", ExpectedVersion: resource.Version}, "update")
	if e != nil {
		t.Fatal(e)
	}
	src = core.SkillSource{}
	json.Unmarshal(resource.Body, &src)
	if src.Alias != "renamed" || !src.Override || len(src.CLIRequirements) != 1 {
		t.Fatal("update changed resource selection metadata", string(resource.Body))
	}
}

func TestSkillImportRejectsTamperedPreviewAndForeignUpload(t *testing.T) {
	m, s, root := skillImportManager(t)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	job, _, e := m.CreateSkillUploadImport(t.Context(), p, "SKILL.md", importMarkdown("original"), "upload")
	if e != nil {
		t.Fatal(e)
	}
	job = runSkillImport(t, m, s, job)
	paths, e := filepath.Glob(filepath.Join(root, "skill-imports", "*", "prepared", job.ID, "*", "SKILL.md"))
	if e != nil || len(paths) != 1 {
		t.Fatal(paths, e)
	}
	if e = os.WriteFile(paths[0], importMarkdown("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = m.ApplySkillImport(t.Context(), p, job.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "tampered"); e == nil {
		t.Fatal("tampered preview package applied")
	}
	if _, e = m.Get(t.Context(), "a", "skills", "example"); core.AsError(e).HTTPStatus != 404 {
		t.Fatal("failed import published resource", e)
	}
	foreign := p
	foreign.TenantID = "b"
	_, _, e = m.CreateManagementJob(t.Context(), foreign, "skill_import", "upload", job.Request, "foreign-upload")
	if e != nil {
		t.Fatal(e)
	}
	claimed, e := s.ClaimManagementJob(t.Context(), "fixture", time.Minute)
	if e != nil || claimed == nil {
		t.Fatal(claimed, e)
	}
	if _, e = m.RunSkillImport(t.Context(), *claimed, func(string) {}); e == nil {
		t.Fatal("foreign project upload consumed")
	}
}

func TestSkillImportTrustedDataRootSymlinkSupportsApplyUpdateRestore(t *testing.T) {
	base := t.TempDir()
	actual := filepath.Join(base, "actual")
	if e := os.Mkdir(actual, 0700); e != nil {
		t.Fatal(e)
	}
	alias := filepath.Join(base, "data-link")
	if e := os.Symlink(actual, alias); e != nil {
		t.Fatal(e)
	}
	m, s, _ := skillImportManager(t, alias)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	first, _, e := m.CreateSkillUploadImport(t.Context(), p, "SKILL.md", importMarkdown("first"), "first")
	if e != nil {
		t.Fatal(e)
	}
	first = runSkillImport(t, m, s, first)
	one, _, e := m.ApplySkillImport(t.Context(), p, first.ID, control.SkillApplyRequest{Path: ".", ID: "example"}, "apply-first")
	if e != nil {
		t.Fatal("trusted configured data-root symlink rejected", e)
	}
	var source core.SkillSource
	json.Unmarshal(one.Body, &source)
	childLink := filepath.Join(filepath.Dir(filepath.Dir(source.Path)), "linked-package")
	if e = os.Symlink(source.Path, childLink); e != nil {
		t.Fatal(e)
	}
	if _, e = m.ManagedPath("a", "linked-package"); core.AsError(e).HTTPStatus != 400 {
		t.Fatal("managed child symlink accepted", e)
	}
	second, _, e := m.CreateSkillUploadImport(t.Context(), p, "SKILL.md", importMarkdown("second"), "second")
	if e != nil {
		t.Fatal(e)
	}
	second = runSkillImport(t, m, s, second)
	two, _, e := m.ApplySkillImport(t.Context(), p, second.ID, control.SkillApplyRequest{Path: ".", ID: "example", ExpectedVersion: one.Version}, "apply-second")
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = m.RestoreSkill(t.Context(), p, "example", control.SkillRestoreRequest{RevisionID: one.RevisionID, ExpectedVersion: two.Version}, "restore"); e != nil {
		t.Fatal("canonical restoration mismatch", e)
	}
}

func TestSkillImportCombinedCandidatePreviewCompletesManagementJob(t *testing.T) {
	m, s, _ := skillImportManager(t)
	p := core.Principal{TenantID: "a", SubjectType: "admin", SubjectID: "operator"}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for i := 0; i < 128; i++ {
		dir := fmt.Sprintf("skills/%03d", i)
		f, e := writer.Create(dir + "/SKILL.md")
		if e != nil {
			t.Fatal(e)
		}
		f.Write(importMarkdown("small package"))
		for j := 0; j < 31; j++ {
			f, e = writer.Create(fmt.Sprintf("%s/references/file-%02d.md", dir, j))
			if e != nil {
				t.Fatal(e)
			}
			f.Write([]byte("tiny reference"))
		}
	}
	if e := writer.Close(); e != nil {
		t.Fatal(e)
	}
	job, _, e := m.CreateSkillUploadImport(t.Context(), p, "skills.zip", archive.Bytes(), "many-candidates")
	if e != nil {
		t.Fatal(e)
	}
	job = runSkillImport(t, m, s, job)
	encoded, e := json.Marshal(job.Result)
	if e != nil {
		t.Fatal(e)
	}
	if len(encoded) <= 256<<10 {
		t.Fatal("fixture did not exceed old result cap", len(encoded))
	}
	var preview struct {
		Candidates []skills.ImportCandidate `json:"candidates"`
	}
	if e = json.Unmarshal(encoded, &preview); e != nil || len(preview.Candidates) != 128 || job.Status != "succeeded" {
		t.Fatal("combined valid candidates were stranded/truncated", len(preview.Candidates), job.Status, e)
	}
}
