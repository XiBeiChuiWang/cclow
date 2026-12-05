package localexec

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const maxStoredFile = 32 << 20

func (e *Executor) fileDir(tenant, conversation string) (string, error) {
	if !validID(tenant) || !validID(conversation) {
		return "", domain.ErrInvalid
	}
	return filepath.Join(e.root, "files", tenant, conversation), nil
}

func (e *Executor) PutFile(ctx context.Context, tenant, conversation, name, media, kind string, body io.Reader) (domain.File, error) {
	dir, err := e.fileDir(tenant, conversation)
	if err != nil {
		return domain.File{}, err
	}
	if kind != "input" && kind != "artifact" && kind != "attachment" && kind != "output" {
		return domain.File{}, fmt.Errorf("%w: invalid file kind", domain.ErrInvalid)
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\\\r\n\x00") {
		return domain.File{}, fmt.Errorf("%w: invalid file name", domain.ErrInvalid)
	}
	if body == nil {
		return domain.File{}, fmt.Errorf("%w: file body is required", domain.ErrInvalid)
	}
	buffered := bufio.NewReader(&contextReader{ctx: ctx, reader: body})
	if genericMediaType(media) {
		sample, _ := buffered.Peek(512)
		media = detectMediaType(name, sample)
	}
	parsedMedia, params, err := mime.ParseMediaType(media)
	if err != nil || !strings.Contains(parsedMedia, "/") {
		return domain.File{}, fmt.Errorf("%w: invalid media type", domain.ErrInvalid)
	}
	media = mime.FormatMediaType(parsedMedia, params)
	if err = makeDurableDir(dir, e.root); err != nil {
		return domain.File{}, err
	}
	staging, err := os.MkdirTemp(dir, ".upload-")
	if err != nil {
		return domain.File{}, err
	}
	defer os.RemoveAll(staging)
	content, err := os.OpenFile(filepath.Join(staging, "content"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return domain.File{}, err
	}
	size, err := io.Copy(content, io.LimitReader(buffered, maxStoredFile+1))
	if err != nil || size > maxStoredFile {
		content.Close()
		if err != nil {
			return domain.File{}, err
		}
		return domain.File{}, fmt.Errorf("%w: file exceeds the storage limit", domain.ErrInvalid)
	}
	if err = syncAndClose(content); err != nil {
		return domain.File{}, err
	}
	if err = ctx.Err(); err != nil {
		return domain.File{}, err
	}
	meta := domain.File{ID: rand.Text(), Name: name, MIME: media, Size: size, Kind: kind}
	metadata, err := os.OpenFile(filepath.Join(staging, "meta.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return domain.File{}, err
	}
	if err = json.NewEncoder(metadata).Encode(meta); err != nil {
		metadata.Close()
		return domain.File{}, err
	}
	if err = syncAndClose(metadata); err != nil {
		return domain.File{}, err
	}
	if err = syncDir(staging); err != nil {
		return domain.File{}, err
	}
	if err = os.Rename(staging, filepath.Join(dir, meta.ID)); err != nil {
		return domain.File{}, err
	}
	if err = syncDir(dir); err != nil {
		return domain.File{}, err
	}
	if err = e.indexFile(tenant, conversation, meta.ID); err != nil {
		return domain.File{}, err
	}
	return meta, nil
}

func genericMediaType(value string) bool {
	media, _, _ := mime.ParseMediaType(value)
	return value == "" || media == "application/octet-stream" || media == "binary/octet-stream"
}

func detectMediaType(name string, sample []byte) string {
	detected := http.DetectContentType(sample)
	if !strings.HasPrefix(detected, "text/plain") {
		return detected
	}
	// Keep a known text subtype such as JSON. A filename alone is
	// insufficient evidence for sending bytes to a multimodal model.
	extType := mime.TypeByExtension(filepath.Ext(name))
	media, _, _ := mime.ParseMediaType(extType)
	if media != "" && !strings.HasPrefix(media, "image/") && media != "application/pdf" {
		return extType
	}
	return detected
}

func (e *Executor) OpenFile(ctx context.Context, tenant, conversation, id string) (domain.File, io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return domain.File{}, nil, err
	}
	dir, err := e.fileDir(tenant, conversation)
	if err != nil || !validID(id) || strings.HasPrefix(id, ".") {
		return domain.File{}, nil, domain.ErrNotFound
	}
	root, err := os.OpenRoot(filepath.Join(dir, id))
	if errors.Is(err, os.ErrNotExist) {
		return domain.File{}, nil, domain.ErrNotFound
	}
	if err != nil {
		return domain.File{}, nil, err
	}
	defer root.Close()
	data, err := root.ReadFile("meta.json")
	if err != nil {
		return domain.File{}, nil, fmt.Errorf("read stored file metadata: %v", err)
	}
	var meta domain.File
	if err = json.Unmarshal(data, &meta); err != nil || meta.ID != id {
		return domain.File{}, nil, errors.New("stored file metadata is invalid")
	}
	content, err := root.Open("content")
	if err != nil {
		return domain.File{}, nil, fmt.Errorf("open stored file content: %v", err)
	}
	info, err := content.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != meta.Size {
		content.Close()
		return domain.File{}, nil, errors.New("stored file content is incomplete")
	}
	if genericMediaType(meta.MIME) {
		var sample [512]byte
		n, readErr := content.ReadAt(sample[:], 0)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			content.Close()
			return domain.File{}, nil, readErr
		}
		meta.MIME = detectMediaType(meta.Name, sample[:n])
	}
	return meta, content, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func workspacePath(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\\x00") || filepath.IsAbs(name) {
		return "", domain.ErrInvalid
	}
	for _, component := range strings.Split(name, "/") {
		if component == ".." {
			return "", domain.ErrInvalid
		}
	}
	return filepath.Clean(name), nil
}

// PrepareWorkspaceInputs makes attachments available to later runs even when
// the model does not call a local tool on the turn that received them.
func (e *Executor) PrepareWorkspaceInputs(ctx context.Context, run domain.Run, files []domain.File) error {
	if len(files) == 0 {
		return nil
	}
	if !validID(run.Tenant) || !validID(run.ConversationID) || !validID(run.ID) {
		return domain.ErrInvalid
	}
	workspace := filepath.Join(e.root, "workspaces", run.Tenant, run.ConversationID)
	if err := os.MkdirAll(workspace, 0700); err != nil {
		return err
	}
	return e.materializeInputs(ctx, workspace, run, files, false)
}

func (e *Executor) materializeInputs(ctx context.Context, workspace string, run domain.Run, files []domain.File, refresh bool) error {
	if len(files) == 0 {
		return nil
	}
	base := filepath.Join("inputs", run.ID)
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, ref := range files {
		if !validID(ref.ID) {
			return domain.ErrInvalid
		}
		dir := filepath.Join(base, ref.ID)
		if err = plainWorkspaceDirs(root, dir); err != nil {
			return err
		}
		if !refresh {
			info, statErr := root.Lstat(filepath.FromSlash(ref.WorkspaceInputPath(run.ID)))
			if statErr == nil && info.Mode().IsRegular() && info.Mode().Perm()&0222 == 0 && info.Size() == ref.Size {
				continue
			}
		}
		meta, input, err := e.OpenFile(ctx, run.Tenant, run.ConversationID, ref.ID)
		if err != nil {
			return err
		}
		err = replaceFile(root, filepath.FromSlash(meta.WorkspaceInputPath(run.ID)), 0400, &contextReader{ctx: ctx, reader: input})
		input.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) workspaceFile(ctx context.Context, workspace, kind string, args arguments, run domain.Run) domain.ToolResult {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return failed("could not open workspace")
	}
	defer root.Close()
	if kind == "file_list" && args.Path == "" {
		args.Path = "."
	}
	name, err := workspacePath(args.Path)
	if err != nil {
		return failed("invalid workspace path")
	}
	if kind == "file_write" {
		if args.Content == nil || name == "." || strings.Split(name, string(filepath.Separator))[0] == "inputs" {
			return failed("invalid or read-only workspace file")
		}
		if len(*args.Content) > maxStoredFile {
			return failed("workspace file exceeds the size limit")
		}
		if err = plainWorkspaceDirs(root, filepath.Dir(name)); err != nil {
			return failed("could not prepare workspace directory for writing")
		}
		if err = replaceFile(root, name, 0600, &contextReader{ctx: ctx, reader: strings.NewReader(*args.Content)}); err != nil {
			return failed("could not write workspace file")
		}
		return domain.ToolResult{State: "succeeded", Text: "Wrote " + filepath.ToSlash(name)}
	}
	info, err := root.Stat(name)
	if err != nil || (kind == "file_list" && !info.IsDir()) || (kind != "file_list" && !info.Mode().IsRegular()) {
		return failed("workspace path missing, invalid, or outside the workspace")
	}
	file, err := root.Open(name)
	if err != nil {
		return failed("could not open workspace path")
	}
	defer file.Close()
	switch kind {
	case "file_list":
		entries, err := file.ReadDir(2048)
		if err != nil && !errors.Is(err, io.EOF) {
			return failed("could not list workspace directory")
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			suffix := ""
			if entry.IsDir() {
				suffix = "/"
			}
			names = append(names, entry.Name()+suffix)
		}
		sort.Strings(names)
		data, _ := json.Marshal(names)
		return domain.ToolResult{State: "succeeded", Text: limitedText(string(data))}
	case "file_read":
		data, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: file}, maxToolText+1))
		if err != nil {
			return failed("could not read workspace file")
		}
		return domain.ToolResult{State: "succeeded", Text: limitedText(string(data))}
	case "file_publish":
		if args.Name == "" {
			args.Name = filepath.Base(name)
		}
		artifact, err := e.PutFile(ctx, run.Tenant, run.ConversationID, args.Name, args.MIME, "artifact", file)
		if err != nil {
			return failed("could not publish workspace file")
		}
		return domain.ToolResult{State: "succeeded", Text: "Published " + artifact.Name + " (" + artifact.ID + ")", Files: []domain.File{artifact}}
	}
	return failed("unsupported workspace file tool")
}

// Refuse linked ancestors before creating directories so users cannot write
// through an alias of the read-only input directory.
func plainWorkspaceDirs(root *os.Root, name string) error {
	if name == "." {
		return nil
	}
	var current string
	for _, component := range strings.Split(name, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := root.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := root.Mkdir(current, 0700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return domain.ErrInvalid
		}
	}
	return nil
}

func limitedText(text string) string {
	if len(text) <= maxToolText {
		return text
	}
	return text[:maxToolText] + "\n[output truncated]"
}

// FindFile locates a file within a tenant. The caller still authorizes access
// to the returned conversation before returning file information or content.
func (e *Executor) FindFile(ctx context.Context, tenant, id string) (string, domain.File, error) {
	if !validID(tenant) || !validID(id) || strings.HasPrefix(id, ".") {
		return "", domain.File{}, domain.ErrNotFound
	}
	if err := ctx.Err(); err != nil {
		return "", domain.File{}, err
	}
	data, err := os.ReadFile(filepath.Join(e.root, "file-index", tenant, id))
	if errors.Is(err, os.ErrNotExist) {
		return "", domain.File{}, domain.ErrNotFound
	}
	if err != nil {
		return "", domain.File{}, err
	}
	conversation := string(data)
	if !validID(conversation) {
		return "", domain.File{}, errors.New("stored file index is invalid")
	}
	meta, body, err := e.OpenFile(ctx, tenant, conversation, id)
	if err != nil {
		return "", domain.File{}, fmt.Errorf("indexed file is unavailable: %v", err)
	}
	body.Close()
	return conversation, meta, nil
}

func (e *Executor) indexFile(tenant, conversation, id string) error {
	dir := filepath.Join(e.root, "file-index", tenant)
	if err := makeDurableDir(dir, e.root); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return replaceFile(root, id, 0600, strings.NewReader(conversation))
}
