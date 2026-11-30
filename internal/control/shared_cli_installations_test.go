package control_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/config"
	"github.com/XiBeiChuiWang/cclow/internal/control"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	storemysql "github.com/XiBeiChuiWang/cclow/internal/store/mysql"
	"github.com/XiBeiChuiWang/cclow/internal/testutil"
)

func TestSharedCLIInstallReusesExistingReleaseAndPreservesPinnedVersion(t *testing.T) {
	ctx := t.Context()
	store, err := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(root, "packages", "lark-cli-1.0.100", "bin", "lark-cli")
	writeSharedExecutable(t, oldPath, "#!/bin/sh\nprintf 'lark-cli 1.0.100\\n'\n")
	if err = os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "bin", "lark-cli")
	if err = os.Symlink("../packages/lark-cli-1.0.100/bin/lark-cli", alias); err != nil {
		t.Fatal(err)
	}
	// Keep filesystem publication, version probes, queue and job state real.
	// The npm fixture replaces network access to the official package registry.
	fakeBin := t.TempDir()
	writeSharedExecutable(t, filepath.Join(fakeBin, "npm"), `#!/bin/sh
grep -Eq '"allowScripts"[[:space:]]*:[[:space:]]*\{[[:space:]]*"@larksuite/cli"[[:space:]]*:[[:space:]]*true' "$3/package.json" || exit 92
grep -Fxq '@larksuite:registry=https://registry.npmjs.org/' "$3/.npmrc" || exit 93
case "$7" in
  @larksuite/cli@1.0.101) version=1.0.101 ;;
  @larksuite/cli@1.0.102) exit 12 ;;
  @larksuite/cli@1.0.103) version=1.0.101 ;;
  *) exit 90 ;;
esac
dir="$3/node_modules/@larksuite/cli/bin"
mkdir -p "$dir" || exit 91
printf '#!/bin/sh\necho lark-cli %s\n' "$version" > "$dir/lark-cli"
chmod +x "$dir/lark-cli"
`)
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	m, err := control.New(ctx, store, &config.Config{Environment: config.Environment{
		DataRoot: t.TempDir(), CLIRoot: root, EnabledDrivers: []string{"local"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	w := control.NewManagementWorker(m)
	t.Cleanup(func() { w.Close(t.Context()) })
	p := core.Principal{SubjectType: "admin", SubjectID: "operator"}
	install := func(version, key string) core.ManagementJob {
		t.Helper()
		job, duplicate, err := m.CreateSharedCLIInstallation(ctx, p, control.SharedCLIInstallationRequest{ID: "lark-cli", Version: version}, key)
		if err != nil || duplicate {
			t.Fatalf("queue shared installation: duplicate=%t, err=%v", duplicate, err)
		}
		if worked, err := w.Once(ctx); err != nil || !worked {
			t.Fatalf("run shared installation: worked=%t, err=%v", worked, err)
		}
		job, err = store.GetManagementJob(ctx, "", job.ID)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	assertSharedInstallResult(t, install("", "reuse-preview-release"), oldPath, "1.0.100", true)
	newPath := filepath.Join(root, "packages", "lark-cli-1.0.101", "bin", "lark-cli")
	assertSharedInstallResult(t, install("1.0.101", "upgrade"), newPath, "1.0.101", false)
	assertSharedInstallResult(t, install("1.0.100", "reuse-historical-release"), oldPath, "1.0.100", true)
	for _, version := range []string{"1.0.102", "1.0.103"} {
		if failed := install(version, "failed-"+version); failed.Status != "failed" || failed.Error == nil {
			t.Fatalf("install version %s should fail: %+v", version, failed)
		}
		if _, err := os.Lstat(filepath.Join(root, "packages", "lark-cli-"+version)); !os.IsNotExist(err) {
			t.Fatalf("failed installation published a version: %s, err=%v", version, err)
		}
	}
	for path, output := range map[string]string{oldPath: "lark-cli 1.0.100\n", alias: "lark-cli 1.0.101\n"} {
		got, err := exec.Command(path, "--version").Output()
		if err != nil || string(got) != output {
			t.Fatalf("run %s: output=%q, err=%v", path, got, err)
		}
	}
	inv, err := m.SharedCLIInventory(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"lark-cli": newPath, "lark-cli-1.0.100": oldPath, "lark-cli-1.0.101": newPath}
	for _, item := range inv.Items {
		if path := want[item.ID]; path == "" || item.ResolvedPath != path || item.Name != "lark-cli" || item.Status != "available" {
			t.Fatalf("unexpected inventory item: %+v", item)
		}
		delete(want, item.ID)
	}
	if len(want) != 0 {
		t.Fatalf("missing inventory entries: %v", want)
	}
}

func TestSharedCLIInstallCancellationDuringInventoryRefreshKeepsPublicationSucceeded(t *testing.T) {
	ctx := t.Context()
	store, err := storemysql.Open(ctx, testutil.MySQLDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	fakeBin := t.TempDir()
	writeSharedExecutable(t, filepath.Join(fakeBin, "npm"), `#!/bin/sh
dir="$3/node_modules/@larksuite/cli/bin"
mkdir -p "$dir" || exit 91
cat > "$dir/lark-cli" <<'EOF'
#!/bin/sh
case "$0" in
  */packages/lark-cli-1.0.100/bin/lark-cli)
    root=${0%/packages/lark-cli-1.0.100/bin/lark-cli}
    touch "$root/probing"
    while [ ! -f "$root/continue-probe" ]; do sleep .02; done ;;
esac
echo 'lark-cli 1.0.100'
EOF
chmod +x "$dir/lark-cli"
`)
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	m, err := control.New(ctx, store, &config.Config{Environment: config.Environment{
		DataRoot: t.TempDir(), CLIRoot: root, EnabledDrivers: []string{"local"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	w := control.NewManagementWorker(m)
	defer w.Close(ctx)
	p := core.Principal{SubjectType: "admin", SubjectID: "operator"}
	job, _, err := m.CreateSharedCLIInstallation(ctx, p, control.SharedCLIInstallationRequest{ID: "lark-cli", Version: "1.0.100"}, "install")
	if err != nil {
		t.Fatal(err)
	}
	var worked bool
	var workerErr error
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		worked, workerErr = w.Once(ctx)
	}()
	continueProbe := func() {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "continue-probe"), nil, 0600); err != nil {
			t.Error(err)
		}
	}
	defer func() {
		continueProbe()
		<-finished
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "probing")); err == nil {
			break
		}
		select {
		case <-finished:
			t.Fatalf("worker finished before probing published CLI: %v", workerErr)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not probe the published CLI")
		}
		time.Sleep(10 * time.Millisecond)
	}
	status, _, err := store.CancelManagementJob(ctx, p, job.ID, "cancel-published")
	if err != nil || status.Status != "succeeded" || status.Result["actual_version"] != "1.0.100" {
		t.Fatalf("cancellation during the inventory probe changed the published job: %+v, %v", status, err)
	}
	continueProbe()
	<-finished
	if workerErr != nil || !worked {
		t.Fatalf("worker finished the task unsuccessfully: worked=%t, err=%v", worked, workerErr)
	}
	inventory, err := m.SharedCLIInventory(ctx, false)
	if err != nil || inventory.Status != "checked" || len(inventory.Items) != 2 || inventory.Items[0].Version != "1.0.100" {
		t.Fatalf("published CLI was not refreshed in the cached inventory: %+v, %v", inventory, err)
	}
}

func assertSharedInstallResult(t *testing.T, job core.ManagementJob, path, version string, reused bool) {
	t.Helper()
	if job.Status != "succeeded" || job.Result["id"] != "lark-cli" || job.Result["actual_version"] != version || job.Result["executable"] != path || job.Result["reused"] != reused {
		t.Fatalf("unexpected installation result: %+v", job)
	}
}

func writeSharedExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
}
