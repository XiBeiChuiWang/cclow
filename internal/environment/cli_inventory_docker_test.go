package environment

import (
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDockerCLIProbeUsesSelectedImageWithoutAccounts(t *testing.T) {
	var definition map[string]any
	removed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/create"):
			json.NewDecoder(r.Body).Decode(&definition)
			w.WriteHeader(201)
			fmt.Fprint(w, `{"Id":"probe"}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/start"):
			w.WriteHeader(204)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/json"):
			fmt.Fprint(w, `{"State":{"Running":false,"ExitCode":0}}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/logs"):
			io.WriteString(w, `[{"id":"tool","name":"tool","command":["/tools/bin/tool"],"status":"available","software_version":"1.2.3","checked_at":"2026-11-27T00:00:00Z"}]`)
		case r.Method == "DELETE":
			removed = true
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	image := "fixture@sha256:" + strings.Repeat("a", 64)
	x := core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000, CLIRoot: "/tools", CLIEnv: map[string]string{"SECRET": "secret:x"}, CLIAuth: []core.CLIAuthBinding{{ProviderID: "account", Mode: "project", ConnectionID: "private"}}}
	out, e := ProbeCLIs(t.Context(), x, nil, Options{DataRoot: t.TempDir(), BaseURL: server.URL, Client: server.Client()})
	if e != nil || len(out) != 1 || !removed {
		t.Fatal(out, e, removed)
	}
	host := definition["HostConfig"].(map[string]any)
	if definition["Image"] != image || definition["User"] != "1000:1000" || host["NetworkMode"] != "none" || host["ReadonlyRootfs"] != true {
		t.Fatal(definition)
	}
	raw, _ := json.Marshal(definition)
	if strings.Contains(string(raw), "secret:x") || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "cli-profiles") {
		t.Fatal("account information reached probe")
	}
	if mounts, ok := host["Mounts"].([]any); ok && len(mounts) > 0 {
		t.Fatal("unexpected profile/host mounts", mounts)
	}
}
func TestDockerCLIProbeRealImage(t *testing.T) {
	image := os.Getenv("CCLOW_TEST_DOCKER_IMAGE")
	if image == "" {
		t.Skip("optional pinned local image")
	}
	out, e := ProbeCLIs(t.Context(), core.ExecutionConfig{Driver: "docker", Image: image, UID: 1000, GID: 1000}, []core.CLICommand{{ID: "python", Command: []string{"/usr/local/bin/python3"}}}, Options{DataRoot: t.TempDir(), Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET")})
	if e != nil || len(out) != 1 || out[0].Status != "available" || out[0].Version == "" {
		t.Fatal(out, e)
	}
}
