package environment

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"sort"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

const workspaceTraceEntries = 4096
const workspaceTraceFiles = 100
const workspaceTraceTime = 250 * time.Millisecond

type workspaceSnapshot struct {
	files   map[string]fs.FileInfo
	limited bool
}

type workspaceTracker struct {
	root   *os.Root
	before workspaceSnapshot
}

func traceProcess(v core.ToolInvocation) bool {
	return v.DebugTrace != nil && (v.ToolCall.Name == "shell" || v.ToolCall.Name == "process_exec")
}

func startWorkspaceTrace(ctx context.Context, v core.ToolInvocation, directory string) *workspaceTracker {
	if !traceProcess(v) {
		return nil
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() {
		return nil
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil
	}
	return &workspaceTracker{root: root, before: scanWorkspace(ctx, root)}
}

func (w *workspaceTracker) close() {
	if w != nil {
		_ = w.root.Close()
	}
}

func scanWorkspace(ctx context.Context, root *os.Root) workspaceSnapshot {
	ctx, cancel := context.WithTimeout(ctx, workspaceTraceTime)
	defer cancel()
	result := workspaceSnapshot{files: map[string]fs.FileInfo{}}
	seen := 0
	var visit func(string)
	visit = func(dir string) {
		folder, err := root.OpenRoot(dir)
		if err != nil {
			result.limited = true
			return
		}
		defer folder.Close()
		f, err := folder.Open(".")
		if err != nil {
			result.limited = true
			return
		}
		defer f.Close()
		for {
			if ctx.Err() != nil || seen >= workspaceTraceEntries {
				result.limited = true
				return
			}
			entries, err := f.ReadDir(32)
			for _, entry := range entries {
				if ctx.Err() != nil || seen >= workspaceTraceEntries {
					result.limited = true
					return
				}
				seen++
				name := path.Join(dir, entry.Name())
				if core.TraceWorkspacePath(name) == "" {
					result.limited = true
					continue
				}
				info, infoErr := folder.Lstat(entry.Name())
				if infoErr != nil {
					result.limited = true
					continue
				}
				if info.IsDir() {
					visit(name)
				} else {
					result.files[name] = info
				}
			}
			if err == io.EOF {
				return
			}
			if err != nil {
				result.limited = true
				return
			}
		}
	}
	visit(".")
	return result
}

func workspaceChanges(before, after workspaceSnapshot) *core.WorkspaceChanges {
	changes := &core.WorkspaceChanges{
		Files:   []core.WorkspaceChange{},
		Limited: before.limited || after.limited,
	}
	for name, info := range after.files {
		if old, existed := before.files[name]; existed {
			if !os.SameFile(old, info) || old.Size() != info.Size() || old.Mode() != info.Mode() ||
				!old.ModTime().Equal(info.ModTime()) {
				changes.Files = append(changes.Files, core.WorkspaceChange{Path: name, Change: "modified"})
			}
		} else if !before.limited {
			changes.Files = append(changes.Files, core.WorkspaceChange{Path: name, Change: "created"})
		}
	}
	if !after.limited {
		for name := range before.files {
			if _, exists := after.files[name]; !exists {
				changes.Files = append(changes.Files, core.WorkspaceChange{Path: name, Change: "deleted"})
			}
		}
	}
	sort.Slice(changes.Files, func(i, j int) bool { return changes.Files[i].Path < changes.Files[j].Path })
	if len(changes.Files) > workspaceTraceFiles {
		changes.Files = changes.Files[:workspaceTraceFiles]
		changes.Limited = true
	}
	return changes
}

func setWorkspaceTrace(ctx context.Context, v core.ToolInvocation, result *core.ToolResult, tracker *workspaceTracker, secrets []string) {
	if v.DebugTrace == nil {
		return
	}
	if traceProcess(v) {
		if tracker == nil {
			result.WorkspaceChanges = &core.WorkspaceChanges{Files: []core.WorkspaceChange{}, Limited: true}
			return
		}
		result.WorkspaceChanges = workspaceChanges(tracker.before, scanWorkspace(context.WithoutCancel(ctx), tracker.root))
		for i := range result.WorkspaceChanges.Files {
			file := &result.WorkspaceChanges.Files[i]
			file.Path = localRedact(file.Path, secrets)
		}
		return
	}
	if result.ExitCode != 0 || result.Error != nil || result.Canceled || result.TimedOut {
		return
	}
	if name := v.DebugTrace.Path; name != "" && (v.ToolCall.Name == "write_file" || v.ToolCall.Name == "edit_file") {
		action := "written"
		if v.ToolCall.Name == "edit_file" {
			action = "modified"
		}
		result.WorkspaceChanges = &core.WorkspaceChanges{
			Files: []core.WorkspaceChange{{Path: localRedact(name, secrets), Change: action}},
		}
	}
}
