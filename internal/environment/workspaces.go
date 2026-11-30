package environment

import (
	"context"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// WorkspaceStatistics never follows a workspace or nested symlink.
func WorkspaceStatistics(ctx context.Context, dataRoot, tenant, conversation string) core.WorkspaceStorage {
	out := core.WorkspaceStorage{State: "not_materialized"}
	root, e := filepath.Abs(filepath.Join(dataRoot, "workspaces", scoped(tenant), scoped(conversation)))
	if e != nil {
		return out
	}
	info, e := os.Lstat(root)
	if os.IsNotExist(e) {
		return out
	}
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		out.State = "unavailable"
		return out
	}
	opened, e := os.OpenRoot(root)
	if e != nil {
		out.State = "unavailable"
		return out
	}
	defer opened.Close()
	out.State = "available"
	deadline := time.Now().Add(time.Second)
	count := 0
	fs.WalkDir(opened.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		count++
		if ctx.Err() != nil || time.Now().After(deadline) || count > 10000 {
			out.Partial = true
			return fs.SkipAll
		}
		if err != nil {
			out.Partial = true
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, e := entry.Info()
		if e != nil {
			out.Partial = true
			return nil
		}
		if info.Mode().IsRegular() {
			out.FileCount++
			out.LogicalBytes += info.Size()
		}
		return nil
	})
	return out
}
