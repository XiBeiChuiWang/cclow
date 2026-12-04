package localexec

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gitlab.yosein.com/shawn/agent-core/internal/domain"
)

// Journal stores a durable start claim and, when available, the final result
// for one logical invocation. An existing claim can never authorize a rerun.
type Journal struct{ root string }

func NewJournal(root string) *Journal { return &Journal{root: root} }

func (j *Journal) dir(in domain.Invocation) (string, error) {
	for _, id := range []string{in.Run.Tenant, in.Run.ConversationID, in.Run.ID, in.Call.ID} {
		if !validID(id) {
			return "", domain.ErrInvalid
		}
	}
	return filepath.Join(j.root, in.Run.Tenant, in.Run.ConversationID, in.Run.ID, in.Call.ID), nil
}

func (j *Journal) Inspect(_ context.Context, in domain.Invocation) (domain.ToolResult, bool) {
	dir, err := j.dir(in)
	if err != nil {
		return domain.ToolResult{}, false
	}
	return readResult(dir)
}

func (j *Journal) RunOnce(ctx context.Context, in domain.Invocation, execute func() domain.ToolResult) domain.ToolResult {
	dir, err := j.dir(in)
	if err != nil {
		return failed("invalid tool invocation identity")
	}
	if result, ok := readResult(dir); ok {
		return result
	}
	if ctx.Err() != nil {
		return unknown("tool start canceled before a result could be recorded")
	}
	if err = makeDurableDir(dir, j.root); err != nil {
		return unknown("could not open tool execution journal")
	}
	marker, err := os.OpenFile(filepath.Join(dir, "started"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		if result, ok := readResult(dir); ok {
			return result
		}
		return unknown("tool already has a start claim and no verified result")
	}
	if err != nil {
		return unknown("could not claim tool execution")
	}
	if err = syncAndClose(marker); err != nil {
		return unknown("could not persist tool start claim")
	}
	if err = syncDir(dir); err != nil {
		return unknown("could not persist tool start claim")
	}
	result := execute()
	if !recordedOutcome(result.State) {
		return unknown("tool returned an invalid result state")
	}
	data, err := json.Marshal(result)
	if err != nil {
		return unknown("could not encode tool result")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return unknown("could not open tool result journal")
	}
	defer root.Close()
	if err = replaceFile(root, "result.json", 0600, strings.NewReader(string(data))); err != nil {
		return unknown("could not persist tool result")
	}
	return result
}

func readResult(dir string) (domain.ToolResult, bool) {
	file, err := os.Open(filepath.Join(dir, "result.json"))
	if err != nil {
		return domain.ToolResult{}, false
	}
	defer file.Close()
	var result domain.ToolResult
	if json.NewDecoder(io.LimitReader(file, 32<<20)).Decode(&result) != nil || !recordedOutcome(result.State) {
		return domain.ToolResult{}, false
	}
	return result, true
}

func recordedOutcome(state string) bool {
	return state == "succeeded" || state == "failed" || state == "unknown"
}

func makeDurableDir(dir, base string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	stop := filepath.Dir(filepath.Clean(base))
	for current := dir; ; current = filepath.Dir(current) {
		if err := syncDir(current); err != nil {
			return err
		}
		if filepath.Clean(current) == stop || filepath.Dir(current) == current {
			return nil
		}
	}
}

func syncDir(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	return syncAndClose(file)
}

func syncAndClose(file *os.File) error {
	return errors.Join(file.Sync(), file.Close())
}

func replaceFile(root *os.Root, name string, mode os.FileMode, contents io.Reader) error {
	dir := filepath.Dir(name)
	staging := filepath.Join(dir, ".tmp-"+rand.Text())
	file, err := root.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer root.Remove(staging)
	if _, err = io.Copy(file, contents); err != nil {
		file.Close()
		return err
	}
	if err = syncAndClose(file); err != nil {
		return err
	}
	if err = root.Rename(staging, name); err != nil {
		return err
	}
	parent, err := root.Open(dir)
	if err != nil {
		return err
	}
	return syncAndClose(parent)
}

func validID(value string) bool {
	if value == "" || value == "." || value == ".." || len(value) > 192 {
		return false
	}
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || strings.ContainsRune("-_.", ch) {
			continue
		}
		return false
	}
	return true
}

func failed(text string) domain.ToolResult  { return domain.ToolResult{State: "failed", Text: text} }
func unknown(text string) domain.ToolResult { return domain.ToolResult{State: "unknown", Text: text} }
