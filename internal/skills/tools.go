package skills

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (*Registry) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	if len(cfg.Skills) == 0 {
		return nil
	}
	return []core.ToolDefinition{{Name: "skill_read", Description: "Read a pinned Skill body or relative resource. Start with SKILL.md, then resolve its references relative to the package. Optional byte offset/limit support long resources.", Parameters: json.RawMessage(`{"type":"object","properties":{"skill":{"type":"string"},"path":{"type":"string"},"offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1,"maximum":16384}},"required":["skill"],"additionalProperties":false}`)}}
}

type readArgs struct {
	Skill  string `json:"skill"`
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

func arguments(v core.ToolInvocation, cfg core.AgentConfig) (readArgs, core.SkillPackage, error) {
	var a readArgs
	var pack core.SkillPackage
	bad := func() (readArgs, core.SkillPackage, error) {
		return a, pack, core.Invalid("INVALID_SKILL_RESOURCE", "Skill resource is not available in this Run")
	}
	d := json.NewDecoder(strings.NewReader(v.ToolCall.Arguments))
	d.DisallowUnknownFields()
	if v.ToolCall.Name != "skill_read" || d.Decode(&a) != nil || d.Decode(new(any)) != io.EOF {
		return bad()
	}
	if a.Path == "" {
		a.Path = "SKILL.md"
	}
	if a.Limit == 0 {
		a.Limit = 16384
	}
	if a.Offset < 0 || a.Limit < 1 || a.Limit > 16384 || strings.HasPrefix(a.Path, "/") || strings.ContainsRune(a.Path, 0) {
		return bad()
	}
	for _, part := range strings.Split(a.Path, "/") {
		if part == ".." || part == "" || part == "." {
			return bad()
		}
	}
	for _, p := range cfg.Skills {
		if p.Name == a.Skill {
			pack = p
			break
		}
	}
	digest, e := hex.DecodeString(pack.Version)
	if e != nil || len(digest) != 32 || pack.Files[a.Path] == "" {
		return bad()
	}
	return a, pack, nil
}
func (r *Registry) Prepare(_ context.Context, v core.ToolInvocation, cfg core.AgentConfig) error {
	_, _, e := arguments(v, cfg)
	return e
}
func (r *Registry) Execute(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (core.ToolResult, error) {
	var result core.ToolResult
	a, pack, e := arguments(v, cfg)
	if e != nil {
		return result, e
	}
	if e = ctx.Err(); e != nil {
		return result, e
	}
	root, e := os.OpenRoot(r.root)
	if e != nil {
		return result, e
	}
	defer root.Close()
	file, e := root.Open(path.Join(pack.Version, a.Path))
	if e != nil {
		return result, core.NotFound()
	}
	defer file.Close()
	info, e := file.Stat()
	if e != nil || !info.Mode().IsRegular() {
		return result, core.NotFound()
	}
	data, e := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if e != nil {
		return result, e
	}
	if len(data) > MaxFileBytes || checksum(data) != pack.Files[a.Path] {
		return result, core.Conflict("SKILL_SNAPSHOT_CHANGED", "pinned Skill resource checksum no longer matches")
	}
	if !utf8.Valid(data) {
		return result, core.Invalid("SKILL_BINARY_RESOURCE", "resource is not UTF-8 text")
	}
	if a.Offset > len(data) {
		return result, core.Invalid("INVALID_SKILL_OFFSET", "offset exceeds resource size")
	}
	start := a.Offset
	for start < len(data) && !utf8.RuneStart(data[start]) {
		start++
	}
	end := min(start+a.Limit, len(data))
	for end > start && end < len(data) && !utf8.RuneStart(data[end]) {
		end--
	}
	if end == start && start < len(data) {
		_, size := utf8.DecodeRune(data[start:])
		end = start + size
	}
	result.Stdout = string(data[start:end])
	result.TotalBytes = int64(len(data))
	result.Truncated = end < len(data)
	result.Data, _ = json.Marshal(map[string]any{"skill": pack.Name, "version": pack.Version, "path": a.Path, "sha256": pack.Files[a.Path], "shown_offset": start, "next_offset": end, "has_more": end < len(data)})
	return result, nil
}
func (*Registry) Cancel(context.Context, core.ToolInvocation, core.AgentConfig) (core.ToolResult, error) {
	return core.ToolResult{Canceled: true, ExitCode: 130}, nil
}
