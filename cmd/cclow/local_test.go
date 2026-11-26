//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalHostAcceptanceWithoutDocker(t *testing.T) {
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Error(e)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if len(in.Messages) > 0 && in.Messages[len(in.Messages)-1].Role == "tool" {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"file created\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
			return
		}
		event := map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call_write", "type": "function", "function": map[string]any{"name": "write_file", "arguments": `{"path":"hello.txt","content":"local host works"}`}}}}, "finish_reason": "tool_calls"}}}
		raw, _ := json.Marshal(event)
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", raw)
	}))
	defer vendor.Close()
	t.Setenv("LOCAL_ACCEPT_DSN", testutil.MySQLDSN(t))
	t.Setenv("LOCAL_ACCEPT_MODEL", "fixture")
	t.Setenv("LOCAL_ACCEPT_APP", "local-test-app")
	root := t.TempDir()
	t.Setenv("LOCAL_ACCEPT_MASTER", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{25}, 32)))
	cfg := map[string]any{"master_key_env": "LOCAL_ACCEPT_MASTER", "environment": map[string]any{"data_root": root, "docker_socket": "/no-docker.sock", "enabled_drivers": []string{"local"}}, "database": map[string]string{"dsn_env": "LOCAL_ACCEPT_DSN"}, "poll_millis": 10, "tenants": []any{map[string]any{"id": "local", "models": []any{map[string]any{"id": "model", "endpoint": vendor.URL, "api_key_env": "LOCAL_ACCEPT_MODEL", "model_id": "fixture"}}, "execution": map[string]any{"driver": "local", "timeout_seconds": 3}, "agents": []any{map[string]string{"id": "agent", "model_profile_id": "model"}}, "bindings": []any{map[string]string{"id": "web", "kind": "api", "agent_id": "agent"}}}}, "access_keys": []any{map[string]string{"tenant_id": "local", "subject_id": "app", "key_env": "LOCAL_ACCEPT_APP"}}}
	raw, _ := json.Marshal(cfg)
	path := filepath.Join(t.TempDir(), "config.json")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	base := "http://" + ln.Addr().String()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, path, ln) }()
	t.Cleanup(func() {
		stop()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(8 * time.Second):
			t.Error("shutdown timed out")
		}
	})
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(5 * time.Second)
	for {
		res, e := client.Get(base + "/readyz")
		if e == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("local-only host not ready", e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	request := func(method, path string, body any) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, base+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer local-test-app")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", core.NewID("key"))
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		if res.StatusCode >= 300 {
			t.Fatalf("%s %d %s", path, res.StatusCode, out)
		}
		return out
	}
	raw = request("POST", "/v1/conversations", map[string]string{"binding_id": "web"})
	var conv core.Conversation
	json.Unmarshal(raw, &conv)
	raw = request("POST", "/v1/conversations/"+conv.ID+"/runs", map[string]any{"source_request_id": "message", "input": map[string]any{"content": []any{map[string]string{"type": "text", "text": "create file"}}}})
	var job core.Run
	json.Unmarshal(raw, &job)
	deadline = time.Now().Add(5 * time.Second)
	for {
		raw = request("GET", "/v1/runs/"+job.ID, nil)
		json.Unmarshal(raw, &job)
		if job.Terminal() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("local tool did not finish", string(raw))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.Status != "succeeded" {
		t.Fatal(string(raw))
	}
	found := false
	filepath.WalkDir(filepath.Join(root, "workspaces"), func(p string, d os.DirEntry, e error) error {
		if e == nil && d.Name() == "hello.txt" {
			data, _ := os.ReadFile(p)
			found = string(data) == "local host works"
		}
		return e
	})
	if !found {
		t.Fatal("agent did not execute local file tool")
	}
	raw = request("GET", "/v1/conversations/"+conv.ID+"/messages", nil)
	if !strings.Contains(string(raw), "file created") {
		t.Fatal(string(raw))
	}
}
