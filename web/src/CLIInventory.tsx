import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { CLIAuthFields, type AuthBinding } from "./CLIAccounts";
import { Api, errorText } from "./api";
import { Field, Loading, Modal, Notice } from "./components";
import { JobPanel, type ManagementJob } from "./ManagementJob";
import { useList } from "./useLoad";
import type { Resource } from "./types";
export const cliStatusLabel: Record<string, string> = {
  available: "可用",
  unchecked: "待检查",
  checked: "已检查",
  check_failed: "检查失败",
  not_installed: "未安装",
  not_executable: "不可执行",
  invalid_path: "路径无效",
  version_unknown: "版本未知",
  version_mismatch: "版本不符",
  changed: "软件已变更",
  unavailable: "不可用",
  environment_required: "请先选择环境",
};
export interface Tool {
  id: string;
  name: string;
  command: string[];
  resolved_path?: string;
  software_version?: string;
  status: string;
  error_code?: string;
}
export interface Inventory {
  node_id: string;
  environment_id: string;
  driver: string;
  cli_root?: string;
  status: string;
  error_code?: string;
  checked_at?: string;
  items: Tool[];
}
export function CLIInventoryPanel({
  api,
  onBound,
}: {
  api: Api;
  onBound: () => void;
}) {
  const envs = useList<Resource>(
    api,
    api.projectPath("/environments?limit=100"),
  );
  const [chosen, setChosen] = useState(""),
    [generation, setGeneration] = useState(0),
    [data, setData] = useState<Inventory | null>(null),
    [error, setError] = useState(""),
    [loading, setLoading] = useState(false),
    [busy, setBusy] = useState(false),
    [job, setJob] = useState<ManagementJob | null>(null),
    [tool, setTool] = useState<Tool | null>(null);
  const env = chosen || envs.items[0]?.id || "default";
  const refresh = () => setGeneration((v) => v + 1);
  useEffect(() => {
    const c = new AbortController();
    setData(null);
    setError("");
    setLoading(true);
    void api
      .request<Inventory>(
        api.projectPath(`/environments/${encodeURIComponent(env)}/cli-tools`),
        { signal: c.signal },
      )
      .then((v) => {
        if (!c.signal.aborted) setData(v);
      })
      .catch((e) => {
        if (!c.signal.aborted) setError(errorText(e));
      })
      .finally(() => {
        if (!c.signal.aborted) setLoading(false);
      });
    return () => c.abort();
  }, [api, env, generation]);
  const check = async () => {
    setBusy(true);
    setError("");
    try {
      setJob(
        await api.request<ManagementJob>(
          api.projectPath(
            `/environments/${encodeURIComponent(env)}/cli-checks`,
          ),
          { method: "POST", body: {} },
        ),
      );
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="panel cli-inventory">
      <div className="section-title">
        <div>
          <h2>执行环境中的软件</h2>
          <p className="capability-help">
            在服务器安装 CLI，再把入口放进软件目录的 bin。Skill
            声明依赖后会自动发现；需要账号时再登记绑定与授权。
          </p>
        </div>
        <button
          className="button primary"
          disabled={busy || loading}
          onClick={check}
        >
          <RefreshCw size={15} />
          {busy ? "提交中…" : "检查软件"}
        </button>
      </div>
      <Field label="检查的执行环境">
        <select
          value={env}
          onChange={(e) => {
            setChosen(e.target.value);
            setJob(null);
          }}
        >
          {!envs.items.length && <option value="default">项目默认环境</option>}
          {envs.items.map((x) => (
            <option key={x.id} value={x.id}>
              {x.id} · {String(x.driver || "docker")}
            </option>
          ))}
        </select>
      </Field>
      {(error || envs.error) && <Notice>{error || envs.error}</Notice>}
      {loading && <Loading />}
      {data && (
        <>
          <div className="cli-directory">
            <small>
              {data.driver === "docker" ? "容器内软件目录" : "服务本机软件目录"}
            </small>
            <code>
              {data.cli_root
                ? `${data.cli_root.replace(/\/$/, "")}/bin`
                : "未设置；仅检查已登记的 CLI"}
            </code>
            <small>
              节点 {data.node_id} · {cliStatusLabel[data.status] || data.status}
              {data.checked_at
                ? ` · ${new Date(data.checked_at).toLocaleString()}`
                : ""}
            </small>
          </div>
          {data.error_code && (
            <Notice>{data.error_code}，请检查目录权限或容器运行环境。</Notice>
          )}
          <p className="capability-help">
            只读查看缓存；点击“检查软件”才提交手动任务。自动检查每分钟更新。软件可用后，账号仍需在“账号授权”单独连接。
          </p>
          {!data.items.length ? (
            <p className="capability-help">
              {data.status === "unchecked" ? "尚无检查结果。" : "未发现软件。"}
              可在目录内安装，或用下方“绑定已有
              CLI”登记现有的绝对路径。目录里的符号链接需指向软件根目录内部。
            </p>
          ) : (
            <div className="cli-inventory-table">
              {data.items.map((x, i) => (
                <article className="cli-inventory-row" key={`${x.id}-${i}`}>
                  <div>
                    <strong>{x.name}</strong>
                    <code>{x.command.join(" ")}</code>
                    {x.resolved_path && x.resolved_path !== x.command[0] && (
                      <small>实际位置：{x.resolved_path}</small>
                    )}
                  </div>
                  <span>{x.software_version || "—"}</span>
                  <div>
                    <span className="status-pill">
                      {cliStatusLabel[x.status] || x.status}
                    </span>
                    {x.error_code && <small>{x.error_code}</small>}
                  </div>
                  <button
                    className="button"
                    disabled={
                      !["available", "version_unknown"].includes(x.status)
                    }
                    onClick={() => setTool(x)}
                  >
                    登记与授权
                  </button>
                </article>
              ))}
            </div>
          )}
        </>
      )}
      {job && <JobPanel api={api} initial={job} onComplete={refresh} />}
      {tool && (
        <BindTool
          key={tool.id}
          api={api}
          tool={tool}
          environment={env}
          onClose={() => setTool(null)}
          onSaved={() => {
            setTool(null);
            refresh();
            onBound();
          }}
        />
      )}
    </section>
  );
}
export function BindTool({
  api,
  tool,
  environment,
  pinned = false,
  existing,
  configureAuth = false,
  onClose,
  onSaved,
}: {
  api: Api;
  tool: Tool;
  environment: string;
  pinned?: boolean;
  existing?: Resource;
  configureAuth?: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [id, setID] = useState(existing?.id || tool.name),
    [name, setName] = useState(tool.name),
    [auth, setAuth] = useState<AuthBinding | undefined>(
      existing?.auth as AuthBinding | undefined,
    ),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const configuration = {
        command: pinned
          ? [tool.resolved_path, ...tool.command.slice(1)]
          : tool.command,
        ...(pinned ? { version_constraint: `= ${tool.software_version}` } : {}),
        provides: Array.from(
          new Set([name, ...((existing?.provides as string[]) || [])]),
        ),
        ...(configureAuth ? { auth: auth || null } : {}),
      };
      const path = api.projectPath("/cli-bindings");
      await api.request(
        existing ? `${path}/${encodeURIComponent(existing.id)}` : path,
        {
          method: existing ? "PATCH" : "POST",
          version: existing?.version,
          body: existing
            ? { ...configuration, installation_id: null, version_args: null }
            : { id, environment_id: environment, ...configuration },
        },
      );
      onSaved();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title={existing ? "切换公共 CLI 版本" : "登记 CLI"}
      subtitle={
        pinned
          ? `使用已检测的 ${tool.name} ${tool.software_version}`
          : "为 Skill 选择可执行文件及所需账号。"
      }
      onClose={onClose}
    >
      <form className="capability-form" onSubmit={save}>
        {error && <Notice>{error}</Notice>}
        <Field label="绑定 ID">
          <input
            required
            pattern="[A-Za-z0-9_\-]{1,96}"
            value={id}
            disabled={!!existing}
            onChange={(e) => setID(e.target.value)}
          />
        </Field>
        <Field label="提供的 CLI 名称" hint="与 Skill 声明的 name 一致。">
          <input
            required
            pattern="[A-Za-z0-9][A-Za-z0-9_\-]{0,95}"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        <code>{pinned ? tool.resolved_path : tool.command.join(" ")}</code>
        {configureAuth && (
          <CLIAuthFields api={api} value={auth} onChange={setAuth} />
        )}
        <div className="capability-actions">
          <button type="button" className="button" onClick={onClose}>
            取消
          </button>
          <button className="button primary" disabled={busy}>
            {busy ? "保存中…" : "保存绑定"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
