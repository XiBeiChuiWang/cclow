//go:build linux || darwin

package environment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

func localHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func localCheckPath(root *os.Root, path string) error {
	if !safeRelative(path) {
		return fmt.Errorf("path must be relative to workspace")
	}
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i := range parts {
		p := filepath.Join(parts[:i+1]...)
		info, e := root.Lstat(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not supported by file tools")
		}
	}
	return nil
}
func localRead(root *os.Root, path string) ([]byte, error) {
	if e := localCheckPath(root, path); e != nil {
		return nil, e
	}
	file, e := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	info, e := file.Stat()
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("regular file required")
	}
	if info.Size() > localMaxFile {
		return nil, fmt.Errorf("file exceeds 20 MiB")
	}
	data, e := io.ReadAll(io.LimitReader(file, localMaxFile+1))
	if len(data) > localMaxFile {
		return nil, fmt.Errorf("file exceeds 20 MiB")
	}
	return data, e
}
func localWrite(root *os.Root, path string, data []byte, expected string) error {
	if len(data) > localMaxFile {
		return fmt.Errorf("file exceeds 20 MiB")
	}
	if e := localCheckPath(root, path); e != nil {
		return e
	}
	if info, e := root.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("regular file required")
	}
	if expected != "" {
		old, e := localRead(root, path)
		if e != nil {
			return e
		}
		if localHash(old) != expected {
			return fmt.Errorf("file content changed")
		}
	}
	dir := filepath.Dir(path)
	if e := root.MkdirAll(dir, 0700); e != nil {
		return e
	}
	temp := filepath.Join(dir, core.NewID(".write"))
	file, e := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer root.Remove(temp)
	_, e = file.Write(data)
	if e == nil {
		e = file.Sync()
	}
	closeErr := file.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temp, path)
}
func (l *Local) runFile(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig, workspace, output string) core.ToolResult {
	r := core.ToolResult{}
	fail := func(e error) core.ToolResult { r.ExitCode = 1; r.Stderr = e.Error(); return r }
	if e := ctx.Err(); e != nil {
		return fail(e)
	}
	unlock, e := l.lockWorkspace(ctx, v)
	if e != nil {
		return fail(e)
	}
	defer unlock()
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return fail(e)
	}
	defer root.Close()
	var a struct {
		Path, Content string
		Expected      string `json:"expected_sha256"`
		Old           string `json:"old_text"`
		New           string `json:"new_text"`
		Filename      string `json:"filename"`
	}
	_ = json.Unmarshal([]byte(v.ToolCall.Arguments), &a)
	if strings.Split(filepath.ToSlash(a.Path), "/")[0] == "inputs" && (v.ToolCall.Name == "write_file" || v.ToolCall.Name == "edit_file") {
		return fail(fmt.Errorf("input files are read-only in file tools"))
	}
	var data []byte
	switch v.ToolCall.Name {
	case "read_file":
		data, e = localRead(root, a.Path)
		if e != nil {
			return fail(e)
		}
		r.TotalBytes = int64(len(data))
		r.Stdout = string(data[:min(localVisible, len(data))])
		r.Truncated = len(data) > localVisible
		if r.Truncated {
			if e = os.WriteFile(filepath.Join(output, "content"), data, 0600); e != nil {
				return fail(e)
			}
		}
		r.Data, _ = json.Marshal(map[string]any{"sha256": localHash(data), "bytes": len(data), "shown_bytes": min(localVisible, len(data))})
	case "write_file", "edit_file":
		data = []byte(a.Content)
		expected := a.Expected
		if v.ToolCall.Name == "edit_file" {
			original, err := localRead(root, a.Path)
			if err != nil {
				return fail(err)
			}
			if a.Old == "" || bytes.Count(original, []byte(a.Old)) != 1 {
				return fail(fmt.Errorf("old_text must match exactly once"))
			}
			data = bytes.Replace(original, []byte(a.Old), []byte(a.New), 1)
			expected = localHash(original)
		}
		if e = localWrite(root, a.Path, data, expected); e != nil {
			return fail(e)
		}
		r.Data, _ = json.Marshal(map[string]any{"sha256": localHash(data), "bytes": len(data)})
	case "publish_artifact":
		data, e = localRead(root, a.Path)
		if e != nil {
			return fail(e)
		}
		if e = os.WriteFile(filepath.Join(output, "artifact"), data, 0600); e != nil {
			return fail(e)
		}
		if a.Filename == "" {
			a.Filename = filepath.Base(a.Path)
		}
		r.Data, _ = json.Marshal(map[string]any{"filename": a.Filename, "sha256": localHash(data), "bytes": len(data)})
	default:
		return fail(fmt.Errorf("unknown file tool"))
	}
	return r
}
func (l *Local) stageLocalInputs(ctx context.Context, v core.ToolInvocation, cfg core.AgentConfig, workspace string) error {
	path, e := l.storage.stageInputs(ctx, v, cfg)
	if e != nil || path == "" {
		return e
	}
	root, e := os.OpenRoot(workspace)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, ref := range cfg.InputFiles {
		target := filepath.Join("inputs", ref.ID)
		if old, e := localRead(root, target); e == nil {
			if int64(len(old)) != ref.Size || localHash(old) != ref.SHA256 {
				return core.Conflict("INPUT_CONTENT_CHANGED", "local input copy changed")
			}
			continue
		}
		data, e := os.ReadFile(filepath.Join(path, ref.ID))
		if e != nil {
			return e
		}
		if e = localWrite(root, target, data, ""); e != nil {
			return e
		}
	}
	return nil
}
