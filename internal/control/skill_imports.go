package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

type SkillApplyRequest struct {
	Path            string `json:"path"`
	ID              string `json:"id"`
	ExpectedVersion int64  `json:"expected_version,omitempty"`
}
type SkillRestoreRequest struct {
	RevisionID      string `json:"revision_id"`
	ExpectedVersion int64  `json:"expected_version"`
}
type skillImportRequest struct {
	UploadID string                      `json:"upload_id,omitempty"`
	Filename string                      `json:"filename,omitempty"`
	GitHub   *skills.GitHubImportRequest `json:"github,omitempty"`
}
type skillImportPreview struct {
	Candidates []skills.ImportCandidate `json:"candidates"`
	Skipped    []skills.ImportIssue     `json:"skipped,omitempty"`
	Source     core.SkillProvenance     `json:"source"`
}

func skillHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func skillManagerPrincipal(p core.Principal) error {
	if !p.IsAdmin() || p.TenantID == "" {
		return core.Forbidden()
	}
	return nil
}
func (m *Manager) skillDataRoot() (string, error) {
	root, e := m.DataRoot()
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(root)
}
func (m *Manager) skillImportRoot(tenant string) (string, error) {
	root, e := m.skillDataRoot()
	if e != nil {
		return "", e
	}
	if tenant == "" {
		return filepath.Join(root, "skill-imports", "platform"), nil
	}
	return filepath.Join(root, "skill-imports", skillHash([]byte(tenant))), nil
}
func (m *Manager) skillPublishedRoot(tenant string) (string, error) {
	root, e := m.skillDataRoot()
	if e != nil {
		return "", e
	}
	return filepath.Join(root, "tenant-resources", skillHash([]byte(tenant))), nil
}
func (m *Manager) CreateSkillUploadImport(ctx context.Context, p core.Principal, filename string, content []byte, key string) (core.ManagementJob, bool, error) {
	if !p.IsAdmin() {
		return core.ManagementJob{}, false, core.Forbidden()
	}
	if filename != "SKILL.md" && (!strings.EqualFold(filepath.Ext(filename), ".zip") || filepath.Base(filename) != filename || strings.ContainsAny(filename, "\\\x00\r\n")) {
		return core.ManagementJob{}, false, core.Invalid("INVALID_SKILL_IMPORT", "upload must be ZIP or SKILL.md")
	}
	limit := skills.MaxUploadBytes
	if filename == "SKILL.md" {
		limit = skills.MaxFileBytes
	}
	if len(content) > limit {
		return core.ManagementJob{}, false, core.Invalid("SKILL_UPLOAD_TOO_LARGE", "Skill upload exceeds its size limit")
	}
	root, e := m.skillImportRoot(p.TenantID)
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	root = filepath.Join(root, "uploads")
	if e = os.MkdirAll(root, 0700); e != nil {
		return core.ManagementJob{}, false, e
	}
	id := skillHash(append(append([]byte(filename), 0), content...))
	destination := filepath.Join(root, id)
	temp, e := os.CreateTemp(root, ".upload-")
	if e != nil {
		return core.ManagementJob{}, false, e
	}
	defer os.Remove(temp.Name())
	if _, e = temp.Write(content); e != nil {
		temp.Close()
		return core.ManagementJob{}, false, e
	}
	if e = temp.Close(); e != nil {
		return core.ManagementJob{}, false, e
	}
	if e = os.Link(temp.Name(), destination); e != nil && !os.IsExist(e) {
		return core.ManagementJob{}, false, e
	}
	return m.CreateManagementJob(ctx, p, "skill_import", "upload", j(skillImportRequest{UploadID: id, Filename: filename}), key)
}
func (m *Manager) CreateSkillGitHubImport(ctx context.Context, p core.Principal, in skills.GitHubImportRequest, key string) (core.ManagementJob, bool, error) {
	if !p.IsAdmin() {
		return core.ManagementJob{}, false, core.Forbidden()
	}
	if e := skills.ValidateGitHubImport(in); e != nil {
		return core.ManagementJob{}, false, e
	}
	if e := skillImportCredential(p.TenantID, in.CredentialRef); e != nil {
		return core.ManagementJob{}, false, e
	}
	return m.CreateManagementJob(ctx, p, "skill_import", "github", j(skillImportRequest{GitHub: &in}), key)
}

func skillImportCredential(tenant, credential string) error {
	if credential == "" {
		return nil
	}
	if tenant == "" {
		return core.Invalid("INVALID_SECRET_REFERENCE", "public Skill imports require a public GitHub repository")
	}
	ref, ok := core.ParseSecretReference(credential)
	if !ok || ref.Scope != core.ScopeProject || ref.Version != "" || !config.ValidID(ref.ID) {
		return core.Invalid("INVALID_SECRET_REFERENCE", "project vault credential reference required")
	}
	return nil
}

// writeSkillPackage publishes a directory once. Existing directories are never
// overwritten and are verified by their content version before use.
func writeSkillPackage(destination string, contents map[string][]byte) error {
	if _, e := os.Lstat(destination); e == nil {
		return nil
	} else if !os.IsNotExist(e) {
		return e
	}
	if e := os.MkdirAll(filepath.Dir(destination), 0700); e != nil {
		return e
	}
	temp, e := os.MkdirTemp(filepath.Dir(destination), ".package-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(temp)
	for name, data := range contents {
		target := filepath.Join(temp, filepath.FromSlash(name))
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		if e = os.WriteFile(target, data, 0600); e != nil {
			return e
		}
	}
	if e = os.Rename(temp, destination); e != nil {
		if _, statErr := os.Lstat(destination); statErr != nil {
			return e
		}
	}
	return nil
}
func (m *Manager) verifyImportedSkill(path, version string) (core.SkillPackage, error) {
	root, e := m.DataRoot()
	if e != nil {
		return core.SkillPackage{}, e
	}
	reg, e := skills.NewRegistry(root)
	if e != nil {
		return core.SkillPackage{}, e
	}
	packages, e := reg.Snapshot(nil, []core.SkillSource{{Path: path}})
	if e != nil || len(packages) != 1 || packages[0].Version != version {
		return core.SkillPackage{}, core.Invalid("SKILL_PACKAGE_CHANGED", "immutable Skill package content does not match its preview")
	}
	return packages[0], nil
}
func (m *Manager) RunSkillImport(ctx context.Context, job core.ManagementJob, log func(string)) (map[string]any, error) {
	if job.Kind != "skill_import" || !config.ValidID(job.ID) {
		return nil, core.Invalid("INVALID_SKILL_IMPORT", "invalid Skill management job")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	var in skillImportRequest
	if e := Decode(job.Request, &in); e != nil {
		return nil, e
	}
	root, e := m.skillImportRoot(job.TenantID)
	if e != nil {
		return nil, e
	}
	var candidates []skills.ImportCandidate
	var skipped []skills.ImportIssue
	source := core.SkillProvenance{Kind: "upload"}
	if in.GitHub != nil {
		if in.UploadID != "" {
			return nil, core.Invalid("INVALID_SKILL_IMPORT", "ambiguous import source")
		}
		token := ""
		if in.GitHub.CredentialRef != "" {
			if e := skillImportCredential(job.TenantID, in.GitHub.CredentialRef); e != nil {
				return nil, e
			}
			if m.Secrets == nil {
				return nil, core.Invalid("SECRET_UNAVAILABLE", "project credential unavailable")
			}
			secret, e := m.Secrets.ResolveSecret(core.WithCallScope(ctx, core.CallScope{OperationID: job.ID}), job.TenantID, "cli", in.GitHub.CredentialRef)
			if e != nil {
				return nil, e
			}
			token = secret.Value
		}
		log("Resolving GitHub reference and downloading immutable archive")
		importer := skills.GitHubImporter{OnInvalid: func(issue skills.ImportIssue) {
			skipped = append(skipped, issue)
			log(fmt.Sprintf("Skipped %q (%q)", issue.Path, issue.Message))
		}}
		candidates, source, e = importer.Import(ctx, *in.GitHub, token)
	} else {
		if len(in.UploadID) != 64 || strings.Trim(in.UploadID, "0123456789abcdef") != "" {
			return nil, core.Invalid("INVALID_SKILL_IMPORT", "management upload required")
		}
		file, openErr := os.Open(filepath.Join(root, "uploads", in.UploadID))
		if openErr != nil {
			return nil, core.Invalid("INVALID_SKILL_IMPORT", "management upload unavailable")
		}
		data, readErr := io.ReadAll(io.LimitReader(file, skills.MaxUploadBytes+1))
		file.Close()
		if readErr != nil {
			return nil, readErr
		}
		if skillHash(append(append([]byte(in.Filename), 0), data...)) != in.UploadID {
			return nil, core.Invalid("INVALID_SKILL_IMPORT", "management upload content changed")
		}
		candidates, e = skills.ParseImport(in.Filename, data, false, "")
	}
	if e != nil {
		return nil, e
	}
	source.ImportJobID = job.ID
	for i := range candidates {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		candidate := &candidates[i]
		destination := filepath.Join(root, "prepared", job.ID, skillHash([]byte(candidate.Path)))
		if e = writeSkillPackage(destination, candidate.Contents); e != nil {
			return nil, e
		}
		if _, e = m.verifyImportedSkill(destination, candidate.ContentVersion); e != nil {
			return nil, e
		}
		candidate.Contents = nil
	}
	log("Skill candidates validated; select a candidate to publish")
	result := map[string]any{"candidates": candidates, "source": source}
	if len(skipped) > 0 {
		result["skipped"] = skipped
	}
	return result, nil
}
func (m *Manager) skillCommandReplay(ctx context.Context, p core.Principal, id, key string, requestHash []byte) (core.ControlResource, bool, error) {
	if p.TenantID == "" {
		return m.Store.LookupPlatformRequest(ctx, p, "skills", id, key, requestHash)
	}
	raw, found, e := m.Store.LookupRequest(ctx, p, "control:skills:"+id, key, requestHash)
	if e != nil || !found {
		return core.ControlResource{}, found, e
	}
	var resource core.ControlResource
	e = json.Unmarshal(raw, &resource)
	return resource, true, e
}
func (m *Manager) ApplySkillImport(ctx context.Context, p core.Principal, jobID string, in SkillApplyRequest, key string) (core.ControlResource, bool, error) {
	if !p.IsAdmin() {
		return core.ControlResource{}, false, core.Forbidden()
	}
	if !config.ValidID(in.ID) || in.ExpectedVersion < 0 {
		return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_IMPORT", "valid Skill id and expected version required")
	}
	commandHash := sha256.Sum256(j(struct {
		JobID   string            `json:"job_id"`
		Request SkillApplyRequest `json:"request"`
	}{jobID, in}))
	if cached, found, e := m.skillCommandReplay(ctx, p, in.ID, key, commandHash[:]); e != nil || found {
		return cached, found, e
	}
	job, e := m.Store.GetManagementJob(ctx, p.TenantID, jobID)
	if e != nil {
		return core.ControlResource{}, false, e
	}
	if job.Kind != "skill_import" || job.Status != "succeeded" {
		return core.ControlResource{}, false, core.Conflict("SKILL_IMPORT_NOT_READY", "Skill import must have succeeded")
	}
	var preview skillImportPreview
	if json.Unmarshal(j(job.Result), &preview) != nil {
		return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_IMPORT", "Skill preview unavailable")
	}
	var selected *skills.ImportCandidate
	for i := range preview.Candidates {
		if preview.Candidates[i].Path == in.Path {
			selected = &preview.Candidates[i]
			break
		}
	}
	if selected == nil {
		return core.ControlResource{}, false, core.NotFound()
	}
	root, e := m.skillImportRoot(p.TenantID)
	if e != nil {
		return core.ControlResource{}, false, e
	}
	staged := filepath.Join(root, "prepared", job.ID, skillHash([]byte(selected.Path)))
	packageMeta, e := m.verifyImportedSkill(staged, selected.ContentVersion)
	if e != nil {
		return core.ControlResource{}, false, e
	}
	provenance := preview.Source
	provenance.ContentVersion = packageMeta.Version
	provenance.Path = path.Join(preview.Source.Path, selected.Path)
	provenance.ImportJobID = job.ID
	if p.TenantID == "" {
		requirements := importedCLIRequirements(provenance, packageMeta, nil)
		publication, e := m.snapshotSkill(core.SkillSource{
			Path: staged, Alias: in.ID, Provenance: &provenance, CLIRequirements: requirements,
		})
		if e != nil {
			return core.ControlResource{}, false, e
		}
		published := publicSkill{
			ID: in.ID, Name: publication.Name, Description: publication.Description,
			ContentVersion: publication.Version, CLIRequirements: requirements, Provenance: &provenance,
		}
		return m.mutatePlatformResource(ctx, p, core.ResourceMutation{
			Kind: "skills", ID: in.ID, Body: j(published),
			ExpectedVersion: in.ExpectedVersion, Key: key, RequestHash: commandHash[:],
		})
	}
	published, e := m.skillPublishedRoot(p.TenantID)
	if e != nil {
		return core.ControlResource{}, false, e
	}
	relative := "imported-skills/" + packageMeta.Version
	published = filepath.Join(published, filepath.FromSlash(relative))
	contents := map[string][]byte{}
	for name := range packageMeta.Files {
		b, e := os.ReadFile(filepath.Join(staged, filepath.FromSlash(name)))
		if e != nil {
			return core.ControlResource{}, false, e
		}
		contents[name] = b
	}
	if e = writeSkillPackage(published, contents); e != nil {
		return core.ControlResource{}, false, e
	}
	if _, e = m.verifyImportedSkill(published, packageMeta.Version); e != nil {
		return core.ControlResource{}, false, e
	}
	source := core.SkillSource{Path: relative, Provenance: &provenance}
	if in.ExpectedVersion > 0 {
		previous, e := m.Get(ctx, p.TenantID, "skills", in.ID)
		if e != nil {
			return core.ControlResource{}, false, e
		}
		var old core.SkillSource
		if json.Unmarshal(previous.Body, &old) != nil {
			return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_IMPORT", "previous Skill metadata unavailable")
		}
		source.Alias = old.Alias
		source.Override = old.Override
		source.CLIRequirements = old.CLIRequirements
	}
	source.CLIRequirements = importedCLIRequirements(provenance, packageMeta, source.CLIRequirements)
	return m.Mutate(ctx, p, "skills", in.ID, j(source), in.ExpectedVersion, false, key, commandHash[:])
}

func importedCLIRequirements(provenance core.SkillProvenance, pack core.SkillPackage, requirements []core.CLIRequirement) []core.CLIRequirement {
	if strings.TrimSuffix(strings.TrimSuffix(provenance.Repository, "/"), ".git") != "https://github.com/larksuite/cli" ||
		!strings.HasPrefix(pack.Name, "lark-") {
		return requirements
	}
	if pack.Requires != nil {
		for _, dependency := range pack.Requires.CLI {
			if dependency.Name == "lark-cli" {
				return requirements
			}
		}
	}
	for _, dependency := range requirements {
		if dependency.Name == "lark-cli" {
			return requirements
		}
	}
	return append(requirements, core.CLIRequirement{Name: "lark-cli"})
}

func (m *Manager) RestoreSkill(ctx context.Context, p core.Principal, id string, in SkillRestoreRequest, key string) (core.ControlResource, bool, error) {
	if e := skillManagerPrincipal(p); e != nil {
		return core.ControlResource{}, false, e
	}
	if !config.ValidID(id) || in.ExpectedVersion <= 0 || in.RevisionID == "" {
		return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_RESTORATION", "revision_id and current expected_version required")
	}
	commandHash := sha256.Sum256(j(struct {
		Restoration SkillRestoreRequest `json:"restoration"`
	}{in}))
	if cached, found, e := m.skillCommandReplay(ctx, p, id, key, commandHash[:]); e != nil || found {
		return cached, found, e
	}
	revisions, e := m.Store.ListResourceRevisions(ctx, p.TenantID, "skills", id)
	if e != nil {
		return core.ControlResource{}, false, e
	}
	for _, revision := range revisions {
		if revision.RevisionID != in.RevisionID {
			continue
		}
		var source core.SkillSource
		if json.Unmarshal(revision.Body, &source) != nil || revision.Retired {
			return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_RESTORATION", "revision is unavailable")
		}
		if source.PlatformRef != nil {
			return m.Mutate(ctx, p, "skills", id, j(source), in.ExpectedVersion, false, key, commandHash[:])
		}
		if source.Provenance == nil || source.Provenance.ContentVersion == "" {
			return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_RESTORATION", "revision must reference an immutable imported package")
		}
		version := source.Provenance.ContentVersion
		if len(version) != 64 || strings.Trim(version, "0123456789abcdef") != "" {
			return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_RESTORATION", "invalid immutable content version")
		}
		root, e := m.skillPublishedRoot(p.TenantID)
		if e != nil {
			return core.ControlResource{}, false, e
		}
		relative := "imported-skills/" + version
		expectedPath := filepath.Join(root, filepath.FromSlash(relative))
		if source.Path != expectedPath {
			return core.ControlResource{}, false, core.Invalid("INVALID_SKILL_RESTORATION", "revision is outside project immutable storage")
		}
		if _, e = m.verifyImportedSkill(expectedPath, version); e != nil {
			return core.ControlResource{}, false, e
		}
		source.Path = relative
		return m.Mutate(ctx, p, "skills", id, j(source), in.ExpectedVersion, false, key, commandHash[:])
	}
	return core.ControlResource{}, false, core.NotFound()
}
