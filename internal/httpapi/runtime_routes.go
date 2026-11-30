package httpapi

import "github.com/cloudwego/hertz/pkg/app/server"

// Runtime routes accept application identities exclusively. Management code
// neither registers these handlers nor calls this HTTP interface.
func (a *runtimeAPI) register(h *server.Hertz) {
	a.registerCLIAuth(h)
	h.GET("/v1/info", a.wrap(a.info))
	h.GET("/v1/catalog/agents", a.wrap(a.catalog))
	h.GET("/v1/catalog/agents/:agent_id", a.wrap(a.catalog))
	h.POST("/v1/conversations", a.wrap(a.createConversation))
	h.GET("/v1/conversations", a.wrap(a.listConversations))
	h.GET("/v1/conversations/:conversation_id", a.wrap(a.getConversation))
	h.PATCH("/v1/conversations/:conversation_id", a.wrap(a.patchConversation))
	h.GET("/v1/conversations/:conversation_id/messages", a.wrap(a.messages))
	h.GET("/v1/conversations/:conversation_id/snapshot", a.wrap(a.snapshot))
	h.GET("/v1/conversations/:conversation_id/events", a.wrap(a.events))
	h.GET("/v1/conversations/:conversation_id/events/stream", a.wrap(a.stream))
	h.POST("/v1/conversations/:conversation_id/runs", a.wrap(a.submitRun))
	h.POST("/v1/conversations/:conversation_id/compactions", a.wrap(a.submitCompaction))
	h.GET("/v1/conversations/:conversation_id/compactions", a.wrap(a.listCompactions))
	h.GET("/v1/conversations/:conversation_id/compactions/:compaction_id", a.wrap(a.getCompaction))
	h.GET("/v1/runs", a.wrap(a.listRuns))
	h.GET("/v1/runs/:run_id", a.wrap(a.getRun))
	h.POST("/v1/runs/:run_id/cancellations", a.wrap(a.cancelRun))
	h.GET("/v1/operations/:operation_id", a.wrap(a.getOperation))
	h.POST("/v1/operations/:operation_id/cancellations", a.wrap(a.cancelOperation))
	h.POST("/v1/files", a.wrap(a.uploadInput))
	h.GET("/v1/files", a.wrap(a.listInputs))
	h.GET("/v1/files/:file_id", a.wrap(a.getInput))
	h.DELETE("/v1/files/:file_id", a.wrap(a.deleteInput))
	h.GET("/v1/files/:file_id/content", a.wrap(a.inputContent))
	h.GET("/v1/artifacts", a.wrap(a.listArtifacts))
	h.GET("/v1/artifacts/:artifact_id", a.wrap(a.getArtifact))
	h.GET("/v1/artifacts/:artifact_id/content", a.wrap(a.artifactContent))
	h.GET("/v1/runs/:run_id/tool-invocations", a.wrap(a.toolInvocations))
	h.GET("/v1/tool-invocations/:invocation_id", a.wrap(a.toolInvocation))
}
