package environment

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

//go:embed helper.py
var helper string

func (*Docker) Definitions(cfg core.AgentConfig) []core.ToolDefinition {
	if cfg.Execution == nil {
		return nil
	}
	defs := []struct{ name, description, schema string }{
		{"shell", "Execute installed CLI commands or generated scripts in the persistent workspace. Each call starts a fresh noninteractive shell. Output is bounded; business authorization belongs to CLI.", `{"type":"object","properties":{"command":{"type":"string"},"cwd":{"type":"string"}},"required":["command"],"additionalProperties":false}`},
		{"read_file", "Read a workspace file or an uploaded read-only file at inputs/<file_id>; returns bounded UTF-8 text and SHA-256.", `{"type":"object","properties":{"path":{"type":"string"}},"required":["path"],"additionalProperties":false}`},
		{"write_file", "Create or replace a UTF-8 workspace file, including newly generated scripts. Optional expected_sha256 prevents overwriting changed content.", `{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"},"expected_sha256":{"type":"string"}},"required":["path","content"],"additionalProperties":false}`},
		{"edit_file", "Replace an exact unique text match; reject ambiguous or changed content.", `{"type":"object","properties":{"path":{"type":"string"},"old_text":{"type":"string"},"new_text":{"type":"string"}},"required":["path","old_text","new_text"],"additionalProperties":false}`},
		{"publish_artifact", "Publish a workspace file as an immutable downloadable artifact.", `{"type":"object","properties":{"path":{"type":"string"},"filename":{"type":"string"}},"required":["path"],"additionalProperties":false}`},
	}
	out := make([]core.ToolDefinition, 0, len(defs))
	for _, v := range defs {
		out = append(out, core.ToolDefinition{Name: v.name, Description: v.description, Parameters: json.RawMessage(v.schema)})
	}
	return out
}
func validateCall(call core.ToolCall) error {
	if call.Name == "process_exec" {
		var request core.ProcessRequest
		if len(call.Arguments) > 1<<20 || json.Unmarshal([]byte(call.Arguments), &request) != nil || len(request.Command) == 0 || len(request.Command) > 64 || !strings.HasPrefix(request.Command[0], "/") || len(request.Input) == 0 || !json.Valid(request.Input) {
			return fmt.Errorf("invalid process request")
		}
		for _, a := range request.Command {
			if strings.ContainsRune(a, 0) || len(a) > 65536 {
				return fmt.Errorf("invalid process argument")
			}
		}
		return nil
	}

	var schema map[string]any
	for _, d := range (*Docker)(nil).Definitions(core.AgentConfig{Execution: &core.ExecutionConfig{}}) {
		if d.Name == call.Name {
			_ = json.Unmarshal(d.Parameters, &schema)
			break
		}
	}
	if schema == nil {
		return fmt.Errorf("unknown tool")
	}
	var args map[string]json.RawMessage
	decoder := json.NewDecoder(strings.NewReader(call.Arguments))
	if decoder.Decode(&args) != nil || args == nil || decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("arguments must be a JSON object")
	}
	props := schema["properties"].(map[string]any)
	for k, raw := range args {
		if _, ok := props[k]; !ok {
			return fmt.Errorf("unknown argument")
		}
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return fmt.Errorf("arguments must be strings")
		}
		if len(v) > 1<<20 {
			return fmt.Errorf("argument exceeds 1 MiB")
		}
	}
	for _, required := range schema["required"].([]any) {
		raw, ok := args[required.(string)]
		if !ok {
			return fmt.Errorf("required argument missing")
		}
		if required != "content" && bytes.Equal(raw, []byte(`""`)) {
			return fmt.Errorf("required argument is empty")
		}
	}
	return nil
}
