package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"strconv"
	"strings"
	"time"
)

var configCollections = []string{"model-profiles", "secrets", "environments", "cli-bindings", "skills", "mcp-servers", "knowledge-sources", "process-tools", "agents", "channel-bindings", "webhook-endpoints"}

func (a *api) registerControl(h *server.Hertz) {
	for _, path := range []string{"/admin/v1/tenants", "/admin/v1/tenants/:tenant_id"} {
		h.GET(path, a.wrap(a.tenantControl))
	}
	h.POST("/admin/v1/tenants", a.wrap(a.tenantControl))
	h.PATCH("/admin/v1/tenants/:tenant_id", a.wrap(a.tenantControl))
	h.GET("/admin/v1/openapi.json", a.wrap(func(_ context.Context, c *app.RequestContext, _ core.Principal) error {
		c.Response.Header.SetContentType("application/json")
		c.Response.SetBody(apicontractBytes())
		return nil
	}))
	for _, path := range []string{"/admin/v1/tenants/:tenant_id/access-keys", "/admin/v1/tenants/:tenant_id/access-keys/:key_id"} {
		h.GET(path, a.wrap(a.accessKeys))
	}
	h.POST("/admin/v1/tenants/:tenant_id/access-keys", a.wrap(a.accessKeys))
	h.POST("/admin/v1/tenants/:tenant_id/access-keys/:key_id/rotations", a.wrap(a.accessKeys))
	h.POST("/admin/v1/tenants/:tenant_id/access-keys/:key_id/revocations", a.wrap(a.accessKeys))
	h.GET("/v1/config/tenant", a.wrap(a.tenantControl))
	h.PATCH("/v1/config/tenant", a.wrap(a.tenantControl))
	h.GET("/v1/config/revisions", a.wrap(a.revisions))
	h.GET("/v1/config/revisions/:revision_id", a.wrap(a.revisions))
	h.POST("/v1/config/validations", a.wrap(a.validateConfig))
	for _, kind := range configCollections {
		kind := kind
		fn := a.wrap(func(ctx context.Context, c *app.RequestContext, p core.Principal) error {
			return a.configResource(ctx, c, p, kind)
		})
		base := "/v1/config/" + kind
		h.GET(base, fn)
		h.POST(base, fn)
		h.GET(base+"/:resource_id", fn)
		h.PATCH(base+"/:resource_id", fn)
		h.DELETE(base+"/:resource_id", fn)
	}
}
func (a *api) management() error {
	if a.controlErr != nil {
		return &core.Error{Code: "MANAGEMENT_UNAVAILABLE", Message: "management initialization failed", HTTPStatus: 503}
	}
	if a.control == nil {
		return &core.Error{Code: "MANAGEMENT_UNAVAILABLE", Message: "management persistence unavailable", HTTPStatus: 503}
	}
	return nil
}
func resourceView(r core.ControlResource) map[string]any {
	out := map[string]any{}
	json.Unmarshal(r.Body, &out)
	out["id"] = r.ID
	out["tenant_id"] = r.TenantID
	out["revision_id"] = r.RevisionID
	out["version"] = r.Version
	out["retired"] = r.Retired
	out["created_at"] = r.CreatedAt
	out["updated_at"] = r.UpdatedAt
	if r.Kind == "skills" {
		delete(out, "path")
		out["source"] = "managed"
	}
	return out
}
func resourceVersion(c *app.RequestContext) (int64, error) {
	v := string(c.Request.Header.Peek("If-Match"))
	if v == "" {
		return 0, core.Precondition(true)
	}
	if len(v) < 4 || !strings.HasPrefix(v, "\"v") || !strings.HasSuffix(v, "\"") {
		return 0, core.Precondition(false)
	}
	n, e := strconv.ParseInt(v[2:len(v)-1], 10, 64)
	if e != nil || n < 1 {
		return 0, core.Precondition(false)
	}
	return n, nil
}
func mergePatch(base, patch json.RawMessage) (json.RawMessage, error) {
	var b, p map[string]json.RawMessage
	if json.Unmarshal(base, &b) != nil || json.Unmarshal(patch, &p) != nil || p == nil {
		return nil, core.Invalid("INVALID_PATCH", "JSON merge patch object required")
	}
	for k, v := range p {
		if k == "id" {
			if old, ok := b[k]; ok && string(old) != string(v) {
				return nil, core.Invalid("IMMUTABLE_ID", "resource identity cannot change")
			}
		}
		if string(v) == "null" {
			delete(b, k)
		} else if len(v) > 0 && v[0] == '{' {
			old, ok := b[k]
			if !ok || len(old) == 0 || old[0] != '{' {
				old = json.RawMessage(`{}`)
			}
			merged, e := mergePatch(old, v)
			if e != nil {
				return nil, e
			}
			b[k] = merged
		} else {
			b[k] = v
		}
	}
	raw, _ := json.Marshal(b)
	return raw, nil
}
func rawObject(c *app.RequestContext) ([]byte, error) {
	var object map[string]json.RawMessage
	if e := body(c, &object); e != nil {
		return nil, e
	}
	return append([]byte{}, c.Request.Body()...), nil
}
func (a *api) configResource(ctx context.Context, c *app.RequestContext, p core.Principal, kind string) error {
	if e := a.management(); e != nil {
		return e
	}
	id := c.Param("resource_id")
	method := string(c.Method())
	if method == "GET" {
		if id != "" {
			r, e := a.control.Get(ctx, p.TenantID, kind, id)
			if e != nil {
				return e
			}
			c.Response.Header.Set("ETag", control.ETag(r))
			view, e := a.managedResourceView(ctx, r)
			if e != nil {
				return e
			}
			writeJSON(c, 200, view)
			return nil
		}
		all, e := a.control.Store.ListResources(ctx, p.TenantID)
		if e != nil {
			return e
		}
		items := []core.ControlResource{}
		for _, r := range all {
			if r.Kind == kind && !r.Retired {
				items = append(items, r)
			}
		}
		return controlPage(c, items, func(r core.ControlResource) (map[string]any, error) { return a.managedResourceView(ctx, r) })
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	var raw []byte
	fingerprint := sha256.Sum256(append([]byte(method+"\x00"+string(c.Request.Header.Peek("If-Match"))), c.Request.Body()...))
	if method != "POST" {
		if replayed, e := a.replayControl(ctx, c, p, kind, id, key, fingerprint[:]); e != nil || replayed {
			return e
		}
	}
	expected := int64(0)
	if method == "POST" {
		raw, e = rawObject(c)
		if e != nil {
			return e
		}
		var object struct {
			ID string `json:"id"`
		}
		json.Unmarshal(raw, &object)
		id = object.ID
		if id == "" {
			id = "res_" + hash([]byte(p.TenantID + ":" + p.SubjectID + ":" + kind + ":" + key))[:24]
		}
	} else {
		expected, e = resourceVersion(c)
		if e != nil {
			return e
		}
		old, e := a.control.Store.GetResource(ctx, p.TenantID, kind, id)
		if e != nil {
			return e
		}
		raw = old.Body
		if method == "PATCH" {
			if !strings.HasPrefix(strings.ToLower(string(c.Request.Header.ContentType())), "application/merge-patch+json") {
				return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/merge-patch+json required", HTTPStatus: 415}
			}
			raw, e = mergePatch(raw, c.Request.Body())
			if e != nil {
				return e
			}
		}
	}
	if method == "POST" {
		if replayed, e := a.replayControl(ctx, c, p, kind, id, key, fingerprint[:]); e != nil || replayed {
			return e
		}
	}
	result, replay, e := a.control.Mutate(ctx, p, kind, id, raw, expected, method == "DELETE", key, fingerprint[:])
	if e != nil {
		return e
	}
	if replay {
		c.Response.Header.Set("Idempotency-Replayed", "true")
	}
	c.Response.Header.Set("ETag", control.ETag(result))
	if method == "DELETE" {
		c.SetStatusCode(204)
	} else {
		status := 200
		if method == "POST" {
			status = 201
			c.Response.Header.Set("Location", "/v1/config/"+kind+"/"+id)
		}
		writeJSON(c, status, resourceView(result))
	}
	return nil
}
func controlPage(c *app.RequestContext, all []core.ControlResource, views ...func(core.ControlResource) (map[string]any, error)) error {
	n, e := limit(c)
	if e != nil {
		return e
	}
	after := c.Query("cursor")
	start := 0
	if after != "" {
		found := false
		for i, r := range all {
			if r.ID == after {
				start = i + 1
				found = true
				break
			}
		}
		if !found {
			return core.Invalid("INVALID_CURSOR", "cursor does not match this collection")
		}
	}
	end := min(start+n, len(all))
	out := []map[string]any{}
	for _, r := range all[start:end] {
		v := resourceView(r)
		if len(views) > 0 {
			var e error
			v, e = views[0](r)
			if e != nil {
				return e
			}
		}
		out = append(out, v)
	}
	next := ""
	if end < len(all) {
		next = all[end-1].ID
	}
	writeJSON(c, 200, core.Page[map[string]any]{Items: out, NextCursor: next, HasMore: next != ""})
	return nil
}
func (a *api) tenantControl(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	id := c.Param("tenant_id")
	admin := strings.HasPrefix(string(c.Path()), "/admin/")
	method := string(c.Method())
	if !admin {
		id = p.TenantID
	}
	if method == "GET" {
		if id != "" {
			r, e := a.control.Get(ctx, id, "tenant", id)
			if e != nil {
				return e
			}
			c.Response.Header.Set("ETag", control.ETag(r))
			writeJSON(c, 200, resourceView(r))
			return nil
		}
		ids, e := a.control.Store.ControlTenantIDs(ctx)
		if e != nil {
			return e
		}
		all := []core.ControlResource{}
		for _, id := range ids {
			r, e := a.control.Get(ctx, id, "tenant", id)
			if e != nil {
				return e
			}
			all = append(all, r)
		}
		return controlPage(c, all)
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	expected := int64(0)
	var raw []byte
	if method == "POST" {
		raw, e = rawObject(c)
		if e != nil {
			return e
		}
		var in struct {
			ID string `json:"id"`
		}
		json.Unmarshal(raw, &in)
		id = in.ID
		if id == "" {
			return core.Invalid("TENANT_ID_REQUIRED", "tenant id is required")
		}
	} else {
		expected, e = resourceVersion(c)
		if e != nil {
			return e
		}
		if !strings.HasPrefix(string(c.Request.Header.ContentType()), "application/merge-patch+json") {
			return &core.Error{Code: "UNSUPPORTED_MEDIA_TYPE", Message: "application/merge-patch+json required", HTTPStatus: 415}
		}
		old, e := a.control.Get(ctx, id, "tenant", id)
		if e != nil {
			return e
		}
		raw, e = mergePatch(old.Body, c.Request.Body())
		if e != nil {
			return e
		}
	}
	if !admin {
		var patch map[string]json.RawMessage
		json.Unmarshal(c.Request.Body(), &patch)
		for _, field := range []string{"id", "enabled", "limits"} {
			if _, ok := patch[field]; ok {
				return core.Forbidden()
			}
		}
	}
	p.TenantID = id
	requestHash := sha256.Sum256(append([]byte(method+string(c.Request.Header.Peek("If-Match"))), c.Request.Body()...))
	result, replay, e := a.control.Mutate(ctx, p, "tenant", id, raw, expected, false, key, requestHash[:])
	if e != nil {
		return e
	}
	if replay {
		c.Response.Header.Set("Idempotency-Replayed", "true")
	}
	c.Response.Header.Set("ETag", control.ETag(result))
	status := 200
	if method == "POST" {
		status = 201
	}
	writeJSON(c, status, resourceView(result))
	return nil
}
func (a *api) revisions(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	all, e := a.control.Store.ListResourceRevisions(ctx, p.TenantID, c.Query("resource_kind"), c.Query("resource_id"))
	if e != nil {
		return e
	}
	if id := c.Param("revision_id"); id != "" {
		for _, r := range all {
			if r.RevisionID == id {
				writeJSON(c, 200, resourceView(r))
				return nil
			}
		}
		return core.NotFound()
	}
	for i := range all {
		all[i].ID = all[i].RevisionID
	}
	return controlPage(c, all)
}
func (a *api) validateConfig(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	var in struct{}
	if e := body(c, &in); e != nil {
		return e
	}
	if _, e := a.control.Snapshot(ctx); e != nil {
		return e
	}
	writeJSON(c, 200, map[string]any{"valid": true, "tenant_id": p.TenantID, "checks": []string{"schema", "references", "limits", "managed_paths"}})
	return nil
}
func (a *api) accessKeys(ctx context.Context, c *app.RequestContext, p core.Principal) error {
	if e := a.management(); e != nil {
		return e
	}
	tenant, id := c.Param("tenant_id"), c.Param("key_id")
	if _, e := a.control.Get(ctx, tenant, "tenant", tenant); e != nil {
		return e
	}
	if string(c.Method()) == "GET" {
		if id != "" {
			key, e := a.control.Store.GetCredential(ctx, tenant, id)
			if e != nil {
				return e
			}
			writeJSON(c, 200, key)
			return nil
		}
		keys, e := a.control.Store.ListCredentials(ctx, tenant)
		if e != nil {
			return e
		}
		writeJSON(c, 200, core.Page[core.AccessCredential]{Items: keys})
		return nil
	}
	key, e := commandKey(c)
	if e != nil {
		return e
	}
	if strings.HasSuffix(string(c.Path()), "/revocations") {
		var in struct{}
		if e = body(c, &in); e != nil {
			return e
		}
		out, e := a.control.Store.RevokeCredential(ctx, tenant, id)
		if e != nil {
			return e
		}
		writeJSON(c, 200, out)
		return nil
	}
	if a.control.Vault == nil {
		return core.Invalid("VAULT_NOT_CONFIGURED", "deployment master key is required to issue credentials")
	}
	var in struct {
		SubjectID         string     `json:"subject_id"`
		Purpose           string     `json:"purpose"`
		AllowedAgentIDs   []string   `json:"allowed_agent_ids,omitempty"`
		AllowedBindingIDs []string   `json:"allowed_binding_ids,omitempty"`
		ExpiresAt         *time.Time `json:"expires_at,omitempty"`
		GraceSeconds      int        `json:"grace_seconds,omitempty"`
	}
	if e = body(c, &in); e != nil {
		return e
	}
	var previous core.AccessCredential
	if id != "" {
		previous, e = a.control.Store.GetCredential(ctx, tenant, id)
		if e != nil {
			return e
		}
		if in.SubjectID != "" && in.SubjectID != previous.SubjectID || in.Purpose != "" && in.Purpose != previous.Purpose {
			return core.Invalid("IMMUTABLE_IDENTITY", "rotation cannot change identity or purpose")
		}
		in.SubjectID = previous.SubjectID
		in.Purpose = previous.Purpose
		in.AllowedAgentIDs = previous.AllowedAgentIDs
		in.AllowedBindingIDs = previous.AllowedBindingIDs
	}
	if !config.ValidID(in.SubjectID) || in.Purpose != core.PurposeAppRuntime && in.Purpose != core.PurposeTenantConfig || in.GraceSeconds < 0 || in.GraceSeconds > 86400 || in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return core.Invalid("INVALID_CREDENTIAL", "invalid credential fields")
	}
	if in.Purpose == core.PurposeTenantConfig && (in.AllowedAgentIDs != nil || in.AllowedBindingIDs != nil) {
		return core.Invalid("INVALID_CREDENTIAL_SCOPE", "tenant_config credentials cannot be constrained to runtime resources")
	}
	live, e := a.control.Snapshot(ctx)
	if e != nil {
		return e
	}
	for _, t := range live.Tenants {
		if t.ID != tenant {
			continue
		}
		for _, wanted := range in.AllowedAgentIDs {
			found := false
			for _, v := range t.Agents {
				if v.ID == wanted {
					found = true
				}
			}
			if !found {
				return core.Invalid("INVALID_CREDENTIAL_SCOPE", "unknown allowed Agent")
			}
		}
		for _, wanted := range in.AllowedBindingIDs {
			found := false
			for _, v := range t.Bindings {
				if v.ID == wanted {
					found = true
				}
			}
			if !found {
				return core.Invalid("INVALID_CREDENTIAL_SCOPE", "unknown allowed binding")
			}
		}
	}
	bytes := make([]byte, 32)
	if _, e = rand.Read(bytes); e != nil {
		return e
	}
	clear := "ck_" + base64.RawURLEncoding.EncodeToString(bytes)
	digest := sha256.Sum256([]byte(clear))
	credential := core.AccessCredential{ID: core.NewID("key"), TenantID: tenant, SubjectID: in.SubjectID, Purpose: in.Purpose, AllowedAgentIDs: in.AllowedAgentIDs, AllowedBindingIDs: in.AllowedBindingIDs, ExpiresAt: in.ExpiresAt, Digest: digest[:]}
	credential.Cipher, e = a.control.Vault.Seal(tenant, credential.ID, 1, "access-key", []byte(clear))
	if e != nil {
		return e
	}
	p.TenantID = tenant
	requestHash := sha256.Sum256(c.Request.Body())
	out, replay, e := a.control.Store.IssueCredential(ctx, p, credential, key, requestHash[:], id, time.Duration(in.GraceSeconds)*time.Second)
	if e != nil {
		return e
	}
	clearBytes, e := a.control.Vault.Open(tenant, out.ID, 1, "access-key", out.Cipher)
	if e != nil {
		return e
	}
	if replay {
		c.Response.Header.Set("Idempotency-Replayed", "true")
	}
	writeJSON(c, 201, map[string]any{"credential": out, "key": string(clearBytes)})
	return nil
}
func purposeAllows(purpose, path, method string, p core.Principal) bool {
	if strings.HasPrefix(path, "/admin/") || path == "/metrics" {
		return purpose == core.PurposePlatform
	}
	if purpose == core.PurposePlatform {
		return false
	}
	management := strings.HasPrefix(path, "/v1/config/") || strings.HasPrefix(path, "/v1/schedules") || strings.HasPrefix(path, "/v1/deliveries") || strings.HasPrefix(path, "/v1/workspaces") || path == "/v1/operations" || strings.HasSuffix(path, "/model-attempts") || strings.HasSuffix(path, "/logs") || strings.HasSuffix(path, "/resolutions")
	if management {
		return purpose == core.PurposeTenantConfig && (!strings.HasPrefix(path, "/v1/config/") || p.AllowedAgentIDs == nil && p.AllowedBindingIDs == nil)
	}
	return purpose == core.PurposeTenantConfig || purpose == core.PurposeAppRuntime
}

func (a *api) replayControl(ctx context.Context, c *app.RequestContext, p core.Principal, kind, id, key string, hash []byte) (bool, error) {
	raw, found, e := a.control.Store.LookupRequest(ctx, p, "control:"+kind+":"+id, key, hash)
	if e != nil || !found {
		return false, e
	}
	var r core.ControlResource
	if e = json.Unmarshal(raw, &r); e != nil {
		return false, e
	}
	c.Response.Header.Set("Idempotency-Replayed", "true")
	c.Response.Header.Set("ETag", control.ETag(r))
	status := 200
	switch string(c.Method()) {
	case "POST":
		status = 201
	case "DELETE":
		c.SetStatusCode(204)
		return true, nil
	}
	writeJSON(c, status, resourceView(r))
	return true, nil
}
