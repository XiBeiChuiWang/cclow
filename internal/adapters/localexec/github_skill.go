package localexec

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const (
	maxGitHubArchiveBytes   = 32 << 20
	maxGitHubArchiveEntries = 4096
)

var (
	githubOwner = regexp.MustCompile("^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$")
	githubRepo  = regexp.MustCompile("^[A-Za-z0-9_.-]{1,100}$")
)

func (e *Executor) ImportGitHubSkill(ctx context.Context, repository, ref, directory string) (domain.SkillConfig, error) {
	return e.importGitHubSkill(ctx, http.DefaultTransport, repository, ref, directory)
}

func (e *Executor) importGitHubSkill(ctx context.Context, transport http.RoundTripper, repository, ref, directory string) (domain.SkillConfig, error) {
	source, err := parseGitHubSkillSource(repository, ref, directory)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("unexpected GitHub API redirect")
	}}
	apiURL := "https://api.github.com/repos/" + source.Repository
	source.Commit, err = resolveGitHubCommit(ctx, client, apiURL, source.Ref)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		// GitHub's ZIP API redirects once to its archive host. Only follow
		// the same repository and the pinned commit selected above.
		prefix := "/" + source.Repository
		u := req.URL
		if len(via) != 1 || u.Scheme != "https" || !strings.EqualFold(u.Host, "codeload.github.com") ||
			u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
			(!strings.EqualFold(u.Path, prefix+"/legacy.zip/"+source.Commit) &&
				!strings.EqualFold(u.Path, prefix+"/zip/"+source.Commit)) {
			return errors.New("unexpected GitHub archive location")
		}
		return nil
	}
	archive, err := readGitHubResponse(ctx, client, apiURL+"/zipball/"+source.Commit, "application/vnd.github+json", maxGitHubArchiveBytes)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	bundle, selected, err := unpackGitHubSkill(ctx, archive, source.Directory)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	skill, err := e.snapshotSkill(ctx, bundle, maxToolText)
	if err != nil {
		return domain.SkillConfig{}, err
	}
	source.Directory = selected
	skill.Source = &source
	return skill, nil
}

func parseGitHubSkillSource(repository, ref, directory string) (domain.GitHubSkillSource, error) {
	invalidSource := func() error {
		return fmt.Errorf("%w: enter owner/repo or a GitHub repository, Skill folder, or SKILL.md URL", domain.ErrInvalid)
	}
	repository = strings.TrimSpace(repository)
	if len(repository) > 4096 {
		return domain.GitHubSkillSource{}, invalidSource()
	}
	repoPath := repository
	if strings.Contains(repository, "://") {
		u, err := url.Parse(repository)
		if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil {
			return domain.GitHubSkillSource{}, invalidSource()
		}
		// GitHub file links may include a display query or line anchor.
		// The URL is only an input format. No query or fragment is sent upstream.
		repoPath = strings.TrimPrefix(u.Path, "/")
	}
	owner, rest, ok := strings.Cut(strings.TrimSuffix(repoPath, "/"), "/")
	repo, suffix, _ := strings.Cut(rest, "/")
	repo = strings.TrimSuffix(repo, ".git")
	if !ok || !githubOwner.MatchString(owner) || !githubRepo.MatchString(repo) || repo == "." || repo == ".." {
		return domain.GitHubSkillSource{}, invalidSource()
	}
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "refs/")
	directory = strings.TrimSuffix(strings.TrimSpace(directory), "/")
	if suffix != "" {
		kind, location, ok := strings.Cut(suffix, "/")
		if !ok || location == "" || (kind != "tree" && kind != "blob") {
			return domain.GitHubSkillSource{}, invalidSource()
		}
		var embeddedDirectory string
		if ref == "" {
			ref, embeddedDirectory, _ = strings.Cut(location, "/")
		} else {
			locationRef := strings.TrimPrefix(strings.TrimPrefix(ref, "heads/"), "tags/")
			if location != locationRef {
				embeddedDirectory, ok = strings.CutPrefix(location, locationRef+"/")
				if !ok {
					return domain.GitHubSkillSource{}, fmt.Errorf("%w: GitHub URL and explicit ref do not match", domain.ErrInvalid)
				}
			}
		}
		if kind == "blob" {
			if path.Base(embeddedDirectory) != "SKILL.md" || !validSkillZipPath(embeddedDirectory) {
				return domain.GitHubSkillSource{}, invalidSource()
			}
			embeddedDirectory = path.Dir(embeddedDirectory)
		}
		if embeddedDirectory != "" && directory != "" && embeddedDirectory != directory {
			return domain.GitHubSkillSource{}, fmt.Errorf("%w: GitHub URL and explicit Skill directory do not match", domain.ErrInvalid)
		}
		if embeddedDirectory != "" {
			directory = embeddedDirectory
		}
	}
	if ref != "" && !validGitHubRef(ref) {
		return domain.GitHubSkillSource{}, fmt.Errorf("%w: invalid GitHub branch, tag, or commit", domain.ErrInvalid)
	}
	// "." explicitly requests a repository-root SKILL.md; empty permits discovery.
	if directory != "." && directory != "" && !validSkillZipPath(directory) {
		return domain.GitHubSkillSource{}, fmt.Errorf("%w: Skill directory must be a repository-relative path", domain.ErrInvalid)
	}
	return domain.GitHubSkillSource{Repository: owner + "/" + repo, Ref: ref, Directory: directory}, nil
}

func validGitHubRef(ref string) bool {
	return len(ref) <= 255 && validSkillZipPath(ref) && !strings.HasPrefix(ref, "-") &&
		!strings.HasSuffix(ref, ".") && !strings.HasSuffix(ref, ".lock") &&
		!strings.Contains(ref, "..") && !strings.Contains(ref, "@{") &&
		!strings.ContainsAny(ref, "~^?*[") && strings.IndexFunc(ref, unicode.IsSpace) == -1
}

func resolveGitHubCommit(ctx context.Context, client *http.Client, apiURL, ref string) (string, error) {
	const maxCommitResponse = 1 << 20
	var commit string
	if ref == "" {
		raw, err := readGitHubResponse(ctx, client, apiURL+"/commits?per_page=1", "application/vnd.github+json", maxCommitResponse)
		if err != nil {
			return "", err
		}
		var commits []struct {
			SHA string `json:"sha"`
		}
		if json.Unmarshal(raw, &commits) == nil && len(commits) == 1 {
			commit = commits[0].SHA
		}
	} else {
		raw, err := readGitHubResponse(ctx, client, apiURL+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha", maxCommitResponse)
		if err != nil {
			return "", err
		}
		commit = strings.TrimSpace(string(raw))
	}
	if len(commit) == 40 {
		if _, err := hex.DecodeString(commit); err == nil {
			return strings.ToLower(commit), nil
		}
	}
	return "", fmt.Errorf("%w: GitHub did not return a complete commit SHA", domain.ErrInvalid)
}

func readGitHubResponse(ctx context.Context, client *http.Client, target, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "cclow-skill-import")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: could not fetch the public GitHub repository or archive", domain.ErrInvalid)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: GitHub repository or ref not found; for a branch containing slashes, enter the ref explicitly", domain.ErrInvalid)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, fmt.Errorf("%w: GitHub rate limit reached; try again later", domain.ErrInvalid)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w: GitHub returned HTTP %d", domain.ErrInvalid, resp.StatusCode)
	case resp.ContentLength > limit:
		return nil, fmt.Errorf("%w: GitHub response exceeds the download limit", domain.ErrInvalid)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: could not read the GitHub response", domain.ErrInvalid)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: GitHub response exceeds the download limit", domain.ErrInvalid)
	}
	return data, nil
}

func unpackGitHubSkill(ctx context.Context, data []byte, directory string) (map[string][]byte, string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > maxGitHubArchiveEntries {
		return nil, "", fmt.Errorf("%w: invalid GitHub ZIP or repository entry limit exceeded", domain.ErrInvalid)
	}
	names := make(map[string]string, len(archive.File))
	entries := make(map[string]*zip.File, len(archive.File))
	var root string
	for _, file := range archive.File {
		name := strings.TrimSuffix(file.Name, "/")
		if !validSkillZipPath(name) {
			return nil, "", fmt.Errorf("%w: GitHub ZIP contains an unsupported path", domain.ErrInvalid)
		}
		inside, relative, nested := strings.Cut(name, "/")
		if root == "" {
			root = inside
		}
		if inside != root || !nested && !file.Mode().IsDir() {
			return nil, "", fmt.Errorf("%w: GitHub ZIP must contain a single archive root", domain.ErrInvalid)
		}
		if !nested {
			continue
		}
		if _, exists := entries[relative]; exists {
			return nil, "", fmt.Errorf("%w: GitHub ZIP contains duplicate paths", domain.ErrInvalid)
		}
		for item := relative; item != "."; item = path.Dir(item) {
			folded := strings.ToLower(item)
			if prior, exists := names[folded]; exists && prior != item {
				return nil, "", fmt.Errorf("%w: GitHub ZIP contains case-colliding paths", domain.ErrInvalid)
			}
			names[folded] = item
		}
		entries[relative] = file
	}
	if directory == "" {
		for name, file := range entries {
			if file.Mode().IsRegular() && path.Base(name) == "SKILL.md" {
				if directory != "" {
					return nil, "", fmt.Errorf("%w: repository contains multiple Skills; select a Skill directory", domain.ErrInvalid)
				}
				directory = path.Dir(name)
			}
		}
	}
	prefix := ""
	if directory != "." && directory != "" {
		prefix = directory + "/"
	}
	skill := entries[prefix+"SKILL.md"]
	if skill == nil || !skill.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%w: selected directory must contain SKILL.md", domain.ErrInvalid)
	}
	bundle, total, count := map[string][]byte{}, 0, 0
	for name, file := range entries {
		relative, selected := strings.CutPrefix(name, prefix)
		if !selected {
			continue
		}
		count++
		if count > maxSkillFiles {
			return nil, "", fmt.Errorf("%w: Skill ZIP entry limit exceeded", domain.ErrInvalid)
		}
		if file.Mode().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() {
			return nil, "", fmt.Errorf("%w: selected Skill contains an unsupported file type", domain.ErrInvalid)
		}
		if relative != "SKILL.md" && path.Base(relative) == "SKILL.md" {
			return nil, "", fmt.Errorf("%w: selected directory contains multiple Skills; select one Skill directory", domain.ErrInvalid)
		}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if parent := entries[dir]; parent != nil && !parent.Mode().IsDir() {
				return nil, "", fmt.Errorf("%w: GitHub ZIP contains conflicting file and directory paths", domain.ErrInvalid)
			}
		}
		content, err := readSkillZipFile(ctx, file, maxSkillBytes-total)
		if err != nil {
			return nil, "", err
		}
		total += len(content)
		bundle[relative] = content
	}
	return bundle, directory, nil
}
