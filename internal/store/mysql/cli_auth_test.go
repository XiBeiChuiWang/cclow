package mysql_test

import (
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"testing"
	"time"
)

func TestCLIAuthSessionSingleUseAndTenantOwnership(t *testing.T) {
	s, _ := setup(t)
	p := core.CLIAuthProvider{ID: "p", Kind: "static_env"}
	if e := s.CreateCLIAuthProvider(ctx, "a", p); e != nil {
		t.Fatal(e)
	}
	c := core.CLIConnection{ID: "c", TenantID: "a", ProviderID: "p", Mode: "user", UserID: "one", Status: "active", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Version: 1}
	if e := s.CreateCLIConnection(ctx, c, []byte("cipher")); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.GetCLIConnection(ctx, "b", "c"); e == nil {
		t.Fatal("cross tenant read")
	}
	got, e := s.ListCLIConnections(ctx, "a", "two")
	if e != nil || len(got) != 0 {
		t.Fatal(got, e)
	}
	if e := s.CreateCLIAuthSession(ctx, "a", "s", "c", "cap", "state", []byte("verifier"), time.Now().Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "s", "cap", false); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "s", "cap", false); e == nil {
		t.Fatal("start replay")
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "", "state", true); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "", "state", true); e == nil {
		t.Fatal("callback replay")
	}
}
func TestCLIAuthExpiredSessionsCannotStart(t *testing.T) {
	s, _ := setup(t)
	if e := s.CreateCLIAuthSession(ctx, "a", "expired", "c", "token", "state", []byte("cipher"), time.Now().Add(-time.Second)); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "expired", "token", false); e == nil {
		t.Fatal("expired session started")
	}
	if _, _, _, e := s.ConsumeCLIAuthSession(ctx, "", "state", true); e == nil {
		t.Fatal("expired session consumed")
	}
}

func TestCLIAuthListsDoNotSilentlyTruncate(t *testing.T) {
	s, _ := setup(t)
	for i := 0; i < 101; i++ {
		id := fmt.Sprintf("p%03d", i)
		if e := s.CreateCLIAuthProvider(ctx, "a", core.CLIAuthProvider{ID: id, Kind: "static_env"}); e != nil {
			t.Fatal(e)
		}
		c := core.CLIConnection{ID: id, TenantID: "a", ProviderID: id, Mode: "user", UserID: "one", Status: "active", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Version: 1}
		if e := s.CreateCLIConnection(ctx, c, []byte("cipher")); e != nil {
			t.Fatal(e)
		}
	}
	providers, e := s.ListCLIAuthProviders(ctx, "a")
	if e != nil || len(providers) != 101 {
		t.Errorf("provider full list truncated: %d %v", len(providers), e)
	}
	for _, user := range []string{"", "one"} {
		connections, e := s.ListCLIConnections(ctx, "a", user)
		if e != nil || len(connections) != 101 {
			t.Errorf("connection full list truncated: %d %v", len(connections), e)
		}
	}
}
