//go:build linux || darwin

package environment

import (
	"context"
	"errors"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lockWorkspace coordinates built-in file operations across executor instances.
// Arbitrary host programs do not honor this advisory lock and are not sandboxed.
func (l *Local) lockWorkspace(ctx context.Context, v core.ToolInvocation) (func(), error) {
	root, e := os.OpenRoot(l.storage.root)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	if e = root.MkdirAll("locks", 0700); e != nil {
		return nil, e
	}
	file, e := root.OpenFile(filepath.Join("locks", scoped(v.TenantID, v.ConversationID)), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	info, e := file.Stat()
	if e != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("workspace lock is not a regular file")
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if e = ctx.Err(); e != nil {
			file.Close()
			return nil, e
		}
		e = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			return func() { syscall.Flock(int(file.Fd()), syscall.LOCK_UN); file.Close() }, nil
		}
		if !errors.Is(e, syscall.EWOULDBLOCK) && !errors.Is(e, syscall.EAGAIN) && !errors.Is(e, syscall.EINTR) {
			file.Close()
			return nil, e
		}
		select {
		case <-ctx.Done():
			file.Close()
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
