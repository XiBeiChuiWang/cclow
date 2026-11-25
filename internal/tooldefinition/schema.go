package tooldefinition

import (
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/google/jsonschema-go/jsonschema"
	"strings"
)

func ValidateSchema(raw json.RawMessage, objectRoot bool) error {
	var schema jsonschema.Schema
	if len(raw) == 0 || len(raw) > 65536 || json.Unmarshal(raw, &schema) != nil {
		return core.Invalid("INVALID_TOOL_SCHEMA", "tool schema must be a supported JSON schema up to 64 KiB")
	}
	if objectRoot {
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil || m["type"] != "object" {
			return core.Invalid("INVALID_TOOL_SCHEMA", "input schema must declare type object")
		}
	}
	if _, e := schema.Resolve(nil); e != nil {
		return core.Invalid("INVALID_TOOL_SCHEMA", "schema references must resolve locally")
	}
	return nil
}
func ValidateValue(schemaRaw, valueRaw json.RawMessage) error {
	var schema jsonschema.Schema
	var value any
	if len(valueRaw) > 1<<20 || json.Unmarshal(schemaRaw, &schema) != nil || json.Unmarshal(valueRaw, &value) != nil {
		return core.Invalid("INVALID_TOOL_ARGUMENTS", "tool JSON does not match its schema")
	}
	resolved, e := schema.Resolve(nil)
	if e != nil {
		return core.Invalid("INVALID_TOOL_SCHEMA", "schema references must resolve locally")
	}
	if e = resolved.Validate(value); e != nil {
		return core.Invalid("INVALID_TOOL_ARGUMENTS", "tool JSON does not match its pinned schema")
	}
	return nil
}
func ValidateProcess(p core.ProcessTool) error {
	if p.ID == "" || p.Name == "" || len(p.Name) > 64 || len(p.Description) > 8192 || p.EnvironmentID == "" || len(p.Command) == 0 || len(p.Command) > 64 || !strings.HasPrefix(p.Command[0], "/") {
		return core.Invalid("INVALID_PROCESS_TOOL", "process tool needs identity, schema and absolute container command")
	}
	for _, a := range p.Command {
		if strings.ContainsRune(a, 0) || len(a) > 65536 {
			return core.Invalid("INVALID_PROCESS_TOOL", "invalid process command argument")
		}
	}
	if e := ValidateSchema(p.InputSchema, true); e != nil {
		return e
	}
	if len(p.OutputSchema) > 0 {
		if e := ValidateSchema(p.OutputSchema, false); e != nil {
			return e
		}
	}
	return nil
}
