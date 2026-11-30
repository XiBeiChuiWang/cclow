package skills

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
)

const MaxUploadBytes = 20 << 20
const MaxGitHubArchiveBytes = 64 << 20
const MaxExtractedBytes = 128 << 20

type ImportCandidate struct {
	Requires       *core.SkillRequirements `json:"requires,omitempty"`
	Path           string                  `json:"path"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	Files          map[string]string       `json:"files"`
	ContentVersion string                  `json:"content_version"`
	Contents       map[string][]byte       `json:"-"`
}
type ImportIssue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}
type GitHubImportRequest struct {
	Repository    string `json:"repository"`
	Ref           string `json:"ref,omitempty"`
	Path          string `json:"path,omitempty"`
	CredentialRef string `json:"credential_ref,omitempty"`
}

type GitHubImporter struct {
	// URLs are checked against official HTTPS hosts even with a custom transport.
	Transport http.RoundTripper
	OnInvalid func(ImportIssue)
}

func importError(message string) error { return core.Invalid("INVALID_SKILL_IMPORT", message) }
func safeImportPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\:\x00") {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// ParseImport validates the whole archive before preparing any package. It never
// executes code, follows links, or extracts archive-selected paths onto disk.
func unsafeZIPExtra(extra []byte) bool {
	for len(extra) > 0 {
		if len(extra) < 4 {
			return true
		}
		kind := binary.LittleEndian.Uint16(extra)
		size := int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if size > len(extra) {
			return true
		}
		// PKWARE Unix links store a target after the twelve-byte fixed fields.
		// ASi Unix can override file type independently of the ZIP external mode.
		if kind == 0x000d && size > 12 || kind == 0x756e {
			return true
		}
		extra = extra[size:]
	}
	return false
}
func ParseImport(filename string, data []byte, github bool, subdir string) ([]ImportCandidate, error) {
	return parseImport(filename, data, github, subdir, nil)
}

func parseImport(filename string, data []byte, github bool, subdir string, onInvalid func(ImportIssue)) ([]ImportCandidate, error) {
	limit := MaxUploadBytes
	if github {
		limit = MaxGitHubArchiveBytes
	}
	if len(data) > limit {
		return nil, importError("archive exceeds upload limit")
	}
	if subdir != "" && !safeImportPath(subdir) {
		return nil, importError("repository path must be a relative directory")
	}
	contents := map[string][]byte{}
	if !github && filename == "SKILL.md" {
		if len(data) > MaxFileBytes {
			return nil, importError("Skill resource exceeds 1 MiB")
		}
		contents["SKILL.md"] = data
	} else {
		if !strings.EqualFold(filepath.Ext(filename), ".zip") {
			return nil, importError("upload must be ZIP or SKILL.md")
		}
		archive, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if e != nil {
			return nil, importError("invalid ZIP archive")
		}
		seen := map[string]bool{}
		total := uint64(0)
		// This structural bound prevents archives of millions of empty entries from
		// exhausting memory while allowing 128 full 256-file Skill packages.
		if len(archive.File) > 32768 {
			return nil, importError("archive exceeds 32768 entries")
		}
		for _, f := range archive.File {
			name := strings.TrimSuffix(f.Name, "/")
			if !safeImportPath(name) || seen[name] {
				return nil, importError("unsafe or duplicate archive path")
			}
			seen[name] = true
			if unsafeZIPExtra(f.Extra) {
				return nil, importError("archive link metadata is forbidden")
			}
			mode := f.Mode()
			if mode&os.ModeType != 0 && !mode.IsDir() {
				return nil, importError("archive links and special files are forbidden")
			}
			if mode.IsDir() {
				if f.UncompressedSize64 != 0 {
					return nil, importError("invalid archive directory")
				}
				continue
			}
			// Bound the decompressed bytes even for files outside a selected subdirectory.
			if f.UncompressedSize64 > MaxExtractedBytes || total+f.UncompressedSize64 > MaxExtractedBytes {
				return nil, importError("archive exceeds 128 MiB decompressed")
			}
			rd, e := f.Open()
			if e != nil {
				return nil, importError("invalid ZIP member")
			}
			b, e := io.ReadAll(io.LimitReader(rd, int64(MaxExtractedBytes)-int64(total)+1))
			rd.Close()
			if e != nil {
				return nil, importError("invalid ZIP member")
			}
			total += uint64(len(b))
			if total > MaxExtractedBytes {
				return nil, importError("archive exceeds 128 MiB decompressed")
			}
			contents[name] = b
		}
		if github {
			prefix := ""
			for name := range contents {
				parts := strings.SplitN(name, "/", 2)
				if len(parts) != 2 {
					return nil, importError("GitHub archive requires one repository root")
				}
				if prefix == "" {
					prefix = parts[0]
				} else if prefix != parts[0] {
					return nil, importError("GitHub archive requires one repository root")
				}
			}
			clean := map[string][]byte{}
			for name, b := range contents {
				clean[strings.TrimPrefix(name, prefix+"/")] = b
			}
			contents = clean
		}
	}
	if subdir != "" {
		clean := map[string][]byte{}
		for name, b := range contents {
			if strings.HasPrefix(name, subdir+"/") {
				clean[strings.TrimPrefix(name, subdir+"/")] = b
			}
		}
		contents = clean
	}
	var roots []string
	for name := range contents {
		if path.Base(name) == "SKILL.md" {
			roots = append(roots, path.Dir(name))
		}
	}
	sort.Strings(roots)
	if len(roots) == 0 {
		return nil, importError("no SKILL.md packages found")
	}
	if len(roots) > 128 {
		return nil, importError("at most 128 Skill candidates are supported")
	}
	// Reuse the established frontmatter, limits and content-version validation.
	temporary, e := os.MkdirTemp("", "cclow-skill-validate-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(temporary)
	reg, e := NewRegistry(temporary)
	if e != nil {
		return nil, e
	}
	result := make([]ImportCandidate, 0, len(roots))
	var firstInvalid error
	for i, root := range roots {
		candidate, err := prepareImportCandidate(reg, filepath.Join(temporary, fmt.Sprintf("candidate-%d", i)), root, contents)
		if err == nil {
			result = append(result, candidate)
			continue
		}
		var invalid invalidSkillPackage
		if !errors.As(err, &invalid) {
			return nil, err
		}
		file := path.Join(subdir, root, "SKILL.md")
		message := err.Error()
		message = strings.ToValidUTF8(message[:min(len(message), 512)], "")
		problem := importError(fmt.Sprintf("%q: %s", file, message))
		if !github {
			return nil, problem
		}
		if firstInvalid == nil {
			firstInvalid = problem
		}
		if onInvalid != nil {
			onInvalid(ImportIssue{Path: file, Message: message})
		}
	}
	if len(result) == 0 {
		return nil, firstInvalid
	}
	return result, nil
}

func prepareImportCandidate(reg *Registry, dir, root string, contents map[string][]byte) (ImportCandidate, error) {
	var candidate ImportCandidate
	files := map[string][]byte{}
	total := 0
	for name, b := range contents {
		relative := name
		if root != "." {
			var included bool
			relative, included = strings.CutPrefix(name, root+"/")
			if !included {
				continue
			}
		}
		if len(b) > MaxFileBytes {
			return candidate, invalidSkillPackage("Skill resource exceeds 1 MiB")
		}
		total += len(b)
		if total > MaxPackageBytes {
			return candidate, invalidSkillPackage("Skill package exceeds 8 MiB")
		}
		files[relative] = b
	}
	if len(files) > MaxPackageFiles {
		return candidate, invalidSkillPackage("Skill package exceeds 256 files")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return candidate, err
	}
	for name, b := range files {
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return candidate, err
		}
		if err := os.WriteFile(target, b, 0600); err != nil {
			return candidate, err
		}
	}
	p, err := reg.snapshot(core.SkillSource{Path: dir})
	if err != nil {
		return candidate, err
	}
	return ImportCandidate{Requires: p.Requires, Path: root, Name: p.Name, Description: p.Description, Files: p.Files, ContentVersion: p.Version, Contents: files}, nil
}
func githubRepository(repository string) (string, error) {
	if strings.HasPrefix(repository, "https://") {
		u, e := url.Parse(repository)
		if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", importError("official GitHub repository required")
		}
		repository = strings.TrimPrefix(u.Path, "/")
	}
	repository = strings.TrimSuffix(repository, ".git")
	p := strings.Split(repository, "/")
	if len(p) != 2 || !safeImportPath(repository) {
		return "", importError("repository must be owner/repo on github.com")
	}
	for _, s := range p {
		for _, c := range s {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
				return "", importError("invalid GitHub repository")
			}
		}
	}
	return repository, nil
}
func ValidateGitHubImport(in GitHubImportRequest) error {
	if _, e := githubRepository(in.Repository); e != nil {
		return e
	}
	if len(in.Ref) > 1024 || strings.ContainsAny(in.Ref, "\x00\r\n") {
		return importError("invalid GitHub reference")
	}
	if in.Path != "" && !safeImportPath(in.Path) {
		return importError("repository path must be relative")
	}
	return nil
}
func officialGitHubURL(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && (u.Host == "api.github.com" || u.Host == "codeload.github.com" || u.Host == "github.com")
}
func (g GitHubImporter) Import(ctx context.Context, in GitHubImportRequest, token string) ([]ImportCandidate, core.SkillProvenance, error) {
	source := core.SkillProvenance{Kind: "github"}
	if e := ValidateGitHubImport(in); e != nil {
		return nil, source, e
	}
	repo, _ := githubRepository(in.Repository)
	source.Repository = "https://github.com/" + repo
	source.Ref = in.Ref
	source.Path = in.Path
	client := &http.Client{Transport: g.Transport, Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !officialGitHubURL(req.URL) {
			return importError("untrusted GitHub redirect")
		}
		if req.URL.Host != "api.github.com" {
			req.Header.Del("Authorization")
		}
		return nil
	}}
	get := func(endpoint string, limit int, accept string) ([]byte, error) {
		u, e := url.Parse(endpoint)
		if e != nil || !officialGitHubURL(u) {
			return nil, importError("untrusted GitHub URL")
		}
		req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if e != nil {
			return nil, importError("invalid GitHub request")
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, e := client.Do(req)
		if e != nil {
			return nil, importError("GitHub request failed")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, importError("GitHub request rejected; check repository, reference and credential")
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
		if e != nil {
			return nil, importError("GitHub response could not be read")
		}
		if len(b) > limit {
			return nil, importError("GitHub response exceeds download limit")
		}
		return b, nil
	}
	ref := in.Ref
	if ref == "" {
		ref = "HEAD"
	}
	raw, e := get("https://api.github.com/repos/"+repo+"/commits/"+url.PathEscape(ref), 128, "application/vnd.github.sha")
	if e != nil {
		return nil, source, e
	}
	commit := strings.TrimSpace(string(raw))
	if len(commit) != 40 {
		return nil, source, importError("GitHub returned invalid commit")
	}
	for _, c := range commit {
		if !(c >= 'a' && c <= 'f' || c >= '0' && c <= '9') {
			return nil, source, importError("GitHub returned invalid commit")
		}
	}
	source.Commit = commit
	archive, e := get("https://api.github.com/repos/"+repo+"/zipball/"+commit, MaxGitHubArchiveBytes, "application/vnd.github+json")
	if e != nil {
		return nil, source, e
	}
	packages, e := parseImport("github.zip", archive, true, in.Path, g.OnInvalid)
	return packages, source, e
}
