// Package httpapi adapts the durable runtime to the public Hertz API.
package httpapi

import (
	"context"
	"encoding/json"
	apicontract "github.com/XiBeiChuiWang/cclow/docs/api"
	"github.com/XiBeiChuiWang/cclow/internal/agent"
	"github.com/XiBeiChuiWang/cclow/internal/application"
	"github.com/XiBeiChuiWang/cclow/internal/auth"
	"github.com/XiBeiChuiWang/cclow/internal/channel"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	hzconfig "github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/network/standard"
	"net/http"
	"os"
	"strings"
	"time"
)

type dependencies struct {
	control    *control.Manager
	controlErr error
	channels   *channel.Service
	artifacts  core.ArtifactStore
	store      core.Store
	runtime    *agent.Runtime
	resolver   core.IdentityResolver
	cfg        *config.Config
}
type endpoint func(context.Context, *app.RequestContext, core.Principal) error

type ingressAPI struct{ *dependencies }

type runtimeAPI struct {
	*dependencies
	usecases *application.Runtime
}
type adminAPI struct {
	*dependencies
	usecases *application.Management
}

func (a *adminAPI) conversation(ctx context.Context, p core.Principal, id string) (core.Conversation, error) {
	return a.usecases.Conversation(ctx, p, id)
}
func (a *adminAPI) run(ctx context.Context, p core.Principal, id string) (core.Run, error) {
	return a.usecases.Run(ctx, p, id)
}

// Options let the host supply a listener without changing transport-independent core types.
func New(store core.Store, runtime *agent.Runtime, resolver core.IdentityResolver, cfg *config.Config, opts ...hzconfig.Option) *server.Hertz {
	return NewWithArtifacts(store, runtime, resolver, cfg, nil, opts...)
}
func NewWithArtifacts(store core.Store, runtime *agent.Runtime, resolver core.IdentityResolver, cfg *config.Config, artifacts core.ArtifactStore, opts ...hzconfig.Option) *server.Hertz {
	return NewManaged(store, runtime, resolver, cfg, artifacts, nil, opts...)
}

// NewManaged shares configuration hooks with the runtime and check worker.
func NewManaged(store core.Store, runtime *agent.Runtime, resolver core.IdentityResolver, cfg *config.Config, artifacts core.ArtifactStore, manager *control.Manager, opts ...hzconfig.Option) *server.Hertz {
	// Programmatic hosts receive the same deployment default as config.Parse
	// and environment.NewExecutor. Publish effective capabilities, never null.
	if cfg.Environment.EnabledDrivers == nil {
		cfg.Environment.EnabledDrivers = []string{"docker"}
	}
	options := []hzconfig.Option{server.WithHostPorts(cfg.Listen), server.WithTransport(standard.NewTransporter), server.WithSenseClientDisconnection(true), server.WithMaxRequestBodySize((20 << 20) + (64 << 10)), server.WithReadTimeout(15 * time.Second), server.WithWriteTimeout(15 * time.Second), server.WithHandleMethodNotAllowed(true)}
	h := server.New(append(options, opts...)...)
	a := &dependencies{store: store, runtime: runtime, resolver: resolver, cfg: cfg, artifacts: artifacts, channels: channel.New(store, cfg)}
	if sqlStore, ok := store.(*storemysql.Store); ok {
		sqlStore.SetRuntimeLimits(cfg.Limits)
		a.control = manager
		if a.control == nil {
			a.control, a.controlErr = control.New(context.Background(), sqlStore, cfg)
		}
		if a.controlErr == nil {
			cfg.Source = a.control.Source
			a.channels.WithSecrets(a.control.Secrets)
			if bootstrap, ok := resolver.(*auth.Resolver); ok {
				for _, k := range bootstrap.BootstrapCredentials() {
					if e := sqlStore.EnsureCredential(context.Background(), k); e != nil {
						a.controlErr = e
						break
					}
				}
				bootstrap.UseRepository(sqlStore)
				ref, e := cfg.AdminKeyReference()
				if e != nil {
					a.controlErr = e
				} else if ref != "" {
					if e = bootstrap.SetAdminKey(os.Getenv(ref)); e != nil {
						a.controlErr = e
					}
				}
			}
		}
	}
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		id := string(c.Request.Header.Peek("X-Request-ID"))
		if !safeToken(id, 128) {
			id = core.NewID("req")
		}
		c.Set("request_id", id)
		c.Response.Header.Set("X-Request-ID", id)
		c.Response.Header.Set("Cache-Control", "no-store")
		c.Next(ctx)
	})
	h.Use(a.cors)
	runtimeHTTP := &runtimeAPI{dependencies: a, usecases: &application.Runtime{Store: store, Config: cfg}}
	adminHTTP := &adminAPI{dependencies: a, usecases: &application.Management{Store: store, Config: cfg}}
	runtimeHTTP.register(h)
	adminHTTP.register(h)
	a.registerConnect(h)
	registerRetired(h)
	h.GET("/metrics", adminHTTP.wrap(adminHTTP.metrics))
	h.GET("/healthz", func(_ context.Context, c *app.RequestContext) { writeJSON(c, 200, map[string]string{"status": "ok"}) })
	h.GET("/readyz", func(ctx context.Context, c *app.RequestContext) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if e := store.Ping(ctx); e != nil {
			problem(c, &core.Error{Code: "NOT_READY", Message: "service is not ready", HTTPStatus: 503, Retryable: true})
			return
		}
		writeJSON(c, 200, map[string]string{"status": "ready"})
	})
	h.GET("/openapi.json", func(_ context.Context, c *app.RequestContext) {
		c.Response.Header.SetContentType("application/json")
		c.Response.SetBody(apicontract.OpenAPI)
	})
	h.POST("/ingress/v1/webhooks/:binding_id/events", (&ingressAPI{a}).webhookIngress)
	h.POST("/ingress/v1/feishu/:binding_id/events", (&ingressAPI{a}).feishuIngress)
	h.NoRoute(func(_ context.Context, c *app.RequestContext) {
		if string(c.Method()) == "OPTIONS" {
			c.SetStatusCode(204)
			return
		}
		problem(c, core.NotFound())
	})
	h.NoMethod(func(_ context.Context, c *app.RequestContext) {
		if string(c.Method()) == "OPTIONS" {
			c.SetStatusCode(204)
			return
		}
		problem(c, &core.Error{Code: "METHOD_NOT_ALLOWED", Message: "method not allowed", HTTPStatus: 405})
	})
	return h
}
func writeJSON(c *app.RequestContext, status int, v any) {
	raw, e := json.Marshal(v)
	if e != nil {
		problem(c, e)
		return
	}
	c.SetStatusCode(status)
	c.Response.Header.SetContentType("application/json")
	c.Response.SetBody(raw)
}
func problem(c *app.RequestContext, e error) {
	p := core.AsError(e)
	if p.HTTPStatus == 429 {
		c.Response.Header.Set("Retry-After", "1")
	}
	if p.HTTPStatus == 401 {
		c.Response.Header.Set("WWW-Authenticate", `Bearer realm="cclow"`)
	}
	requestID, _ := c.Get("request_id")
	writeJSON(c, p.HTTPStatus, map[string]any{"type": "urn:cclow:problem:" + strings.ToLower(p.Code), "title": http.StatusText(p.HTTPStatus), "status": p.HTTPStatus, "detail": p.Message, "code": p.Code, "request_id": requestID, "retryable": p.Retryable, "stage": p.Stage})
	c.Response.Header.SetContentType("application/problem+json")
}
func etag(c *app.RequestContext, v any) bool {
	raw, _ := json.Marshal(v)
	sum := hash(raw)
	tag := `"` + sum + `"`
	c.Response.Header.Set("ETag", tag)
	if matchesETag(string(c.Request.Header.Peek("If-None-Match")), tag) {
		c.SetStatusCode(304)
		return true
	}
	return false
}
