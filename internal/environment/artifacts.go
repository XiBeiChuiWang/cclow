package environment

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func (d *Docker) importArtifacts(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig, result *core.ToolResult) error {
	if d.artifacts == nil {
		return nil
	}
	outputs := []struct{ path, kind, filename string }{}
	if v.ToolCall.Name == "publish_artifact" && result.ExitCode == 0 {
		var metadata struct {
			Filename string `json:"filename"`
		}
		if json.Unmarshal(result.Data, &metadata) != nil {
			return unknown()
		}
		outputs = append(outputs, struct{ path, kind, filename string }{"artifact", "published", metadata.Filename})
	}
	if result.Truncated {
		if v.ToolCall.Name == "shell" || v.ToolCall.Name == "process_exec" {
			for _, field := range []string{"stdout", "stderr"} {
				outputs = append(outputs, struct{ path, kind, filename string }{field, "log-" + field, field + ".txt"})
			}
		} else if v.ToolCall.Name == "read_file" {
			outputs = append(outputs, struct{ path, kind, filename string }{"content", "file-content", "file-content.txt"})
		}
	}
	if len(outputs) == 0 {
		return nil
	}
	root, e := os.OpenRoot(filepath.Join(d.root, "tasks", scoped(v.TenantID), scoped(v.ExecutionID())))
	if e != nil {
		return unknown()
	}
	defer root.Close()
	for _, out := range outputs {
		file, e := root.Open(out.path)
		if e != nil {
			return unknown()
		}
		info, e := file.Stat()
		if e != nil || !info.Mode().IsRegular() {
			file.Close()
			return unknown()
		}
		artifact, e := d.artifacts.Put(ctx, core.Artifact{TenantID: v.TenantID, ConversationID: v.ConversationID, RunID: v.RunID, InvocationID: v.ID, ExecutionAttemptID: v.ExecutionAttemptID, AgentID: cfg.AgentID, BindingID: cfg.BindingID, Filename: out.filename, Kind: out.kind}, file)
		file.Close()
		if e != nil {
			return e
		}
		result.ArtifactIDs = append(result.ArtifactIDs, artifact.ID)
		result.Artifacts = append(result.Artifacts, artifact)
	}
	return nil
}
