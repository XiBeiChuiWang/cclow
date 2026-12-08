package localexec

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
	"gopkg.in/yaml.v3"
)

const (
	maxSkillFiles          = 256
	maxSkillBytes          = 16 << 20
	maxInstalledSkillFiles = 4096
	maxInstalledSkillBytes = 32 << 20
	maxInstalledSkillPage  = 256 << 10
)

func (e *Executor) PutSkill(ctx context.Context, name string, body io.Reader) (domain.SkillConfig, error) {
	if body == nil {
		return domain.SkillConfig{}, domain.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: body}, maxSkillBytes+1))
	if err != nil {
		return domain.SkillConfig{}, err
	}
	if len(data) == 0 || len(data) > maxSkillBytes {
		return domain.SkillConfig{}, fmt.Errorf("%w: invalid Skill upload size", domain.ErrInvalid)
	}
	bundle := map[string][]byte{"SKILL.md": data}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md":
	case ".zip":
		bundle, err = unpackSkill(ctx, data)
		if err != nil {
			return domain.SkillConfig{}, err
		}
	default:
		return domain.SkillConfig{}, fmt.Errorf("%w: upload SKILL.md or a Skill ZIP", domain.ErrInvalid)
	}
	return e.snapshotSkill(ctx, bundle, maxToolText)
}

func (e *Executor) InstalledCLISkill(ctx context.Context, directory string) (domain.SkillConfig, error) {
	if e.cliRoot == "" || !validID(directory) {
		return domain.SkillConfig{}, domain.ErrInvalid
	}
	installed, err := os.OpenRoot(filepath.Join(e.cliRoot, "skills"))
	if err != nil {
		return domain.SkillConfig{}, domain.ErrNotFound
	}
	defer installed.Close()
	root, err := installed.OpenRoot(directory)
	if err != nil {
		return domain.SkillConfig{}, domain.ErrNotFound
	}
	defer root.Close()
	files := map[string][]byte{}
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if len(files) >= maxInstalledSkillFiles || !entry.Type().IsRegular() {
			return fmt.Errorf("%w: installed Skill must contain regular files within the package limit", domain.ErrInvalid)
		}
		f, err := root.Open(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: f}, int64(maxInstalledSkillBytes-total+1)))
		if err != nil {
			return err
		}
		total += len(data)
		if total > maxInstalledSkillBytes {
			return fmt.Errorf("%w: installed Skill exceeds the package size limit", domain.ErrInvalid)
		}
		files[path] = data
		return nil
	})
	if err != nil {
		return domain.SkillConfig{}, err
	}
	result, err := e.snapshotSkill(ctx, files, maxInstalledSkillPage)
	result.CLIOnly = true
	return result, err
}

func (e *Executor) snapshotSkill(ctx context.Context, bundle map[string][]byte, mainLimit int) (domain.SkillConfig, error) {
	text := string(bundle["SKILL.md"])
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" || len(text) > mainLimit {
		return domain.SkillConfig{}, fmt.Errorf("%w: invalid SKILL.md content", domain.ErrInvalid)
	}
	description, err := skillDescription(text)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	keys := make([]string, 0, len(bundle))
	for key := range bundle {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	digest := sha256.New()
	for _, key := range keys {
		_, _ = fmt.Fprintf(digest, "%d:%s%d:", len(key), key, len(bundle[key]))
		_, _ = digest.Write(bundle[key])
	}
	bundleID := hex.EncodeToString(digest.Sum(nil))
	if err := e.writeSkillBundle(ctx, bundleID, bundle, keys); err != nil {
		return domain.SkillConfig{}, err
	}
	return domain.SkillConfig{Text: text, Description: description, Bundle: bundleID}, nil
}

func unpackSkill(ctx context.Context, data []byte) (map[string][]byte, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > maxSkillFiles {
		return nil, fmt.Errorf("%w: invalid Skill ZIP or entry limit exceeded", domain.ErrInvalid)
	}
	all := map[string][]byte{}
	skillPath := ""
	total := 0
	for _, entry := range archive.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if !validSkillZipPath(name) || !entry.Mode().IsRegular() && !entry.Mode().IsDir() {
			return nil, fmt.Errorf("%w: unsupported Skill ZIP path", domain.ErrInvalid)
		}
		if entry.Mode().IsDir() {
			continue
		}
		if _, exists := all[name]; exists {
			return nil, fmt.Errorf("%w: duplicate Skill ZIP entry", domain.ErrInvalid)
		}
		raw, err := readSkillZipFile(ctx, entry, maxSkillBytes-total)
		if err != nil {
			return nil, err
		}
		total += len(raw)
		all[name] = raw
		if path.Base(name) == "SKILL.md" {
			if skillPath != "" {
				return nil, fmt.Errorf("%w: ZIP contains multiple Skills", domain.ErrInvalid)
			}
			skillPath = name
		}
	}
	if skillPath == "" {
		return nil, fmt.Errorf("%w: ZIP must contain SKILL.md", domain.ErrInvalid)
	}
	dir := path.Dir(skillPath)
	if dir == "." {
		return all, nil
	}
	bundle := map[string][]byte{}
	for name, content := range all {
		relative, ok := strings.CutPrefix(name, dir+"/")
		if !ok {
			return nil, fmt.Errorf("%w: ZIP entry outside Skill directory", domain.ErrInvalid)
		}
		bundle[relative] = content
	}
	return bundle, nil
}

func validSkillZipPath(name string) bool {
	return len(name) <= 4096 && fs.ValidPath(name) && name != "." &&
		!strings.ContainsAny(name, "\\:") && strings.IndexFunc(name, unicode.IsControl) == -1
}

func readSkillZipFile(ctx context.Context, entry *zip.File, remaining int) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(remaining) {
		return nil, fmt.Errorf("%w: expanded Skill ZIP exceeds size limit", domain.ErrInvalid)
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: unreadable Skill ZIP entry", domain.ErrInvalid)
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: reader}, int64(remaining+1)))
	if err != nil || len(data) > remaining {
		return nil, fmt.Errorf("%w: unreadable or oversized Skill ZIP entry", domain.ErrInvalid)
	}
	return data, nil
}

func skillDescription(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", nil
	}
	metadata, _, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---")
	if !ok {
		return "", fmt.Errorf("%w: incomplete Skill front matter", domain.ErrInvalid)
	}
	var parsed struct {
		Description string `yaml:"description"`
	}
	if yaml.Unmarshal([]byte(metadata), &parsed) != nil {
		return "", fmt.Errorf("%w: invalid Skill front matter", domain.ErrInvalid)
	}
	return strings.TrimSpace(parsed.Description), nil
}

func (e *Executor) writeSkillBundle(ctx context.Context, id string, bundle map[string][]byte, keys []string) error {
	dir := filepath.Join(e.root, "skills")
	if err := makeDurableDir(dir, e.root); err != nil {
		return err
	}
	target := filepath.Join(dir, id)
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		return nil
	}
	staging, err := os.MkdirTemp(dir, ".skill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	root, err := os.OpenRoot(staging)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, key := range keys {
		name := filepath.FromSlash(key)
		if err = root.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		if err = replaceFile(root, name, 0400, &contextReader{ctx: ctx, reader: bytes.NewReader(bundle[key])}); err != nil {
			return err
		}
		if err = makeDurableDir(filepath.Join(staging, filepath.Dir(name)), staging); err != nil {
			return err
		}
	}
	if err = os.Rename(staging, target); err != nil {
		if info, statErr := os.Stat(target); statErr != nil || !info.IsDir() {
			return err
		}
	}
	return syncDir(dir)
}

func (e *Executor) readSkill(resource domain.Resource, name string, offset int64) domain.ToolResult {
	var cfg domain.SkillConfig
	if err := json.Unmarshal(resource.Data, &cfg); err != nil {
		return failed("invalid Skill resource")
	}
	if name == "" {
		name = "SKILL.md"
	}
	name, err := workspacePath(name)
	if err != nil || name == "." {
		return failed("invalid Skill path")
	}
	if cfg.Bundle == "" {
		if name == "SKILL.md" && cfg.Text != "" {
			return skillPage(strings.NewReader(cfg.Text), int64(len(cfg.Text)), offset)
		}
		return failed("Skill reference file is unavailable")
	}
	if len(cfg.Bundle) != 64 {
		return failed("invalid Skill bundle")
	}
	if _, err = hex.DecodeString(cfg.Bundle); err != nil {
		return failed("invalid Skill bundle")
	}
	root, err := os.OpenRoot(filepath.Join(e.root, "skills", cfg.Bundle))
	if err != nil {
		return failed("published Skill bundle is unavailable")
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return failed("Skill reference file is unavailable")
	}
	file, err := root.Open(name)
	if err != nil {
		return failed("Skill reference file is unavailable")
	}
	defer file.Close()
	return skillPage(file, info.Size(), offset)
}

func skillPage(file io.ReaderAt, size, offset int64) domain.ToolResult {
	if offset < 0 || offset > size {
		return failed("invalid Skill file offset")
	}
	limit := domain.ToolResultContextBytes
	if size-offset > int64(limit) {
		// The model must receive the continuation as well as the page text.
		limit -= len(skillContinuation(size))
	}
	data, err := io.ReadAll(io.NewSectionReader(file, offset, int64(limit)+1))
	if err != nil || (!utf8.Valid(data) && len(data) <= limit) {
		return failed("Skill reference file is unreadable or is not text")
	}
	if len(data) > limit {
		end := limit
		for end > limit-utf8.UTFMax && !utf8.RuneStart(data[end]) {
			end--
		}
		data = data[:end]
	}
	if !utf8.Valid(data) {
		return failed("Skill reference file is unreadable or is not text")
	}
	result := string(data)
	if next := offset + int64(len(data)); next < size {
		result += skillContinuation(next)
	}
	return domain.ToolResult{State: "succeeded", Text: result}
}

func skillContinuation(offset int64) string {
	return fmt.Sprintf("\n[Read more with offset %d]", offset)
}
