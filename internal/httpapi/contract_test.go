package httpapi_test

import (
	"encoding/json"
	apicontract "github.com/XiBeiChuiWang/cclow/docs/api"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/httpapi"
	"os"
	"regexp"
	"strings"
	"testing"
)

func canonical(path string) string {
	return regexp.MustCompile(`\{[^}]+\}|:[^/]+`).ReplaceAllString(path, "{}")
}
func TestApprovedHTTPContractMatchesRoutesAndOpenAPI(t *testing.T) {
	spec, e := os.ReadFile("../../docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md")
	if e != nil {
		t.Fatal(e)
	}
	approved := map[string]bool{}
	for _, m := range regexp.MustCompile(`\| (GET|POST|PATCH|DELETE|PUT) \| ([^ |]+) \|`).FindAllStringSubmatch(string(spec), -1) {
		approved[m[1]+" "+canonical(m[2])] = true
	}
	if len(approved) != 131 {
		t.Fatal("approved inventory changed", len(approved))
	}
	var doc map[string]any
	if e = json.Unmarshal(apicontract.OpenAPI, &doc); e != nil {
		t.Fatal(e)
	}
	api := map[string]bool{}
	opIDs := map[string]bool{}
	public := map[string]bool{"/healthz": true, "/readyz": true, "/openapi.json": true}
	for path, value := range doc["paths"].(map[string]any) {
		for method, opValue := range value.(map[string]any) {
			if !strings.Contains(" get post patch delete put ", " "+method+" ") {
				continue
			}
			key := strings.ToUpper(method) + " " + canonical(path)
			api[key] = true
			op := opValue.(map[string]any)
			id, _ := op["operationId"].(string)
			if id == "" || opIDs[id] {
				t.Error("operationId missing/duplicate", key, id)
			}
			opIDs[id] = true
			sec, exists := op["security"].([]any)
			if !exists {
				sec, _ = doc["security"].([]any)
			}
			if !public[path] && !strings.HasPrefix(path, "/ingress/") && len(sec) == 0 {
				t.Error("bearer security missing", key)
			}
		}
	}
	cfg := &config.Config{Environment: config.Environment{DataRoot: t.TempDir()}}
	h := httpapi.New(nil, nil, runtimeIdentity{}, cfg)
	defer h.Engine.Close()
	routes := map[string]bool{}
	for _, r := range h.Routes() {
		if r.Method == "OPTIONS" || r.Method == "GET" && (r.Path == "/" || r.Path == "/assets/*filepath" || r.Path == "/favicon.svg") {
			continue
		}
		routes[r.Method+" "+canonical(r.Path)] = true
	}
	for key := range approved {
		if !api[key] {
			t.Error("approved operation absent from OpenAPI", key)
		}
		if !routes[key] {
			t.Error("approved operation absent from real Hertz routes", key)
		}
	}
	for key := range routes {
		if !api[key] {
			t.Error("registered operation missing OpenAPI", key)
		}
	}
	if len(routes) != len(approved) || len(api) != len(approved) {
		t.Error("inventory mismatch", len(approved), len(routes), len(api))
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	var visit func(any)
	visit = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if ref, ok := x["$ref"].(string); ok && strings.HasPrefix(ref, "#/components/schemas/") {
				if _, ok = schemas[strings.TrimPrefix(ref, "#/components/schemas/")]; !ok {
					t.Error("unresolved schema ref", ref)
				}
			}
			for _, value := range x {
				visit(value)
			}
		case []any:
			for _, value := range x {
				visit(value)
			}
		}
	}
	visit(doc)
	info := schemas["Info"].(map[string]any)
	props, _ := info["properties"].(map[string]any)
	for _, key := range []string{"api_version", "event_schema_version", "features", "limits", "runtime_limits"} {
		if props[key] == nil {
			t.Error("capability response schema omits actual field", key)
		}
	}
}
