package control

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

type publicSkill struct {
	ID              string                `json:"id"`
	SourceProject   string                `json:"source_project,omitempty"`
	SourceSkill     string                `json:"source_skill,omitempty"`
	SourceRevision  string                `json:"source_revision_id,omitempty"`
	Name            string                `json:"name,omitempty"`
	Description     string                `json:"description,omitempty"`
	ContentVersion  string                `json:"content_version,omitempty"`
	CLIRequirements []core.CLIRequirement `json:"cli_requirements,omitempty"`
	Provenance      *core.SkillProvenance `json:"provenance,omitempty"`
}

func (m *Manager) preparePublicSkill(ctx context.Context, raw []byte) ([]byte, error) {
	var publication publicSkill
	if err := Decode(raw, &publication); err != nil {
		return nil, err
	}
	if !config.ValidID(publication.SourceProject) || !config.ValidID(publication.SourceSkill) {
		return nil, core.Invalid("INVALID_SKILL_SOURCE", "source_project and source_skill are required")
	}
	resource, err := m.Get(ctx, publication.SourceProject, "skills", publication.SourceSkill)
	if err != nil {
		return nil, err
	}
	if publication.SourceRevision != "" && publication.SourceRevision != resource.RevisionID {
		return nil, core.Precondition(false)
	}
	var source core.SkillSource
	if err = json.Unmarshal(resource.Body, &source); err != nil {
		return nil, err
	}
	if source.PlatformRef != nil {
		return nil, core.Invalid("INVALID_SKILL_SOURCE", "publish from a project-owned Skill")
	}
	source.Alias = publication.ID
	pack, err := m.snapshotSkill(source)
	if err != nil {
		return nil, err
	}
	publication.Name, publication.Description = pack.Name, pack.Description
	publication.ContentVersion = pack.Version
	publication.CLIRequirements = source.CLIRequirements
	publication.Provenance = nil
	// The public revision owns a content-addressed snapshot. Subsequent changes
	// to the project source do not change this revision.
	publication.SourceRevision = ""
	return j(publication), nil
}

// checkPublicSkillSelection runs under the configuration write lock. A
// previously selected revision stays usable after retirement.
func (m *Manager) checkPublicSkillSelection(ctx context.Context, tenant, skillID string, ref core.PlatformSkillRef) error {
	current, err := m.Store.GetPlatformResource(ctx, "skills", ref.ID)
	if err != nil {
		return err
	}
	if !current.Retired {
		return nil
	}
	previous, err := m.Store.GetResource(ctx, tenant, "skills", skillID)
	if err == nil && !previous.Retired {
		var source core.SkillSource
		if json.Unmarshal(previous.Body, &source) == nil && source.PlatformRef != nil && *source.PlatformRef == ref {
			return nil
		}
	} else if err != nil && core.AsError(err).HTTPStatus != 404 {
		return err
	}
	return core.Conflict("PUBLIC_SKILL_RETIRED", "this public Skill can no longer be selected")
}

func (m *Manager) resolveSkillSource(ctx context.Context, source core.SkillSource) (core.SkillSource, error) {
	ref := source.PlatformRef
	if ref == nil {
		return source, nil
	}
	if !config.ValidID(ref.ID) || !config.ValidID(ref.RevisionID) || source.Path != "" ||
		source.Alias != "" || source.Override || source.Provenance != nil ||
		len(source.CLIRequirements) > 0 || source.PinnedContentVersion != "" {
		return source, core.Invalid("INVALID_PUBLIC_SKILL", "a public Skill reference must specify only its id and revision_id")
	}
	revision, _, err := m.Store.GetPrivatePlatformRevision(ctx, "skills", ref.ID, ref.RevisionID)
	if err != nil || revision.Retired {
		return source, core.Invalid("INVALID_PUBLIC_SKILL", "the selected public Skill revision is unavailable")
	}
	var published publicSkill
	if json.Unmarshal(revision.Body, &published) != nil || len(published.ContentVersion) != 64 ||
		strings.Trim(published.ContentVersion, "0123456789abcdef") != "" {
		return source, core.Invalid("INVALID_PUBLIC_SKILL", "the selected public Skill revision is invalid")
	}
	root, err := m.DataRoot()
	if err != nil {
		return source, err
	}
	return core.SkillSource{
		Path:  filepath.Join(root, "skills", published.ContentVersion),
		Alias: published.Name, PinnedContentVersion: published.ContentVersion,
		CLIRequirements: published.CLIRequirements,
	}, nil
}

func (m *Manager) snapshotSkill(source core.SkillSource) (core.SkillPackage, error) {
	root, err := m.DataRoot()
	if err != nil {
		return core.SkillPackage{}, err
	}
	registry, err := skills.NewRegistry(root)
	if err != nil {
		return core.SkillPackage{}, err
	}
	packages, err := registry.Snapshot(nil, []core.SkillSource{source})
	if err != nil {
		return core.SkillPackage{}, core.Invalid("INVALID_SKILL", "Skill package could not be prepared")
	}
	return packages[0], nil
}

func (m *Manager) SkillPackage(ctx context.Context, r core.ControlResource) (core.SkillPackage, error) {
	var source core.SkillSource
	if err := json.Unmarshal(r.Body, &source); err != nil {
		return core.SkillPackage{}, err
	}
	source, err := m.resolveSkillSource(ctx, source)
	if err != nil {
		return core.SkillPackage{}, err
	}
	return m.snapshotSkill(source)
}
