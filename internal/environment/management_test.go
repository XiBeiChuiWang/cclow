package environment

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagementInstallCreatesExecutableWithCleanEnvironment(t *testing.T) {
	t.Setenv("PLATFORM_SECRET_SHOULD_NOT_PASS", "private")
	root := t.TempDir()
	req := CLIInstallSpec{Kind: "command", Executable: "bin/tool", Command: []string{"/bin/sh", "-c", `test -z "$PLATFORM_SECRET_SHOULD_NOT_PASS" && mkdir -p bin && printf '#!/bin/sh\nprintf "fixture 1.0\\n"\n' > bin/tool && chmod +x bin/tool`}}
	result, e := InstallCLI(context.Background(), root, "tool", req, core.ExecutionConfig{Driver: "local"}, Options{}, func(string) {})
	if e != nil || !strings.Contains(result.Version, "fixture 1.0") {
		t.Fatal(result, e)
	}
	if info, e := os.Stat(filepath.Join(root, "bin/tool")); e != nil || info.Mode()&0111 == 0 {
		t.Fatal(info, e)
	}
}
func TestManagementInstallRejectsEscapedOrNonExecutable(t *testing.T) {
	for _, cmd := range []string{`ln -s /bin/sh tool`, `printf '#!/bin/sh\necho bad\n' > tool`} {
		_, e := InstallCLI(context.Background(), t.TempDir(), "tool", CLIInstallSpec{Kind: "command", Executable: "tool", Command: []string{"/bin/sh", "-c", cmd}}, core.ExecutionConfig{Driver: "local"}, Options{}, func(string) {})
		if e == nil {
			t.Fatal("unsafe or unverified executable accepted")
		}
	}
}

func TestManagementNPMAndPipInstallOfflinePackages(t *testing.T) {
	for _, kind := range []string{"npm", "pip"} {
		t.Run(kind, func(t *testing.T) {
			packageFile := offlineCLIPackage(t, kind)
			root := t.TempDir()
			executable := "bin/fixture"
			if kind == "npm" {
				executable = "node_modules/.bin/fixture"
			}
			installed, e := InstallCLI(t.Context(), root, "tool", CLIInstallSpec{Kind: kind, Package: packageFile, Executable: executable}, core.ExecutionConfig{Driver: "local"}, Options{}, func(string) {})
			if e != nil || !strings.Contains(installed.Version, "fixture 1.0") {
				t.Fatal(installed, e)
			}
		})
	}
}
func offlineCLIPackage(t *testing.T, kind string) string {
	t.Helper()
	if kind == "npm" {
		file := filepath.Join(t.TempDir(), "fixture.tgz")
		f, e := os.Create(file)
		if e != nil {
			t.Fatal(e)
		}
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		files := map[string]string{"package/package.json": `{"name":"cclow-fixture","version":"1.0.0","bin":{"fixture":"cli.js"}}`, "package/cli.js": "#!/usr/bin/env node\nconsole.log('fixture 1.0')\n"}
		for name, body := range files {
			if e = tw.WriteHeader(&tar.Header{Name: name, Size: int64(len(body)), Mode: 0755}); e != nil {
				t.Fatal(e)
			}
			if _, e = tw.Write([]byte(body)); e != nil {
				t.Fatal(e)
			}
		}
		tw.Close()
		gz.Close()
		f.Close()
		return file
	}
	file := filepath.Join(t.TempDir(), "cclow_fixture-1.0-py3-none-any.whl")
	f, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	zw := zip.NewWriter(f)
	files := map[string]string{"cclow_fixture.py": "def main():\n    print('fixture 1.0')\n", "cclow_fixture-1.0.dist-info/METADATA": "Metadata-Version: 2.1\nName: cclow-fixture\nVersion: 1.0\n", "cclow_fixture-1.0.dist-info/WHEEL": "Wheel-Version: 1.0\nGenerator: fixture\nRoot-Is-Purelib: true\nTag: py3-none-any\n", "cclow_fixture-1.0.dist-info/entry_points.txt": "[console_scripts]\nfixture = cclow_fixture:main\n", "cclow_fixture-1.0.dist-info/RECORD": ""}
	for name, body := range files {
		w, e := zw.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(body)); e != nil {
			t.Fatal(e)
		}
	}
	zw.Close()
	f.Close()
	return file
}

func TestManagementDockerInstallsInPersistentDedicatedContainer(t *testing.T) {
	root := t.TempDir()
	var definitions []map[string]any
	created, removed := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1.47/containers/create":
			var definition map[string]any
			if e := json.NewDecoder(r.Body).Decode(&definition); e != nil {
				t.Error(e)
			}
			definitions = append(definitions, definition)
			created++
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"Id":"install-%d"}`, created)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/start"):
			if created == 1 {
				if e := os.MkdirAll(filepath.Join(root, "bin"), 0700); e != nil {
					t.Error(e)
				}
				if e := os.WriteFile(filepath.Join(root, "bin/tool"), []byte("#!/bin/sh\necho fixture 1.0\n"), 0755); e != nil {
					t.Error(e)
				}
			}
			w.WriteHeader(204)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/json"):
			io.WriteString(w, `{"State":{"Running":false,"ExitCode":0}}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/logs"):
			if created == 1 {
				io.WriteString(w, strings.Repeat("x", (2<<20)+10))
			} else {
				io.WriteString(w, "fixture 1.0\n")
			}
		case r.Method == "DELETE":
			removed++
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	result, e := InstallCLI(t.Context(), root, "install-version", CLIInstallSpec{Kind: "command", Executable: "bin/tool", Command: []string{"install-fixture"}}, core.ExecutionConfig{Driver: "docker", Image: "fixture@sha256:" + strings.Repeat("a", 64)}, Options{DataRoot: t.TempDir(), BaseURL: server.URL, Client: server.Client()}, func(string) {})
	if e != nil || result.Executable != "/cli/install-version/bin/tool" || result.Version != "fixture 1.0" || created != 2 || removed != 2 {
		t.Fatal(result, e, created, removed)
	}
	for _, def := range definitions {
		host := def["HostConfig"].(map[string]any)
		if host["ReadonlyRootfs"] != true {
			t.Fatal(def)
		}
		mounts := host["Mounts"].([]any)
		mount := mounts[0].(map[string]any)
		if len(mounts) != 1 || mount["ReadOnly"] != false || mount["Target"] != "/cli/install-version" {
			t.Fatal(mounts)
		}
		for _, v := range def["Env"].([]any) {
			if strings.HasPrefix(v.(string), "PLATFORM_SECRET") {
				t.Fatal("inherited secret")
			}
		}
	}
}

func TestManagementInstallAcceptsExecutableWithoutVersionFlag(t *testing.T) {
	result, e := InstallCLI(t.Context(), t.TempDir(), "tool", CLIInstallSpec{Kind: "command", Executable: "tool", Command: []string{"/bin/sh", "-c", `printf '#!/bin/sh\nexit 1\n' > tool; chmod +x tool`}}, core.ExecutionConfig{Driver: "local"}, Options{}, func(string) {})
	if e != nil || result.Executable == "" || result.Version != "" {
		t.Fatal(result, e)
	}
}

func TestManagementDockerRealInstall(t *testing.T) {
	image := os.Getenv("CCLOW_TEST_DOCKER_IMAGE")
	if image == "" {
		t.Skip("set CCLOW_TEST_DOCKER_IMAGE for dedicated real container installation")
	}
	for _, kind := range []string{"command", "pip", "npm-missing"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			mountID := "install-fixture"
			spec := CLIInstallSpec{Kind: "command", Executable: "bin/fixture", Command: []string{"python3", "-c", `import os;os.makedirs('bin');open('bin/fixture','w').write('#!/usr/bin/env python3\nprint("fixture 1.0")\n');os.chmod('bin/fixture',0o755)`}}
			if kind == "pip" {
				wheel, e := os.ReadFile(offlineCLIPackage(t, "pip"))
				if e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(root, "cclow_fixture-1.0-py3-none-any.whl"), wheel, 0644); e != nil {
					t.Fatal(e)
				}
				spec.Kind = "pip"
				spec.Package = "/cli/" + mountID + "/cclow_fixture-1.0-py3-none-any.whl"
			}
			if kind == "npm-missing" {
				spec.Kind = "npm"
				spec.Package = "unavailable-fixture"
			}
			got, e := InstallCLI(t.Context(), root, mountID, spec, core.ExecutionConfig{Driver: "docker", Image: image}, Options{DataRoot: t.TempDir(), Socket: os.Getenv("CCLOW_TEST_DOCKER_SOCKET")}, func(string) {})
			if kind == "npm-missing" {
				if e == nil {
					t.Fatal("missing npm runtime accepted")
				}
				return
			}
			if e != nil || got.Version != "fixture 1.0" {
				t.Fatal(got, e)
			}
		})
	}
}
