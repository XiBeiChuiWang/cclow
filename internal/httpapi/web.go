package httpapi

import (
	"context"
	"io"
	"io/fs"
	"mime"
	"os"
	"path"
	"strings"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
)

// registerWeb keeps the console's static surface separate from the versioned API.
// Hash routes let browser navigation work without an API-swallowing SPA fallback.
func registerWeb(h *server.Hertz) {
	rootPath := os.Getenv("CCLOW_WEB_DIR")
	if rootPath == "" {
		rootPath = "web/dist"
	}
	serve := func(c *app.RequestContext, name string) {
		root, err := os.OpenRoot(rootPath)
		if err != nil {
			if name == "index.html" {
				problem(c, &core.Error{Code: "WEB_NOT_BUILT", Message: "build the console with npm --prefix web ci && npm --prefix web run build", HTTPStatus: 503})
			} else {
				problem(c, core.NotFound())
			}
			return
		}
		defer root.Close()
		file, err := root.Open(name)
		if err != nil {
			problem(c, core.NotFound())
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
			problem(c, core.NotFound())
			return
		}
		body, err := io.ReadAll(io.LimitReader(file, (16<<20)+1))
		if err != nil || len(body) > 16<<20 {
			problem(c, core.NotFound())
			return
		}
		contentType := mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		c.Response.Header.SetContentType(contentType)
		c.Response.Header.Set("X-Content-Type-Options", "nosniff")
		c.Response.SetBody(body)
	}
	h.GET("/", func(_ context.Context, c *app.RequestContext) { serve(c, "index.html") })
	h.GET("/favicon.svg", func(_ context.Context, c *app.RequestContext) { serve(c, "favicon.svg") })
	h.GET("/assets/*filepath", func(_ context.Context, c *app.RequestContext) {
		name := strings.TrimPrefix(c.Param("filepath"), "/")
		if !fs.ValidPath(name) {
			problem(c, core.NotFound())
			return
		}
		serve(c, "assets/"+name)
	})
}
