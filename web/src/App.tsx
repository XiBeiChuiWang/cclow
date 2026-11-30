import { useEffect, useMemo, useState } from "react";
import {
  Activity,
  ArrowLeft,
  Blocks,
  BookOpen,
  Bot,
  CalendarClock,
  ChevronRight,
  Code2,
  FlaskConical,
  FolderKanban,
  Layers3,
  LogOut,
  Menu,
  MessagesSquare,
  Network,
  Settings2,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { Api, errorText, type Session } from "./api";
import { AdminAssistant } from "./admin-assistant/AdminAssistant";
import { Logo, Loading, Notice } from "./components";
import { PublicResources } from "./PublicResources";
import { Platform, ProjectSettings } from "./Platform";
import { Settings } from "./Settings";
import { Workbench } from "./Workbench";
import { Monitor } from "./Monitor";
import { useList } from "./useLoad";
import type { Resource } from "./types";
export const projectNavigation = [
  { id: "overview", label: "项目概览", icon: Layers3 },
  { id: "workbench", label: "调试工作台", icon: FlaskConical },
  { id: "runs", label: "运行记录", icon: Activity },
  { id: "agents", label: "Agents", icon: Bot },
  { id: "channel-bindings", label: "接入渠道", icon: Network },
  { id: "model-profiles", label: "项目模型", icon: SlidersHorizontal },
  { id: "tools", label: "工具与知识", icon: Blocks },
  { id: "environments", label: "执行环境", icon: Code2 },
  { id: "schedules", label: "定时任务", icon: CalendarClock },
  { id: "settings", label: "项目设置", icon: Settings2 },
];
export function App() {
  const [session, setSession] = useState<Session | null | undefined>(undefined);
  useEffect(() => {
    // Remove only this application's retired, tab-scoped credential cache.
    try {
      window.sessionStorage.removeItem("cclow.connections.v1");
    } catch {
      /* storage may be disabled */
    }
    const controller = new AbortController();
    void new Api()
      .request<Session>("/console/session", { signal: controller.signal })
      .then(setSession)
      .catch(() => {
        if (!controller.signal.aborted) setSession(null);
      });
    const expired = () => setSession(null);
    window.addEventListener("console:session-expired", expired);
    return () => {
      controller.abort();
      window.removeEventListener("console:session-expired", expired);
    };
  }, []);
  if (session === undefined)
    return (
      <div className="login-page">
        <Loading />
      </div>
    );
  return session ? (
    <Console session={session} onLogout={() => setSession(null)} />
  ) : (
    <Login onLogin={setSession} />
  );
}
function Login({ onLogin }: { onLogin: (s: Session) => void }) {
  const [key, setKey] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  return (
    <main className="login-page">
      <section className="login-intro">
        <div className="brand">
          <Logo />
          <strong>cclow</strong>
          <span>AGENT CONSOLE</span>
        </div>
        <div className="login-copy">
          <span className="eyebrow">从一个核心，构建多个应用</span>
          <h1>
            把 Agent 能力
            <br />
            变成可复用的服务。
          </h1>
          <p>
            统一管理项目、模型和工具，在独立工作台验证真实任务，再连接你的网页与飞书机器人。
          </p>
          <div className="login-pills">
            <span>
              <FolderKanban size={16} />
              多项目
            </span>
            <span>
              <Network size={16} />
              多渠道
            </span>
            <span>
              <FlaskConical size={16} />
              真实调试
            </span>
          </div>
        </div>
        <small>Go Core + 独立管理 Web · HTTP / SSE</small>
      </section>
      <section className="login-form">
        <div className="login-card">
          <span className="eyebrow">管理员入口</span>
          <h2>登录管理后台</h2>
          <p>一次登录，管理所有项目。</p>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setBusy(true);
              setError("");
              try {
                onLogin(
                  await new Api().request<Session>("/console/session", {
                    method: "POST",
                    body: { admin_key: key },
                  }),
                );
              } catch (e) {
                setError(errorText(e));
              } finally {
                setKey("");
                setBusy(false);
              }
            }}
          >
            <label className="field">
              <span className="field-label">管理员口令</span>
              <input
                type="password"
                required
                autoComplete="current-password"
                value={key}
                onChange={(e) => setKey(e.target.value)}
                placeholder="输入部署时配置的管理员口令"
              />
            </label>
            {error && <Notice>{error}</Notice>}
            <button className="button primary" disabled={busy}>
              {busy ? "正在登录…" : "登录管理后台"}
              <ChevronRight size={17} />
            </button>
          </form>
          <small>口令只用于本次登录，管理凭证由 Web 服务保管。</small>
        </div>
      </section>
    </main>
  );
}
function Console({
  session,
  onLogout,
}: {
  session: Session;
  onLogout: () => void;
}) {
  const [route, setRoute] = useState(
      () => window.location.hash.slice(2) || "projects",
    ),
    [mobile, setMobile] = useState(false);
  useEffect(() => {
    const change = () => {
      setRoute(window.location.hash.slice(2) || "projects");
      setMobile(false);
    };
    window.addEventListener("hashchange", change);
    return () => window.removeEventListener("hashchange", change);
  }, []);
  const globalApi = useMemo(
      () => new Api("", session.csrf_token),
      [session.csrf_token],
    ),
    projects = useList<Resource>(globalApi, "/admin/v1/tenants?limit=100");
  const [root, id, tab = "overview"] = route.split("?")[0].split("/"),
    projectId = root === "p" ? id : "",
    project = projects.items.find((p) => p.id === projectId),
    api = useMemo(
      () => new Api(projectId, session.csrf_token),
      [projectId, session.csrf_token],
    );
  const [drivers, setDrivers] = useState<string[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    void globalApi
      .request<{ enabled_execution_drivers: string[] }>("/admin/v1/info", {
        signal: controller.signal,
      })
      .then((info) => {
        if (!controller.signal.aborted)
          setDrivers(info.enabled_execution_drivers || []);
      })
      .catch(() => {});
    return () => controller.abort();
  }, [globalApi]);
  const title =
    projectNavigation.find((n) => n.id === tab)?.label || "项目概览";
  return (
    <div className="console-shell">
      <aside className={`console-sidebar ${mobile ? "open" : ""}`}>
        <a href="#/projects" className="brand">
          <Logo />
          <strong>cclow</strong>
          <span>CONSOLE</span>
        </a>
        <button
          className="icon-button mobile-close"
          onClick={() => setMobile(false)}
          aria-label="关闭导航"
        >
          <X size={20} />
        </button>
        <nav className="platform-links">
          <a
            href="#/projects"
            className={
              !projectId &&
              !["models", "public-resources", "assistant"].includes(root)
                ? "active"
                : ""
            }
          >
            <FolderKanban size={18} />
            所有项目
          </a>
          <a href="#/models" className={root === "models" ? "active" : ""}>
            <SlidersHorizontal size={18} />
            公共模型
          </a>
          <a
            href="#/public-resources"
            className={root === "public-resources" ? "active" : ""}
          >
            <Code2 size={18} />
            公共能力
          </a>
          <a
            href="#/assistant"
            className={root === "assistant" ? "active" : ""}
          >
            <MessagesSquare size={18} />
            配置助手
          </a>
        </nav>
        {projectId && (
          <>
            <div className="project-picker">
              <small>当前项目</small>
              <select
                aria-label="切换项目"
                value={projectId}
                onChange={(e) =>
                  (window.location.hash = `/p/${e.target.value}/overview`)
                }
              >
                {projects.items.map((p) => (
                  <option value={p.id} key={p.id}>
                    {String(p.name || p.id)}
                  </option>
                ))}
              </select>
            </div>
            <nav className="project-links">
              {projectNavigation.map((item) => (
                <a
                  key={item.id}
                  href={`#/p/${projectId}/${item.id}`}
                  className={tab === item.id ? "active" : ""}
                >
                  <item.icon size={18} />
                  {item.label}
                </a>
              ))}
            </nav>
          </>
        )}
        <div className="sidebar-footer">
          <span className="admin-dot" />
          统一管理员
          <button
            className="icon-button"
            aria-label="退出登录"
            onClick={async () => {
              try {
                await globalApi.request("/console/session", {
                  method: "DELETE",
                });
              } finally {
                onLogout();
              }
            }}
          >
            <LogOut size={16} />
          </button>
        </div>
      </aside>
      {mobile && (
        <button
          className="sidebar-shade"
          aria-label="关闭导航"
          onClick={() => setMobile(false)}
        />
      )}
      <div className="console-main">
        <header className="console-topbar">
          <button
            className="icon-button mobile-menu"
            onClick={() => setMobile(true)}
            aria-label="展开导航"
          >
            <Menu size={21} />
          </button>
          <div className="breadcrumbs">
            <a href="#/projects">工作空间</a>
            {projectId && (
              <>
                <ChevronRight size={14} />
                <span>{String(project?.name || projectId)}</span>
              </>
            )}
            <ChevronRight size={14} />
            <strong>
              {projectId
                ? title
                : root === "models"
                  ? "公共模型"
                  : root === "public-resources"
                    ? "公共能力"
                    : root === "assistant"
                      ? "配置助手"
                      : "所有项目"}
            </strong>
          </div>
          <span className="service-label">
            <span />
            管理控制台
          </span>
        </header>
        <main className="console-content">
          {!projectId ? (
            root === "models" ? (
              <Settings
                api={globalApi}
                section="model-profiles"
                scope="platform"
                projects={projects.items}
              />
            ) : root === "public-resources" ? (
              <PublicResources api={globalApi} />
            ) : root === "assistant" ? (
              <AdminAssistant api={globalApi} />
            ) : (
              <Platform api={globalApi} projects={projects} drivers={drivers} />
            )
          ) : projects.loading ? (
            <Loading />
          ) : !project ? (
            <Notice>
              没有找到此项目。<a href="#/projects">返回项目列表</a>
            </Notice>
          ) : tab === "workbench" ? (
            <Workbench key={projectId} api={api} />
          ) : tab === "runs" ? (
            <Monitor key={projectId} api={api} />
          ) : tab === "settings" ? (
            <ProjectSettings
              api={api}
              project={project}
              onSaved={projects.refresh}
            />
          ) : (
            <Settings
              key={`${projectId}:${tab}`}
              api={api}
              section={tab}
              enabledDrivers={drivers}
              project={project}
            />
          )}
        </main>
      </div>
    </div>
  );
}
