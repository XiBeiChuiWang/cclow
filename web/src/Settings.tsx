import { useEffect, useRef, useState } from "react";
import {
  Bot,
  Cable,
  CheckCircle2,
  Layers3,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  SlidersHorizontal,
  Trash2,
} from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Loading, Notice, PageHeading } from "./components";
import { navigation } from "./App";
import { ResourceForm } from "./ResourceForm";
import { Platform } from "./Platform";
import { Schedules } from "./Schedules";
import { useList } from "./useLoad";
import type { Resource } from "./types";

const descriptions: Record<string, string> = {
  "model-profiles": "连接模型服务，管理端点、凭证和生成参数。",
  agents: "定义 Agent 的模型、系统指令、工具范围与上下文策略。",
  "channel-bindings": "将 Agent 接入网页、飞书机器人或 Webhook。",
  environments: "配置脚本和 CLI 的隔离执行环境。",
  "cli-bindings": "连接现有业务 CLI，复用你的业务操作与权限。",
  skills: "登记服务端 Skill 包，按需读取能力和操作指南。",
  "mcp-servers": "通过 MCP 接入外部工具、资源和提示词。",
  "knowledge-sources": "连接独立维护的知识检索服务。",
  "process-tools": "将命令声明为带输入、输出 Schema 的 Agent 工具。",
  "webhook-endpoints": "配置任务结果的签名投递地址。",
  secrets: "管理当前应用的加密密钥，已保存的明文不会再次返回。",
};
export function Settings({
  api,
  section,
  onConnect,
}: {
  api: Api;
  section: string;
  onConnect: () => void;
}) {
  if (
    !(section === "platform"
      ? api.connection.platformKey
      : api.connection.configKey)
  )
    return (
      <div className="settings-page">
        <PageHeading
          title={section === "platform" ? "租户管理" : "配置中心"}
          description="管理 Agent 服务的模型、工具和应用配置。"
        />
        <Empty
          icon={<Cable size={26} />}
          title={`填写${section === "platform" ? "平台" : "租户配置"} Key`}
          action={
            <button className="button primary" onClick={onConnect}>
              打开连接设置
            </button>
          }
        >
          应用 Key 用于运行任务，配置 Key 用于管理当前应用。
        </Empty>
      </div>
    );
  if (section === "platform") return <Platform key="platform" api={api} />;
  if (section === "schedules") return <Schedules key="schedules" api={api} />;
  if (section === "overview") return <Overview key="overview" api={api} />;
  if (!descriptions[section])
    return (
      <Empty
        title="没有这个配置页面"
        action={
          <a className="button" href="#/settings/overview">
            返回应用概览
          </a>
        }
      />
    );
  return <ResourcePage key={section} api={api} kind={section} />;
}
function ResourcePage({ api, kind }: { api: Api; kind: string }) {
  const path = `/v1/config/${kind}`;
  const data = useList<Resource>(api, path + "?limit=100");
  const [search, setSearch] = useState(""),
    [editor, setEditor] = useState<Resource | "new" | null>(null),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [busy, setBusy] = useState("");
  const controller = useRef(new AbortController());
  useEffect(() => {
    const next = new AbortController();
    controller.current = next;
    return () => next.abort();
  }, []);
  const nav = navigation.find((v) => v.id === kind)!,
    Icon = nav.icon;
  const removable = async (resource: Resource) => {
    if (!window.confirm(`删除 ${resource.id}？已有任务保留提交时的配置。`))
      return;
    setBusy(resource.id);
    setError("");
    setNotice("");
    try {
      await api.request(`${path}/${encodeURIComponent(resource.id)}`, {
        method: "DELETE",
        purpose: "config",
        version: resource.version,
        signal: controller.current.signal,
      });
      setNotice("配置已删除");
      data.refresh();
    } catch (e) {
      if (!controller.current.signal.aborted) setError(errorText(e));
    } finally {
      if (!controller.current.signal.aborted) setBusy("");
    }
  };
  const check = async (resource: Resource) => {
    setBusy(resource.id);
    setError("");
    setNotice("检查已提交，正在等待结果…");
    const signal = controller.current.signal;
    try {
      let operation = await api.request<{
        id: string;
        status: string;
        error?: { message: string };
        result?: unknown;
      }>(
        `${path}/${encodeURIComponent(resource.id)}/${kind === "skills" ? "refreshes" : "checks"}`,
        { method: "POST", purpose: "config", body: {}, signal },
      );
      for (
        let i = 0;
        i < 30 && ["queued", "running", "pending"].includes(operation.status);
        i++
      ) {
        await new Promise<void>((resolve) => {
          const timer = setTimeout(resolve, 1000);
          signal.addEventListener(
            "abort",
            () => {
              clearTimeout(timer);
              resolve();
            },
            { once: true },
          );
        });
        if (signal.aborted) return;
        operation = await api.request(`/v1/operations/${operation.id}`, {
          purpose: "config",
          signal,
        });
      }
      if (signal.aborted) return;
      if (operation.status === "failed")
        throw new Error(operation.error?.message || "资源检查未通过");
      setNotice(
        ["succeeded", "completed"].includes(operation.status)
          ? "资源检查通过"
          : `检查仍在进行，任务 ID：${operation.id}`,
      );
      if (kind === "skills") data.refresh();
    } catch (e) {
      if (!signal.aborted) {
        setNotice("");
        setError(errorText(e));
      }
    } finally {
      if (!signal.aborted) setBusy("");
    }
  };
  const canCheck = [
    "model-profiles",
    "environments",
    "mcp-servers",
    "knowledge-sources",
    "channel-bindings",
    "skills",
  ].includes(kind);
  return (
    <div className="settings-page">
      <PageHeading
        title={nav.label}
        description={descriptions[kind]}
        action={
          <>
            <button className="button" onClick={data.refresh}>
              <RefreshCw size={15} />
              刷新
            </button>
            <button className="button primary" onClick={() => setEditor("new")}>
              <Plus size={16} />
              添加
              {kind === "model-profiles"
                ? "模型"
                : kind === "agents"
                  ? " Agent"
                  : "配置"}
            </button>
          </>
        }
      />
      {(error || data.error) && <Notice>{error || data.error}</Notice>}
      {notice && <Notice success>{notice}</Notice>}
      <section className="panel">
        <div className="table-toolbar">
          <div className="search-box">
            <Search size={16} />
            <input
              aria-label="搜索配置"
              placeholder="搜索资源名称或端点"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <span className="table-count">{data.items.length} 项配置</span>
        </div>
        {data.loading ? (
          <Loading />
        ) : data.items.length === 0 ? (
          <Empty
            icon={<Icon size={25} />}
            title={`还没有${nav.label}`}
            action={
              <button className="button" onClick={() => setEditor("new")}>
                <Plus size={15} />
                添加第一项配置
              </button>
            }
          >
            添加配置后，可以在 Agent 中选择和使用。
          </Empty>
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>资源</th>
                  <th>配置摘要</th>
                  <th>版本</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items
                  .filter((v) =>
                    `${v.id} ${v.endpoint || ""} ${v.name || ""}`
                      .toLowerCase()
                      .includes(search.toLowerCase()),
                  )
                  .map((resource) => (
                    <tr key={resource.id}>
                      <td>
                        <div className="resource-name">
                          <span className="resource-icon">
                            <Icon size={18} />
                          </span>
                          <div>
                            <strong>{resource.id}</strong>
                            <small>
                              {resource.model_id
                                ? String(resource.model_id)
                                : resource.updated_at
                                  ? new Date(
                                      String(resource.updated_at),
                                    ).toLocaleDateString("zh-CN") + " 更新"
                                  : "已配置"}
                            </small>
                          </div>
                        </div>
                      </td>
                      <td>
                        <span className="cell-description">
                          {String(
                            resource.endpoint ||
                              resource.system_prompt ||
                              resource.description ||
                              resource.transport ||
                              resource.kind ||
                              resource.image ||
                              resource.alias ||
                              resource.url ||
                              resource.purpose ||
                              "—",
                          )}
                        </span>
                      </td>
                      <td>
                        <span className="badge">v{resource.version}</span>
                      </td>
                      <td>
                        <div className="table-actions">
                          {canCheck && (
                            <button
                              className="text-button"
                              disabled={!!busy}
                              onClick={() => check(resource)}
                            >
                              {busy === resource.id
                                ? "处理中…"
                                : kind === "skills"
                                  ? "刷新"
                                  : "检查"}
                            </button>
                          )}
                          <button
                            className="text-button"
                            onClick={() => setEditor(resource)}
                          >
                            编辑
                          </button>
                          <button
                            className="icon-button"
                            aria-label={`删除 ${resource.id}`}
                            disabled={!!busy}
                            onClick={() => removable(resource)}
                          >
                            <Trash2 size={16} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <p className="section-note">
        <ShieldCheck size={14} />{" "}
        配置按应用隔离，保存时检查版本。变更对新提交的任务生效。
      </p>
      {editor && (
        <ResourceForm
          api={api}
          kind={kind}
          title={kind === "model-profiles" ? "模型" : nav.label}
          resource={editor === "new" ? undefined : editor}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            setNotice("配置已保存");
            data.refresh();
          }}
        />
      )}
    </div>
  );
}
function Overview({ api }: { api: Api }) {
  const [tenant, setTenant] = useState<Resource>(),
    [counts, setCounts] = useState<Record<string, number>>({}),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [editing, setEditing] = useState(false),
    [generation, refresh] = useState(0),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    const controller = new AbortController(),
      signal = controller.signal;
    void Promise.all([
      api.request<Resource>("/v1/config/tenant", { purpose: "config", signal }),
      ...["model-profiles", "agents", "channel-bindings", "mcp-servers"].map(
        (kind) =>
          api.all<Resource>(`/v1/config/${kind}?limit=100`, signal, "config"),
      ),
    ])
      .then(([record, ...lists]) => {
        if (signal.aborted) return;
        setTenant(record as Resource);
        setCounts(
          Object.fromEntries(
            ["model-profiles", "agents", "channel-bindings", "mcp-servers"].map(
              (kind, i) => [kind, (lists[i] as Resource[]).length],
            ),
          ),
        );
      })
      .catch((e) => {
        if (!signal.aborted) setError(errorText(e));
      });
    return () => controller.abort();
  }, [api, generation]);
  const validate = async () => {
    setBusy(true);
    setNotice("");
    setError("");
    try {
      await api.request("/v1/config/validations", {
        purpose: "config",
        method: "POST",
        body: {},
      });
      setNotice("当前应用配置校验通过");
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="settings-page">
      <PageHeading
        title="应用概览"
        description="在这里连接模型、配置能力，让你的 Agent 开始工作。"
        action={
          <button className="button" disabled={busy} onClick={validate}>
            <CheckCircle2 size={16} />
            校验配置
          </button>
        }
      />
      {error && <Notice>{error}</Notice>}
      {notice && <Notice success>{notice}</Notice>}
      <div className="stats-grid">
        {[
          ["model-profiles", "模型服务", SlidersHorizontal, "已连接的模型配置"],
          ["agents", "Agent", Bot, "当前应用的智能体"],
          ["channel-bindings", "接入渠道", Layers3, "网页、飞书与 Webhook"],
          ["mcp-servers", "MCP 服务", Cable, "已登记的外部能力"],
        ].map(([kind, label, Icon, note]) => {
          const Component = Icon as typeof Bot;
          return (
            <a
              className="stat-card"
              href={`#/settings/${kind}`}
              key={String(kind)}
            >
              <div className="stat-card-top">
                {String(label)}
                <Component size={18} />
              </div>
              <div className="stat-value">{counts[String(kind)] ?? "—"}</div>
              <div className="stat-note">{String(note)}</div>
            </a>
          );
        })}
      </div>
      <div className="setup-grid">
        <section className="panel">
          <div className="panel-header">
            <div>
              <h2>搭建你的应用</h2>
              <p>从模型开始，把能力连接起来。</p>
            </div>
          </div>
          <div className="panel-body">
            {[
              [
                "model-profiles",
                "配置模型",
                "设置模型端点、API Key 和生成参数",
                SlidersHorizontal,
              ],
              ["agents", "定义 Agent", "选择模型，编写系统指令并挂载工具", Bot],
              [
                "channel-bindings",
                "连接应用入口",
                "让 Agent 在网页、飞书或 Webhook 中工作",
                Layers3,
              ],
            ].map(([kind, title, text, Icon]) => {
              const Component = Icon as typeof Bot;
              return (
                <div className="setup-item" key={String(kind)}>
                  <span className="setup-item-icon">
                    <Component size={17} />
                  </span>
                  <div>
                    <strong>{String(title)}</strong>
                    <p>{String(text)}</p>
                  </div>
                  <a className="text-button" href={`#/settings/${kind}`}>
                    配置
                  </a>
                </div>
              );
            })}
          </div>
        </section>
        <section className="panel">
          <div className="panel-header">
            <h2>应用信息</h2>
            <button
              className="text-button"
              disabled={!tenant}
              onClick={() => setEditing(true)}
            >
              编辑
            </button>
          </div>
          <div className="panel-body">
            <div className="info-list">
              <div className="info-row">
                <span>应用 ID</span>
                <strong>{tenant?.id || "—"}</strong>
              </div>
              <div className="info-row">
                <span>名称</span>
                <strong>
                  {String(tenant?.name || api.connection.name || "—")}
                </strong>
              </div>
              <div className="info-row">
                <span>说明</span>
                <strong>{String(tenant?.description || "尚未填写")}</strong>
              </div>
              <div className="info-row">
                <span>默认模型</span>
                <strong>
                  {String(tenant?.default_model_profile_id || "由 Agent 指定")}
                </strong>
              </div>
              <div className="info-row">
                <span>配置版本</span>
                <strong>{tenant ? `v${tenant.version}` : "—"}</strong>
              </div>
            </div>
            <p className="section-note">
              一个应用对应一个独立租户。模型、会话、工具和密钥均归属当前应用。
            </p>
          </div>
        </section>
      </div>
      {editing && tenant && (
        <ResourceForm
          api={api}
          kind="tenant"
          title="应用信息"
          basePath="/v1/config/tenant"
          resource={tenant}
          onClose={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            refresh((v) => v + 1);
          }}
        />
      )}
    </div>
  );
}
