package auth_test

import (
	"context"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/auth"
	"github.com/XiBeiChuiWang/cclow/internal/config"
)

func TestResolveApplicationIdentityAndRotation(t *testing.T) {
	t.Setenv("TEST_KEY_A", "private-app-a")
	t.Setenv("TEST_KEY_A_NEXT", "private-app-a-next")
	t.Setenv("TEST_KEY_B", "private-app-b")
	r, err := auth.New([]config.AccessKey{
		{TenantID: "a", SubjectID: "service_a", KeyEnv: "TEST_KEY_A", AllowedBindingIDs: []string{"binding_a"}},
		{TenantID: "a", SubjectID: "service_a", KeyEnv: "TEST_KEY_A_NEXT", AllowedBindingIDs: []string{"binding_a"}},
		{TenantID: "b", SubjectID: "service_b", KeyEnv: "TEST_KEY_B"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.Resolve(context.Background(), "private-app-a")
	if err != nil {
		t.Fatal(err)
	}
	next, err := r.Resolve(context.Background(), "private-app-a-next")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Resolve(context.Background(), "private-app-b")
	if err != nil {
		t.Fatal(err)
	}
	if a.TenantID != "a" || b.TenantID != "b" || a.SubjectType != "application" || a.UserID != nil || next.SubjectID != a.SubjectID {
		t.Fatalf("identity mismatch: %#v %#v %#v", a, next, b)
	}
	if a.Allows("agent", "binding_b") {
		t.Fatal("credential binding constraint ignored")
	}
	if _, err = r.Resolve(context.Background(), "unknown"); err == nil {
		t.Fatal("unknown credential accepted")
	}
}

func TestDuplicateAndMissingKeysRejected(t *testing.T) {
	t.Setenv("SAME_KEY_1", "same")
	t.Setenv("SAME_KEY_2", "same")
	if _, err := auth.New([]config.AccessKey{{TenantID: "a", SubjectID: "a", KeyEnv: "SAME_KEY_1"}, {TenantID: "b", SubjectID: "b", KeyEnv: "SAME_KEY_2"}}); err == nil {
		t.Fatal("ambiguous key accepted")
	}
	if _, err := auth.New([]config.AccessKey{{TenantID: "a", SubjectID: "a", KeyEnv: "MISSING_CCLOW_TEST_KEY"}}); err == nil {
		t.Fatal("missing secret accepted")
	}
}
