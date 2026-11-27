package httpapi_test

import (
	"encoding/json"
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
	spec, e := os.ReadFile("../../docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md")
	if e != nil {
		t.Fatal(e)
	}
	primary := map[string]bool{}
	expected := map[string]bool{}
	legacy := map[string]bool{}
	for _, line := range strings.Split(string(spec), "\n") {
		fields := strings.Split(line, "|")
		if len(fields) >= 6 && regexp.MustCompile(`^\s*\d+\s*$`).MatchString(fields[1]) {
			old := strings.Trim(strings.TrimSpace(fields[2]), "`")
			target := strings.Trim(strings.TrimSpace(fields[4]), "`")
			legacy[old] = true
			primary[old] = true
			expected[target] = true
		}
		if len(fields) >= 4 && strings.Contains(line, "`") && !regexp.MustCompile(`^\|\s*\d+`).MatchString(line) {
			for _, m := range regexp.MustCompile("`((?:GET|POST|PATCH|DELETE) /(?:admin/v1|v1|connect/v1)/[^`]+)`").FindAllStringSubmatch(line, -1) {
				expected[m[1]] = true
			}
		}
	}
	// The protected management contract is part of the original primary mapping.
	expected["GET /admin/v1/openapi.json"] = true
	if len(primary) != 131 {
		t.Fatalf("legacy primary mapping count: %d", len(primary))
	}
	normalized := map[string]bool{}
	for key := range expected {
		parts := strings.SplitN(key, " ", 2)
		normalized[parts[0]+" "+canonical(parts[1])] = true
	}
	expected = normalized
	if len(expected) != 199 {
		t.Fatalf("approved target count: %d", len(expected))
	}
	documented := map[string]bool{}
	operationIDs := map[string]bool{}
	for _, domain := range []struct {
		name  string
		count int
	}{{"runtime", 41}, {"admin", 158}} {
		raw, e := os.ReadFile("../../docs/api/" + domain.name + ".json")
		if e != nil {
			t.Fatal(e)
		}
		var doc map[string]any
		if e = json.Unmarshal(raw, &doc); e != nil {
			t.Fatal(e)
		}
		schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
		count := 0
		for path, v := range doc["paths"].(map[string]any) {
			for method, value := range v.(map[string]any) {
				if !strings.Contains(" get post patch delete put ", " "+method+" ") {
					continue
				}
				count++
				key := strings.ToUpper(method) + " " + canonical(path)
				if documented[key] {
					t.Error("operation belongs to both domains", key)
				}
				documented[key] = true
				if domain.name == "runtime" && strings.HasPrefix(path, "/admin/") || domain.name == "admin" && strings.HasPrefix(path, "/v1/") {
					t.Error("cross-domain route", key)
				}
				op := value.(map[string]any)
				id, _ := op["operationId"].(string)
				if id == "" || operationIDs[id] {
					t.Error("missing/duplicate operationId", key, id)
				}
				operationIDs[id] = true
				sec, ok := op["security"]
				if !ok {
					sec = doc["security"]
				}
				if domain.name == "admin" && len(sec.([]any)) == 0 {
					t.Error("unprotected management operation", key)
				}
			}
		}
		if count != domain.count {
			t.Errorf("%s operations: %d, want %d", domain.name, count, domain.count)
		}
		var visit func(any)
		visit = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				if ref, ok := x["$ref"].(string); ok {
					if !strings.HasPrefix(ref, "#/components/schemas/") || schemas[strings.TrimPrefix(ref, "#/components/schemas/")] == nil {
						t.Error("unresolved/cross-document schema reference", ref)
					}
				}
				for _, v := range x {
					visit(v)
				}
			case []any:
				for _, v := range x {
					visit(v)
				}
			}
		}
		visit(doc)
	}
	h := httpapi.New(nil, nil, runtimeIdentity{}, &config.Config{Environment: config.Environment{DataRoot: t.TempDir()}})
	defer h.Engine.Close()
	routes := map[string]bool{}
	for _, r := range h.Routes() {
		if r.Method == "OPTIONS" {
			continue
		}
		key := r.Method + " " + canonical(r.Path)
		if !expected[key] {
			retired := false
			for old := range legacy {
				p := strings.SplitN(old, " ", 2)
				if p[0]+" "+canonical(p[1]) == key {
					retired = true
				}
			}
			if retired {
				continue
			}
		}
		routes[key] = true
	}
	for key := range expected {
		if !documented[key] || !routes[key] {
			t.Error("approved operation missing contract/route", key, documented[key], routes[key])
		}
	}
	for key := range routes {
		if !expected[key] || !documented[key] {
			t.Error("unapproved/undocumented active route", key)
		}
	}
	for key := range documented {
		if !expected[key] {
			t.Error("unapproved contract operation", key)
		}
	}
}

func TestCapabilityContractOwnershipAndEphemeralBoundaries(t *testing.T) {
	for _, domain := range []string{"admin", "runtime"} {
		raw, e := os.ReadFile("../../docs/api/" + domain + ".json")
		if e != nil {
			t.Fatal(e)
		}
		var doc struct {
			Components struct {
				Schemas map[string]map[string]any `json:"schemas"`
			} `json:"components"`
			Paths map[string]map[string]map[string]any `json:"paths"`
		}
		if e = json.Unmarshal(raw, &doc); e != nil {
			t.Fatal(e)
		}
		for _, name := range []string{"CLIConnection", "CLIAuthSession", "CLIConnectionCreate"} {
			if doc.Components.Schemas[name] == nil {
				t.Errorf("%s lacks %s schema", domain, name)
			}
		}
		run := "Run"
		if domain == "admin" {
			run = "AdminRunView"
		}
		props := doc.Components.Schemas[run]["properties"].(map[string]any)
		context, ok := props["credential_context"].(map[string]any)
		if !ok || context["readOnly"] != true {
			t.Errorf("%s Run credential context must be server-owned", domain)
		}
		if domain == "runtime" {
			create := doc.Components.Schemas["CLIConnectionCreate"]
			if create != nil {
				p := create["properties"].(map[string]any)
				if p["user_id"] != nil || p["mode"] != nil {
					t.Error("runtime CLI connection accepts caller-selected ownership")
				}
			}
			for _, path := range []string{"/connect/v1/sessions/{session_id}", "/connect/v1/callback"} {
				op := doc.Paths[path]["get"]
				if op == nil {
					t.Error("missing public capability route", path)
					continue
				}
				sec, ok := op["security"].([]any)
				if !ok || len(sec) != 0 {
					t.Error("connect capability endpoint must not inherit application key", path)
				}
			}
		} else {
			for _, name := range []string{"ManagementJob", "CLIInstallationRequest", "SkillImportResult", "SkillProvenance", "CLIAuthBinding", "FeishuConnectionStatus"} {
				if doc.Components.Schemas[name] == nil {
					t.Error("missing capability schema", name)
				}
			}
			if job := doc.Components.Schemas["ManagementJob"]; job != nil {
				p := job["properties"].(map[string]any)
				for _, secret := range []string{"request", "owner", "epoch", "lease_until", "cancel_requested"} {
					if p[secret] != nil {
						t.Error("management job leaks private execution input", secret)
					}
				}
			}
			if op := doc.Paths["/admin/v1/tenants/{tenant_id}/skill-imports"]["post"]; op != nil {
				content := op["requestBody"].(map[string]any)["content"].(map[string]any)
				if content["application/json"] == nil || content["multipart/form-data"] == nil {
					t.Error("Skill import must describe both JSON and file upload")
				}
			}
		}
	}
}
