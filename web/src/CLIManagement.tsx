import { useState, type FormEvent } from "react";
import { Download, Plus, RefreshCw, Terminal } from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Field, Loading, Modal, Notice } from "./components";
import {
  JobPanel,
  ManagementHistory,
  type ManagementJob,
} from "./ManagementJob";
import { CLIInventoryPanel } from "./CLIInventory";
import { ResourceForm } from "./ResourceForm";
import { useList } from "./useLoad";
import type { Resource } from "./types";
export function CLIManagement({ api }: { api: Api }) {
  const list = useList<Resource>(
    api,
    api.projectPath("/cli-bindings?limit=100"),
  );
  const [install, setInstall] = useState<Resource | "new" | null>(null),
    [editor, setEditor] = useState<Resource | "new" | null>(null),
    [job, setJob] = useState<ManagementJob | null>(null),
    [error, setError] = useState("");
  const retire = async (item: Resource) => {
    if (!window.confirm(`退役 CLI「${item.id}」？`)) return;
    try {
      await api.request(api.projectPath(`/cli-bindings/${item.id}`), {
        method: "DELETE",
        version: item.version,
      });
      list.refresh();
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <>
      <CLIInventoryPanel api={api} onBound={list.refresh} />
      <div className="capability-intro">
        <div>
          <h2>让 Agent 使用业务工具</h2>
          <p>
            CLI 提供命令，Skill 告诉 Agent
            如何使用。可在服务器自行安装，由平台检查；也保留后台安装。
          </p>
        </div>
        <div className="button-row">
          <button className="button" onClick={() => setEditor("new")}>
            <Plus size={16} />
            绑定已有 CLI
          </button>
          <button className="button" onClick={() => setInstall("new")}>
            <Download size={16} />
            安装 CLI
          </button>
        </div>
      </div>
      {(error || list.error) && <Notice>{error || list.error}</Notice>}
      {job && <JobPanel api={api} initial={job} onComplete={list.refresh} />}
      <div className="section-title">
        <h2>项目 CLI 绑定与授权</h2>
        <button className="button" onClick={list.refresh}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>
      {list.loading ? (
        <Loading />
      ) : !list.items.length ? (
        <section className="panel">
          <Empty icon={<Terminal size={28} />} title="还没有 CLI">
            无需登录的工具可由 Skill
            自动发现；需要账号或自定义命令时在这里登记。
          </Empty>
        </section>
      ) : (
        <div className="resource-grid">
          {list.items.map((item) => {
            const auth = item.auth as
              { mode?: string; provider_id?: string } | undefined;
            return (
              <article key={item.id} className="resource-card">
                <div className="resource-card-head">
                  <span className="resource-icon">
                    <Terminal size={20} />
                  </span>
                  <span className="status-pill">
                    {item.installation_id ? "已安装" : "已绑定"}
                  </span>
                </div>
                <h3>{item.id}</h3>
                <p>执行环境：{String(item.environment_id || "default")}</p>
                <div className="capability-meta">
                  {auth
                    ? auth.mode === "user"
                      ? "每位用户独立授权"
                      : "使用项目授权账号"
                    : "无需登录 / 使用环境凭证"}
                  <br />
                  {Array.isArray(item.command) ? item.command.join(" ") : ""}
                </div>
                <footer>
                  <small>配置 v{item.version}</small>
                  <div>
                    <button
                      className="text-button"
                      onClick={() => setEditor(item)}
                    >
                      配置与授权
                    </button>
                    <button
                      className="text-button"
                      onClick={() => setInstall(item)}
                    >
                      更新软件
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
      <ManagementHistory api={api} />
      {install && (
        <InstallCLI
          api={api}
          existing={install === "new" ? undefined : install}
          onClose={() => setInstall(null)}
          onSubmitted={(value) => {
            setJob(value);
            setInstall(null);
          }}
        />
      )}
      {editor && (
        <ResourceForm
          api={api}
          kind="cli-bindings"
          title="CLI"
          resource={editor === "new" ? undefined : editor}
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            list.refresh();
          }}
        />
      )}
    </>
  );
}
export function InstallCLI({
  api,
  existing,
  dependency,
  initialEnvironment,
  onClose,
  onSubmitted,
}: {
  api: Api;
  existing?: Resource;
  dependency?: string;
  initialEnvironment?: string;
  onClose: () => void;
  onSubmitted: (job: ManagementJob) => void;
}) {
  const envs = useList<Resource>(
    api,
    api.projectPath("/environments?limit=100"),
  );
  const isFeishu = dependency === "lark-cli";
  const feishuInstaller =
    "npm install --prefix . --no-audit --no-fund -- @larksuite/cli\nnode node_modules/@larksuite/cli/scripts/install.js";
  const [id, setID] = useState(existing?.id || dependency || ""),
    [environment, setEnvironment] = useState(
      String(existing?.environment_id || initialEnvironment || ""),
    ),
    [kind, setKind] = useState(isFeishu ? "command" : "npm"),
    [pkg, setPackage] = useState(
      dependency === "lark-cli" ? "@larksuite/cli" : "",
    ),
    [version, setVersion] = useState(""),
    [executable, setExecutable] = useState(
      dependency === "lark-cli" ? "node_modules/.bin/lark-cli" : "",
    ),
    [script, setScript] = useState(isFeishu ? feishuInstaller : ""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onSubmitted(
        await api.request<ManagementJob>(
          api.projectPath("/cli-installations"),
          {
            method: "POST",
            body: {
              id,
              environment_id: environment,
              kind,
              executable,
              ...(kind === "command"
                ? { install_command: ["/bin/sh", "-eu", "-c", script] }
                : { package: pkg, ...(version ? { version } : {}) }),
              ...(existing ? { expected_version: existing.version } : {}),
            },
          },
        ),
      );
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title={existing ? `更新软件 · ${existing.id}` : "安装 CLI"}
      subtitle="服务端在所选执行环境中安装，成功后自动创建 CLI 绑定。失败时保留原版本。"
      onClose={onClose}
    >
      <form className="capability-form" onSubmit={submit}>
        {(error || envs.error) && <Notice>{error || envs.error}</Notice>}
        <div className="button-row">
          <button
            type="button"
            className="button"
            onClick={() => {
              setID(existing?.id || "lark-cli");
              setKind("command");
              setPackage("@larksuite/cli");
              setScript(feishuInstaller);
              setExecutable("node_modules/.bin/lark-cli");
            }}
          >
            填入飞书 CLI 配置
          </button>
        </div>
        <div className="form-grid">
          <Field label="CLI 名称">
            <input
              required
              disabled={!!existing}
              pattern="[A-Za-z0-9_\-]{1,96}"
              placeholder="例如 feishu-cli"
              value={id}
              onChange={(e) => setID(e.target.value)}
            />
          </Field>
          <Field label="安装到执行环境">
            <select
              required
              value={environment}
              onChange={(e) => setEnvironment(e.target.value)}
            >
              <option value="">选择环境</option>
              {envs.items.map((env) => (
                <option value={env.id} key={env.id}>
                  {env.id} · {String(env.driver || "docker")}
                </option>
              ))}
            </select>
          </Field>
          <Field label="安装方式">
            <select
              value={kind}
              onChange={(e) => {
                setKind(e.target.value);
                setExecutable("");
              }}
            >
              <option value="npm">npm 软件包</option>
              <option value="pip">Python 软件包</option>
              <option value="command">自定义安装脚本</option>
            </select>
          </Field>
          {kind !== "command" && (
            <>
              <Field label="软件包">
                <input
                  required
                  value={pkg}
                  onChange={(e) => setPackage(e.target.value)}
                  placeholder={kind === "npm" ? "@larksuite/cli" : "软件包名称"}
                />
              </Field>
              <Field
                label="软件版本"
                hint="留空解析当前版本，安装后记录实际结果。"
              >
                <input
                  value={version}
                  onChange={(e) => setVersion(e.target.value)}
                  placeholder="可选，例如 1.0.0"
                />
              </Field>
            </>
          )}
          {kind === "command" && (
            <Field
              label="安装脚本"
              hint="由管理员提供，在独立安装目录中执行。"
              wide
            >
              <textarea
                required
                rows={6}
                value={script}
                onChange={(e) => setScript(e.target.value)}
                placeholder="将工具安装到当前目录，并保留可执行文件。"
              />
            </Field>
          )}
          <Field
            label="可执行文件位置"
            hint={
              kind === "npm"
                ? "相对于安装目录，例如 node_modules/.bin/lark-cli。"
                : kind === "pip"
                  ? "相对于安装目录，例如 bin/my-cli。"
                  : "填写安装完成后可执行文件的相对位置，例如 bin/my-cli。"
            }
            wide
          >
            <input
              required
              value={executable}
              onChange={(e) => setExecutable(e.target.value)}
              placeholder={
                kind === "npm" ? "node_modules/.bin/lark-cli" : "bin/my-cli"
              }
            />
          </Field>
        </div>
        <p className="capability-help">
          local 在项目专属目录安装；Docker
          在所选镜像的安装容器内准备工具并持久保存。环境需要提供对应的
          Node.js、Python 或脚本运行时。
        </p>
        <div className="capability-actions">
          <button type="button" className="button" onClick={onClose}>
            取消
          </button>
          <button className="button primary" disabled={busy || envs.loading}>
            {busy ? "正在提交…" : "开始安装"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
