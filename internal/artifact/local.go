// Package artifact keeps immutable output bytes separately from the working files.
package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

const MaxBytes = 20 << 20

type Local struct{ root string }

func NewLocal(root string) (*Local, error) {
	root, e := filepath.Abs(filepath.Join(root, "artifacts"))
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return nil, e
	}
	return &Local{root}, nil
}
func artifactID(v core.Artifact) string {
	parts := []string{v.TenantID, v.ConversationID, v.RunID, v.InvocationID, v.Kind}
	if v.ExecutionAttemptID != "" {
		parts = append(parts, v.ExecutionAttemptID)
	}
	s := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "artifact_" + hex.EncodeToString(s[:16])
}
func validID(v string) bool {
	if len(v) != len("artifact_")+32 || !strings.HasPrefix(v, "artifact_") {
		return false
	}
	_, e := hex.DecodeString(strings.TrimPrefix(v, "artifact_"))
	return e == nil
}
func (s *Local) Put(ctx context.Context, v core.Artifact, input io.Reader) (core.Artifact, error) {
	if v.TenantID == "" || v.ConversationID == "" || v.RunID == "" || v.InvocationID == "" || v.Kind == "" {
		return v, core.Invalid("INVALID_ARTIFACT_SCOPE", "artifact ownership required")
	}
	if e := ctx.Err(); e != nil {
		return v, e
	}
	v.ID = artifactID(v)
	v.Filename = CleanFilename(v.Filename)

	temp, e := os.CreateTemp(s.root, ".import-")
	if e != nil {
		return v, e
	}
	name := temp.Name()
	defer os.Remove(name)
	defer temp.Close()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(temp, h), io.LimitReader(input, MaxBytes+1))
	if e != nil {
		return v, e
	}
	if n > MaxBytes {
		return v, core.Invalid("ARTIFACT_TOO_LARGE", "artifact exceeds 20 MiB")
	}
	if e = ctx.Err(); e != nil {
		return v, e
	}
	if e = temp.Sync(); e != nil {
		return v, e
	}
	v.Size = n
	v.SHA256 = hex.EncodeToString(h.Sum(nil))
	v.CreatedAt = time.Now().UTC()
	if _, e = temp.Seek(0, io.SeekStart); e != nil {
		return v, e
	}
	sample := make([]byte, 512)
	size, _ := temp.Read(sample)
	v.MediaType = http.DetectContentType(sample[:size])
	destination := filepath.Join(s.root, v.ID)
	if e = os.Link(name, destination); e != nil {
		if !errors.Is(e, os.ErrExist) {
			return v, e
		}
		existing, e := s.Open(ctx, v.ID)
		if e != nil {
			return v, e
		}
		defer existing.Close()
		h = sha256.New()
		size, e := io.Copy(h, existing)
		if e != nil || size != v.Size || hex.EncodeToString(h.Sum(nil)) != v.SHA256 {
			return v, core.Conflict("ARTIFACT_CONFLICT", "published bytes are immutable")
		}
	}
	return v, nil
}
func (s *Local) Open(ctx context.Context, id string) (core.ReadSeekCloser, error) {
	if !validID(id) {
		return nil, core.NotFound()
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	root, e := os.OpenRoot(s.root)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	f, e := root.Open(id)
	if e != nil {
		return nil, core.NotFound()
	}
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("artifact is not a regular file")
	}
	return f, nil
}

func CleanFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" || name == "" || strings.ContainsAny(name, "\x00\r\n") {
		name = "output.bin"
	}
	name = strings.ToValidUTF8(name, "_")
	if len(name) > 200 {
		name = name[:200]
		for !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
	}
	return name
}
