package httpapi

import (
	"context"
	apicontract "github.com/XiBeiChuiWang/cclow/docs/api"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

func (a *adminAPI) register(h *server.Hertz) {
	a.registerManagement(h)
	h.POST("/admin/v1/assistant/turns", a.wrap(a.assistantTurn))
	a.registerCLIInventory(h)
	a.registerSkillImports(h)
	a.registerCLIAuth(h)
	h.GET("/admin/v1/tenants/:tenant_id/channel-bindings/:resource_id/connection", a.wrap(a.feishuConnectionStatus))
	root := "/admin/v1/tenants"
	project := root + "/:tenant_id"
	h.GET("/admin/v1/openapi.json", a.wrap(func(_ context.Context, c *app.RequestContext, _ core.Principal) error {
		c.Response.Header.SetContentType("application/json")
		c.Response.SetBody(apicontract.AdminOpenAPI)
		return nil
	}))
	h.GET(root, a.wrap(a.tenantControl))
	h.POST(root, a.wrap(a.tenantControl))
	h.GET(project, a.wrap(a.tenantControl))
	h.PATCH(project, a.wrap(a.tenantControl))
	h.GET("/admin/v1/info", a.wrap(a.info))

	for _, path := range []string{project + "/access-keys", project + "/access-keys/:key_id"} {
		h.GET(path, a.wrap(a.accessKeys))
	}
	h.POST(project+"/access-keys", a.wrap(a.accessKeys))
	h.POST(project+"/access-keys/:key_id/rotations", a.wrap(a.accessKeys))
	h.POST(project+"/access-keys/:key_id/revocations", a.wrap(a.accessKeys))
	h.GET(project+"/revisions", a.wrap(a.revisions))
	h.GET(project+"/revisions/:revision_id", a.wrap(a.revisions))
	h.POST(project+"/validations", a.wrap(a.validateConfig))
	for _, kind := range configCollections {
		kind := kind
		handler := a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
			return a.configResource(ctx, c, p, kind)
		})
		path := project + "/" + kind
		h.GET(path, handler)
		h.POST(path, handler)
		h.GET(path+"/:resource_id", handler)
		h.PATCH(path+"/:resource_id", handler)
		h.DELETE(path+"/:resource_id", handler)
	}
	for _, kind := range []string{"model-profiles", "environments", "mcp-servers", "knowledge-sources", "channel-bindings", "skills"} {
		kind := kind
		suffix := "checks"
		if kind == "skills" {
			suffix = "refreshes"
		}
		h.POST(project+"/"+kind+"/:resource_id/"+suffix, a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
			if e := a.management(); e != nil {
				return e
			}
			key, e := commandKey(c)
			if e != nil {
				return e
			}
			var cmd core.CheckCommand
			if e = body(c, &cmd); e != nil {
				return e
			}
			operation, dup, e := a.control.CreateCheck(ctx, p, kind, c.Param("resource_id"), cmd, key)
			if e != nil {
				return e
			}
			replay(c, dup)
			c.Response.Header.Set("Location", "/admin/v1/tenants/"+p.TenantID+"/operations/"+operation.ID)
			writeJSON(c, 202, operation)
			return nil
		}))
	}
	for _, kind := range []string{"model-profiles", "secrets", "skills", "skill-groups"} {
		kind := kind
		handler := a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
			return a.platformResource(ctx, c, p, kind)
		})
		path := "/admin/v1/" + kind
		h.GET(path, handler)
		h.POST(path, handler)
		h.GET(path+"/:resource_id", handler)
		h.PATCH(path+"/:resource_id", handler)
		h.DELETE(path+"/:resource_id", handler)
	}
	h.GET(project+"/available-models", a.wrap(a.availableModels))
	h.POST(project+"/available-models/:scope/:resource_id/checks", a.wrap(a.checkAvailableModel))

	h.GET(project+"/mcp-servers/:resource_id/tools", a.wrap(a.cachedTools))
	h.POST(project+"/debug/conversations", a.wrap(a.createDebugConversation))
	h.POST(project+"/debug/conversations/:conversation_id/runs", a.wrap(a.submitDebug))
	h.POST(project+"/debug/files", a.wrap(a.uploadDebug))
	h.DELETE(project+"/debug/files/:file_id", a.wrap(a.deleteDebugFile))
	h.GET(project+"/conversations", a.wrap(a.listConversations))
	h.GET(project+"/conversations/:conversation_id", a.wrap(a.getConversation))
	h.GET(project+"/conversations/:conversation_id/messages", a.wrap(a.messages))
	h.GET(project+"/conversations/:conversation_id/snapshot", a.wrap(a.snapshot))
	h.GET(project+"/conversations/:conversation_id/events", a.wrap(a.events))
	h.GET(project+"/conversations/:conversation_id/events/stream", a.wrap(a.stream))
	h.GET(project+"/conversations/:conversation_id/compactions", a.wrap(a.listCompactions))
	h.GET(project+"/conversations/:conversation_id/compactions/:compaction_id", a.wrap(a.getCompaction))
	h.GET(project+"/runs", a.wrap(a.listRuns))
	h.GET(project+"/runs/:run_id", a.wrap(a.getRun))
	h.POST(project+"/runs/:run_id/cancellations", a.wrap(a.cancelRun))
	h.GET(project+"/runs/:run_id/model-attempts", a.wrap(a.modelAttempts))
	h.GET(project+"/runs/:run_id/tool-invocations", a.wrap(a.toolInvocations))
	h.GET(project+"/tool-invocations/:invocation_id", a.wrap(a.toolInvocation))
	h.GET(project+"/tool-invocations/:invocation_id/logs", a.wrap(a.toolLogs))
	h.GET(project+"/files", a.wrap(a.listInputs))
	h.GET(project+"/files/:file_id", a.wrap(a.getInput))
	h.GET(project+"/files/:file_id/content", a.wrap(a.inputContent))
	h.GET(project+"/artifacts", a.wrap(a.listArtifacts))
	h.GET(project+"/artifacts/:artifact_id", a.wrap(a.getArtifact))
	h.GET(project+"/artifacts/:artifact_id/content", a.wrap(a.artifactContent))
	h.GET(project+"/operations", a.wrap(a.listOperations))
	h.GET(project+"/operations/:operation_id", a.wrap(a.getOperation))
	h.POST(project+"/operations/:operation_id/cancellations", a.wrap(a.cancelOperation))
	h.GET(project+"/workspaces", a.wrap(a.workspaces))
	h.GET(project+"/workspaces/:workspace_id", a.wrap(a.workspace))
	h.GET(project+"/deliveries", a.wrap(a.listDeliveries))
	h.GET(project+"/deliveries/:delivery_id", a.wrap(a.getDelivery))
	h.GET(project+"/deliveries/:delivery_id/attempts", a.wrap(a.deliveryAttempts))
	h.POST(project+"/deliveries/:delivery_id/redeliveries", a.wrap(a.redeliver))
	h.POST(project+"/schedules", a.wrap(a.createSchedule))
	h.GET(project+"/schedules", a.wrap(a.listSchedules))
	h.GET(project+"/schedules/:schedule_id", a.wrap(a.getSchedule))
	h.PATCH(project+"/schedules/:schedule_id", a.wrap(a.updateSchedule))
	h.DELETE(project+"/schedules/:schedule_id", a.wrap(a.updateSchedule))
	h.POST(project+"/schedules/:schedule_id/triggers", a.wrap(a.triggerSchedule))
	h.GET(project+"/schedules/:schedule_id/firings", a.wrap(a.scheduleFirings))
	h.POST(project+"/runs/:run_id/resolutions", a.wrap(a.resolveRun))
	h.GET(project+"/runs/:run_id/resolutions", a.wrap(a.resolutions))
}
func (a *adminAPI) info(_ context.Context, c *app.RequestContext, _ core.Principal) error {
	writeJSON(c, 200, map[string]any{"api_version": "v1", "domain": "admin", "public_url": a.cfg.PublicURL, "enabled_execution_drivers": a.cfg.Environment.EnabledDrivers, "features": []string{"projects", "configuration", "runtime_observation", "cancellation", "diagnostics", "schedules"}})
	return nil
}
