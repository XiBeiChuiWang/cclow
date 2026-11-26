import { useState, type FormEvent } from "react";
import { KeyRound, Plus, RefreshCw, Trash2 } from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Field, Loading, Modal, Notice } from "./components";
import { JobPanel, type ManagementJob } from "./ManagementJob";
import { useList } from "./useLoad";
import type { Resource } from "./types";
interface Provider {
  id: string;
  label?: string;
  kind: string;
  environment_id?: string;
}
interface Connection {
  id: string;
  provider_id: string;
  mode: string;
  user_id?: string;
  label?: string;
  status: string;
  expires_at?: string;
}
export interface AuthBinding {
  provider_id?: string;
  mode?: string;
  connection_id?: string;
}
const connectionStatus: Record<string, string> = {
  pending: "等待授权",
  active: "已授权",
  expired: "已过期",
  revoked: "已撤销",
  unsupported: "暂不支持",
};
const providerKind: Record<string, string> = {
  static_env: "Token / 密钥",
  cli_profile: "CLI 登录",
  feishu_oauth: "飞书个人授权",
  unsupported: "需专门适配",
};
export function CLIAccounts({ api }: { api: Api }) {
  const providers = useList<Provider>(
      api,
      api.projectPath("/cli-auth-providers"),
    ),
    connections = useList<Connection>(api, api.projectPath("/cli-connections"));
  const [create, setCreate] = useState(false),
    [provider, setProvider] = useState(false),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(""),
    [job, setJob] = useState<ManagementJob | null>(null),
    [link, setLink] = useState(""),
    [input, setInput] = useState(""),
    [inputConnection, setInputConnection] = useState("");
  const action = async (
    connection: Connection,
    kind: "login" | "status" | "logout" | "revoke",
  ) => {
    setBusy(connection.id);
    setError("");
    setLink("");
    try {
      if (kind === "revoke") {
        await api.request(
          api.projectPath(`/cli-connections/${connection.id}/revocations`),
          { method: "POST", body: {} },
        );
        connections.refresh();
      } else if (
        kind === "login" &&
        providers.items.find((p) => p.id === connection.provider_id)?.kind ===
          "feishu_oauth"
      ) {
        const session = await api.request<{ connect_url: string }>(
          api.projectPath("/cli-auth-sessions"),
          { method: "POST", body: { connection_id: connection.id } },
        );
        setLink(session.connect_url);
      } else {
        const value = await api.request<ManagementJob>(
          api.projectPath(`/cli-connections/${connection.id}/jobs`),
          { method: "POST", body: { action: kind } },
        );
        setJob(value);
        setInputConnection(kind === "login" ? connection.id : "");
      }
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  };
  const submitInput = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.request(
        api.projectPath(`/cli-connections/${inputConnection}/inputs`),
        { method: "POST", body: { input } },
      );
      setInput("");
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <>
      <div className="capability-intro">
        <div>
          <h2>账号授权</h2>
          <p>
            项目账号可供多个 Agent
            使用；个人账号由使用者各自授权，每次任务使用发起人的身份。
          </p>
        </div>
        <div className="button-row">
          <button className="button" onClick={() => setProvider(true)}>
            <Plus size={15} />
            配置授权方式
          </button>
          <button className="button primary" onClick={() => setCreate(true)}>
            <KeyRound size={15} />
            添加授权账号
          </button>
        </div>
      </div>
      {(error || providers.error || connections.error) && (
        <Notice>{error || providers.error || connections.error}</Notice>
      )}
      {link && (
        <Notice success>
          <span>
            授权入口已创建，请在新页面完成登录。
            <br />
            <a
              className="capability-connection-link"
              href={link}
              target="_blank"
              rel="noopener noreferrer"
            >
              打开登录授权页面
            </a>
            <br />
            完成后点击刷新查看账号状态。
          </span>
        </Notice>
      )}
      <div className="section-title">
        <h2>项目与个人账号</h2>
        <button
          className="button"
          onClick={() => {
            connections.refresh();
            providers.refresh();
          }}
        >
          <RefreshCw size={15} />
          刷新授权状态
        </button>
      </div>
      {connections.loading ? (
        <Loading />
      ) : !connections.items.length ? (
        <section className="panel">
          <Empty icon={<KeyRound size={28} />} title="还没有授权账号">
            先配置 CLI
            的授权方式，再添加项目账号；个人授权可以从飞书对话中发起。
          </Empty>
        </section>
      ) : (
        <div className="capability-account-grid">
          {connections.items.map((c) => {
            const p = providers.items.find((p) => p.id === c.provider_id);
            return (
              <article className="resource-card" key={c.id}>
                <div className="resource-card-head">
                  <span className="resource-icon">
                    <KeyRound size={20} />
                  </span>
                  <span
                    className={`status-pill ${c.status !== "active" ? "muted" : ""}`}
                  >
                    {connectionStatus[c.status] || c.status}
                  </span>
                </div>
                <h3>{c.label || c.id}</h3>
                <p>
                  {p?.label || c.provider_id} ·{" "}
                  {c.mode === "user" ? "个人账号" : "项目账号"}
                </p>
                {c.user_id && (
                  <small className="capability-meta">
                    所属用户：{c.user_id}
                  </small>
                )}
                {c.expires_at && (
                  <div className="capability-meta">
                    有效期至 {new Date(c.expires_at).toLocaleString()}
                  </div>
                )}
                <footer>
                  <small>{providerKind[p?.kind || ""] || "授权账号"}</small>
                  <div>
                    {p?.kind !== "static_env" && p?.kind !== "unsupported" && (
                      <button
                        className="text-button"
                        disabled={!!busy}
                        onClick={() => action(c, "login")}
                      >
                        {c.status === "active" ? "重新授权" : "登录授权"}
                      </button>
                    )}
                    <button
                      className="text-button"
                      disabled={!!busy}
                      onClick={() => action(c, "status")}
                    >
                      检查状态
                    </button>
                    {p?.kind === "cli_profile" && (
                      <button
                        className="text-button"
                        disabled={!!busy}
                        onClick={() => action(c, "logout")}
                      >
                        退出登录
                      </button>
                    )}
                    <button
                      className="text-button danger"
                      disabled={!!busy || c.status === "revoked"}
                      onClick={() => action(c, "revoke")}
                    >
                      撤销
                    </button>
                  </div>
                </footer>
              </article>
            );
          })}
        </div>
      )}
      {job && (
        <JobPanel
          api={api}
          initial={job}
          onComplete={() => {
            connections.refresh();
            setInputConnection("");
          }}
        />
      )}
      {inputConnection && (
        <form className="panel capability-form" onSubmit={submitInput}>
          <Field
            label="登录交互输入"
            hint="仅发送到当前登录进程，不保存到任务日志。"
          >
            <input
              type="password"
              autoComplete="off"
              value={input}
              onChange={(e) => setInput(e.target.value)}
            />
          </Field>
          <div className="button-row">
            <button className="button" disabled={!input}>
              发送输入
            </button>
          </div>
        </form>
      )}
      <details className="panel capability-history">
        <summary>已配置的授权方式（{providers.items.length}）</summary>
        <div className="capability-history-list">
          {providers.items.map((p) => (
            <div key={p.id} className="capability-version-row">
              <span>
                {p.label || p.id}
                <br />
                <small>
                  {p.id} · {providerKind[p.kind] || p.kind}
                </small>
              </span>
            </div>
          ))}
        </div>
        <p className="capability-help">
          选择适配方式时，Token 通过加密凭证注入；CLI
          登录为每份授权保留独立配置；飞书 OAuth 负责用户授权与刷新。
        </p>
      </details>
      {provider && (
        <ProviderForm
          api={api}
          onClose={() => setProvider(false)}
          onSaved={() => {
            setProvider(false);
            providers.refresh();
          }}
        />
      )}
      {create && (
        <ConnectionForm
          api={api}
          providers={providers.items}
          onClose={() => setCreate(false)}
          onSaved={() => {
            setCreate(false);
            connections.refresh();
          }}
        />
      )}
    </>
  );
}
function ConnectionForm({
  api,
  providers,
  onClose,
  onSaved,
}: {
  api: Api;
  providers: Provider[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const [id, setID] = useState(""),
    [label, setLabel] = useState(""),
    [rows, setRows] = useState([{ name: "", value: "" }]),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const selected = providers.find((p) => p.id === id);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const env = Object.fromEntries(
        rows.filter((r) => r.name).map((r) => [r.name, r.value]),
      );
      await api.request(api.projectPath("/cli-connections"), {
        method: "POST",
        body: {
          provider_id: id,
          mode: "project",
          ...(label ? { label } : {}),
          ...(selected?.kind === "static_env" ? { env } : {}),
        },
      });
      setRows([{ name: "", value: "" }]);
      onSaved();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="添加授权账号"
      subtitle="这里创建明确供项目使用的账号。个人用户从自己的对话入口授权，无需填写内部用户标识。"
      onClose={onClose}
    >
      <form onSubmit={submit} className="capability-form">
        {error && <Notice>{error}</Notice>}
        <Field label="授权方式">
          <select
            required
            value={id}
            onChange={(e) => {
              setID(e.target.value);
              setRows([{ name: "", value: "" }]);
            }}
          >
            <option value="">选择已配置的方式</option>
            {providers.map((p) => (
              <option key={p.id} value={p.id}>
                {p.label || p.id}
              </option>
            ))}
          </select>
        </Field>
        {!providers.length && (
          <p className="capability-help">
            请先关闭此窗口，点击「配置授权方式」。
          </p>
        )}
        <Field label="账号名称">
          <input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="例如 项目文档账号"
          />
        </Field>
        {selected?.kind === "static_env" && (
          <>
            <p className="capability-help">
              填写 CLI 读取的环境变量。值只提交一次，加密保存后不会再显示。
            </p>
            {rows.map((row, i) => (
              <div className="capability-secret-row" key={i}>
                <Field label={`变量名 ${i + 1}`}>
                  <input
                    required
                    pattern="[A-Za-z_][A-Za-z0-9_]*"
                    value={row.name}
                    onChange={(e) =>
                      setRows(
                        rows.map((r, j) =>
                          j === i ? { ...r, name: e.target.value } : r,
                        ),
                      )
                    }
                  />
                </Field>
                <Field label={`变量值 ${i + 1}`}>
                  <input
                    type="password"
                    required
                    autoComplete="new-password"
                    value={row.value}
                    onChange={(e) =>
                      setRows(
                        rows.map((r, j) =>
                          j === i ? { ...r, value: e.target.value } : r,
                        ),
                      )
                    }
                  />
                </Field>
                <button
                  type="button"
                  className="icon-button"
                  aria-label={`删除变量 ${i + 1}`}
                  disabled={rows.length === 1}
                  onClick={() => setRows(rows.filter((_, j) => j !== i))}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            ))}
            <div>
              <button
                type="button"
                className="button"
                onClick={() => setRows([...rows, { name: "", value: "" }])}
              >
                <Plus size={14} />
                添加变量
              </button>
            </div>
          </>
        )}
        {selected?.kind === "unsupported" && (
          <Notice>
            此 CLI 的登录依赖桌面环境，当前适配器不能在服务器上完成授权。
          </Notice>
        )}
        <div className="capability-actions">
          <button type="button" className="button" onClick={onClose}>
            取消
          </button>
          <button
            className="button primary"
            disabled={busy || !selected || selected.kind === "unsupported"}
          >
            {busy ? "正在保存…" : "保存授权账号"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
function ProviderForm({
  api,
  onClose,
  onSaved,
}: {
  api: Api;
  onClose: () => void;
  onSaved: () => void;
}) {
  const envs = useList<Resource>(
      api,
      api.projectPath("/environments?limit=100"),
    ),
    channels = useList<Resource>(
      api,
      api.projectPath("/channel-bindings?limit=100"),
    );
  const [id, setID] = useState(""),
    [label, setLabel] = useState(""),
    [kind, setKind] = useState("feishu_oauth"),
    [environment, setEnvironment] = useState(""),
    [binding, setBinding] = useState(""),
    [scopes, setScopes] = useState("offline_access"),
    [login, setLogin] = useState(""),
    [status, setStatus] = useState(""),
    [logout, setLogout] = useState(""),
    [profileEnv, setProfileEnv] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const argv = (s: string) =>
    s
      .split("\n")
      .map((v) => v.trim())
      .filter(Boolean);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api.request(api.projectPath("/cli-auth-providers"), {
        method: "POST",
        body: {
          id,
          label: label || id,
          kind,
          ...(kind === "feishu_oauth"
            ? {
                feishu_binding_id: binding,
                scopes: scopes.split(/[\s,]+/).filter(Boolean),
                token_env: "LARKSUITE_CLI_USER_ACCESS_TOKEN",
                app_id_env: "LARKSUITE_CLI_APP_ID",
              }
            : {}),
          ...(kind === "cli_profile"
            ? {
                environment_id: environment,
                login_command: argv(login),
                status_command: argv(status),
                logout_command: argv(logout),
                ...(profileEnv ? { profile_env: profileEnv } : {}),
              }
            : {}),
        },
      });
      onSaved();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="配置授权方式"
      subtitle="描述 CLI 如何取得身份。软件包和授权账号可以分别复用。"
      onClose={onClose}
    >
      <form className="capability-form" onSubmit={submit}>
        {error && <Notice>{error}</Notice>}
        <div className="form-grid">
          <Field label="授权方式 ID">
            <input
              required
              pattern="[A-Za-z0-9_\-]{1,96}"
              value={id}
              onChange={(e) => setID(e.target.value)}
              placeholder="例如 feishu-personal"
            />
          </Field>
          <Field label="显示名称">
            <input
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="例如 飞书个人账号"
            />
          </Field>
          <Field label="CLI 的登录方式" wide>
            <select value={kind} onChange={(e) => setKind(e.target.value)}>
              <option value="feishu_oauth">飞书 OAuth 浏览器授权</option>
              <option value="static_env">Token / 环境变量</option>
              <option value="cli_profile">CLI 登录命令与独立配置</option>
              <option value="unsupported">暂不支持的桌面登录</option>
            </select>
          </Field>
          {kind === "feishu_oauth" && (
            <>
              <Field
                label="飞书机器人接入"
                hint="使用同一个飞书应用，便于校验授权账号与发送人。"
                wide
              >
                <select
                  required
                  value={binding}
                  onChange={(e) => setBinding(e.target.value)}
                >
                  <option value="">选择飞书接入</option>
                  {channels.items
                    .filter((c) => c.kind === "feishu")
                    .map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.id}
                      </option>
                    ))}
                </select>
              </Field>
              <Field
                label="申请的授权范围"
                hint="填写所需 scope，以空格或逗号分隔。offline_access 用于离线刷新。"
                wide
              >
                <textarea
                  value={scopes}
                  onChange={(e) => setScopes(e.target.value)}
                  rows={3}
                />
              </Field>
              <p className="wide capability-help">
                需在飞书开放平台配置本服务的 /connect/v1/callback
                授权回调，并由部署配置 public_url
                指定可访问地址。个人用户首次调用时，会收到自己的授权入口。
              </p>
            </>
          )}
          {kind === "cli_profile" && (
            <>
              <Field label="登录执行环境" wide>
                <select
                  required
                  value={environment}
                  onChange={(e) => setEnvironment(e.target.value)}
                >
                  <option value="">选择安装了 CLI 的环境</option>
                  {envs.items.map((env) => (
                    <option key={env.id} value={env.id}>
                      {env.id} · {String(env.driver || "docker")}
                    </option>
                  ))}
                </select>
              </Field>
              {[
                ["登录命令", login, setLogin],
                ["状态检查命令", status, setStatus],
                ["退出命令", logout, setLogout],
              ].map(([name, value, set]) => (
                <Field
                  key={String(name)}
                  label={String(name)}
                  hint="每行一个参数；第一行填写可执行文件绝对路径。"
                  wide
                >
                  <textarea
                    required={name !== "退出命令"}
                    rows={3}
                    value={String(value)}
                    onChange={(e) =>
                      (set as (v: string) => void)(e.target.value)
                    }
                  />
                </Field>
              ))}
              <Field
                label="配置目录变量"
                hint="可选，CLI 如有专用配置目录环境变量，在这里填写变量名。"
                wide
              >
                <input
                  value={profileEnv}
                  onChange={(e) => setProfileEnv(e.target.value)}
                  placeholder="例如 MY_CLI_CONFIG_DIR"
                />
              </Field>
            </>
          )}
        </div>
        <div className="capability-actions">
          <button type="button" className="button" onClick={onClose}>
            取消
          </button>
          <button className="button primary" disabled={busy}>
            {busy ? "正在保存…" : "保存授权方式"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
export function CLIAuthFields({
  api,
  value,
  onChange,
}: {
  api: Api;
  value: AuthBinding | undefined;
  onChange: (value: AuthBinding | undefined) => void;
}) {
  const providers = useList<Provider>(
      api,
      api.projectPath("/cli-auth-providers"),
    ),
    connections = useList<Connection>(api, api.projectPath("/cli-connections"));
  const mode = value?.mode || "none";
  return (
    <div className="wide capability-auth-fields">
      <Field label="执行时使用的账号">
        <select
          value={mode}
          onChange={(e) =>
            onChange(
              e.target.value === "none"
                ? undefined
                : { mode: e.target.value, provider_id: "" },
            )
          }
        >
          <option value="none">无需登录 / 使用环境凭证</option>
          <option value="project">固定的项目授权账号</option>
          <option value="user">每次使用发起人的个人授权</option>
        </select>
      </Field>
      {mode !== "none" && (
        <>
          <Field label="授权适配方式">
            <select
              required
              value={value?.provider_id || ""}
              onChange={(e) => onChange({ mode, provider_id: e.target.value })}
            >
              <option value="">选择授权方式</option>
              {providers.items.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label || p.id}
                </option>
              ))}
            </select>
          </Field>
          {mode === "project" ? (
            <Field label="项目授权账号">
              <select
                required
                value={value?.connection_id || ""}
                onChange={(e) =>
                  onChange({ ...value, connection_id: e.target.value })
                }
              >
                <option value="">选择账号</option>
                {connections.items
                  .filter(
                    (c) =>
                      c.mode === "project" &&
                      c.provider_id === value?.provider_id &&
                      c.status !== "revoked",
                  )
                  .map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.label || c.id} ·{" "}
                      {connectionStatus[c.status] || c.status}
                    </option>
                  ))}
              </select>
            </Field>
          ) : (
            <p className="capability-help">
              通过已验证的任务发起人查找个人授权。未授权时提示本人登录；群聊任务不使用个人凭证。
            </p>
          )}
          <p className="capability-help">
            在「工具与知识 → 账号授权」中配置授权方式和账号。
          </p>
        </>
      )}
      {(providers.error || connections.error) && (
        <Notice>{providers.error || connections.error}</Notice>
      )}
    </div>
  );
}
