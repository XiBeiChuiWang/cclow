package control

import (
	"strings"
	"unicode/utf8"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
)

type publicSkillGroup struct {
	ID     string                  `json:"id"`
	Name   string                  `json:"name"`
	Skills []core.PlatformSkillRef `json:"skills"`
}

func validatePublicSkillGroup(raw []byte, resources []core.ControlResource, lookupRevision storemysql.PlatformRevisionLookup) error {
	var group publicSkillGroup
	if err := Decode(raw, &group); err != nil {
		return err
	}
	if strings.TrimSpace(group.Name) == "" || utf8.RuneCountInString(group.Name) > 128 {
		return core.Invalid("INVALID_SKILL_GROUP", "group name must contain 1 to 128 characters")
	}
	if len(group.Skills) < 1 || len(group.Skills) > 128 {
		return core.Invalid("INVALID_SKILL_GROUP", "group must list 1 to 128 public Skills")
	}
	current := make(map[string]core.ControlResource)
	for _, resource := range resources {
		if resource.Kind == "skills" {
			current[resource.ID] = resource
		}
	}
	seen := make(map[string]bool, len(group.Skills))
	for _, ref := range group.Skills {
		if !config.ValidID(ref.ID) || !config.ValidID(ref.RevisionID) {
			return core.Invalid("INVALID_PUBLIC_SKILL", "each member must specify a public Skill id and revision_id")
		}
		if seen[ref.ID] {
			return core.Invalid("INVALID_SKILL_GROUP", "a Skill id can occur only once in a group")
		}
		seen[ref.ID] = true
		skill, exists := current[ref.ID]
		if !exists {
			return core.Invalid("INVALID_PUBLIC_SKILL", "the selected public Skill does not exist: "+ref.ID)
		}
		if skill.Retired {
			return core.Conflict("PUBLIC_SKILL_RETIRED", "this public Skill can no longer be selected: "+ref.ID)
		}
		if skill.RevisionID != ref.RevisionID {
			revision, err := lookupRevision("skills", ref.ID, ref.RevisionID)
			if err != nil && core.AsError(err).HTTPStatus != 404 {
				return err
			}
			if err != nil || revision.Retired {
				return core.Invalid("INVALID_PUBLIC_SKILL", "the selected public Skill revision is unavailable: "+ref.ID)
			}
		}
	}
	return nil
}
