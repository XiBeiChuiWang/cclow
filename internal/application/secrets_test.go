package application

import "testing"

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
