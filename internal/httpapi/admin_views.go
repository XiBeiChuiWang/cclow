package httpapi

import "github.com/XiBeiChuiWang/cclow/internal/core"

// Management owns these views and can evolve diagnostic fields independently
// from runtime HTTP DTOs. Shared types below are internal domain values only.
type AdminConversationView core.Conversation
type AdminRunView core.Run
type AdminFileView core.InputFile
type AdminArtifactView core.Artifact

func adminPath(p core.Principal, suffix string) string {
	return "/admin/v1/tenants/" + p.TenantID + suffix
}
