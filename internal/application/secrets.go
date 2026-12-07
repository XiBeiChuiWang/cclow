package application

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

type Secrets struct {
	catalog Catalog
	aead    cipher.AEAD
}

func NewSecrets(c Catalog, keyHex string) (*Secrets, error) {
	key, e := hex.DecodeString(keyHex)
	if e != nil || len(key) != 32 {
		return nil, fmt.Errorf("AGENT_MASTER_KEY must be a hex-encoded 32-byte key")
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCM(b)
	if e != nil {
		return nil, e
	}
	return &Secrets{catalog: c, aead: a}, nil
}
func (s *Secrets) Seal(tenant, id, value string) (string, error) {
	if strings.TrimSpace(value) == "" || len(value) > 64<<10 {
		return "", domain.ErrInvalid
	}
	sealed, err := s.sealBytes(tenant, id, []byte(value))
	return base64.RawStdEncoding.EncodeToString(sealed), err
}
func (s *Secrets) sealBytes(tenant, id string, value []byte) ([]byte, error) {
	n := make([]byte, s.aead.NonceSize())
	if _, e := rand.Read(n); e != nil {
		return nil, e
	}
	return s.aead.Seal(n, n, value, []byte(tenant+"\x00"+id)), nil
}
func (s *Secrets) Open(tenant, id, value string) (string, error) {
	b, e := base64.RawStdEncoding.DecodeString(value)
	if e != nil {
		return "", fmt.Errorf("credential encoding invalid")
	}
	v, err := s.openBytes(tenant, id, b)
	return string(v), err
}
func (s *Secrets) openBytes(tenant, id string, b []byte) ([]byte, error) {
	if len(b) < s.aead.NonceSize() {
		return nil, fmt.Errorf("credential encoding invalid")
	}
	n := s.aead.NonceSize()
	v, e := s.aead.Open(nil, b[:n], b[n:], []byte(tenant+"\x00"+id))
	if e != nil {
		return nil, fmt.Errorf("credential cannot be decrypted")
	}
	return v, nil
}
func (s *Secrets) Secret(ctx context.Context, tenant, id string) (string, error) {
	if strings.HasPrefix(id, ownedCredentialPrefix) {
		return s.owned(ctx, tenant, id)
	}
	if strings.HasPrefix(id, "env:") {
		k := strings.TrimPrefix(id, "env:")
		if !strings.HasPrefix(k, "AGENT_PROVIDER_SECRET_") && k != "OPENAI_API_KEY" && k != "DEEPSEEK_API_KEY" && k != "ARK_API_KEY" {
			return "", fmt.Errorf("unapproved environment credential reference")
		}
		if v := os.Getenv(k); v != "" {
			return v, nil
		}
		return "", fmt.Errorf("configured environment credential is unavailable")
	}
	r, e := s.catalog.GetResource(ctx, tenant, "secret", id, 0)
	if e != nil || !r.Enabled {
		return "", fmt.Errorf("credential reference is unavailable")
	}
	var data struct {
		Ciphertext string `json:"ciphertext"`
	}
	if e = json.Unmarshal(r.Data, &data); e != nil {
		return "", fmt.Errorf("credential payload is invalid")
	}
	return s.Open(tenant, id, data.Ciphertext)
}
