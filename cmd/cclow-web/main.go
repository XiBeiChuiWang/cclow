// cclow-web is the independently deployed management browser host.
package main

import (
	"context"
	"flag"
	"github.com/XiBeiChuiWang/cclow/internal/webconsole"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8090", "management Web listener")
	core := flag.String("core", "http://127.0.0.1:8080", "fixed Core origin")
	origin := flag.String("origin", "", "public Console origin, e.g. https://console.example.com")
	keyEnv := flag.String("admin-key-env", "CCLOW_ADMIN_KEY", "administrator key environment reference")
	assets := flag.String("assets", "web/dist", "built management assets")
	allowHTTP := flag.Bool("allow-http", false, "explicitly allow development HTTP Console origin")
	flag.Parse()
	handler, e := webconsole.New(webconsole.Options{CoreURL: *core, Origin: *origin, AdminKeyEnv: *keyEnv, AssetRoot: *assets, AllowHTTP: *allowHTTP})
	if e != nil {
		log.Fatal(e)
	}
	server := &http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Printf("management Web listening on %s", *listen)
	if e = server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
