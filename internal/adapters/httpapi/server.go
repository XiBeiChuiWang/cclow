package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"gitlab.yosein.com/shawn/cclow/internal/application"
	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gitlab.yosein.com/shawn/cclow/internal/runtime"
)

type Files interface {
	PutFile(context.Context, string, string, string, string, string, io.Reader) (domain.File, error)
	OpenFile(context.Context, string, string, string) (domain.File, io.ReadCloser, error)
	FindFile(context.Context, string, string) (string, domain.File, error)
	PutSkill(context.Context, string, io.Reader) (domain.SkillConfig, error)
	ImportGitHubSkill(context.Context, string, string, string) (domain.SkillConfig, error)
	CheckCLI(context.Context, domain.CLIConfig) error
	InstalledCLISkill(context.Context, string) (domain.SkillConfig, error)
}
type MCP interface {
	Discover(context.Context, string, domain.MCPConfig, string, map[string]string) ([]domain.ToolDefinition, error)
}
type Feishu interface {
	Status(context.Context, string, string) map[string]any
}
type API struct {
	Store       application.Store
	Files       Files
	Secrets     *application.Secrets
	Model       domain.Model
	MCP         MCP
	Feishu      Feishu
	Schedules   *application.ScheduleService
	Users       *application.UserService
	CLIAccounts *application.PersonalCLIAccounts
	Bus         *runtime.Bus
	Ready       func(context.Context) error
	WebRoot     string
	auth        *sessions
	resourceMu  sync.Mutex
}

func (a *API) Register(h *server.Hertz, username, password string, secure bool) {
	a.auth = newSessions(username, password, secure)
	v := h.Group("/v1")
	v.GET("/agents", a.app(a.listAgents))
	v.POST("/conversations", a.app(a.createConversation))
	v.GET("/conversations/:id", a.app(a.getConversation))
	v.GET("/conversations/:id/messages", a.app(a.messages))
	v.POST("/conversations/:id/runs", a.app(a.submit))
	v.GET("/conversations/:id/events", a.app(a.stream))
	v.POST("/conversations/:id/compactions", a.app(a.compact))
	v.POST("/conversations/:id/files", a.app(a.upload))
	v.GET("/runs/:id", a.app(a.run))
	v.POST("/runs/:id/cancel", a.app(a.cancel))
	v.GET("/operations/:id", a.app(a.operation))
	v.GET("/files/:id", a.app(a.file))
	v.GET("/files/:id/content", a.app(a.download))
	h.GET("/healthz", func(_ context.Context, c *app.RequestContext) { c.JSON(200, map[string]string{"status": "alive"}) })
	h.GET("/readyz", func(ctx context.Context, c *app.RequestContext) {
		if a.Ready != nil && a.Ready(ctx) != nil {
			sendError(c, 503, "DATABASE_UNAVAILABLE", "MySQL is unavailable")
			return
		}
		c.JSON(200, map[string]string{"status": "ready"})
	})
	h.GET("/openapi.json", a.openAPI)
	a.registerAdmin(h)
	h.NoRoute(a.static)
}

type handler func(context.Context, *app.RequestContext, domain.Principal) error

func (a *API) app(f handler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		p, e := a.principal(ctx, c)
		if e != nil {
			fail(c, e)
			return
		}
		if e = f(ctx, c, p); e != nil {
			fail(c, e)
		}
	}
}
func sendError(c *app.RequestContext, status int, code, msg string) {
	id := string(c.Response.Header.Peek("X-Request-ID"))
	if id == "" {
		id = runtime.NewID("req")
		c.Response.Header.Set("X-Request-ID", id)
	}
	c.JSON(status, map[string]string{"code": code, "message": msg, "request_id": id})
}
func fail(c *app.RequestContext, e error) {
	switch {
	case errors.Is(e, domain.ErrUserDisabled):
		sendError(c, 403, "USER_DISABLED", "此项目用户已停用")
	case errors.Is(e, domain.ErrUnauthorized):
		c.Response.Header.Set("WWW-Authenticate", "Bearer")
		sendError(c, 401, "UNAUTHORIZED", "Invalid application credential")
	case errors.Is(e, domain.ErrNotFound), errors.Is(e, os.ErrNotExist):
		sendError(c, 404, "NOT_FOUND", "Resource not found")
	case errors.Is(e, domain.ErrConflict):
		sendError(c, 409, "CONFLICT", e.Error())
	case errors.Is(e, domain.ErrInvalid):
		sendError(c, 400, "INVALID_REQUEST", e.Error())
	case errors.Is(e, context.Canceled), errors.Is(e, context.DeadlineExceeded):
		sendError(c, 503, "REQUEST_INTERRUPTED", "Request interrupted")
	default:
		sendError(c, 500, "INTERNAL_ERROR", "The operation failed")
	}
}

var errWritten = errors.New("response already written")

func decode(c *app.RequestContext, dst any) bool {
	body := c.Request.Body()
	if len(body) == 0 || len(body) > 1<<20 {
		sendError(c, 400, "INVALID_BODY", "A JSON request body is required")
		return false
	}
	j := json.NewDecoder(bytes.NewReader(body))
	j.DisallowUnknownFields()
	if e := j.Decode(dst); e != nil {
		sendError(c, 400, "INVALID_BODY", "Invalid request fields or JSON encoding")
		return false
	}
	if e := j.Decode(new(any)); e != io.EOF {
		sendError(c, 400, "INVALID_BODY", "Only one JSON object is accepted")
		return false
	}
	return true
}
func checkKey(c *app.RequestContext) (string, error) {
	key := string(c.GetHeader("Idempotency-Key"))
	if key == "" || len(key) > 128 || strings.TrimSpace(key) != key || strings.ContainsAny(key, ",\t\r\n") {
		return "", fmt.Errorf("%w: valid Idempotency-Key required", domain.ErrInvalid)
	}
	return key, nil
}
func number(s string, zero int64) (int64, error) {
	if s == "" {
		return zero, nil
	}
	v, e := strconv.ParseInt(s, 10, 64)
	if e != nil || v < 0 {
		return 0, domain.ErrInvalid
	}
	return v, nil
}
func pageSize(c *app.RequestContext, maxSize int64) (int, error) {
	n, e := number(c.Query("limit"), 30)
	if e != nil || n < 1 || n > maxSize {
		return 0, domain.ErrInvalid
	}
	return int(n), nil
}
func (a *API) listAgents(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	list, e := a.Store.ListResources(ctx, p.Tenant, "agent")
	if e != nil {
		return e
	}
	out := make([]map[string]any, 0, len(list))
	for _, r := range list {
		if r.Enabled {
			out = append(out, map[string]any{"agent_id": r.ID, "name": r.Name, "version": r.Version})
		}
	}
	c.JSON(200, map[string]any{"items": out})
	return nil
}

type convView struct {
	domain.Conversation
	Cursor string `json:"event_cursor"`
}

func view(v domain.Conversation) convView { return convView{v, cursor(v.ID, v.EventSeq)} }
func (a *API) createConversation(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	var b struct {
		AgentID  string `json:"agent_id"`
		External string `json:"external_context_key"`
	}
	if !decode(c, &b) {
		return nil
	}
	key, e := checkKey(c)
	if e != nil {
		return e
	}
	if !resourceID.MatchString(b.AgentID) || len(b.External) > 256 {
		return domain.ErrInvalid
	}
	v, isNew, e := a.Store.CreateConversation(ctx, p, b.AgentID, b.External, key)
	if e != nil {
		return e
	}
	status := 200
	if isNew {
		status = 201
	}
	c.JSON(status, view(v))
	return nil
}
func (a *API) getConversation(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	v, e := a.Store.GetConversation(ctx, p, c.Param("id"))
	if e != nil {
		return e
	}
	c.JSON(200, view(v))
	return nil
}
func (a *API) messages(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	id := c.Param("id")
	n, e := pageSize(c, 100)
	if e != nil {
		return e
	}
	h, e := number(c.Query("through_seq"), -1)
	if e != nil {
		return e
	}
	s := c.Query("cursor")
	if s != "" {
		_, n, e := parseCursor(id, s)
		if e != nil || n <= 0 {
			return domain.ErrInvalid
		}
		if h < 0 || n < h {
			h = n
		}
	}
	items, e := a.Store.Messages(ctx, p, id, h, n)
	if e != nil {
		return e
	}
	if items == nil {
		items = []domain.Message{}
	}
	next := ""
	if len(items) == n && items[0].Seq > 1 {
		next = cursor(id, items[0].Seq-1)
	}
	c.JSON(200, map[string]any{"items": items, "next_cursor": next, "has_more": next != ""})
	return nil
}

type submission struct {
	Input  domain.Input `json:"input"`
	Tenant string       `json:"tenant_id,omitempty"`
}

func (a *API) submit(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	var b submission
	if !decode(c, &b) {
		return nil
	}
	key, e := checkKey(c)
	if e != nil {
		return e
	}
	if b.Tenant != "" {
		return domain.ErrInvalid
	}
	return a.submitInput(ctx, c, p, c.Param("id"), b.Input, "chat", key)
}
func (a *API) submitInput(ctx context.Context, c *app.RequestContext, p domain.Principal, id string, in domain.Input, kind, key string) error {
	if (strings.TrimSpace(in.Text) == "" && len(in.Attachments) == 0 && kind == "chat") || len(in.Text) > 16<<10 || len(in.Attachments) > 8 {
		return domain.ErrInvalid
	}
	if _, e := a.Store.GetConversation(ctx, p, id); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, att := range in.Attachments {
		if a.Files == nil || seen[att.FileID] || (att.Mode != "" && att.Mode != "model" && att.Mode != "workspace" && att.Mode != "both") {
			return domain.ErrInvalid
		}
		seen[att.FileID] = true
		_, f, e := a.Files.OpenFile(ctx, p.Tenant, id, att.FileID)
		if e != nil {
			return e
		}
		f.Close()
	}
	r, e := a.Store.Submit(ctx, p, id, in, kind, key, nil)
	if e != nil {
		return e
	}
	if kind == "compaction" {
		c.JSON(202, map[string]any{"operation_id": r.ID, "run_id": r.ID, "conversation_id": id, "status": "queued"})
	} else {
		c.JSON(202, map[string]any{"run_id": r.ID, "conversation_id": id, "status": "queued"})
	}
	return nil
}
func (a *API) compact(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	var b struct {
		Focus string `json:"focus"`
	}
	if !decode(c, &b) {
		return nil
	}
	key, e := checkKey(c)
	if e != nil {
		return e
	}
	return a.submitInput(ctx, c, p, c.Param("id"), domain.Input{Text: b.Focus}, "compaction", key)
}
func (a *API) run(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	r, e := a.Store.GetRun(ctx, p, c.Param("id"))
	if e != nil {
		return e
	}
	c.JSON(200, publicRun(r))
	return nil
}
func publicRun(r domain.Run) domain.Run {
	r.Attempts = nil
	r.Tools = nil
	r.Origin = nil
	return r
}
func (a *API) operation(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	r, e := a.Store.GetRun(ctx, p, c.Param("id"))
	if e != nil {
		return e
	}
	if r.Kind != "compaction" {
		return domain.ErrNotFound
	}
	c.JSON(200, map[string]any{"operation_id": r.ID, "run_id": r.ID, "conversation_id": r.ConversationID, "status": r.Status, "compactions": r.Compactions, "error": r.Error})
	return nil
}
func (a *API) cancel(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	r, e := a.Store.Cancel(ctx, p, c.Param("id"))
	if e != nil {
		return e
	}
	c.JSON(200, publicRun(r))
	return nil
}
func (a *API) upload(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	id := c.Param("id")
	if _, e := a.Store.GetConversation(ctx, p, id); e != nil {
		return e
	}
	if a.Files == nil {
		return domain.ErrNotFound
	}
	file, e := c.FormFile("file")
	if e != nil {
		return fmt.Errorf("%w: multipart file is required", domain.ErrInvalid)
	}
	f, e := file.Open()
	if e != nil {
		return e
	}
	defer f.Close()
	out, e := a.Files.PutFile(ctx, p.Tenant, id, filepath.Base(file.Filename), file.Header.Get("Content-Type"), "input", f)
	if e != nil {
		return e
	}
	c.JSON(201, out)
	return nil
}
func (a *API) fileAuth(ctx context.Context, c *app.RequestContext, p domain.Principal) (string, domain.File, error) {
	var f domain.File
	if a.Files == nil {
		return "", f, domain.ErrNotFound
	}
	conv, f, e := a.Files.FindFile(ctx, p.Tenant, c.Param("id"))
	if e != nil {
		return "", f, e
	}
	if _, e = a.Store.GetConversation(ctx, p, conv); e != nil {
		return "", f, e
	}
	return conv, f, nil
}
func (a *API) file(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	_, v, e := a.fileAuth(ctx, c, p)
	if e != nil {
		return e
	}
	c.JSON(200, v)
	return nil
}
func (a *API) download(ctx context.Context, c *app.RequestContext, p domain.Principal) error {
	conv, v, e := a.fileAuth(ctx, c, p)
	if e != nil {
		return e
	}
	_, body, e := a.Files.OpenFile(ctx, p.Tenant, conv, v.ID)
	if e != nil {
		return e
	}
	contentType := v.MIME
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Response.Header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": v.Name}))
	c.Response.Header.Set("X-Content-Type-Options", "nosniff")
	c.Response.Header.Set("Cache-Control", "private, no-store")
	c.SetContentType(contentType)
	c.Response.SetBodyStream(body, int(v.Size))
	return nil
}
func (a *API) static(_ context.Context, c *app.RequestContext) {
	uri := string(c.Path())
	if strings.HasPrefix(uri, "/v1/") || strings.HasPrefix(uri, "/admin/v1") || a.WebRoot == "" || (string(c.Method()) != "GET" && string(c.Method()) != "HEAD") {
		sendError(c, 404, "NOT_FOUND", "Resource not found")
		return
	}
	name := "index.html"
	if strings.HasPrefix(uri, "/assets/") {
		tail := strings.TrimPrefix(uri, "/assets/")
		if tail == "" || filepath.Base(tail) != tail {
			sendError(c, 404, "NOT_FOUND", "Resource not found")
			return
		}
		name = filepath.Join("assets", tail)
	}
	raw, e := os.ReadFile(filepath.Join(a.WebRoot, name))
	if e != nil {
		sendError(c, 404, "CONSOLE_NOT_BUILT", "Build the management console with npm run build")
		return
	}
	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Response.Header.Set("X-Content-Type-Options", "nosniff")
	if name == "index.html" {
		c.Response.Header.Set("Cache-Control", "no-store")
		c.Response.Header.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
	}
	c.Data(200, ct, raw)
}

var resourceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,47}$`)

func validEndpoint(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Host != "" && u.User == nil && u.Fragment == "" && (u.Scheme == "https" || u.Scheme == "http")
}
