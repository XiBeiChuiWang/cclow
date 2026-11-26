package secret_test

import (
	"bytes"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"testing"
)

func TestVaultBindsTenantPurposeAndVersion(t *testing.T) {
	v, e := secret.New(bytes.Repeat([]byte{42}, 32))
	if e != nil {
		t.Fatal(e)
	}
	encrypted, e := v.Seal("a", "token", 1, "model", []byte("secret-value"))
	if e != nil || bytes.Contains(encrypted, []byte("secret-value")) {
		t.Fatal(e)
	}
	clear, e := v.Open("a", "token", 1, "model", encrypted)
	if e != nil || string(clear) != "secret-value" {
		t.Fatal(e)
	}
	for _, scope := range [][3]string{{"b", "token", "model"}, {"a", "token", "cli"}, {"a", "other", "model"}} {
		if _, e = v.Open(scope[0], scope[1], 1, scope[2], encrypted); e == nil {
			t.Fatal("wrong scope decrypted")
		}
	}
	if _, e = v.Open("a", "token", 2, "model", encrypted); e == nil {
		t.Fatal("wrong version decrypted")
	}
}

func TestScopedVaultSeparatesPlatformAndProjectNamespaces(t *testing.T) {
	v, err := secret.New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := v.SealScoped("platform", "", "same", 1, "model", []byte("public-model-key"))
	if err != nil {
		t.Fatal(err)
	}
	value, err := v.OpenScoped("platform", "", "same", 1, "model", cipher)
	if err != nil || string(value) != "public-model-key" {
		t.Fatal("platform scope did not decrypt", err)
	}
	for _, scope := range [][2]string{{"project", "platform"}, {"project", "scope-v1"}, {"project", "a"}, {"platform", "a"}} {
		if _, err = v.OpenScoped(scope[0], scope[1], "same", 1, "model", cipher); err == nil {
			t.Fatalf("platform cipher was accepted in another scope: %v", scope)
		}
	}
	legacy, err := v.Seal("a", "same", 1, "model", []byte("legacy"))
	if err != nil {
		t.Fatal(err)
	}
	if value, err = v.OpenScoped("project", "a", "same", 1, "model", legacy); err != nil || string(value) != "legacy" {
		t.Fatal("legacy project ciphertext was not preserved", err)
	}
}
