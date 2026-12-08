package localexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"gitlab.yosein.com/shawn/cclow/internal/domain"
)

const agentBrowser = "agent-browser"
const allBrowserDomains = "*"

// runAgentBrowser keeps connection and storage settings under the executor's
// control. Tool calls only describe actions within the selected browser.
func (e *Executor) runAgentBrowser(ctx context.Context, in domain.Invocation, workspace, entry string, cfg domain.CLIConfig, args []string) domain.ToolResult {
	if len(in.Env) != 0 {
		return failed("agent-browser 使用独立的会话浏览器，请将 CLI 账号模式设为「不需要账号」")
	}
	domains := strings.TrimSpace(os.Getenv("AGENT_BROWSER_ALLOWED_DOMAINS"))
	if domains == "" {
		domains = "example.com,example.org"
	}
	argv, err := agentBrowserArgs(workspace, in.Call.ID, domains, args)
	if err != nil {
		return failed(err.Error())
	}
	settings, err := e.agentBrowserSettings(in.Run, cfg, domains)
	if err != nil {
		return failed(err.Error())
	}
	switch argv[0] {
	case "skills", "snapshot", "get", "screenshot", "close":
		// These commands do not send mutating browser actions. A normal
		// exit with an error can be reported to the Agent directly.
		in.CLIFailedWithoutEffect = func([]string, int, []byte) bool { return true }
	}
	return e.run(ctx, in, workspace, entry, argv, settings)
}

func (e *Executor) agentBrowserSettings(run domain.Run, cfg domain.CLIConfig, domains string) (map[string]string, error) {
	deployment := sha256.Sum256([]byte(e.root))
	directory := filepath.Join(os.TempDir(), "cclow-ab-"+hex.EncodeToString(deployment[:8]))
	// The browser daemon retains the network policy it was launched with.
	identity := sha256.Sum256([]byte(run.Tenant + "\x00" + run.ConversationID + "\x00" + domains))
	session := hex.EncodeToString(identity[:10])
	if len(filepath.Join(directory, session+".sock")) > 103 {
		// Some hosts use a long TMPDIR. The directory is private to the
		// worker's system account and stable for this deployment.
		directory = filepath.Join("/tmp", fmt.Sprintf("cclow-ab-%d-%x", os.Geteuid(), deployment[:8]))
	}
	if err := os.Mkdir(directory, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errors.New("无法创建浏览器运行目录")
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, errors.New("浏览器运行目录必须是独立的私有目录")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("浏览器运行目录归属不正确")
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, errors.New("无法打开浏览器运行目录")
	}
	defer root.Close()
	if err := replaceFile(root, "config.json", 0600, strings.NewReader("{}")); err != nil {
		return nil, errors.New("无法准备浏览器配置")
	}

	settings := map[string]string{
		"AGENT_BROWSER_CONFIG":             filepath.Join(directory, "config.json"),
		"AGENT_BROWSER_SESSION":            session,
		"AGENT_BROWSER_SOCKET_DIR":         directory,
		"AGENT_BROWSER_CONTENT_BOUNDARIES": "1",
		"AGENT_BROWSER_MAX_OUTPUT":         "16000",
	}
	if domains != allBrowserDomains {
		settings["AGENT_BROWSER_ALLOWED_DOMAINS"] = domains
	}
	chrome := os.Getenv("AGENT_BROWSER_EXECUTABLE_PATH")
	explicitChrome := chrome != ""
	if chrome == "" {
		chrome = filepath.Join(e.cliRoot, agentBrowser, cfg.Version, "chrome")
	}
	if !filepath.IsAbs(chrome) {
		return nil, errors.New("Chrome 可执行文件必须使用绝对路径")
	}
	resolved, resolveErr := filepath.EvalSymlinks(chrome)
	if resolveErr == nil {
		if info, err := os.Stat(resolved); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			settings["AGENT_BROWSER_EXECUTABLE_PATH"] = resolved
		}
	}
	if explicitChrome && settings["AGENT_BROWSER_EXECUTABLE_PATH"] == "" {
		return nil, errors.New("配置的 Chrome 可执行文件不可用")
	}
	return settings, nil
}

func agentBrowserArgs(workspace, callID, domains string, args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("请选择浏览器命令")
	}
	switch args[0] {
	case "open":
		if len(args) == 2 {
			u, err := url.ParseRequestURI(args[1])
			if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil {
				if !allowedBrowserHost(u.Hostname(), domains) {
					return nil, errors.New("该域名不在 AGENT_BROWSER_ALLOWED_DOMAINS 允许列表中")
				}
				return args, nil
			}
		}
	case "snapshot":
		if len(args) == 1 || len(args) == 2 && (args[1] == "-i" || args[1] == "--interactive") {
			return args, nil
		}
	case "get":
		if len(args) == 2 && (args[1] == "title" || args[1] == "url") {
			return args, nil
		}
		if len(args) == 3 && args[1] == "text" && browserOperand(args[2]) {
			return args, nil
		}
	case "click":
		if len(args) == 2 && browserOperand(args[1]) {
			return args, nil
		}
	case "fill":
		if len(args) == 3 && browserOperand(args[1]) {
			return []string{"fill", args[1], "--", args[2]}, nil
		}
	case "close", "back", "forward", "reload":
		if len(args) == 1 {
			return args, nil
		}
	case "skills":
		if len(args) == 2 && args[1] == "list" ||
			len(args) == 3 && args[1] == "get" && args[2] == "core" ||
			len(args) == 5 && args[1] == "get" && args[2] == "core" && args[3] == "--ref" && validID(args[4]) {
			return args, nil
		}
	case "screenshot":
		if len(args) > 3 {
			break
		}
		name, full := "", false
		for _, arg := range args[1:] {
			if arg == "--full" && !full {
				full = true
				continue
			}
			if name != "" || !validID(arg) || !browserOperand(arg) || !strings.HasSuffix(arg, ".png") {
				return nil, errors.New("截图路径须为会话工作区内的 PNG 文件名")
			}
			name = arg
		}
		if name == "" {
			name = "browser-" + callID + ".png"
		}
		if info, err := os.Lstat(filepath.Join(workspace, name)); err == nil && !info.Mode().IsRegular() ||
			err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("截图目标不可写")
		}
		argv := []string{"screenshot", name}
		if full {
			argv = append(argv, "--full")
		}
		return argv, nil
	}
	return nil, errors.New("浏览器命令或参数不受支持。可用 open、snapshot、get、click、fill、screenshot、back、forward、reload、close 和 skills")
}

func browserOperand(value string) bool {
	return value != "" && !strings.HasPrefix(value, "-")
}

func allowedBrowserHost(host, domains string) bool {
	if domains == allBrowserDomains {
		return true
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, raw := range strings.Split(domains, ",") {
		domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		if host == domain {
			return true
		}
		if suffix, wildcard := strings.CutPrefix(domain, "*."); wildcard && strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}
