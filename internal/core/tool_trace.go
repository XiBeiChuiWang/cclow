package core

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type WorkspaceChange struct {
	Path   string `json:"path"`
	Change string `json:"change"`
}

type WorkspaceChanges struct {
	Files   []WorkspaceChange `json:"files"`
	Limited bool              `json:"limited,omitempty"`
}

type ToolTrace struct {
	Command          string            `json:"command,omitempty"`
	Path             string            `json:"path,omitempty"`
	SkillName        string            `json:"skill_name,omitempty"`
	Stdout           string            `json:"stdout,omitempty"`
	Stderr           string            `json:"stderr,omitempty"`
	OutputLimited    bool              `json:"output_limited,omitempty"`
	WorkspaceChanges *WorkspaceChanges `json:"workspace_changes,omitempty"`
}

// NewToolTrace projects only the invocation details used in the debug UI.
func NewToolTrace(v ToolInvocation, cfg AgentConfig) *ToolTrace {
	var args struct {
		Command string `json:"command"`
		Path    string `json:"path"`
		Skill   string `json:"skill"`
	}
	trace := &ToolTrace{}
	switch v.ToolCall.Name {
	case "shell", "read_file", "write_file", "edit_file", "publish_artifact", "skill_read":
		if json.Unmarshal([]byte(v.ToolCall.Arguments), &args) != nil {
			return trace
		}
		switch v.ToolCall.Name {
		case "shell":
			trace.Command = traceText(args.Command, 2048)
		case "skill_read":
			trace.SkillName = traceText(args.Skill, 96)
			if args.Path == "" {
				args.Path = "SKILL.md"
			}
			trace.Path = TraceWorkspacePath(args.Path)
		default:
			trace.Path = TraceWorkspacePath(args.Path)
		}
	default:
		if route := v.Definition.Route; route != nil && route.Adapter == "process" {
			for _, bound := range cfg.ProcessTools {
				if bound.Tool.ID == route.ServerID {
					display := make([]string, len(bound.Tool.Command))
					for i, arg := range bound.Tool.Command {
						if arg == "" || strings.ContainsAny(arg, " \t\r\n'\"") {
							arg = strconv.Quote(arg)
						}
						display[i] = arg
					}
					trace.Command = traceText(strings.Join(display, " "), 2048)
					break
				}
			}
		}
	}
	return trace
}

func TraceWorkspacePath(path string) string {
	if path == "" || len(path) > 512 || !utf8.ValidString(path) || strings.Contains(path, "\\") ||
		strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return ""
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return ""
		}
	}
	return path
}

func traceText(value string, limit int) string {
	var b strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		if b.Len()+utf8.RuneLen(r) > limit {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}
