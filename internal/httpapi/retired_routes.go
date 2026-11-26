package httpapi

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

// Known retired commands are explicit; unknown routes still return 404.
func registerRetired(h *server.Hertz) {
	h.GET("/v1/operations", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/deliveries", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/deliveries/:delivery_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/deliveries/:delivery_id/attempts", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/deliveries/:delivery_id/redeliveries", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/model-profiles", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/model-profiles", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/model-profiles/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/model-profiles/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/model-profiles/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/secrets", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/secrets", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/secrets/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/secrets/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/secrets/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/environments", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/environments", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/environments/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/environments/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/environments/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/cli-bindings", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/cli-bindings", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/cli-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/cli-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/cli-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/skills", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/skills", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/skills/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/skills/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/skills/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/mcp-servers", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/mcp-servers", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/mcp-servers/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/mcp-servers/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/mcp-servers/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/knowledge-sources", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/knowledge-sources", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/knowledge-sources/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/knowledge-sources/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/knowledge-sources/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/process-tools", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/process-tools", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/process-tools/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/process-tools/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/process-tools/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/agents", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/agents", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/agents/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/agents/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/agents/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/channel-bindings", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/channel-bindings", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/channel-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/channel-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/channel-bindings/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/webhook-endpoints", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/webhook-endpoints", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/webhook-endpoints/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/webhook-endpoints/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/config/webhook-endpoints/:resource_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/tenant", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/config/tenant", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/validations", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/revisions", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/revisions/:revision_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/runs/:run_id/model-attempts", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/tool-invocations/:invocation_id/logs", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/workspaces", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/workspaces/:workspace_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/schedules", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/schedules", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/schedules/:schedule_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.PATCH("/v1/schedules/:schedule_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.DELETE("/v1/schedules/:schedule_id", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/schedules/:schedule_id/triggers", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/schedules/:schedule_id/firings", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/runs/:run_id/resolutions", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/runs/:run_id/resolutions", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/model-profiles/:resource_id/checks", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/environments/:resource_id/checks", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/mcp-servers/:resource_id/checks", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/knowledge-sources/:resource_id/checks", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/channel-bindings/:resource_id/checks", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.POST("/v1/config/skills/:resource_id/refreshes", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
	h.GET("/v1/config/mcp-servers/:resource_id/tools", func(_ context.Context, c *app.RequestContext) {
		problem(c, &core.Error{Code: "API_RETIRED", Message: "management operations moved to /admin/v1/tenants/{tenant_id}", HTTPStatus: 410})
	})
}
