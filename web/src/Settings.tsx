import { useEffect, useRef, useState } from "react";
import {
  ArrowRight,
  BookOpen,
  Bot,
  CheckCircle2,
  ChevronRight,
  FlaskConical,
  Network,
  Plus,
  RefreshCw,
  Search,
  SlidersHorizontal,
} from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Loading, Notice, PageHeading } from "./components";
import { ResourceForm } from "./ResourceForm";
import { Schedules } from "./Schedules";
import { useList } from "./useLoad";
import type { Resource } from "./types";
const descriptions: Record<string, { title: string; description: string }> = {
  "model-profiles": {
    title: "项目模型",
    description: "为项目连接专属模型，或选择平台公共模型。",
  },
  agents: {
    title: "Agents",
    description: "组合模型、指令和能力，同一项目可以拥有多个 Agent。",
  },
  "channel-bindings": {
    title: "接入渠道",
    description:
      "一个机器人绑定一个默认 Agent；多个机器人可以复用同一个 Agent。",
  },
  environments: {
    title: "执行环境",
    description:
      "项目分别选择部署启用的 local 或 Docker 模式，Agent 绑定具名环境。",
  },
  "cli-bindings": {
    title: "CLI",
    description: "挂载现有业务命令，业务鉴权和审批继续由 CLI 承接。",
  },
  skills: {
    title: "Skills",
    description: "接入服务端已有的 Skill 包，为 Agent 提供可按需读取的指导。",
  },
  "mcp-servers": { title: "MCP", description: "连接外部工具、资源和提示词。" },
  "knowledge-sources": {
    title: "知识检索",
    description: "连接外部维护的知识检索系统。",
  },
  "process-tools": {
    title: "进程工具",
    description: "将固定命令声明为带输入、输出 Schema 的工具。",
  },
  "webhook-endpoints": {
    title: "结果投递",
    description: "将任务结果可靠投递到业务回调。",
  },
  secrets: {
    title: "项目密钥",
    description: "仅保存加密值，已保存的明文不会再次显示。",
  },
};
export function Settings({
  api,
  section,
  scope = "project",
  project,
  projects = [],
  enabledDrivers,
}: {
  api: Api;
  section: string;
  scope?: "project" | "platform";
  project?: Resource;
  projects?: Resource[];
  enabledDrivers?: string[];
}) {
  const [tab, setTab] = useState("cli-bindings"),
    [modelScope, setModelScope] = useState<"project" | "platform">("project");
  if (section === "overview") return <Overview api={api} project={project!} />;
  if (section === "schedules") return <Schedules api={api} />;
  if (section === "tools")
    return (
      <>
        <PageHeading
          eyebrow="能力库"
          title="工具与知识"
          description="项目统一维护能力，在 Agent 中按需选择。"
        />
        <div className="tabs">
          {[
            "cli-bindings",
            "skills",
            "mcp-servers",
            "knowledge-sources",
            "process-tools",
            "webhook-endpoints",
            "secrets",
          ].map((kind) => (
            <button
              key={kind}
              className={tab === kind ? "active" : ""}
              onClick={() => setTab(kind)}
            >
              {descriptions[kind].title}
            </button>
          ))}
        </div>
        <ResourcePage key={tab} api={api} kind={tab} embedded />
      </>
    );
  if (section === "model-profiles" && scope === "project")
    return (
      <>
        <PageHeading
          eyebrow="模型配置"
          title="项目模型"
          description="自建模型只属于当前项目，公共模型由平台统一提供。"
        />
        <div className="tabs">
          <button
            className={modelScope === "project" ? "active" : ""}
            onClick={() => setModelScope("project")}
          >
            项目自建
          </button>
          <button
            className={modelScope === "platform" ? "active" : ""}
            onClick={() => setModelScope("platform")}
          >
            平台公共
          </button>
        </div>
        <ResourcePage
          key={modelScope}
          api={api}
          kind={section}
          scope={modelScope}
          embedded
        />
      </>
    );
  return (
    <ResourcePage
      key={`${scope}:${section}`}
      api={api}
      kind={section}
      scope={scope}
      projects={projects}
      enabledDrivers={enabledDrivers}
    />
  );
}
function ResourcePage({
  api,
  kind,
  scope = "project",
  embedded = false,
  projects = [],
  enabledDrivers,
}: {
  api: Api;
  kind: string;
  scope?: "project" | "platform";
  embedded?: boolean;
  projects?: Resource[];
  enabledDrivers?: string[];
}) {
  const definition = descriptions[kind] || {
      title: kind,
      description: "管理项目配置。",
    },
    base =
      scope === "platform" ? `/admin/v1/${kind}` : api.projectPath(`/${kind}`),
    data = useList<Resource>(api, base + "?limit=100");
  const [search, setSearch] = useState(""),
    [editor, setEditor] = useState<Resource | "new" | null>(null),
    [notice, setNotice] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(""),
    [checkProject, setCheckProject] = useState(
      api.tenantId || projects[0]?.id || "",
    ),
    [callbackBase, setCallbackBase] = useState("");
  const controller = useRef(new AbortController());
  useEffect(() => {
    const c = new AbortController();
    controller.current = c;
    return () => c.abort();
  }, []);
  const check = async (item: Resource) => {
    setBusy(item.id);
    setError("");
    setNotice("");
    const signal = controller.current.signal;
    try {
      const project = api.tenantId || checkProject;
      if (scope === "platform" && !project)
        throw new Error("请先选择用于检查的项目");
      const path =
        scope === "platform"
          ? `/admin/v1/tenants/${encodeURIComponent(project)}/available-models/platform/${item.id}/checks`
          : `${base}/${item.id}/${kind === "skills" ? "refreshes" : "checks"}`;
      let op = await api.request<Resource>(path, {
        method: "POST",
        body: {},
        signal,
      });
      setNotice("已提交检查，正在等待结果…");
      for (
        let i = 0;
        i < 45 &&
        !signal.aborted &&
        !["succeeded", "failed", "canceled"].includes(String(op.status));
        i++
      ) {
        await new Promise((resolve) => setTimeout(resolve, 1000));
        if (signal.aborted) return;
        op = await api.request<Resource>(
          `/admin/v1/tenants/${project}/operations/${op.id}`,
          { signal },
        );
      }
      if (op.status !== "succeeded")
        throw new Error(
          String(
            (op.error as { message?: string })?.message ||
              "检查尚未完成，请在运行记录的操作列表查看",
          ),
        );
      setNotice("检查成功，配置可用。");
    } catch (e) {
      if (!signal.aborted) {
        setNotice("");
        setError(errorText(e));
      }
    } finally {
      if (!signal.aborted) setBusy("");
    }
  };
  const retire = async (item: Resource) => {
    if (!window.confirm(`退役配置「${item.id}」？已有任务保留配置快照。`))
      return;
    try {
      await api.request(`${base}/${item.id}`, {
        method: "DELETE",
        version: item.version,
      });
      data.refresh();
    } catch (e) {
      setError(errorText(e));
    }
  };
  const title =
    scope === "platform"
      ? kind === "model-profiles"
        ? "公共模型"
        : "平台模型密钥"
      : definition.title;
  const actions = (
    <>
      <button className="button" onClick={data.refresh}>
        <RefreshCw size={15} />
        刷新
      </button>
      <button className="button primary" onClick={() => setEditor("new")}>
        <Plus size={16} />
        {kind === "agents"
          ? "新建 Agent"
          : kind === "channel-bindings"
            ? "添加接入"
            : "添加配置"}
      </button>
    </>
  );
  const items = data.items.filter((item) =>
    JSON.stringify(item).toLowerCase().includes(search.toLowerCase()),
  );
  return (
    <>
      {embedded ? (
        <div className="section-title">
          <h2>{title}</h2>
          <div className="button-row">{actions}</div>
        </div>
      ) : (
        <PageHeading
          eyebrow={scope === "platform" ? "平台资源" : "项目配置"}
          title={title}
          description={definition.description}
          action={actions}
        />
      )}
      {scope === "platform" && !api.tenantId && projects.length > 0 && (
        <label className="inline-select">
          模型检查的项目
          <select
            value={checkProject}
            onChange={(e) => setCheckProject(e.target.value)}
          >
            <option value="">请选择</option>
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {String(p.name || p.id)}
              </option>
            ))}
          </select>
        </label>
      )}
      {kind === "environments" && (
        <div className="setup-note">
          部署允许：{enabledDrivers?.join(" / ") || "由服务部署配置决定"}
          。本地模式在服务本机的项目/会话目录执行；Docker 模式需要已安装
          Docker。
        </div>
      )}
      {(error || data.error) && <Notice>{error || data.error}</Notice>}
      {notice && <Notice success>{notice}</Notice>}
      <section className="panel">
        <div className="resource-toolbar">
          <Search size={17} />
          <input
            aria-label="搜索配置"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="搜索名称、端点或配置"
          />
          <span>{items.length} 项</span>
        </div>
        {data.loading ? (
          <Loading />
        ) : !items.length ? (
          <Empty
            icon={<SlidersHorizontal size={27} />}
            title={`还没有${title}`}
            action={
              <button
                className="button primary"
                onClick={() => setEditor("new")}
              >
                <Plus size={15} />
                添加第一项配置
              </button>
            }
          >
            先保存配置，再到 Agent 中选择使用。
          </Empty>
        ) : (
          <div className="resource-grid">
            {items.map((item) => {
              const ref = item.model_ref as
                { scope?: string; id?: string } | undefined;
              return (
                <article className="resource-card" key={item.id}>
                  <div className="resource-card-head">
                    <span className="resource-icon">
                      {kind === "agents" ? (
                        <Bot size={20} />
                      ) : kind === "channel-bindings" ? (
                        <Network size={20} />
                      ) : (
                        <SlidersHorizontal size={20} />
                      )}
                    </span>
                    <span
                      className={`status-pill ${item.disabled ? "muted" : ""}`}
                    >
                      {item.disabled
                        ? "已停用"
                        : scope === "platform"
                          ? "公共"
                          : kind === "environments"
                            ? String(item.driver || "docker")
                            : kind === "channel-bindings"
                              ? String(item.kind)
                              : "已保存"}
                    </span>
                  </div>
                  <h3>{item.id}</h3>
                  <p>
                    {String(
                      item.model_id ||
                        item.description ||
                        item.endpoint ||
                        item.system_prompt ||
                        "准备就绪，可在 Agent 中选择。",
                    )}
                  </p>
                  {ref && (
                    <div className="resource-meta">
                      {ref.scope === "platform" ? "公共模型" : "项目模型"} ·{" "}
                      {ref.id}
                    </div>
                  )}
                  {kind === "channel-bindings" && (
                    <div className="resource-meta">
                      关联 Agent：{String(item.agent_id)}
                    </div>
                  )}
                  <footer>
                    <small>版本 v{item.version}</small>
                    <div>
                      {kind === "agents" && (
                        <a
                          className="text-button"
                          href={`#/p/${api.tenantId}/workbench?agent=${encodeURIComponent(item.id)}`}
                        >
                          调试
                        </a>
                      )}
                      {[
                        "model-profiles",
                        "environments",
                        "mcp-servers",
                        "knowledge-sources",
                        "channel-bindings",
                        "skills",
                      ].includes(kind) && (
                        <button
                          className="text-button"
                          disabled={busy === item.id}
                          onClick={() => check(item)}
                        >
                          {busy === item.id ? "检查中…" : "检查"}
                        </button>
                      )}
                      <button
                        className="text-button"
                        onClick={() => setEditor(item)}
                      >
                        配置
                      </button>
                      <button
                        className="text-button danger"
                        onClick={() => retire(item)}
                      >
                        退役
                      </button>
                    </div>
                  </footer>
                </article>
              );
            })}
          </div>
        )}
      </section>
      {kind === "channel-bindings" && (
        <section className="panel settings-card">
          <h2>飞书接入：保存后配置事件订阅</h2>
          <p>
            填写可访问核心服务的 HTTPS 地址，复制对应回调到飞书开放平台。订阅
            im.message.receive_v1，并启用机器人所需消息权限。
          </p>
          <input
            aria-label="核心服务公网地址"
            placeholder="https://你的核心公网域名（能访问 ingress 接口）"
            value={callbackBase}
            onChange={(e) =>
              setCallbackBase(e.target.value.replace(/\/+$/, ""))
            }
          />
          {data.items
            .filter((item) => item.kind === "feishu")
            .map((item) => (
              <div className="callback-row" key={item.id}>
                <strong>{item.id}</strong>
                <code>
                  {callbackBase || "$CORE_PUBLIC_URL"}/ingress/v1/feishu/
                  {item.id}/events
                </code>
              </div>
            ))}
          <small>
            私聊、群聊、群话题分别形成上下文。管理 Web 代理不转发机器人入站。
          </small>
        </section>
      )}
      {editor && (
        <ResourceForm
          api={api}
          kind={kind}
          title={kind === "agents" ? "Agent" : title}
          scope={scope}
          basePath={base}
          enabledDrivers={enabledDrivers}
          resource={editor === "new" ? undefined : editor}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            setNotice("配置已保存，新任务将使用最新版本。");
            data.refresh();
          }}
        />
      )}
    </>
  );
}
function Overview({ api, project }: { api: Api; project: Resource }) {
  const agents = useList<Resource>(api, api.projectPath("/agents?limit=100")),
    models = useList<Resource>(
      api,
      api.projectPath("/available-models?limit=100"),
    ),
    channels = useList<Resource>(
      api,
      api.projectPath("/channel-bindings?limit=100"),
    ),
    runs = useList<Resource>(api, api.projectPath("/runs?limit=6"));
  return (
    <>
      <PageHeading
        eyebrow="项目概览"
        title={String(project.name || project.id)}
        description={String(
          project.description || "配置一次，让你的 Agent 在不同入口工作。",
        )}
        action={
          <a className="button primary" href={`#/p/${project.id}/workbench`}>
            <FlaskConical size={17} />
            打开调试工作台
          </a>
        }
      />
      <div className="stat-grid">
        {[
          ["可用模型", models.items.length],
          ["Agents", agents.items.length],
          ["接入渠道", channels.items.length],
          ["最近任务", runs.items.length],
        ].map(([name, value]) => (
          <div className="stat-card" key={name}>
            <small>{name}</small>
            <strong>{value}</strong>
          </div>
        ))}
      </div>
      <section className="panel settings-card">
        <div className="section-title">
          <h2>搭建你的应用</h2>
          <span className="muted-text">建议按顺序完成</span>
        </div>
        <div className="setup-steps">
          {[
            {
              title: "连接模型",
              description: "使用公共模型或自建模型",
              path: "model-profiles",
              done: models.items.length > 0,
            },
            {
              title: "配置 Agent",
              description: "选择模型、环境和工具",
              path: "agents",
              done: agents.items.length > 0,
            },
            {
              title: "调试与接入",
              description: "验证任务，再连接网页或飞书",
              path: "channel-bindings",
              done: channels.items.length > 0,
            },
          ].map((step, i) => (
            <a href={`#/p/${project.id}/${step.path}`} key={step.path}>
              <span className={`step-number ${step.done ? "done" : ""}`}>
                {step.done ? <CheckCircle2 size={20} /> : i + 1}
              </span>
              <div>
                <h3>{step.title}</h3>
                <p>{step.description}</p>
              </div>
              <ChevronRight size={17} />
            </a>
          ))}
        </div>
      </section>
      <section className="panel settings-card">
        <div className="section-title">
          <h2>最近运行</h2>
          <a className="text-button" href={`#/p/${project.id}/runs`}>
            查看全部
            <ArrowRight size={15} />
          </a>
        </div>
        {runs.error && <Notice>{runs.error}</Notice>}
        {!runs.items.length ? (
          <Empty title="任务将在这里留下记录">
            可以先到工作台发起一次真实调试。
          </Empty>
        ) : (
          runs.items.map((run) => (
            <div className="recent-run" key={run.id}>
              <span className="status-pill">{String(run.status)}</span>
              <div>
                <strong>{String(run.agent_id)}</strong>
                <small>{String(run.id)}</small>
              </div>
              <span>{String(run.trigger_type)}</span>
            </div>
          ))
        )}
      </section>
    </>
  );
}
