package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

func TestEncryptedSecretsBindCiphertextToTenantAndID(t *testing.T) {
	s, e := NewSecrets(nil, "0000000000000000000000000000000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	enc, e := s.Seal("alpha", "project-key", "secret")
	if e != nil || enc == "secret" {
		t.Fatal("secret not encrypted", e)
	}
	if v, e := s.Open("alpha", "project-key", enc); e != nil || v != "secret" {
		t.Fatal("could not decrypt", e)
	}
	if _, e = s.Open("beta", "project-key", enc); e == nil {
		t.Fatal("ciphertext accepted in another tenant")
	}
	if _, e = s.Open("alpha", "other-key", enc); e == nil {
		t.Fatal("ciphertext accepted for another ID")
	}
}

type credentialCatalog struct {
	Catalog
	resource domain.Resource
}

func (c *credentialCatalog) GetResource(_ context.Context, tenant, kind, id string, _ int64) (domain.Resource, error) {
	res := c.resource
	if res.Tenant != tenant || res.Kind != kind || res.ID != id {
		return domain.Resource{}, domain.ErrNotFound
	}
	return res, nil
}

func TestResourceCredentialIsEncryptedPreservedAndTenantScoped(t *testing.T) {
	ctx := context.Background()
	catalog := &credentialCatalog{}
	secrets, err := NewSecrets(catalog, strings.Repeat("0", 64))
	if err != nil {
		t.Fatal(err)
	}
	resource := domain.Resource{Tenant: "alpha", ID: "bot", Kind: "feishu", Enabled: true, Data: json.RawMessage(`{"app_id":"cli_example"}`)}
	raw := "private fixture credential"
	if err = secrets.BindResource(ctx, &resource, ResourceCredentials{Value: &raw}); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Ref string `json:"secret_ref"`
	}
	if json.Unmarshal(resource.Data, &data) != nil || data.Ref == "" || strings.Contains(string(resource.Data), raw) {
		t.Fatalf("resource must contain a reference and encrypted credential only: %s", resource.Data)
	}
	resource.Version = 1
	catalog.resource = resource
	safe := WithoutResourceCiphertexts(resource)
	if strings.Contains(string(safe.Data), resourceCredentialData) || strings.Contains(string(safe.Data), raw) {
		t.Fatalf("admin response exposes credential material: %s", safe.Data)
	}
	if err = secrets.BindResource(ctx, &safe, ResourceCredentials{}); err != nil {
		t.Fatal(err)
	}
	catalog.resource = safe
	if value, err := secrets.Secret(ctx, "alpha", data.Ref); err != nil || value != raw {
		t.Fatalf("edit without credential input must keep it usable, got %v", err)
	}
	if _, err := secrets.Secret(ctx, "beta", data.Ref); err == nil {
		t.Fatal("credential resolved outside its owning tenant")
	}
}

func TestEnvironmentCredentialsCanRotateAndRemoveIndependently(t *testing.T) {
	ctx := context.Background()
	catalog := &credentialCatalog{}
	secrets, err := NewSecrets(catalog, strings.Repeat("0", 64))
	if err != nil {
		t.Fatal(err)
	}
	resource := domain.Resource{Tenant: "alpha", ID: "cli-account", Kind: "account", Enabled: true, Data: json.RawMessage(`{"secret_env":{"LEGACY_TOKEN":"old-key"}}`)}
	patch := ResourceCredentials{Env: map[string]string{"API_TOKEN": "original token", "OTHER_TOKEN": "unmodified token"}}
	if err = secrets.BindResource(ctx, &resource, patch); err != nil {
		t.Fatal(err)
	}
	resource.Version = 1
	catalog.resource = resource
	update := WithoutResourceCiphertexts(resource)
	if err = secrets.BindResource(ctx, &update, ResourceCredentials{
		Env: map[string]string{"API_TOKEN": "rotated token"}, RemoveEnv: []string{"LEGACY_TOKEN"},
	}); err != nil {
		t.Fatal(err)
	}
	catalog.resource = update
	var account domain.Account
	if err = json.Unmarshal(update.Data, &account); err != nil {
		t.Fatal(err)
	}
	if _, exists := account.SecretEnv["LEGACY_TOKEN"]; exists {
		t.Fatal("removed environment credential is still referenced")
	}
	for name, want := range map[string]string{"API_TOKEN": "rotated token", "OTHER_TOKEN": "unmodified token"} {
		value, err := secrets.Secret(ctx, "alpha", account.SecretEnv[name])
		if err != nil || value != want {
			t.Fatalf("credential %s yielded unexpected result: %v", name, err)
		}
	}
}
