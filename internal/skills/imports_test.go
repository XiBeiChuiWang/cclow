package skills_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/XiBeiChuiWang/cclow/internal/skills"
)

const skillMD = "---\nname: example\ndescription: fixture skill\n---\nRead references.\n"

type zipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func importZIP(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestImportStandaloneAndMultipleCandidates(t *testing.T) {
	p, e := skills.ParseImport("SKILL.md", []byte(skillMD), false, "")
	if e != nil || len(p) != 1 || p[0].Path != "." || p[0].Name != "example" || p[0].ContentVersion == "" {
		t.Fatal(p, e)
	}
	archive := importZIP(t, zipEntry{"repo-abc/one/SKILL.md", []byte(skillMD), 0600}, zipEntry{"repo-abc/two/SKILL.md", []byte(strings.Replace(skillMD, "example", "second", 1)), 0600}, zipEntry{"repo-abc/one/references/a.md", []byte("guide"), 0600})
	p, e = skills.ParseImport("archive.zip", archive, true, "")
	if e != nil || len(p) != 2 || p[0].Path != "one" || p[1].Path != "two" || len(p[0].Files) != 2 {
		t.Fatal(p, e)
	}
	p, e = skills.ParseImport("archive.zip", archive, true, "one")
	if e != nil || len(p) != 1 || p[0].Path != "." {
		t.Fatal(p, e)
	}
}

func TestGitHubImportFindsNestedSkillsDespiteInvalidCandidates(t *testing.T) {
	archive := importZIP(t,
		zipEntry{"repo-abc/skills/lark-doc/SKILL.md", []byte(skillMD), 0600},
		zipEntry{"repo-abc/skills/lark-doc/references/guide.md", []byte("guide"), 0600},
		zipEntry{"repo-abc/isolated/nested/good-skill/SKILL.md", []byte(skillMD), 0600},
		zipEntry{"repo-abc/tests/bad-skill/SKILL.md", []byte("Missing frontmatter"), 0600},
	)
	p, e := skills.ParseImport("github.zip", archive, true, "")
	if e != nil || len(p) != 2 || p[0].Path != "isolated/nested/good-skill" ||
		p[1].Path != "skills/lark-doc" || len(p[1].Files) != 2 {
		t.Fatalf("expected both valid packages at their repository-relative paths, got %v: %v", p, e)
	}
	p, e = skills.ParseImport("github.zip", archive, true, "isolated/nested/good-skill")
	if e != nil || len(p) != 1 || p[0].Path != "." {
		t.Fatalf("expected explicit path to override the default, got %v: %v", p, e)
	}
	_, e = skills.ParseImport("github.zip", archive, true, "tests/bad-skill")
	if e == nil || !strings.Contains(e.Error(), "tests/bad-skill/SKILL.md") {
		t.Fatalf("expected error to identify the rejected file, got %v", e)
	}
}

func TestImportRejectsUnsafeArchiveEntries(t *testing.T) {
	for _, entry := range []zipEntry{{"../escape", nil, 0600}, {"/absolute", nil, 0600}, {"C:/absolute", nil, 0600}, {"foo\\bar", nil, 0600}, {"foo/./bar", nil, 0600}, {"foo/../bar", nil, 0600}, {"link", []byte("SKILL.md"), os.ModeSymlink | 0777}, {"device", nil, os.ModeDevice | 0600}, {"pipe", nil, os.ModeNamedPipe | 0600}} {
		t.Run(entry.name, func(t *testing.T) {
			_, e := skills.ParseImport("x.zip", importZIP(t, zipEntry{"SKILL.md", []byte(skillMD), 0600}, entry), false, "")
			if e == nil {
				t.Fatal("accepted unsafe entry")
			}
		})
	}
	_, e := skills.ParseImport("x.zip", importZIP(t, zipEntry{"SKILL.md", []byte(skillMD), 0600}, zipEntry{"SKILL.md", []byte(skillMD), 0600}), false, "")
	if e == nil {
		t.Fatal("duplicate accepted")
	}
}
func TestImportEnforcesPackageAndUploadLimits(t *testing.T) {
	exact := append([]byte(skillMD), bytes.Repeat([]byte("x"), skills.MaxFileBytes-len(skillMD))...)
	if _, e := skills.ParseImport("SKILL.md", exact, false, ""); e != nil {
		t.Fatal("1 MiB boundary", e)
	}
	if _, e := skills.ParseImport("SKILL.md", append(exact, 'x'), false, ""); e == nil {
		t.Fatal("file limit bypass")
	}
	entries := []zipEntry{{"SKILL.md", []byte(skillMD), 0600}}
	for i := 1; i < skills.MaxPackageFiles; i++ {
		entries = append(entries, zipEntry{string(rune(0x100 + i)), nil, 0600})
	}
	if _, e := skills.ParseImport("x.zip", importZIP(t, entries...), false, ""); e != nil {
		t.Fatal("256 boundary", e)
	}
	entries = append(entries, zipEntry{"extra", nil, 0600})
	if _, e := skills.ParseImport("x.zip", importZIP(t, entries...), false, ""); e == nil {
		t.Fatal("file count bypass")
	}
	entries = []zipEntry{{"SKILL.md", exact, 0600}}
	for i := 1; i < 8; i++ {
		entries = append(entries, zipEntry{string(rune('a' + i)), bytes.Repeat([]byte("x"), skills.MaxFileBytes), 0600})
	}
	if _, e := skills.ParseImport("x.zip", importZIP(t, entries...), false, ""); e != nil {
		t.Fatal("8 MiB boundary", e)
	}
	entries = append(entries, zipEntry{"extra", []byte("x"), 0600})
	if _, e := skills.ParseImport("x.zip", importZIP(t, entries...), false, ""); e == nil {
		t.Fatal("package bytes bypass")
	}
	if _, e := skills.ParseImport("x.zip", make([]byte, skills.MaxUploadBytes+1), false, ""); e == nil {
		t.Fatal("upload limit bypass")
	}
	if _, e := skills.ParseImport("x.zip", make([]byte, skills.MaxGitHubArchiveBytes+1), true, ""); e == nil {
		t.Fatal("GitHub archive limit bypass")
	}
}

// A real local HTTP fixture receives official-host requests via an injected transport.
type fixtureTransport struct{ host string }

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	u := *r.URL
	clone.URL = &u
	clone.URL.Scheme = "http"
	clone.URL.Host = f.host
	return http.DefaultTransport.RoundTrip(clone)
}
func TestGitHubResolvesArbitraryRefBeforePrivateArchiveDownload(t *testing.T) {
	sha := strings.Repeat("a", 40)
	calls := 0
	archive := importZIP(t,
		zipEntry{"wrapper/pkg/one/SKILL.md", []byte(skillMD), 0600},
		zipEntry{"wrapper/pkg/two/SKILL.md", []byte(strings.Replace(skillMD, "example", "two", 1)), 0600},
		zipEntry{"wrapper/pkg/test/invalid/SKILL.md", []byte("Missing frontmatter"), 0600},
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer private-fixture-token" {
			t.Error("missing private authorization")
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/acme/skills/commits/"):
			if !strings.HasSuffix(r.URL.Path, "feature/slash") {
				t.Error(r.URL.Path)
			}
			if r.Header.Get("Accept") != "application/vnd.github.sha" {
				t.Error("commit resolution must request SHA-only media type")
			}
			io.WriteString(w, sha+"\n")
		case r.URL.Path == "/repos/acme/skills/zipball/"+sha:
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	var skipped []skills.ImportIssue
	g := skills.GitHubImporter{
		Transport: fixtureTransport{strings.TrimPrefix(server.URL, "http://")},
		OnInvalid: func(issue skills.ImportIssue) { skipped = append(skipped, issue) },
	}
	packages, source, e := g.Import(context.Background(), skills.GitHubImportRequest{Repository: "https://github.com/acme/skills", Ref: "feature/slash", Path: "pkg"}, "private-fixture-token")
	if e != nil || len(packages) != 2 || source.Commit != sha || calls != 2 {
		t.Fatal(packages, source, calls, e)
	}
	if len(skipped) != 1 || skipped[0].Path != "pkg/test/invalid/SKILL.md" || skipped[0].Message == "" {
		t.Fatalf("incorrect diagnostics for skipped candidates: %+v", skipped)
	}
	raw, _ := json.Marshal(source)
	if bytes.Contains(raw, []byte("private-fixture-token")) {
		t.Fatal("token leaked")
	}
}
func TestGitHubRejectsUntrustedRepositoryAndRedirect(t *testing.T) {
	g := skills.GitHubImporter{}
	for _, repo := range []string{"http://github.com/a/b", "https://evil.example/a/b", "https://github.com@evil.example/a/b", "https://github.com/a/b?token=secret", "a/../b", "https://github.com/a/b/tree/main"} {
		if _, _, e := g.Import(context.Background(), skills.GitHubImportRequest{Repository: repo}, ""); e == nil {
			t.Fatal("untrusted repository", repo)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://evil.example/leak")
		w.WriteHeader(302)
		io.WriteString(w, "private-fixture-token")
	}))
	defer srv.Close()
	g.Transport = fixtureTransport{strings.TrimPrefix(srv.URL, "http://")}
	_, _, e := g.Import(context.Background(), skills.GitHubImportRequest{Repository: "a/b"}, "private-fixture-token")
	if e == nil || strings.Contains(e.Error(), "private-fixture-token") {
		t.Fatal("unsafe redirect or secret leak", e)
	}
}

// Exact archive-size boundaries use uncompressed ZIP entries outside the Skill
// subtree; the Skill itself stays small and valid.
func archiveAtSize(t *testing.T, size int, github bool) []byte {
	t.Helper()
	prefix := ""
	if github {
		prefix = "wrapper/"
	}
	build := func(padding int) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.CreateHeader(&zip.FileHeader{Name: prefix + "padding.bin", Method: zip.Store})
		io.CopyN(f, zeroImportReader{}, int64(padding))
		f, _ = w.CreateHeader(&zip.FileHeader{Name: prefix + "pkg/SKILL.md", Method: zip.Store})
		f.Write([]byte(skillMD))
		if e := w.Close(); e != nil {
			t.Fatal(e)
		}
		return b.Bytes()
	}
	overhead := len(build(0))
	return build(size - overhead)
}

type zeroImportReader struct{}

func (zeroImportReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }
func TestImportExactArchiveByteLimits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limit  int
		github bool
	}{{"upload", skills.MaxUploadBytes, false}, {"github", skills.MaxGitHubArchiveBytes, true}} {
		t.Run(tc.name, func(t *testing.T) {
			archive := archiveAtSize(t, tc.limit, tc.github)
			if len(archive) != tc.limit {
				t.Fatal("fixture size")
			}
			if _, e := skills.ParseImport("boundary.zip", archive, tc.github, ""); e != nil {
				t.Fatal("exact archive boundary rejected", e)
			}
			archive = append(archive, 0)
			if _, e := skills.ParseImport("boundary.zip", archive, tc.github, ""); e == nil {
				t.Fatal("archive byte limit bypassed")
			}
		})
	}
}
func TestImportExactDecompressedLimit(t *testing.T) {
	build := func(extra int) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		f, _ := w.Create("pkg/SKILL.md")
		f.Write([]byte(skillMD))
		remaining := skills.MaxExtractedBytes - len(skillMD) + extra
		for i := 0; remaining > 0; i++ {
			count := min(remaining, skills.MaxFileBytes)
			f, _ = w.Create("outside/" + strconv.Itoa(i))
			io.CopyN(f, zeroImportReader{}, int64(count))
			remaining -= count
		}
		w.Close()
		return b.Bytes()
	}
	if _, e := skills.ParseImport("exact.zip", build(0), false, ""); e != nil {
		t.Fatal("128 MiB boundary rejected", e)
	}
	if _, e := skills.ParseImport("oversize.zip", build(1), false, ""); e == nil {
		t.Fatal("decompression limit bypassed")
	}
}
func TestImportRejectsHardlinkMetadata(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create("SKILL.md")
	f.Write([]byte(skillMD))
	extra := make([]byte, 4+12+len("SKILL.md"))
	binary.LittleEndian.PutUint16(extra, 0x000d)
	binary.LittleEndian.PutUint16(extra[2:], uint16(len(extra)-4))
	copy(extra[16:], "SKILL.md")
	f, _ = w.CreateHeader(&zip.FileHeader{Name: "hardlink", Extra: extra})
	f.Write(nil)
	w.Close()
	if _, e := skills.ParseImport("hardlink.zip", b.Bytes(), false, ""); e == nil {
		t.Fatal("Unix hardlink target metadata accepted")
	}
}

func TestGitHubRedirectStripsPrivateTokenAndDefaultRef(t *testing.T) {
	sha := strings.Repeat("b", 40)
	archive := importZIP(t, zipEntry{"wrapper/SKILL.md", []byte(skillMD), 0600})
	codeload := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/private/commits/HEAD":
			if r.Header.Get("Authorization") != "Bearer private-fixture-token" {
				t.Error("private commit lookup lost token")
			}
			if r.Header.Get("Accept") != "application/vnd.github.sha" {
				t.Error("commit resolution must request SHA-only media type")
			}
			io.WriteString(w, sha+"\n")
		case "/repos/acme/private/zipball/" + sha:
			w.Header().Set("Location", "https://codeload.github.com/acme/private/archive")
			w.WriteHeader(302)
		case "/acme/private/archive":
			codeload = true
			if r.Header.Get("Authorization") != "" {
				t.Error("token forwarded to archive host")
			}
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	g := skills.GitHubImporter{Transport: fixtureTransport{strings.TrimPrefix(srv.URL, "http://")}}
	p, source, e := g.Import(t.Context(), skills.GitHubImportRequest{Repository: "acme/private"}, "private-fixture-token")
	if e != nil || len(p) != 1 || source.Commit != sha || !codeload {
		t.Fatal(source, e)
	}
}

func TestImportedSkillSnapshotsRejectContentDriftAndAllowAlias(t *testing.T) {
	candidates, e := skills.ParseImport("SKILL.md", []byte(skillMD), false, "")
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	dir := t.TempDir()
	if e = os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0600); e != nil {
		t.Fatal(e)
	}
	reg, e := skills.NewRegistry(root)
	if e != nil {
		t.Fatal(e)
	}
	source := core.SkillSource{Path: dir, Alias: "renamed", Provenance: &core.SkillProvenance{Kind: "upload", ContentVersion: candidates[0].ContentVersion}}
	if p, e := reg.Snapshot(nil, []core.SkillSource{source}); e != nil || len(p) != 1 || p[0].Name != "renamed" {
		t.Fatal("alias changed source content identity", e)
	}
	if e = os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD+"changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = reg.Snapshot(nil, []core.SkillSource{source}); e == nil {
		t.Fatal("immutable imported package silently changed for new Runs")
	}
}
