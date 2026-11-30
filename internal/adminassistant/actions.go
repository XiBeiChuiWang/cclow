package adminassistant

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
)

type result struct {
	data    any
	message string
	url     string
	failed  bool
}

type actionContext struct {
	admin       core.Principal
	modelID     string
	key         string
	fingerprint []byte
	activity    *Activity
	emit        Emit
}

type action struct {
	label string
	call  func(context.Context, *actionContext, json.RawMessage) (result, error)
}

var schemaString = map[string]any{"type": "string"}
var schemaStrings = map[string]any{"type": "array", "items": schemaString, "maxItems": 128}

func register[T any](a *Assistant, name, label, description string, fields map[string]any, required []string, run func(context.Context, *actionContext, T) (result, error)) {
	if required == nil {
		required = []string{}
	}
	properties := map[string]any{"type": "object", "properties": fields, "required": required, "additionalProperties": false}
	raw, _ := json.Marshal(properties)
	a.definitions = append(a.definitions, core.ToolDefinition{Name: name, Description: description, Parameters: raw})
	a.actions[name] = action{label: label, call: func(ctx context.Context, state *actionContext, raw json.RawMessage) (result, error) {
		var arguments T
		if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) || len(raw) > 24<<10 {
			return result{}, core.Invalid("INVALID_ASSISTANT_ARGUMENTS", "management tools require a valid JSON object")
		}
		if err := control.Decode(raw, &arguments); err != nil {
			return result{}, err
		}
		return run(ctx, state, arguments)
	}}
}

func (a *Assistant) execute(ctx context.Context, p core.Principal, call core.ToolCall, key, modelID string, emit Emit) string {
	operation, ok := a.actions[call.Name]
	if !ok {
		return marshalResult(safeError(core.Invalid("ASSISTANT_TOOL_UNAVAILABLE", "this management tool is unavailable")))
	}
	progress := &Activity{ID: core.NewID("assistant_activity"), Name: operation.label, Status: "running", Message: "正在执行…"}
	emit("assistant.activity", *progress)
	fingerprint := sha256.Sum256([]byte(call.Name + "\x00" + call.Arguments))
	state := &actionContext{admin: p, modelID: modelID, key: key, fingerprint: fingerprint[:], activity: progress, emit: emit}
	output, err := operation.call(ctx, state, json.RawMessage(call.Arguments))
	if err != nil {
		problem := safeError(err)
		progress.Status, progress.Message = "failed", problem["message"].(string)
		emit("assistant.activity", *progress)
		return marshalResult(problem)
	}
	progress.Status, progress.Message, progress.URL = "succeeded", output.message, output.url
	if output.failed {
		progress.Status = "failed"
	}
	emit("assistant.activity", *progress)
	return marshalResult(map[string]any{"ok": !output.failed, "result": output.data})
}

func (a *Assistant) project(ctx context.Context, state *actionContext, id string) (core.Principal, error) {
	if !config.ValidID(id) {
		return core.Principal{}, core.Invalid("INVALID_PROJECT_ID", "select an existing project ID")
	}
	if _, err := a.manager.Get(ctx, id, "tenant", id); err != nil {
		return core.Principal{}, err
	}
	p := state.admin
	p.TenantID = id
	return p, nil
}

func (a *Assistant) save(ctx context.Context, state *actionContext, p core.Principal, kind, id string, body any, expected int64) (core.ControlResource, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return core.ControlResource{}, err
	}
	r, _, err := a.manager.Mutate(ctx, p, kind, id, raw, expected, false, state.key, state.fingerprint)
	return r, err
}
