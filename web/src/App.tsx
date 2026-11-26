import { useEffect, useMemo, useState, type ComponentType } from "react";
import {
  BookOpen,
  Bot,
  Cable,
  CalendarClock,
  ChevronDown,
  CircleHelp,
  Code2,
  KeyRound,
  Layers3,
  Menu,
  MessageSquare,
  Network,
  Plug,
  Plus,
  Settings2,
  SlidersHorizontal,
  Terminal,
  Webhook,
  X,
} from "lucide-react";
import { Api } from "./api";
import { Chat } from "./Chat";
import { ConnectionDialog } from "./ConnectionDialog";
import { useConnections } from "./connection";
import { Logo } from "./components";

export const navigation = [
  { id: "overview", label: "应用概览", icon: Layers3 },
  { id: "model-profiles", label: "模型服务", icon: SlidersHorizontal },
  { id: "agents", label: "Agent 配置", icon: Bot },
  { id: "channel-bindings", label: "接入渠道", icon: Network },
  { id: "environments", label: "执行环境", icon: Code2 },
  { id: "cli-bindings", label: "CLI 绑定", icon: Terminal },
  { id: "skills", label: "Skills", icon: BookOpen },
  { id: "mcp-servers", label: "MCP 服务", icon: Plug },
  { id: "knowledge-sources", label: "知识检索", icon: BookOpen },
  { id: "process-tools", label: "进程工具", icon: Terminal },
  { id: "webhook-endpoints", label: "Webhook 输出", icon: Webhook },
  { id: "secrets", label: "密钥管理", icon: KeyRound },
  { id: "schedules", label: "定时任务", icon: CalendarClock },
  { id: "platform", label: "租户管理", icon: Layers3 },
];
function useRoute() {
  const [route, setRoute] = useState(
    () => window.location.hash.slice(2) || "chat",
  );
  useEffect(() => {
    const change = () => setRoute(window.location.hash.slice(2) || "chat");
    window.addEventListener("hashchange", change);
    return () => window.removeEventListener("hashchange", change);
  }, []);
  return route;
}
export function App({
  Settings,
}: {
  Settings?: ComponentType<{
    api: Api;
    section: string;
    onConnect: () => void;
  }>;
}) {
  const route = useRoute(),
    { current, connections, select } = useConnections();
  const [dialog, setDialog] = useState<"edit" | "create" | null>(null),
    [mobile, setMobile] = useState(false);
  const [ready, setReady] = useState(false);
  const identity = [
    current.id,
    current.baseUrl,
    current.tenantId,
    current.appKey,
    current.configKey,
    current.platformKey,
  ].join("\0");
  const api = useMemo(() => new Api(current), [identity]);
  useEffect(() => {
    const controller = new AbortController();
    const check = () => {
      void fetch(api.url("/readyz"), {
        signal: controller.signal,
        cache: "no-store",
        credentials: "omit",
      })
        .then((r) => {
          if (!controller.signal.aborted) setReady(r.ok);
        })
        .catch(() => {
          if (!controller.signal.aborted) setReady(false);
        });
    };
    setReady(false);
    check();
    const timer = setInterval(check, 15000);
    return () => {
      controller.abort();
      clearInterval(timer);
    };
  }, [api]);
  const settings = route.startsWith("settings"),
    section = route.split("/")[1] || "overview";
  const go = () => setMobile(false);
  return (
    <div className="app-shell">
      <aside className={`sidebar ${mobile ? "is-open" : ""}`}>
        <a className="brand" href="#/chat" onClick={go}>
          <Logo small />
          <span>cclow</span>
          <span className="brand-tag">CONSOLE</span>
        </a>
        <div className="workspace-select">
          <div className="workspace-icon">{current.name.slice(0, 1)}</div>
          <div>
            <span>当前应用</span>
            <select
              aria-label="切换应用"
              value={current.id}
              onChange={(e) => select(e.target.value)}
            >
              {connections.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.name}
                </option>
              ))}
            </select>
          </div>
          <button
            className="icon-button"
            aria-label="添加应用连接"
            onClick={() => setDialog("create")}
          >
            <Plus size={16} />
          </button>
        </div>
        <div className="nav-group-label">工作空间</div>
        <a
          className={`nav-item ${!settings ? "active" : ""}`}
          href="#/chat"
          onClick={go}
        >
          <MessageSquare size={18} />
          对话
        </a>
        <a
          className={`nav-item ${settings ? "active" : ""}`}
          href="#/settings/overview"
          onClick={go}
        >
          <Settings2 size={18} />
          配置中心
        </a>
        {settings && (
          <>
            <div className="nav-divider" />
            <nav className="settings-nav">
              {navigation.map(({ id, label, icon: Icon }) => (
                <a
                  href={`#/settings/${id}`}
                  className={`nav-item ${section === id ? "active" : ""}`}
                  key={id}
                  onClick={go}
                >
                  <Icon size={17} />
                  {label}
                </a>
              ))}
            </nav>
          </>
        )}
        {!settings && (
          <div className="sidebar-card">
            <div className="sidebar-card-icon">
              <Layers3 size={19} />
            </div>
            <strong>让 Agent 连接你的工作</strong>
            <p>接入模型、工具与知识，构建自己的 AI 应用。</p>
            <a href="#/settings/overview">配置我的应用</a>
          </div>
        )}
        <div className="sidebar-bottom">
          <button className="nav-item" onClick={() => setDialog("edit")}>
            <Cable size={18} />
            连接设置
          </button>
          <a
            className="nav-item"
            href="https://github.com/XiBeiChuiWang/cclow"
            target="_blank"
            rel="noreferrer"
          >
            <CircleHelp size={18} />
            项目文档
          </a>
          <div className="sidebar-user">
            <span className="user-avatar">{current.name.slice(0, 1)}</span>
            <div>
              <strong>{current.name}</strong>
              <small>{current.tenantId || "未选择应用"}</small>
            </div>
            <button
              className="icon-button"
              aria-label="编辑当前连接"
              onClick={() => setDialog("edit")}
            >
              <Settings2 size={16} />
            </button>
          </div>
        </div>
      </aside>
      {mobile && (
        <button
          className="sidebar-scrim"
          aria-label="关闭导航"
          onClick={() => setMobile(false)}
        />
      )}
      <main className="main-panel">
        <header className="topbar">
          <div className="topbar-left">
            <button
              className="icon-button mobile-menu"
              aria-label={mobile ? "关闭菜单" : "打开菜单"}
              onClick={() => setMobile(!mobile)}
            >
              {mobile ? <X size={20} /> : <Menu size={20} />}
            </button>
            <span>{current.name}</span>
            <span className="breadcrumb-divider">/</span>
            <strong>
              {settings
                ? navigation.find((v) => v.id === section)?.label || "配置中心"
                : "对话工作空间"}
            </strong>
          </div>
          <div className="topbar-right">
            <span className={`service-status ${ready ? "ready" : ""}`}>
              <i />
              {ready ? "服务已就绪" : "服务未连接"}
            </span>
            <button
              className="connection-button"
              onClick={() => setDialog("edit")}
            >
              连接设置
              <ChevronDown size={14} />
            </button>
          </div>
        </header>
        <div className="content-panel" key={identity}>
          {settings && Settings ? (
            <Settings
              api={api}
              section={section}
              onConnect={() => setDialog("edit")}
            />
          ) : (
            <Chat api={api} onConnect={() => setDialog("edit")} />
          )}
        </div>
      </main>
      {dialog && (
        <ConnectionDialog
          create={dialog === "create"}
          onClose={() => setDialog(null)}
        />
      )}
    </div>
  );
}
