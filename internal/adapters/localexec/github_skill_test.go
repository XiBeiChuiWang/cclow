package localexec

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const githubFixtureSHA = "0123456789abcdef0123456789abcdef01234567"

type githubFixtureTransport func(*http.Request) (*http.Response, error)

func (f githubFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubSkillImportPinsArchiveAndSnapshotsSelectedDirectory(t *testing.T) {
	archive := githubFixtureArchive(t,
		zipFixtureEntry{"org-repo-sha/README.md", "repository README", 0644},
		zipFixtureEntry{"org-repo-sha/skills/triage/SKILL.md", "---\ndescription: Triage alerts\n---\n# Triage", 0644},
		zipFixtureEntry{"org-repo-sha/skills/triage/references/guide.md", "versioned guide", 0644},
		zipFixtureEntry{"org-repo-sha/skills/other/SKILL.md", "other Skill", 0644},
		zipFixtureEntry{"org-repo-sha/unrelated/link", "../README.md", os.ModeSymlink | 0777},
	)
	var requests []string
	location := "https://codeload.github.com/org/repo/legacy.zip/" + githubFixtureSHA
	client := githubFixtureTransport(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("public archive request sent login material")
		}
		switch r.URL.Host {
		case "api.github.com":
			if strings.Contains(r.URL.Path, "/commits/") {
				return githubFixtureResponse(http.StatusOK, []byte(githubFixtureSHA), ""), nil
			}
			return githubFixtureResponse(http.StatusFound, nil, location), nil
		case "codeload.github.com":
			return githubFixtureResponse(http.StatusOK, archive, ""), nil
		default:
			t.Fatalf("unexpected upstream %s", r.URL.Host)
			return nil, nil
		}
	})
	ex := New(t.TempDir(), "")
	cfg, err := ex.importGitHubSkill(context.Background(), client, "https://github.com/org/repo/tree/release/v1/skills/triage", "refs/heads/release/v1", "")
	if err != nil {
		t.Fatal(err)
	}
	wantRequests := []string{
		"https://api.github.com/repos/org/repo/commits/heads%2Frelease%2Fv1",
		"https://api.github.com/repos/org/repo/zipball/" + githubFixtureSHA,
		location,
	}
	if !slices.Equal(requests, wantRequests) {
		t.Fatalf("wrong ref or archive requested: %v", requests)
	}
	if cfg.Description != "Triage alerts" || cfg.Bundle == "" || cfg.Source == nil ||
		cfg.Source.Repository != "org/repo" || cfg.Source.Commit != githubFixtureSHA ||
		cfg.Source.Directory != "skills/triage" {
		t.Fatalf("missing snapshot or provenance: %+v", cfg)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	resource := domain.Resource{Data: raw}
	if got := ex.readSkill(resource, "references/guide.md", 0); got.State != "succeeded" || got.Text != "versioned guide" {
		t.Fatalf("reference did not survive snapshotting: %+v", got)
	}
	if got := ex.readSkill(resource, "README.md", 0); got.State != "failed" {
		t.Fatalf("file outside the requested Skill was included: %+v", got)
	}
	local := githubFixtureArchive(t,
		zipFixtureEntry{"SKILL.md", cfg.Text, 0644},
		zipFixtureEntry{"references/guide.md", "versioned guide", 0644},
	)
	uploaded, err := ex.PutSkill(context.Background(), "skill.zip", bytes.NewReader(local))
	if err != nil || uploaded.Bundle != cfg.Bundle {
		t.Fatalf("identical local and GitHub bundles should share the snapshot: %+v, %v", uploaded, err)
	}
}

func TestGitHubSkillImportRejectsUntrustedSourcesAndRedirects(t *testing.T) {
	for _, source := range []string{"https://github.com.example.org/org/repo", "https://token@github.com/org/repo", "https://github.com:8443/org/repo", "https://github.com/org/repo/tree/main/../private", "file:///org/repo"} {
		t.Run(source, func(t *testing.T) {
			ex := New(t.TempDir(), "")
			client := githubFixtureTransport(func(r *http.Request) (*http.Response, error) {
				t.Fatalf("invalid source reached %s", r.URL.Host)
				return nil, nil
			})
			if _, err := ex.importGitHubSkill(context.Background(), client, source, "", ""); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("invalid source was accepted: %v", err)
			}
		})
	}
	for _, redirect := range []string{
		"https://other.example.org/org/repo/legacy.zip/" + githubFixtureSHA,
		"http://codeload.github.com/org/repo/legacy.zip/" + githubFixtureSHA,
		"https://codeload.github.com/org/different/legacy.zip/" + githubFixtureSHA,
		"https://codeload.github.com/org/repo/legacy.zip/main",
	} {
		client := githubFixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "api.github.com" {
				t.Fatalf("unexpected request after redirect: %s", r.URL)
			}
			if strings.HasSuffix(r.URL.Path, "commits") {
				return githubFixtureResponse(http.StatusOK, []byte(`[{"sha":"`+githubFixtureSHA+`"}]`), ""), nil
			}
			return githubFixtureResponse(http.StatusFound, nil, redirect), nil
		})
		ex := New(t.TempDir(), "")
		if _, err := ex.importGitHubSkill(context.Background(), client, "org/repo", "", ""); err == nil {
			t.Fatalf("accepted archive redirect %s", redirect)
		}
	}
}

func TestGitHubSkillSourceHandlesCopiedFileLinks(t *testing.T) {
	for _, tc := range []struct {
		link, ref, wantRef, directory string
	}{
		{"https://github.com/org/repo/blob/main/SKILL.md?plain=1#L1", "", "main", "."},
		{"https://github.com/org/repo/blob/main/skills/triage/SKILL.md", "", "main", "skills/triage"},
		{"https://github.com/org/repo/blob/v1/skills/triage/SKILL.md", "refs/tags/v1", "tags/v1", "skills/triage"},
		{"https://github.com/org/repo/blob/release/v1/skills/SKILL.md", "refs/heads/release/v1", "heads/release/v1", "skills"},
		{"https://github.com/org/repo/blob/" + githubFixtureSHA + "/SKILL.md", "", githubFixtureSHA, "."},
	} {
		got, err := parseGitHubSkillSource(tc.link, tc.ref, "")
		if err != nil || got.Repository != "org/repo" || got.Ref != tc.wantRef || got.Directory != tc.directory {
			t.Errorf("source %s resolved as %+v, %v", tc.link, got, err)
		}
	}
	for _, link := range []string{"https://github.com/org/repo/blob/main/README.md", "https://github.com/org/repo/blob/main/../../SKILL.md"} {
		if _, err := parseGitHubSkillSource(link, "", ""); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("rejected file URL resolved: %s, %v", link, err)
		}
	}
}

func TestGitHubSkillArchiveFindsSingleNestedSkillAndRejectsAmbiguity(t *testing.T) {
	skill := zipFixtureEntry{"root/skills/single/SKILL.md", "# Single", 0644}
	archive := githubFixtureArchive(t, zipFixtureEntry{"root/README.md", "not in Skill", 0644}, skill)
	bundle, selected, err := unpackGitHubSkill(context.Background(), archive, "")
	if err != nil || selected != "skills/single" || len(bundle) != 1 || string(bundle["SKILL.md"]) != "# Single" {
		t.Fatalf("unexpected discovery result: %v %q %v", bundle, selected, err)
	}
	archive = githubFixtureArchive(t, skill, zipFixtureEntry{"root/skills/other/SKILL.md", "# Other", 0644})
	if _, _, err := unpackGitHubSkill(context.Background(), archive, ""); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("multiple Skills imported without an explicit path: %v", err)
	}
}

func TestGitHubSkillArchiveRejectsPathsLinksAndOversizedContent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		entry zipFixtureEntry
	}{
		{"traversal", zipFixtureEntry{"root/outside/../escape", "bad", 0644}},
		{"symbolic link", zipFixtureEntry{"root/skill/guide.md", "/etc/example", os.ModeSymlink | 0777}},
		{"portable alias", zipFixtureEntry{"root/skill/skill.md", "case alias", 0644}},
		{"oversized file", zipFixtureEntry{"root/skill/data.txt", strings.Repeat("x", maxSkillBytes+1), 0644}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			archive := githubFixtureArchive(t, zipFixtureEntry{"root/skill/SKILL.md", "# Valid", 0644}, tc.entry)
			if _, _, err := unpackGitHubSkill(context.Background(), archive, "skill"); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("unsafe archive was accepted: %v", err)
			}
		})
	}
}

type zipFixtureEntry struct {
	path string
	text string
	mode os.FileMode
}

func githubFixtureArchive(t *testing.T, entries ...zipFixtureEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.path, Method: zip.Deflate}
		header.SetMode(entry.mode)
		w, err := archive.CreateHeader(header)
		if err == nil {
			_, err = io.WriteString(w, entry.text)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func githubFixtureResponse(status int, data []byte, location string) *http.Response {
	headers := make(http.Header)
	if location != "" {
		headers.Set("Location", location)
	}
	return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(bytes.NewReader(data))}
}
