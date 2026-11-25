package environment_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPContainerPolicyAndOwnedCleanup(t *testing.T) {
	t.Setenv("MCP_SECRET_REF", "secret-value")
	t.Setenv("PLATFORM_KEY", "never-inherited")
	var labels map[string]string
	var removed int
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1.47/containers/create":
			var body struct {
				Entrypoint, Cmd, Env []string
				Labels               map[string]string
				OpenStdin            bool
				HostConfig           struct {
					ReadonlyRootfs, AutoRemove bool
					Memory, PidsLimit          int
					CapDrop                    []string
				}
			}
			json.NewDecoder(r.Body).Decode(&body)
			labels = body.Labels
			if len(body.Entrypoint) != 1 || body.Entrypoint[0] != "/server" || !body.OpenStdin || !body.HostConfig.AutoRemove || !body.HostConfig.ReadonlyRootfs || body.HostConfig.Memory != 128<<20 || strings.Join(body.HostConfig.CapDrop, ",") != "ALL" {
				t.Errorf("unsafe local MCP policy %+v", body)
			}
			if !strings.Contains(strings.Join(body.Env, ","), "CLI_KEY=secret-value") || strings.Contains(strings.Join(body.Env, ","), "never-inherited") {
				t.Error("wrong container environment")
			}
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"mcp"}`)
		case r.Method == "GET":
			json.NewEncoder(w).Encode(map[string]any{"Config": map[string]any{"Labels": labels}})
		case r.Method == "DELETE":
			removed++
			w.WriteHeader(204)
		default:
			t.Error("unexpected engine request")
			w.WriteHeader(500)
		}
	}))
	defer engine.Close()
	d, e := environment.NewDocker(environment.Options{DataRoot: t.TempDir(), BaseURL: engine.URL, Client: engine.Client(), DockerBinary: "/usr/bin/true"})
	if e != nil {
		t.Fatal(e)
	}
	x := config().Execution
	x.CLIEnv = map[string]string{"CLI_KEY": "MCP_SECRET_REF"}
	cmd, cleanup, e := d.MCPCommand(context.Background(), "a", "conv", core.MCPServer{ID: "docs", Command: []string{"/server", "--stdio"}, Execution: x})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "secret-value") || strings.Contains(strings.Join(cmd.Env, ","), "PLATFORM_KEY") || strings.Contains(strings.Join(cmd.Args, " "), "/server") {
		t.Fatal("server/credentials escaped into host process", cmd.Args)
	}
	cleanup()
	cleanup()
	if removed != 1 {
		t.Fatal("cleanup not idempotent", removed)
	}
}
