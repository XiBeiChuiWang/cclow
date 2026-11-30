package adminassistant

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

type skillScan struct {
	ProjectID  string `json:"project_id,omitempty"`
	Repository string `json:"repository"`
	Ref        string `json:"ref,omitempty"`
	Path       string `json:"path,omitempty"`
}

type skillApplication struct {
	ProjectID  string                      `json:"project_id,omitempty"`
	JobID      string                      `json:"job_id"`
	Candidates []control.SkillApplyRequest `json:"candidates"`
	GroupID    string                      `json:"group_id,omitempty"`
	GroupName  string                      `json:"group_name,omitempty"`
}

type publicSkillSelection struct {
	ProjectID string `json:"project_id"`
	SkillID   string `json:"skill_id,omitempty"`
	GroupID   string `json:"group_id,omitempty"`
}

func (a *Assistant) registerSkillActions() {
	register(a, "list_public_capabilities", "查看公共能力", "列出公共 Skills、Skill 组和已检查的公共 CLI。", map[string]any{}, nil, a.publicCapabilities)
	register(a, "scan_github_skills", "扫描 GitHub Skills", "从公共 GitHub 仓库递归扫描 Skill 候选。project_id 省略时准备发布为公共 Skill，填写时准备导入指定项目。飞书官方仓库为 https://github.com/larksuite/cli。", map[string]any{"project_id": schemaString, "repository": schemaString, "ref": schemaString, "path": schemaString}, []string{"repository"}, a.scanSkills)
	register(a, "apply_github_skills", "导入 Skill 候选", "从成功扫描任务应用选中的候选。path 使用任务返回的仓库相对路径，id 是要保存的资源 ID。公共导入时可一并创建 Skill 组。", map[string]any{
		"project_id": schemaString, "job_id": schemaString, "group_id": schemaString, "group_name": schemaString,
		"candidates": map[string]any{"type": "array", "minItems": 1, "maxItems": 128, "items": map[string]any{"type": "object", "required": []string{"path", "id"}, "additionalProperties": false, "properties": map[string]any{"path": schemaString, "id": schemaString, "expected_version": map[string]any{"type": "integer", "minimum": 0}}}},
	}, []string{"job_id", "candidates"}, a.applySkills)
	register(a, "use_public_skills", "选用公共 Skill", "给项目引入指定的公共 Skill 或整个 Skill 组并固定修订。返回项目 Skill ID，可交给 configure_agent 的 add_skill_ids。", map[string]any{"project_id": schemaString, "skill_id": schemaString, "group_id": schemaString}, []string{"project_id"}, a.selectSkills)
}

func (a *Assistant) publicCapabilities(ctx context.Context, _ *actionContext, _ struct{}) (result, error) {
	resources, err := a.manager.Store.ListPlatformResources(ctx)
	if err != nil {
		return result{}, err
	}
	public := map[string][]map[string]any{}
	for _, r := range resources {
		if r.Retired || len(public[r.Kind]) >= 128 {
			continue
		}
		var item map[string]any
		switch r.Kind {
		case "skills":
			item = fields(r, "name", "cli_requirements")
		case "skill-groups":
			item = fields(r, "name")
		case "model-profiles":
			item = fields(r, "model_id", "disabled")
		default:
			continue
		}
		public[r.Kind] = append(public[r.Kind], item)
	}
	inv, err := a.manager.SharedCLIInventory(ctx, false)
	if err != nil {
		return result{}, err
	}
	available := make([]map[string]string, 0, len(inv.Items))
	for _, tool := range inv.Items {
		available = append(available, map[string]string{"id": tool.ID, "name": tool.Name, "version": tool.Version, "status": tool.Status})
	}
	return result{data: map[string]any{"skills": public["skills"], "groups": public["skill-groups"], "models": public["model-profiles"], "cli": available, "cli_check_status": inv.Status}, message: "已读取公共 Skills、Skill 组和 CLI"}, nil
}

func (a *Assistant) skillPrincipal(ctx context.Context, state *actionContext, id string) (core.Principal, error) {
	if id == "" {
		return state.admin, nil
	}
	return a.project(ctx, state, id)
}

func (a *Assistant) scanSkills(ctx context.Context, state *actionContext, in skillScan) (result, error) {
	p, err := a.skillPrincipal(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	job, _, err := a.manager.CreateSkillGitHubImport(ctx, p, skills.GitHubImportRequest{Repository: in.Repository, Ref: in.Ref, Path: in.Path}, state.key)
	if err != nil {
		return result{}, err
	}
	job, err = a.awaitJob(ctx, state, job)
	if err != nil {
		return result{}, err
	}
	var preview struct {
		Candidates []struct {
			Path     string                  `json:"path"`
			Name     string                  `json:"name"`
			Requires *core.SkillRequirements `json:"requires,omitempty"`
		} `json:"candidates"`
		Skipped []json.RawMessage `json:"skipped"`
	}
	raw, err := json.Marshal(job.Result)
	if err != nil {
		return result{}, err
	}
	if err := json.Unmarshal(raw, &preview); err != nil {
		return result{}, err
	}
	return result{data: map[string]any{"job_id": job.ID, "candidates": preview.Candidates, "skipped_count": len(preview.Skipped)}, message: fmt.Sprintf("已找到 %d 个 Skill 候选", len(preview.Candidates))}, nil
}

func (a *Assistant) applySkills(ctx context.Context, state *actionContext, in skillApplication) (result, error) {
	if !config.ValidID(in.JobID) || len(in.Candidates) < 1 || len(in.Candidates) > 128 || (in.GroupID == "") != (in.GroupName == "") || (in.GroupID != "" && (in.ProjectID != "" || !config.ValidID(in.GroupID))) {
		return result{}, core.Invalid("INVALID_SKILL_IMPORT", "choose 1 to 128 candidates and a valid group only for public imports")
	}
	seen := map[string]bool{}
	for _, c := range in.Candidates {
		if !config.ValidID(c.ID) || seen[c.ID] || c.ExpectedVersion < 0 {
			return result{}, core.Invalid("INVALID_SKILL_IMPORT", "candidate IDs must be unique and valid")
		}
		seen[c.ID] = true
	}
	p, err := a.skillPrincipal(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	state.activity.JobID = in.JobID
	var completed []core.PlatformSkillRef
	var failures []map[string]any
	for i, c := range in.Candidates {
		if err := ctx.Err(); err != nil {
			return result{}, err
		}
		r, _, err := a.manager.ApplySkillImport(ctx, p, in.JobID, c, fmt.Sprintf("%s:%d", state.key, i))
		if err != nil {
			problem := safeError(err)
			problem["id"] = c.ID
			failures = append(failures, problem)
			continue
		}
		completed = append(completed, core.PlatformSkillRef{ID: r.ID, RevisionID: r.RevisionID})
	}
	data := map[string]any{"applied": completed, "failures": failures}
	message := fmt.Sprintf("已导入 %d 个 Skill，%d 个失败", len(completed), len(failures))
	failed := len(failures) > 0
	if in.GroupID != "" && len(failures) == 0 {
		body, _ := json.Marshal(map[string]any{"id": in.GroupID, "name": in.GroupName, "skills": completed})
		r, _, err := a.manager.PlatformMutate(ctx, p, "skill-groups", in.GroupID, body, 0, false, state.key, state.fingerprint)
		if err != nil {
			data["group_error"] = safeError(err)
			message = fmt.Sprintf("已导入 %d 个 Skill，创建 Skill 组失败", len(completed))
			failed = true
		} else {
			data["group_id"] = r.ID
			message = fmt.Sprintf("已导入 %d 个 Skill 并创建组 %s", len(completed), r.ID)
		}
	}
	return result{data: data, message: message, failed: failed}, nil
}

func (a *Assistant) selectSkills(ctx context.Context, state *actionContext, in publicSkillSelection) (result, error) {
	if (in.SkillID == "") == (in.GroupID == "") {
		return result{}, core.Invalid("INVALID_PUBLIC_SKILL", "select one public Skill or one Skill group")
	}
	p, err := a.project(ctx, state, in.ProjectID)
	if err != nil {
		return result{}, err
	}
	var references []core.PlatformSkillRef
	if in.GroupID != "" {
		group, err := a.manager.PlatformGet(ctx, "skill-groups", in.GroupID)
		if err != nil {
			return result{}, err
		}
		var data struct {
			Skills []core.PlatformSkillRef `json:"skills"`
		}
		if err := json.Unmarshal(group.Body, &data); err != nil {
			return result{}, err
		}
		references = data.Skills
	} else {
		skill, err := a.manager.PlatformGet(ctx, "skills", in.SkillID)
		if err != nil {
			return result{}, err
		}
		references = []core.PlatformSkillRef{{ID: skill.ID, RevisionID: skill.RevisionID}}
	}
	ids := make([]string, 0, len(references))
	var failures []map[string]any
	for i, ref := range references {
		if err := ctx.Err(); err != nil {
			return result{}, err
		}
		previous, err := a.manager.Get(ctx, p.TenantID, "skills", ref.ID)
		if err == nil {
			var source core.SkillSource
			if json.Unmarshal(previous.Body, &source) == nil && source.PlatformRef != nil && *source.PlatformRef == ref {
				ids = append(ids, ref.ID)
				continue
			}
			err = core.Conflict("PROJECT_SKILL_EXISTS", "项目已使用该 Skill ID，请检查现有配置")
		} else if core.AsError(err).HTTPStatus == 404 {
			member := *state
			member.key = fmt.Sprintf("%s:%d", state.key, i)
			_, err = a.save(ctx, &member, p, "skills", ref.ID, core.SkillSource{PlatformRef: &ref}, 0)
		}
		if err != nil {
			problem := safeError(err)
			problem["id"] = ref.ID
			failures = append(failures, problem)
		} else {
			ids = append(ids, ref.ID)
		}
	}
	return result{data: map[string]any{"skill_ids": ids, "failures": failures}, message: fmt.Sprintf("项目已选用 %d 个 Skill，%d 个失败", len(ids), len(failures)), failed: len(failures) > 0}, nil
}
