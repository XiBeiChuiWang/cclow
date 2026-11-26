package control_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIAuthProfileOwnHomeAndEphemeralInput(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	script := filepath.Join(t.TempDir(), "auth")
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in\nlogin) printf '%s' \"$HOME\" > \"$HOME/account\"; echo 'Open https://example.test/login code ABC';;\nstatus) test -s \"$HOME/account\";;\nlogout) rm -f \"$HOME/account\";;\nesac\n"), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "profile", Kind: "cli_profile", LoginCommand: []string{script, "login"}, StatusCommand: []string{script, "status"}, LogoutCommand: []string{script, "logout"}})
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	homes := []string{}
	for _, user := range []string{"one", "two"} {
		c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "profile", Mode: "user", UserID: user})
		if e != nil {
			t.Fatal(e)
		}
		job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", core.NewID("key"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Once(ctx); e != nil {
			t.Fatal(e)
		}
		got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
		if e != nil || got.Status != "succeeded" || !strings.Contains(got.Logs, "ABC") {
			t.Fatal(got, e)
		}
		r := authRun(t, m, user, "")
		material, e := m.ResolveCLIAuth(ctx, "a", r.ID, core.CLIAuthBinding{ProviderID: "profile", Mode: "user"})
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(filepath.Join(material.Profile, "account"))
		if e != nil || string(raw) != material.Profile {
			t.Fatal("HOME not scoped", e)
		}
		homes = append(homes, material.Profile)
		if e = m.CLIAuthInput(ctx, p, c.ID, "never persist"); e == nil {
			t.Fatal("input accepted without active job")
		}
	}
	if homes[0] == homes[1] {
		t.Fatal("accounts share HOME")
	}
}
func TestCLIAuthInputIsEphemeralAndNeverEchoed(t *testing.T) {
	m, p := authManager(t)
	ctx := context.Background()
	script := filepath.Join(t.TempDir(), "interactive")
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncase \"$1\" in\nlogin) echo 'Enter code'; read secret; echo \"$secret\"; printf '%s' \"$secret\" > \"$HOME/token\";;\nstatus) test -s \"$HOME/token\";;\nlogout) rm -f \"$HOME/token\";;\nesac\n"), 0700); e != nil {
		t.Fatal(e)
	}
	_, e := m.CreateCLIAuthProvider(ctx, p, core.CLIAuthProvider{ID: "interactive", Kind: "cli_profile", LoginCommand: []string{script, "login"}, StatusCommand: []string{script, "status"}, LogoutCommand: []string{script, "logout"}})
	if e != nil {
		t.Fatal(e)
	}
	c, e := m.CreateCLIConnection(ctx, p, core.CreateCLIConnection{ProviderID: "interactive", Mode: "project"})
	if e != nil {
		t.Fatal(e)
	}
	job, _, e := m.CreateCLIAuthJob(ctx, p, c.ID, "login", "login")
	if e != nil {
		t.Fatal(e)
	}
	w := control.NewManagementWorker(m)
	m.RegisterCLIAuthHandlers(w)
	done := make(chan error, 1)
	go func() { _, e := w.Once(ctx); done <- e }()
	until := time.Now().Add(3 * time.Second)
	for {
		e = m.CLIAuthInput(ctx, p, c.ID, "fixture-login-password")
		if e == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal(e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	got, e := m.Store.GetManagementJob(ctx, "a", job.ID)
	if e != nil || got.Status != "succeeded" {
		t.Fatal(got, e)
	}
	if strings.Contains(got.Logs, "fixture-login-password") || strings.Contains(string(got.Request), "fixture-login-password") {
		t.Fatal("ephemeral input leaked")
	}
}
