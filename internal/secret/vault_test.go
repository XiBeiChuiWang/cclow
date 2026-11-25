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
