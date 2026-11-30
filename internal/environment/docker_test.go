package environment_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/environment"
)

func config() core.AgentConfig {
	return core.AgentConfig{TenantID: "a", Execution: &core.ExecutionConfig{Image: "python@sha256:" + strings.Repeat("a", 64), UID: 1000, GID: 1000, MemoryMiB: 128, CPUMillis: 500, PIDs: 32, TimeoutSeconds: 5, Network: "none"}}
}
func invocation(id, name, args string) core.ToolInvocation {
	return core.ToolInvocation{ID: id, TenantID: "a", ConversationID: "conv", RunID: "run", ToolCall: core.ToolCall{ID: "call", Name: name, Arguments: args}}
}
func TestDockerStableExecutionAndPolicy(t *testing.T) {
	ctx := context.Background()
	var labels map[string]string
	state := "missing"
	starts := 0
	created := 0
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1.47/containers/create":
			created++
			var c struct {
				Image, User          string
				Entrypoint, Cmd, Env []string
				Labels               map[string]string
				HostConfig           struct {
					ReadonlyRootfs              bool
					Privileged                  bool
					CapDrop, SecurityOpt        []string
					Memory, NanoCPUs, PidsLimit int64
					NetworkMode                 string
					Mounts                      []struct {
						Source, Target, Type string
						ReadOnly             bool
					}
				}
			}
			if e := json.NewDecoder(r.Body).Decode(&c); e != nil {
				t.Error(e)
			}
			labels = c.Labels
			if c.User != "1000:1000" || !c.HostConfig.ReadonlyRootfs || c.HostConfig.Privileged || c.HostConfig.Memory != 128<<20 || c.HostConfig.NanoCPUs != 500000000 || c.HostConfig.PidsLimit != 32 || c.HostConfig.NetworkMode != "none" || strings.Join(c.HostConfig.CapDrop, ",") != "ALL" {
				t.Errorf("unsafe execution policy %+v", c)
			}
			for _, mount := range c.HostConfig.Mounts {
				if strings.Contains(mount.Source, "docker.sock") || mount.Target == "/" {
					t.Error("unsafe mount")
				}
			}
			if !strings.HasPrefix(r.URL.Query().Get("name"), "cclow-") {
				t.Error("no stable name")
			}
			state = "created"
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"container"}`)
		case strings.HasSuffix(r.URL.Path, "/json"):
			if state == "missing" {
				w.WriteHeader(404)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"Id": "container", "Config": map[string]any{"Labels": labels}, "State": map[string]any{"Status": state, "Running": state == "running", "ExitCode": 0, "StartedAt": map[bool]string{true: "0001-01-01T00:00:00Z", false: "2026-01-01T00:00:00Z"}[state == "created"]}})
		case strings.HasSuffix(r.URL.Path, "/start"):
			starts++
			state = "exited"
			w.WriteHeader(204)
		case strings.HasSuffix(r.URL.Path, "/logs"):
			raw := []byte(`{"stdout":"done","stderr":"","exit_code":0}`)
			header := make([]byte, 8)
			header[0] = 1
			binary.BigEndian.PutUint32(header[4:], uint32(len(raw)))
			w.Write(header)
			w.Write(raw)
		default:
			t.Errorf("unexpected Engine request %s %s", r.Method, r.URL)
			w.WriteHeader(500)
		}
	}))
	defer engine.Close()
	e, err := environment.NewDocker(environment.Options{DataRoot: t.TempDir(), BaseURL: engine.URL, Client: engine.Client()})
	if err != nil {
		t.Fatal(err)
	}
	v := invocation("inv_1", "shell", `{"command":"cli help"}`)
	cfg := config()
	if err = e.Prepare(ctx, v, cfg); err != nil {
		t.Fatal(err)
	}
	result, err := e.Execute(ctx, v, cfg)
	if err != nil || result.Stdout != "done" {
		t.Fatal(result, err)
	}
	v.StartAuthorized = true
	if _, err = e.Execute(ctx, v, cfg); err != nil {
		t.Fatal(err)
	}
	if starts != 1 || created != 1 {
		t.Fatal("task was restarted", starts, created)
	}
	state = "missing"
	if _, err = e.Execute(ctx, v, cfg); core.AsError(err).Code != "EXECUTION_UNKNOWN" {
		t.Fatal("lost command was recreated", err)
	}
	if created != 1 {
		t.Fatal("duplicate task created")
	}
}
func TestUnstartedAuthorizedTaskIsAmbiguous(t *testing.T) {
	// Recovery must not issue a second start when the first process might still send it.
	cfg := config()
	v := invocation("inv", "shell", `{"command":"write business data"}`)
	v.StartAuthorized = true
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("recovery attempted mutation")
		}
		fmt.Fprintf(w, `{"Config":{"Labels":%s},"State":{"Status":"created","Running":false,"StartedAt":"0001-01-01T00:00:00Z"}}`, mustJSON(environment.TaskLabels(v, cfg)))
	}))
	defer engine.Close()
	env, e := environment.NewDocker(environment.Options{DataRoot: t.TempDir(), BaseURL: engine.URL})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = env.Execute(context.Background(), v, cfg); core.AsError(e).Code != "EXECUTION_UNKNOWN" {
		t.Fatal(e)
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

var _ = os.Getuid
