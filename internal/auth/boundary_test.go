package auth_test

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/auth"
	"github.com/XiBeiChuiWang/cclow/internal/config"
	"testing"
)

func TestAdminAndApplicationAreDifferentIdentities(t *testing.T) {
	t.Setenv("BOUNDARY_APP", "application-secret")
	r, err := auth.New([]config.AccessKey{{TenantID: "project", SubjectID: "web", KeyEnv: "BOUNDARY_APP", Purpose: "app_runtime"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = r.SetPlatformKey("administrator-secret"); err != nil {
		t.Fatal(err)
	}
	admin, purpose, err := r.ResolveCredential(context.Background(), "administrator-secret")
	if err != nil || purpose != "admin" || admin.SubjectType != "admin" || admin.TenantID != "" {
		t.Fatalf("administrator was not resolved independently: %+v purpose=%s err=%v", admin, purpose, err)
	}
	application, purpose, err := r.ResolveCredential(context.Background(), "application-secret")
	if err != nil || purpose != "app_runtime" || application.TenantID != "project" || application.SubjectID != "web" {
		t.Fatalf("application identity changed: %+v %s %v", application, purpose, err)
	}
	if err = r.SetPlatformKey("application-secret"); err == nil {
		t.Fatal("same credential accepted for both domains")
	}
	// A failed replacement must not install the rejected application key as admin.
	_, purpose, err = r.ResolveCredential(context.Background(), "application-secret")
	if err != nil || purpose != "app_runtime" {
		t.Fatalf("rejected replacement changed identity: %s %v", purpose, err)
	}
}

func TestLegacyRestrictedCredentialRequiresMigration(t *testing.T) {
	t.Setenv("BOUNDARY_APP", "application-secret")
	for _, bindings := range [][]string{{}, {"binding"}} {
		_, err := auth.New([]config.AccessKey{{TenantID: "project", SubjectID: "web", KeyEnv: "BOUNDARY_APP", Purpose: "app_runtime", AllowedBindingIDs: bindings}})
		if err == nil {
			t.Fatalf("legacy Binding scope silently widened: %#v", bindings)
		}
	}
	_, err := auth.New([]config.AccessKey{{TenantID: "project", SubjectID: "web", KeyEnv: "BOUNDARY_APP", Purpose: "tenant_config"}})
	if err == nil {
		t.Fatal("retired tenant_config credential accepted")
	}
}

func TestAdminOnlyBootstrap(t *testing.T) {
	r, err := auth.New(nil)
	if err != nil {
		t.Fatalf("administrator-only startup rejected: %v", err)
	}
	if err = r.SetPlatformKey("bootstrap-admin"); err != nil {
		t.Fatal(err)
	}
	_, purpose, err := r.ResolveCredential(context.Background(), "bootstrap-admin")
	if err != nil || purpose != "admin" {
		t.Fatalf("bootstrap admin unavailable: %s %v", purpose, err)
	}
	if _, _, err = r.ResolveCredential(context.Background(), ""); err == nil {
		t.Fatal("empty credential accepted")
	}
}
