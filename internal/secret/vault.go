// Package secret encrypts private control data; values never enter public revisions.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
)

type Vault struct{ aead cipher.AEAD }

func New(key []byte) (*Vault, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("master key must contain 32 bytes")
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCM(b)
	return &Vault{a}, e
}
func aad(tenant, id string, version int64, purpose string) []byte {
	b, _ := json.Marshal([]any{tenant, id, version, purpose})
	return b
}
func (v *Vault) Seal(tenant, id string, version int64, purpose string, value []byte) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, e := io.ReadFull(rand.Reader, nonce); e != nil {
		return nil, e
	}
	return v.aead.Seal(nonce, nonce, value, aad(tenant, id, version, purpose)), nil
}
func (v *Vault) Open(tenant, id string, version int64, purpose string, data []byte) ([]byte, error) {
	n := v.aead.NonceSize()
	if len(data) < n {
		return nil, fmt.Errorf("private value unavailable")
	}
	plain, e := v.aead.Open(nil, data[:n], data[n:], aad(tenant, id, version, purpose))
	if e != nil {
		return nil, fmt.Errorf("private value unavailable")
	}
	return plain, nil
}

// Scoped project data retains the original tenant-bound format. Platform data
// uses a distinct six-element AAD encoding, disjoint from every project tenant ID.
func (v *Vault) SealScoped(scope, tenant, id string, version int64, purpose string, value []byte) ([]byte, error) {
	if scope == "project" && tenant != "" {
		return v.Seal(tenant, id, version, purpose, value)
	}
	if scope != "platform" || tenant != "" {
		return nil, fmt.Errorf("invalid secret scope")
	}
	associated, _ := json.Marshal([]any{"scope-v1", scope, tenant, id, version, purpose})
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return v.aead.Seal(nonce, nonce, value, associated), nil
}
func (v *Vault) OpenScoped(scope, tenant, id string, version int64, purpose string, data []byte) ([]byte, error) {
	if scope == "project" && tenant != "" {
		return v.Open(tenant, id, version, purpose, data)
	}
	if scope != "platform" || tenant != "" {
		return nil, fmt.Errorf("invalid secret scope")
	}
	n := v.aead.NonceSize()
	if len(data) < n {
		return nil, fmt.Errorf("private value unavailable")
	}
	associated, _ := json.Marshal([]any{"scope-v1", scope, tenant, id, version, purpose})
	plain, err := v.aead.Open(nil, data[:n], data[n:], associated)
	if err != nil {
		return nil, fmt.Errorf("private value unavailable")
	}
	return plain, nil
}
