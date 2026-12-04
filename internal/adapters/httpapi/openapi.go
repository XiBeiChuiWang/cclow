package httpapi

import (
	"context"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
)

type object map[string]any

func jsonSchema(s any) object { return object{"application/json": object{"schema": s}} }
func ref(name string) object  { return object{"$ref": "#/components/schemas/" + name} }
func envelope(props object, required ...string) object {
	s := object{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func parameter(name, where string, required bool) object {
	return object{"name": name, "in": where, "required": required, "schema": object{"type": "string"}}
}
func (a *API) openAPI(_ context.Context, c *app.RequestContext) {
	str := object{"type": "string"}
	integer := object{"type": "integer"}
	boolean := object{"type": "boolean"}
	paths := object{}
	add := func(path, method, operation, code string, input, output object, parameters ...object) {
		response := object{"description": "Successful operation", "content": jsonSchema(output)}
		op := object{"operationId": operation, "responses": object{code: response}}
		parameters = append(parameters, object{"$ref": "#/components/parameters/VerifiedUser"})
		if strings.Contains(path, "{id}") {
			parameters = append(parameters, parameter("id", "path", true))
		}
		if len(parameters) > 0 {
			op["parameters"] = parameters
		}
		if input != nil {
			op["requestBody"] = object{"required": true, "content": jsonSchema(input)}
		}
		replies := op["responses"].(object)
		for _, s := range []string{"400", "401", "404", "409", "500"} {
			replies[s] = object{"description": "Request unsuccessful", "content": jsonSchema(ref("Error"))}
		}
		v, ok := paths[path].(object)
		if !ok {
			v = object{}
			paths[path] = v
		}
		v[method] = op
	}
	idem := parameter("Idempotency-Key", "header", true)
	add("/v1/agents", "get", "listAgents", "200", nil, envelope(object{"items": object{"type": "array", "items": envelope(object{"agent_id": str, "name": str, "version": integer}, "agent_id", "name")}}, "items"))
	add("/v1/conversations", "post", "createConversation", "201", envelope(object{"agent_id": str, "external_context_key": str}, "agent_id"), ref("Conversation"), idem)
	create := paths["/v1/conversations"].(object)["post"].(object)["responses"].(object)
	create["200"] = object{"description": "Existing conversation", "content": jsonSchema(ref("Conversation"))}
	add("/v1/conversations/{id}", "get", "getConversation", "200", nil, ref("Conversation"))
	add("/v1/conversations/{id}/messages", "get", "listMessages", "200", nil, envelope(object{"items": object{"type": "array", "items": ref("Message")}, "next_cursor": str, "has_more": boolean}, "items"), parameter("cursor", "query", false), parameter("through_seq", "query", false), parameter("limit", "query", false))
	add("/v1/conversations/{id}/runs", "post", "submitRun", "202", envelope(object{"input": ref("Input")}, "input"), ref("Receipt"), idem)
	add("/v1/runs/{id}", "get", "getRun", "200", nil, ref("Run"))
	add("/v1/runs/{id}/cancel", "post", "cancelRun", "200", nil, ref("Run"))
	add("/v1/conversations/{id}/compactions", "post", "compact", "202", envelope(object{"focus": str}), ref("Receipt"), idem)
	add("/v1/operations/{id}", "get", "getOperation", "200", nil, envelope(object{"operation_id": str, "run_id": str, "status": str, "compactions": integer, "error": str}))
	add("/v1/conversations/{id}/events", "get", "subscribeConversation", "200", nil, nil, parameter("Last-Event-ID", "header", false), parameter("after_event_id", "query", false))
	paths["/v1/conversations/{id}/events"].(object)["get"].(object)["responses"].(object)["200"] = object{"description": "SSE stream with stream.ready, run.status_changed, message.committed, assistant.text_delta, tool.status_changed and context.compacted. Persisted events carry a replayable ID.", "content": object{"text/event-stream": object{"schema": str}}}
	add("/v1/conversations/{id}/files", "post", "uploadFile", "201", nil, ref("File"))
	paths["/v1/conversations/{id}/files"].(object)["post"].(object)["requestBody"] = object{"required": true, "content": object{"multipart/form-data": object{"schema": envelope(object{"file": object{"type": "string", "format": "binary"}}, "file")}}}
	add("/v1/files/{id}", "get", "getFile", "200", nil, ref("File"))
	add("/v1/files/{id}/content", "get", "downloadFile", "200", nil, nil)
	paths["/v1/files/{id}/content"].(object)["get"].(object)["responses"].(object)["200"] = object{"description": "Download attachment or published artifact", "content": object{"application/octet-stream": object{"schema": object{"type": "string", "format": "binary"}}}}
	c.JSON(200, object{
		"openapi": "3.1.0", "info": object{"title": "Agent Core Runtime API", "version": "1.0.0", "description": "Server-to-server access. The business application verifies and forwards X-User-ID."},
		"security": []object{{"appKey": []string{}}},
		"paths":    paths, "components": object{"securitySchemes": object{"appKey": object{"type": "http", "scheme": "bearer"}},
			"parameters": object{"VerifiedUser": object{"name": "X-User-ID", "in": "header", "description": "Verified by the upstream business application. Omit for the application service identity.", "schema": object{"type": "string", "minLength": 1, "maxLength": 160}}},
			"schemas": object{
				"Input":        envelope(object{"text": str, "attachments": object{"type": "array", "items": envelope(object{"file_id": str, "mode": object{"enum": []string{"model", "workspace", "both"}}}, "file_id")}}),
				"Conversation": envelope(object{"conversation_id": str, "agent_id": str, "last_message_seq": integer, "event_cursor": str, "head_run_id": str, "queue_depth": integer}, "conversation_id", "agent_id", "event_cursor"),
				"Message":      envelope(object{"message_id": str, "run_id": str, "seq": integer, "role": str, "text": str}, "message_id", "seq", "role"),
				"Receipt":      envelope(object{"run_id": str, "conversation_id": str, "operation_id": str, "status": str}, "run_id", "conversation_id", "status"),
				"Run":          envelope(object{"run_id": str, "conversation_id": str, "status": object{"enum": []string{"queued", "running", "needs_attention", "succeeded", "failed", "canceled"}}, "cancel_requested": boolean, "result": ref("Message"), "error_code": str, "error": str, "files": object{"type": "array", "items": ref("File")}}, "run_id", "conversation_id", "status"),
				"File":         envelope(object{"id": str, "name": str, "mime": str, "size": integer, "kind": str}, "id", "name"),
				"Error":        envelope(object{"code": str, "message": str, "request_id": str}, "code", "message", "request_id"),
			}},
	})
}
