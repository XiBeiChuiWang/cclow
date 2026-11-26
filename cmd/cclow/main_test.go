package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

func TestHostAcceptance(t *testing.T) {
	entered := make(chan struct{})
	canceled := make(chan struct{})
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer vendor-key" {
			t.Error("bad model endpoint or key")
		}
		var in struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Error(e)
			return
		}
		if in.Messages[len(in.Messages)-1].Content == "wait" {
			close(entered)
			<-r.Context().Done()
			close(canceled)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"host answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer vendor.Close()
	t.Setenv("CCLOW_ACCEPT_DSN", testutil.MySQLDSN(t))
	t.Setenv("CCLOW_ACCEPT_MODEL", "vendor-key")
	t.Setenv("CCLOW_ACCEPT_A", "a")
	t.Setenv("CCLOW_ACCEPT_B", "b")
	t.Setenv("CCLOW_ACCEPT_ADMIN", "host-admin")
	t.Setenv("CCLOW_ACCEPT_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{25}, 32)))
	cfg := map[string]any{"admin_key_env": "CCLOW_ACCEPT_ADMIN", "master_key_env": "CCLOW_ACCEPT_MASTER", "environment": map[string]string{"data_root": t.TempDir()}, "database": map[string]string{"dsn_env": "CCLOW_ACCEPT_DSN"}, "poll_millis": 10, "tenants": []any{}, "access_keys": []any{}}
	for _, id := range []string{"a", "b"} {
		cfg["tenants"] = append(cfg["tenants"].([]any), map[string]any{"id": id, "models": []any{map[string]any{"id": "deepseek", "endpoint": vendor.URL + "/v1", "api_key_env": "CCLOW_ACCEPT_MODEL", "model_id": "test"}}, "agents": []any{map[string]string{"id": "assistant", "model_profile_id": "deepseek"}}, "bindings": []any{map[string]string{"id": "web", "kind": "api", "agent_id": "assistant"}}})
		cfg["access_keys"] = append(cfg["access_keys"].([]any), map[string]string{"tenant_id": id, "subject_id": "web", "key_env": "CCLOW_ACCEPT_" + strings.ToUpper(id)})
	}
	raw, _ := json.Marshal(cfg)
	path := filepath.Join(t.TempDir(), "config.json")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	url, stopHost := startAcceptanceHost(t, path)
	client := &http.Client{Timeout: 3 * time.Second}
	request := func(method, path, key, id string, in any, match ...string) (int, []byte) {
		var raw []byte
		if in != nil {
			raw, _ = json.Marshal(in)
		}
		req, _ := http.NewRequest(method, url+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Idempotency-Key", id)
		req.Header.Set("Content-Type", "application/json")
		if method == "PATCH" {
			req.Header.Set("Content-Type", "application/merge-patch+json")
		}
		if len(match) > 0 {
			req.Header.Set("If-Match", match[0])
		}
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
	status, b := request("POST", "/v1/conversations", "a", "conv", map[string]string{"binding_id": "web"})
	if status != 201 {
		t.Fatalf("conversation %d %s", status, b)
	}
	var conv core.Conversation
	json.Unmarshal(b, &conv)
	submit := func(id, text string) core.Run {
		status, b := request("POST", "/v1/conversations/"+conv.ID+"/runs", "a", id, map[string]any{"source_request_id": id, "input": map[string]any{"content": []any{map[string]string{"type": "text", "text": text}}}})
		if status != 202 {
			t.Fatalf("submit %d %s", status, b)
		}
		var run core.Run
		json.Unmarshal(b, &run)
		return run
	}
	first := submit("first", "hello")
	if dup := submit("first", "hello"); dup.ID != first.ID {
		t.Fatal("host duplicate execution")
	}
	terminal := func(id string) core.Run {
		for until := time.Now().Add(4 * time.Second); ; {
			_, b := request("GET", "/v1/runs/"+id, "a", "", nil)
			var r core.Run
			json.Unmarshal(b, &r)
			if r.Terminal() {
				return r
			}
			if time.Now().After(until) {
				t.Fatal("not terminal", string(b))
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if r := terminal(first.ID); r.Status != "succeeded" {
		t.Fatal(r)
	}
	status, b = request("GET", "/v1/conversations/"+conv.ID+"/messages", "a", "", nil)
	if status != 200 || !bytes.Contains(b, []byte("host answer")) {
		t.Fatal("missing answer", string(b))
	}
	status, b = request("GET", "/v1/runs/"+first.ID, "b", "", nil)
	if status != 404 {
		t.Fatal("cross tenant access", string(b))
	}
	debugRun := func(t *testing.T) {
		key := core.NewID("host-debug")
		status, b := request("POST", "/admin/v1/tenants/a/debug/conversations", "host-admin", key+"-conv", map[string]string{"agent_id": "assistant"})
		if status != 201 {
			t.Fatalf("debug conversation %d %s", status, b)
		}
		var debug core.Conversation
		if e := json.Unmarshal(b, &debug); e != nil {
			t.Fatal(e)
		}
		status, b = request("POST", "/admin/v1/tenants/a/debug/conversations/"+debug.ID+"/runs", "host-admin", key+"-run", map[string]any{"source_request_id": key + "-run", "input": core.Input{Content: []core.ContentBlock{{Type: "text", Text: "hello from workbench"}}}})
		if status != 202 {
			t.Fatalf("debug submit %d %s", status, b)
		}
		var job core.Run
		if e := json.Unmarshal(b, &job); e != nil {
			t.Fatal(e)
		}
		for until := time.Now().Add(4 * time.Second); ; {
			status, b = request("GET", "/admin/v1/tenants/a/runs/"+job.ID, "host-admin", "", nil)
			if status != 200 || json.Unmarshal(b, &job) != nil {
				t.Fatalf("debug run %d %s", status, b)
			}
			if job.Terminal() {
				break
			}
			if time.Now().After(until) {
				t.Fatal("debug not terminal", string(b))
			}
			time.Sleep(10 * time.Millisecond)
		}
		if job.Status != "succeeded" {
			t.Fatal("workbench failed before model call", string(b))
		}
		status, b = request("GET", "/admin/v1/tenants/a/conversations/"+debug.ID+"/messages", "host-admin", "", nil)
		if status != 200 || !bytes.Contains(b, []byte("host answer")) {
			t.Fatal("missing debug model answer", string(b))
		}
		status, b = request("GET", "/v1/conversations/"+debug.ID, "a", "", nil)
		if status != 404 {
			t.Fatal("application accessed admin debug conversation", status, string(b))
		}
		status, b = request("POST", "/v1/conversations", "a", key+"-forge", map[string]string{"binding_id": "_debug", "agent_id": "assistant"})
		if status != 404 {
			t.Fatal("application created reserved debug binding", status, string(b))
		}
	}
	t.Run("admin debug uses production guard", debugRun)
	second := submit("second", "wait")
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("model not called")
	}
	status, b = request("POST", "/v1/runs/"+second.ID+"/cancellations", "a", "cancel", struct{}{})
	if status != 202 {
		t.Fatal(status, string(b))
	}
	if r := terminal(second.ID); r.Status != "canceled" {
		t.Fatal(r)
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("model HTTP call did not cancel")
	}
	status, b = request("GET", "/openapi.json", "", "", nil)
	var spec map[string]any
	if status != 200 || json.Unmarshal(b, &spec) != nil || spec["openapi"] != "3.1.0" {
		t.Fatal("OpenAPI unavailable", status, string(b))
	}
	// Management changes are authoritative after restart; the bootstrap file
	// still contains both routes, one now retired and the other disabled.
	status, b = request("DELETE", "/admin/v1/tenants/a/channel-bindings/web", "host-admin", "retire-web", nil, `"v1"`)
	if status != 204 {
		t.Fatal("retire bootstrap route", status, string(b))
	}
	status, b = request("PATCH", "/admin/v1/tenants/b/channel-bindings/web", "host-admin", "disable-web", map[string]bool{"disabled": true}, `"v1"`)
	if status != 200 {
		t.Fatal("disable bootstrap route", status, string(b))
	}
	stopHost()
	url, _ = startAcceptanceHost(t, path)
	t.Run("admin debug works after retiring bootstrap route and restarting", debugRun)
}

func startAcceptanceHost(t *testing.T, path string) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + ln.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, path, ln) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(8 * time.Second):
				t.Error("host shutdown timed out")
			}
			ln.Close()
		})
	}
	t.Cleanup(stop)
	client := &http.Client{Timeout: time.Second}
	for until := time.Now().Add(5 * time.Second); ; {
		res, err := client.Get(url + "/readyz")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				return url, stop
			}
		}
		if time.Now().After(until) {
			t.Fatal("host not ready", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHostRunsManagementJobs(t *testing.T) {
	t.Setenv("CCLOW_MGMT_DSN", testutil.MySQLDSN(t))
	t.Setenv("CCLOW_MGMT_ADMIN", "admin-management")
	t.Setenv("CCLOW_MGMT_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{31}, 32)))
	cfg := map[string]any{"admin_key_env": "CCLOW_MGMT_ADMIN", "master_key_env": "CCLOW_MGMT_MASTER", "database": map[string]string{"dsn_env": "CCLOW_MGMT_DSN"}, "environment": map[string]any{"data_root": t.TempDir(), "enabled_drivers": []string{"local"}}, "tenants": []any{map[string]any{"id": "management", "environments": []any{map[string]string{"id": "local", "driver": "local"}}}}}
	raw, _ := json.Marshal(cfg)
	path := filepath.Join(t.TempDir(), "config.json")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	base, _ := startAcceptanceHost(t, path)
	client := &http.Client{Timeout: 3 * time.Second}
	request := func(method, suffix, contentType string, payload []byte) []byte {
		t.Helper()
		r, _ := http.NewRequest(method, base+"/admin/v1/tenants/management"+suffix, bytes.NewReader(payload))
		r.Header.Set("Authorization", "Bearer admin-management")
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("Idempotency-Key", core.NewID("host"))
		res, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		if res.StatusCode < 200 || res.StatusCode > 299 {
			t.Fatalf("%s: %d %s", suffix, res.StatusCode, out)
		}
		return out
	}
	poll := func(raw []byte) core.ManagementJob {
		t.Helper()
		var j core.ManagementJob
		if e := json.Unmarshal(raw, &j); e != nil {
			t.Fatal(e)
		}
		for until := time.Now().Add(5 * time.Second); ; {
			out := request("GET", "/management-jobs/"+j.ID, "application/json", nil)
			if e := json.Unmarshal(out, &j); e != nil {
				t.Fatal(e)
			}
			if j.Status == "succeeded" {
				return j
			}
			if j.Status == "failed" || time.Now().After(until) {
				t.Fatalf("management job: %s", out)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	install, _ := json.Marshal(map[string]any{"id": "fixture", "environment_id": "local", "kind": "command", "install_command": []string{"/bin/sh", "-eu", "-c", "mkdir -p bin; printf '#!/bin/sh\nif [ \"${1:-}\" = --version ]; then echo fixture-1; else echo installed; fi\n' > bin/fixture; chmod +x bin/fixture"}, "executable": "bin/fixture"})
	job := poll(request("POST", "/cli-installations", "application/json", install))
	if job.Result["binding_id"] != "fixture" {
		t.Fatalf("installation result: %#v", job.Result)
	}
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, e := w.CreateFormFile("file", "SKILL.md")
	if e != nil {
		t.Fatal(e)
	}
	io.WriteString(part, "---\nname: host-guide\ndescription: Host integration fixture\n---\nUse this guide.\n")
	w.Close()
	imported := poll(request("POST", "/skill-imports", w.FormDataContentType(), form.Bytes()))
	apply, _ := json.Marshal(map[string]string{"path": ".", "id": "host-guide"})
	out := request("POST", "/skill-imports/"+imported.ID+"/skills", "application/json", apply)
	var skill map[string]any
	json.Unmarshal(out, &skill)
	if skill["id"] != "host-guide" {
		t.Fatalf("skill publish: %s", out)
	}
}
