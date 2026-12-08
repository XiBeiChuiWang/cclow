package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

type adminHandler func(context.Context, *app.RequestContext) error

func admin(f adminHandler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		if e := f(ctx, c); e != nil && e != errWritten {
			fail(c, e)
		}
	}
}
func (a *API) registerAdmin(h *server.Hertz) {
	h.POST("/admin/v1/session", func(_ context.Context, c *app.RequestContext) { a.auth.login(c) })
	g := h.Group("/admin/v1", a.auth.check)
	g.GET("/session", func(_ context.Context, c *app.RequestContext) {
		v, _ := a.auth.get(c)
		c.JSON(200, map[string]string{"csrf_token": v.csrf, "username": a.auth.user})
	})
	g.DELETE("/session", func(_ context.Context, c *app.RequestContext) {
		a.auth.mu.Lock()
		delete(a.auth.values, string(c.Cookie(cookieName)))
		a.auth.mu.Unlock()
		c.SetCookie(cookieName, "", -1, "/admin/v1", "", protocol.CookieSameSiteStrictMode, a.auth.secure, true)
		c.SetStatusCode(204)
	})
	g.GET("/resources", admin(a.resources))
	g.POST("/resources", admin(a.saveResource))
	g.DELETE("/resources", admin(a.deleteResource))
	g.GET("/keys", admin(a.keys))
	g.POST("/keys", admin(a.issueKey))
	g.DELETE("/keys/:id", admin(a.revokeKey))
	g.POST("/check", admin(a.checkResource))
	g.POST("/models/test", admin(a.modelProbe))
	g.POST("/skills/preview", admin(a.skillPreview))
	g.POST("/skills/preview-github", admin(a.gitHubSkillPreview))
	g.POST("/skills/preview-installed", admin(a.installedSkillPreview))
	g.GET("/runs", admin(a.adminRuns))
	g.GET("/runs/:id", admin(a.adminRun))
	g.POST("/runs/:id/cancel", admin(a.adminCancel))
	g.POST("/runs/:id/resolve", admin(a.resolve))
	g.GET("/run-conversations", admin(a.adminRunConversations))
	g.GET("/run-conversations/:id", admin(a.adminRunConversation))
	g.GET("/run-conversations/:id/messages", admin(a.adminRunConversationMessages))
	g.GET("/run-conversations/:id/runs", admin(a.adminRunConversationRuns))
	g.GET("/files/:id/content", admin(a.adminDownload))
	g.GET("/feishu/:id/status", admin(a.feishuStatus))
	g.GET("/deliveries", admin(a.adminDeliveries))
	g.POST("/deliveries/:id/retry", admin(a.adminRetryDelivery))
	g.GET("/schedules", admin(a.listSchedules))
	g.POST("/schedules", admin(a.saveSchedule))
	g.DELETE("/schedules/:id", admin(a.deleteSchedule))
	g.POST("/schedules/preview", admin(a.previewSchedule))
	g.GET("/schedules/:id/firings", admin(a.scheduleFirings))
	g.POST("/schedules/:id/run", admin(a.trialSchedule))
	g.GET("/users", admin(a.listProjectUsers))
	g.PUT("/users/:id", admin(a.setProjectUserStatus))
	g.GET("/users/:id/authorizations", admin(a.listUserAuthorizations))
	g.POST("/users/:id/authorizations/:account_id/revoke", admin(a.revokeUserAuthorization))
	g.GET("/debug/conversations", admin(a.debugList))
	g.POST("/debug/conversations", admin(a.debugCreate))
	g.GET("/debug/conversations/:id", admin(func(ctx context.Context, c *app.RequestContext) error {
		return a.getConversation(ctx, c, a.debug(c.Query("tenant_id")))
	}))
	g.GET("/debug/conversations/:id/messages", admin(func(ctx context.Context, c *app.RequestContext) error {
		return a.messages(ctx, c, a.debug(c.Query("tenant_id")))
	}))
	g.GET("/debug/conversations/:id/events", admin(func(ctx context.Context, c *app.RequestContext) error {
		return a.stream(ctx, c, a.debug(c.Query("tenant_id")))
	}))
	g.POST("/debug/conversations/:id/runs", admin(a.debugSubmit))
	g.POST("/debug/conversations/:id/compact", admin(a.debugCompact))
	g.POST("/debug/conversations/:id/files", admin(func(ctx context.Context, c *app.RequestContext) error {
		return a.upload(ctx, c, a.debug(c.Query("tenant_id")))
	}))
}
func mask(r domain.Resource) domain.Resource {
	if r.Kind == "secret" {
		r.Data = json.RawMessage(`{"configured":true}`)
	}
	return application.WithoutResourceCiphertexts(r)
}
func (a *API) resources(ctx context.Context, c *app.RequestContext) error {
	t, k := c.Query("tenant_id"), c.Query("kind")
	if !knownKind(k) {
		return domain.ErrInvalid
	}
	rows, e := a.Store.ListResources(ctx, t, k)
	if e != nil {
		return e
	}
	if rows == nil {
		rows = []domain.Resource{}
	}
	for i, r := range rows {
		rows[i] = mask(r)
	}
	c.JSON(200, map[string]any{"items": rows})
	return nil
}
func (a *API) saveResource(ctx context.Context, c *app.RequestContext) error {
	var request struct {
		domain.Resource
		Credentials application.ResourceCredentials `json:"credentials"`
	}
	if !decode(c, &request) {
		return nil
	}
	r := application.WithoutResourceCiphertexts(request.Resource)
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		r.Name = r.ID
	}
	if len(r.Name) > 250 || !knownKind(r.Kind) || !resourceID.MatchString(r.ID) || r.Tenant != "" && !resourceID.MatchString(r.Tenant) || r.Version < 0 {
		return domain.ErrInvalid
	}
	var data map[string]json.RawMessage
	if e := json.Unmarshal(r.Data, &data); e != nil || data == nil {
		return domain.ErrInvalid
	}
	if r.Tenant != "" {
		t, e := a.Store.GetResource(ctx, "", "tenant", r.Tenant, 0)
		if e != nil {
			return e
		}
		if !t.Enabled {
			return fmt.Errorf("%w: project disabled", domain.ErrInvalid)
		}
	}
	a.resourceMu.Lock()
	defer a.resourceMu.Unlock()
	if a.Secrets != nil {
		if e := a.Secrets.BindResource(ctx, &r, request.Credentials); e != nil {
			return e
		}
	} else if !request.Credentials.Empty() {
		return invalid("credential configuration unavailable")
	}
	if e := a.validateResource(ctx, &r); e != nil {
		return e
	}
	v, e := a.Store.PutResource(ctx, r, r.Version)
	if e != nil {
		return e
	}
	_ = a.Store.Audit(ctx, a.auth.user, r.Tenant, r.Kind+":"+r.ID, fmt.Sprintf("saved version %d", v.Version))
	status := 200
	if r.Version == 0 {
		status = 201
	}
	c.JSON(status, mask(v))
	return nil
}
func (a *API) keys(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	catalog, ok := a.Store.(interface {
		ListKeys(context.Context, string) ([]domain.AppKey, error)
	})
	if !ok {
		return domain.ErrNotFound
	}
	keys, e := catalog.ListKeys(ctx, t)
	if e != nil {
		return e
	}
	if keys == nil {
		keys = []domain.AppKey{}
	}
	c.JSON(200, map[string]any{"items": keys})
	return nil
}
func (a *API) issueKey(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant string `json:"tenant_id"`
		App    string `json:"application_id"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) || !resourceID.MatchString(b.App) {
		return domain.ErrInvalid
	}
	t, e := a.Store.GetResource(ctx, "", "tenant", b.Tenant, 0)
	if e != nil {
		return e
	}
	if !t.Enabled {
		return domain.ErrInvalid
	}
	k, e := a.Store.NewKey(ctx, b.Tenant, b.App)
	if e != nil {
		return e
	}
	_ = a.Store.Audit(ctx, a.auth.user, b.Tenant, "key:"+b.App, "issued")
	c.JSON(201, map[string]string{"key": k})
	return nil
}
func (a *API) revokeKey(ctx context.Context, c *app.RequestContext) error {
	t, id := c.Query("tenant_id"), c.Param("id")
	if !resourceID.MatchString(t) || !resourceID.MatchString(id) {
		return domain.ErrInvalid
	}
	if e := a.Store.RevokeKey(ctx, t, id); e != nil {
		return e
	}
	_ = a.Store.Audit(ctx, a.auth.user, t, "key:"+id, "revoked")
	c.SetStatusCode(204)
	return nil
}
func (a *API) skillPreview(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if t != "" && !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	f, e := c.FormFile("file")
	if e != nil {
		return fmt.Errorf("%w: attach a SKILL.md or ZIP", domain.ErrInvalid)
	}
	b, e := f.Open()
	if e != nil {
		return e
	}
	defer b.Close()
	v, e := a.Files.PutSkill(ctx, f.Filename, b)
	if e != nil {
		return fmt.Errorf("%w: %s", domain.ErrInvalid, e.Error())
	}
	c.JSON(200, v)
	return nil
}
func (a *API) installedSkillPreview(ctx context.Context, c *app.RequestContext) error {
	var body struct {
		Directory string `json:"directory"`
	}
	if !decode(c, &body) {
		return nil
	}
	if a.Files == nil || !resourceID.MatchString(body.Directory) {
		return domain.ErrInvalid
	}
	skill, e := a.Files.InstalledCLISkill(ctx, body.Directory)
	if e != nil {
		return e
	}
	c.JSON(200, skill)
	return nil
}

func (a *API) gitHubSkillPreview(ctx context.Context, c *app.RequestContext) error {
	tenant := c.Query("tenant_id")
	if a.Files == nil || tenant != "" && !resourceID.MatchString(tenant) {
		return domain.ErrInvalid
	}
	var input struct {
		Repository string `json:"repository"`
		Ref        string `json:"ref"`
		Directory  string `json:"directory"`
	}
	if !decode(c, &input) {
		return nil
	}
	skill, err := a.Files.ImportGitHubSkill(ctx, input.Repository, input.Ref, input.Directory)
	if err != nil {
		return err
	}
	c.JSON(200, skill)
	return nil
}

func (a *API) adminRuns(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	out, e := a.Store.ListRuns(ctx, t, 100)
	if e != nil {
		return e
	}
	if out == nil {
		out = []domain.Run{}
	}
	c.JSON(200, map[string]any{"items": out})
	return nil
}
func (a *API) adminRun(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	r, e := a.Store.GetRun(ctx, domain.Principal{Tenant: t}, c.Param("id"))
	if e != nil {
		return e
	}
	c.JSON(200, r)
	return nil
}
func (a *API) adminCancel(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant string `json:"tenant_id"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) {
		return domain.ErrInvalid
	}
	v, e := a.Store.Cancel(ctx, domain.Principal{Tenant: b.Tenant}, c.Param("id"))
	if e != nil {
		return e
	}
	_ = a.Store.Audit(ctx, a.auth.user, b.Tenant, "run:"+v.ID, "cancel requested")
	c.JSON(200, v)
	return nil
}
func (a *API) resolve(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant  string `json:"tenant_id"`
		CallID  string `json:"call_id"`
		Outcome string `json:"outcome"`
		Result  string `json:"result"`
		Reason  string `json:"reason"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) || b.CallID == "" || strings.TrimSpace(b.Reason) == "" || (b.Outcome != "succeeded" && b.Outcome != "failed" && b.Outcome != "success" && b.Outcome != "failure") {
		return domain.ErrInvalid
	}
	r, e := a.Store.Resolve(ctx, b.Tenant, c.Param("id"), b.CallID, domain.Resolution{Outcome: b.Outcome, Reason: strings.TrimSpace(b.Reason), Result: b.Result, Actor: a.auth.user})
	if e != nil {
		return e
	}
	c.JSON(200, r)
	return nil
}
func (a *API) adminDownload(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	return a.download(ctx, c, domain.Principal{Tenant: t})
}
func (a *API) feishuStatus(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	if _, e := a.Store.GetResource(ctx, t, "feishu", c.Param("id"), 0); e != nil {
		return e
	}
	if a.Feishu == nil {
		c.JSON(200, map[string]any{"connected": false})
		return nil
	}
	c.JSON(200, a.Feishu.Status(ctx, t, c.Param("id")))
	return nil
}

type deliveryMonitor interface {
	LookupDelivery(context.Context, string, string) (application.Delivery, error)
	RetryDelivery(context.Context, string, string) error
	ListDeliveries(context.Context, string, int) ([]application.Delivery, error)
}

func (a *API) adminDeliveries(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	m, ok := a.Store.(deliveryMonitor)
	if !ok {
		return domain.ErrNotFound
	}
	rows, e := m.ListDeliveries(ctx, t, 100)
	if e != nil {
		return e
	}
	if rows == nil {
		rows = []application.Delivery{}
	}
	c.JSON(200, map[string]any{"items": rows})
	return nil
}
func (a *API) adminRetryDelivery(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant string `json:"tenant_id"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) {
		return domain.ErrInvalid
	}
	m, ok := a.Store.(deliveryMonitor)
	if !ok {
		return domain.ErrNotFound
	}
	d, e := m.LookupDelivery(ctx, b.Tenant, c.Param("id"))
	if e != nil {
		return e
	}
	if d.State != "failed" {
		return fmt.Errorf("%w: only confirmed failed delivery can be retried", domain.ErrConflict)
	}
	if e = m.RetryDelivery(ctx, b.Tenant, d.ID); e != nil {
		return e
	}
	_ = a.Store.Audit(ctx, a.auth.user, b.Tenant, "delivery:"+d.ID, "retry")
	c.JSON(202, map[string]string{"status": "queued"})
	return nil
}
func (a *API) debug(t string) domain.Principal {
	return domain.Principal{Tenant: t, App: "debug:" + a.auth.user}
}
func (a *API) debugList(ctx context.Context, c *app.RequestContext) error {
	t := c.Query("tenant_id")
	if !resourceID.MatchString(t) {
		return domain.ErrInvalid
	}
	rows, e := a.Store.ListConversations(ctx, t, 100)
	if e != nil {
		return e
	}
	out := make([]convView, 0, len(rows))
	for _, v := range rows {
		if v.App == a.debug(t).App {
			out = append(out, view(v))
		}
	}
	c.JSON(200, map[string]any{"items": out})
	return nil
}
func (a *API) debugCreate(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant  string `json:"tenant_id"`
		AgentID string `json:"agent_id"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) || !resourceID.MatchString(b.AgentID) {
		return domain.ErrInvalid
	}
	v, _, e := a.Store.CreateConversation(ctx, a.debug(b.Tenant), b.AgentID, "", runtime.NewID("idem"))
	if e != nil {
		return e
	}
	c.JSON(201, view(v))
	return nil
}
func (a *API) debugSubmit(ctx context.Context, c *app.RequestContext) error {
	var b submission
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) {
		return domain.ErrInvalid
	}
	k := string(c.GetHeader("Idempotency-Key"))
	if k == "" {
		k = runtime.NewID("idem")
	}
	return a.submitInput(ctx, c, a.debug(b.Tenant), c.Param("id"), b.Input, "chat", k)
}
func (a *API) debugCompact(ctx context.Context, c *app.RequestContext) error {
	var b struct {
		Tenant string `json:"tenant_id"`
		Focus  string `json:"focus"`
	}
	if !decode(c, &b) {
		return nil
	}
	if !resourceID.MatchString(b.Tenant) {
		return domain.ErrInvalid
	}
	return a.submitInput(ctx, c, a.debug(b.Tenant), c.Param("id"), domain.Input{Text: b.Focus}, "compaction", runtime.NewID("idem"))
}
