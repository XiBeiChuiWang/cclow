package environment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (d *Docker) stageInputs(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig) (string, error) {
	if len(cfg.InputFiles) == 0 {
		return "", nil
	}
	if len(cfg.InputFiles) > 128 || d.artifacts == nil {
		return "", core.Invalid("INPUT_STORAGE_UNAVAILABLE", "input files cannot be staged")
	}
	path := filepath.Join(d.root, "inputs", scoped(v.TenantID), scoped(v.ConversationID, v.RunID))
	if e := os.MkdirAll(path, 0755); e != nil {
		return "", unavailable()
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || resolved != path {
		return "", unavailable()
	}
	root, e := os.OpenRoot(path)
	if e != nil {
		return "", unavailable()
	}
	defer root.Close()
	for _, ref := range cfg.InputFiles {
		if ref.TenantID != v.TenantID || !safeRelative(ref.ID) || strings.ContainsAny(ref.ID, "/\\") || !strings.HasPrefix(ref.ID, "file_") || ref.Size < 0 || ref.Size > 20<<20 {
			return "", core.Invalid("INVALID_INPUT_REFERENCE", "input reference is invalid")
		}
		if existing, e := root.Open(ref.ID); e == nil {
			hash := sha256.New()
			n, err := io.Copy(hash, io.LimitReader(existing, (20<<20)+1))
			existing.Close()
			if err != nil || n != ref.Size || hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 {
				return "", core.Conflict("INPUT_CONTENT_CHANGED", "immutable input checksum changed")
			}
			continue
		}
		source, e := d.artifacts.Open(ctx, ref.ContentID)
		if e != nil {
			return "", unavailable()
		}
		temp := core.NewID(".input")
		dest, e := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			source.Close()
			return "", unavailable()
		}
		hash := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(dest, hash), io.LimitReader(source, (20<<20)+1))
		source.Close()
		syncErr := dest.Sync()
		dest.Close()
		if copyErr != nil || syncErr != nil || n != ref.Size || hex.EncodeToString(hash.Sum(nil)) != ref.SHA256 || ctx.Err() != nil {
			root.Remove(temp)
			return "", core.Conflict("INPUT_CONTENT_CHANGED", "input bytes do not match their committed checksum")
		}
		if e = root.Chmod(temp, 0444); e != nil {
			root.Remove(temp)
			return "", unavailable()
		}
		if e = root.Rename(temp, ref.ID); e != nil {
			root.Remove(temp)
			return "", unavailable()
		}
	}
	return path, nil
}
