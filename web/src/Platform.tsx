import { useState } from "react";
import {
  ArrowRight,
  Check,
  Copy,
  FolderKanban,
  KeyRound,
  Plus,
  RefreshCw,
  Settings2,
  ShieldCheck,
} from "lucide-react";
import { Api, errorText } from "./api";
import {
  Empty,
  Field,
  Loading,
  Modal,
  Notice,
  PageHeading,
} from "./components";
import { ResourceForm } from "./ResourceForm";
import { useList } from "./useLoad";
import type { Resource } from "./types";
type Projects = {
  items: Resource[];
  loading: boolean;
  error: string;
  refresh: () => void;
};
export function Platform({
  api,
  projects,
  drivers,
}: {
  api: Api;
  projects: Projects;
  drivers: string[];
}) {
  const [create, setCreate] = useState(false);
  return (
    <>
      <PageHeading
        eyebrow="工作空间"
        title="所有项目"
        description="每个项目都是一个独立 AI 应用，共用同一个 Agent 核心。"
        action={
          <button className="button primary" onClick={() => setCreate(true)}>
            <Plus size={17} />
            新建项目
          </button>
        }
      />
      <div className="workspace-banner">
        <div>
          <span className="eyebrow">从想法到应用</span>
          <h2>选模型，配置 Agent，再接入渠道。</h2>
          <p>项目之间隔离会话与工具，公共模型可以在所有项目复用。</p>
        </div>
        <div className="workspace-flow">
          <span>模型</span>
          <ArrowRight size={15} />
          <span>Agent</span>
          <ArrowRight size={15} />
          <span>调试与接入</span>
        </div>
      </div>
      {projects.error && <Notice>{projects.error}</Notice>}
      {projects.loading ? (
        <Loading />
      ) : (
        <div className="project-grid">
          {projects.items.map((project) => (
            <a
              href={`#/p/${project.id}/overview`}
              className="project-card"
              key={project.id}
            >
              <div className="project-card-top">
                <span className="project-symbol">
                  {String(project.name || project.id)
                    .slice(0, 1)
                    .toUpperCase()}
                </span>
                <span
                  className={`status-pill ${project.enabled === false ? "muted" : ""}`}
                >
                  {project.enabled === false ? "已停用" : "已启用"}
                </span>
              </div>
              <h3>{String(project.name || project.id)}</h3>
              <p>
                {String(
                  project.description || "配置独立的 Agent、工具和接入渠道。",
                )}
              </p>
              <footer>
                <code>{project.id}</code>
                <span>
                  进入项目
                  <ArrowRight size={15} />
                </span>
              </footer>
            </a>
          ))}
          <button
            className="project-card project-card-add"
            onClick={() => setCreate(true)}
          >
            <span className="add-ring">
              <Plus size={26} />
            </span>
            <h3>创建新应用</h3>
            <p>问答助手、文档站、业务巡检…</p>
          </button>
        </div>
      )}
      <div className="deployment-note">
        <ShieldCheck size={17} />
        <span>
          部署已启用的执行模式：
          {drivers.length ? drivers.join(" / ") : "读取中"}
          。项目分别创建环境，Agent 选择环境。
        </span>
      </div>
      {create && (
        <ResourceForm
          api={api}
          kind="tenant"
          title="项目"
          basePath="/admin/v1/tenants"
          onClose={() => setCreate(false)}
          onSaved={() => {
            setCreate(false);
            projects.refresh();
          }}
        />
      )}
    </>
  );
}
export function ProjectSettings({
  api,
  project,
  onSaved,
}: {
  api: Api;
  project: Resource;
  onSaved: () => void;
}) {
  const [edit, setEdit] = useState(false),
    [keys, setKeys] = useState(false),
    [error, setError] = useState("");
  return (
    <>
      <PageHeading
        eyebrow="项目管理"
        title="项目设置"
        description="基础信息和上游应用接入凭证。"
      />
      <section className="panel settings-card">
        <div className="section-title">
          <h2>基本信息</h2>
          <button className="button" onClick={() => setEdit(true)}>
            <Settings2 size={15} />
            编辑项目
          </button>
        </div>
        <dl className="detail-grid">
          <div>
            <dt>项目名称</dt>
            <dd>{String(project.name || project.id)}</dd>
          </div>
          <div>
            <dt>项目 ID</dt>
            <dd>
              <code>{project.id}</code>
            </dd>
          </div>
          <div>
            <dt>状态</dt>
            <dd>{project.enabled === false ? "已停用" : "启用"}</dd>
          </div>
          <div>
            <dt>说明</dt>
            <dd>{String(project.description || "—")}</dd>
          </div>
        </dl>
      </section>
      <section className="panel settings-card">
        <div className="section-title">
          <div>
            <h2>应用接入 Key</h2>
            <p>供你的网页服务或业务应用调用 C 端。后台使用管理员会话。</p>
          </div>
          <button className="button primary" onClick={() => setKeys(true)}>
            <KeyRound size={16} />
            管理应用 Key
          </button>
        </div>
        <p className="section-note">
          Key 固定项目和调用应用身份，可限制 Agent 范围。最终用户身份由可信
          Token 适配器补充，客户端请求头不能冒充用户。
        </p>
      </section>
      <section className="panel settings-card">
        <h2>标准 API 接入</h2>
        <p>使用核心服务的应用 API 提交任务，通过 SSE 获取增量和完整结果。</p>
        <pre className="code-block">{`POST $CORE_URL/v1/conversations\nAuthorization: Bearer $APPLICATION_KEY\nIdempotency-Key: create-conversation-001\n\n{"binding_id":"your-api-binding","external_context_key":"your-chat-id"}\n\nPOST $CORE_URL/v1/conversations/{conversation_id}/runs\nGET  $CORE_URL/v1/conversations/{conversation_id}/events/stream`}</pre>
        <button
          className="text-button"
          onClick={async () => {
            try {
              await api.download(
                "/admin/v1/openapi.json",
                "cclow-admin-openapi.json",
              );
            } catch (e) {
              setError(errorText(e));
            }
          }}
        >
          下载管理 OpenAPI
        </button>
      </section>
      {error && <Notice>{error}</Notice>}
      {edit && (
        <ResourceForm
          api={api}
          kind="tenant"
          title="项目"
          resource={project}
          basePath="/admin/v1/tenants"
          onClose={() => setEdit(false)}
          onSaved={() => {
            setEdit(false);
            onSaved();
          }}
        />
      )}
      {keys && <AccessKeys api={api} onClose={() => setKeys(false)} />}
    </>
  );
}
function AccessKeys({ api, onClose }: { api: Api; onClose: () => void }) {
  const data = useList<Resource>(
      api,
      api.projectPath("/access-keys?limit=100"),
    ),
    agents = useList<Resource>(api, api.projectPath("/agents?limit=100"));
  const [subject, setSubject] = useState(""),
    [selected, setSelected] = useState<string[] | null>(null),
    [issued, setIssued] = useState(""),
    [copied, setCopied] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const mutate = async (
    action: "create" | "rotate" | "revoke",
    resource?: Resource,
  ) => {
    setBusy(true);
    setError("");
    try {
      const path = api.projectPath(
        `/access-keys${resource ? `/${resource.id}/${action === "rotate" ? "rotations" : "revocations"}` : ""}`,
      );
      const result = await api.request<{ key?: string }>(path, {
        method: "POST",
        body:
          action === "create"
            ? {
                subject_id: subject,
                purpose: "app_runtime",
                allowed_agent_ids: selected,
              }
            : action === "rotate"
              ? { grace_seconds: 300 }
              : {},
      });
      if (result.key) setIssued(result.key);
      data.refresh();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="应用接入 Key"
      subtitle="仅用于上游应用运行，不授予后台管理权限。"
      onClose={onClose}
      wide
    >
      <div className="modal-body">
        {(error || data.error) && <Notice>{error || data.error}</Notice>}
        {issued ? (
          <div className="issued-key">
            <Notice success>
              请立即保存此 Key。关闭窗口后不在浏览器保留。
            </Notice>
            <pre>{issued}</pre>
            <button
              className="button"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(issued);
                  setCopied(true);
                } catch {
                  setError("复制失败，请手动保存");
                }
              }}
            >
              {copied ? <Check size={15} /> : <Copy size={15} />}复制 Key
            </button>
            <button
              className="text-button"
              onClick={() => {
                setIssued("");
                setCopied(false);
              }}
            >
              继续管理
            </button>
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void mutate("create");
            }}
          >
            <div className="form-grid">
              <Field
                label="调用应用 ID *"
                hint="稳定的服务身份，例如 docs-web。轮换后保持不变。"
              >
                <input
                  required
                  value={subject}
                  onChange={(e) => setSubject(e.target.value)}
                  placeholder="docs-web"
                />
              </Field>
              <Field label="允许调用的 Agent">
                <select
                  value={selected === null ? "*" : selected[0] || "none"}
                  onChange={(e) =>
                    setSelected(
                      e.target.value === "*"
                        ? null
                        : e.target.value === "none"
                          ? []
                          : [e.target.value],
                    )
                  }
                >
                  <option value="*">全部 Agent</option>
                  <option value="none">不授予 Agent（禁用调用）</option>
                  {agents.items.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.id}
                    </option>
                  ))}
                </select>
              </Field>
            </div>
            <button className="button primary" disabled={busy} type="submit">
              <Plus size={15} />
              签发应用 Key
            </button>
          </form>
        )}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>应用身份</th>
                <th>Agent 范围</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((item) => (
                <tr key={item.id}>
                  <td>{String(item.subject_id)}</td>
                  <td>
                    {item.allowed_agent_ids === null
                      ? "全部"
                      : Array.isArray(item.allowed_agent_ids)
                        ? item.allowed_agent_ids.join(", ") || "无"
                        : "全部"}
                  </td>
                  <td>
                    {item.revoked_at
                      ? "已撤销"
                      : item.expires_at &&
                          new Date(String(item.expires_at)) < new Date()
                        ? "已过期"
                        : "有效"}
                  </td>
                  <td>
                    <button
                      className="text-button"
                      disabled={busy || !!item.revoked_at}
                      onClick={() => mutate("rotate", item)}
                    >
                      轮换
                    </button>
                    <button
                      className="text-button danger"
                      disabled={busy || !!item.revoked_at}
                      onClick={() => mutate("revoke", item)}
                    >
                      撤销
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </Modal>
  );
}
