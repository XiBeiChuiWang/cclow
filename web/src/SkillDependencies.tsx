import { useEffect, useState } from "react";
import { Api, errorText } from "./api";
import { Field, Loading, Modal, Notice } from "./components";
import { useList } from "./useLoad";
import {
  BindTool,
  cliStatusLabel,
  type Inventory,
  type Tool,
} from "./CLIInventory";
import { SharedSoftware } from "./PublicResources";
import { InstallCLI } from "./CLIManagement";
import { CLIAccounts } from "./CLIAccounts";
import { ResourceForm } from "./ResourceForm";
import { JobPanel, type ManagementJob } from "./ManagementJob";
import type { Resource } from "./types";

interface Requirement {
  name: string;
  version?: string;
}
interface Dependency extends Requirement {
  status: string;
  actual_version?: string;
  error_code?: string;
  binding_id?: string;
  authorization_configured?: boolean;
  authorization_status?: string;
}
type Step =
  | { kind: "install"; name: string }
  | { kind: "shared"; name: string; bindingId?: string }
  | { kind: "bind"; tool: Tool; pinned: boolean; existing?: Resource }
  | { kind: "binding"; resource: Resource }
  | { kind: "accounts" | "enable" };

const authLabels: Record<string, string> = {
  active: "账号已授权",
  pending: "等待授权",
  per_user: "按发起人授权",
  expired: "授权已过期",
  revoked: "授权已撤销",
  not_connected: "账号未连接",
};

export function SkillDependencies({
  api,
  resource,
  onClose,
  onSaved,
}: {
  api: Api;
  resource: Resource;
  onClose: () => void;
  onSaved: (resource: Resource) => void;
}) {
  const envs = useList<Resource>(
    api,
    api.projectPath("/environments?limit=100"),
  );
  const [selected, setSelected] = useState("");
  const [data, setData] = useState<Dependency[] | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [step, setStep] = useState<Step | null>(null);
  const [job, setJob] = useState<ManagementJob | null>(null);
  const [generation, setGeneration] = useState(0);
  const [extra, setExtra] = useState(
    ((resource.cli_requirements || []) as Requirement[])
      .map((r) => [r.name, r.version].filter(Boolean).join(" "))
      .join("\n"),
  );
  const env =
    selected ||
    envs.items.find((item) => item.id === "default")?.id ||
    envs.items[0]?.id ||
    "";
  const local =
    (envs.items.find((item) => item.id === env)?.driver || "local") === "local";
  const refresh = () => setGeneration((value) => value + 1);
  const back = () => {
    setStep(null);
    refresh();
  };
  const environmentPath = api.projectPath(
    `/environments/${encodeURIComponent(env)}`,
  );
  const skillPath = api.projectPath(
    `/skills/${encodeURIComponent(resource.id)}`,
  );

  useEffect(() => {
    const controller = new AbortController();
    setData(null);
    setError("");
    void api
      .request<{ items: Dependency[] }>(
        `${skillPath}/dependencies?environment_id=${encodeURIComponent(env)}`,
        { signal: controller.signal },
      )
      .then(({ items }) => {
        if (!controller.signal.aborted) setData(items);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(errorText(e));
      });
    return () => controller.abort();
  }, [api, skillPath, env, generation, resource.version]);

  const perform = async (operation: () => Promise<void>) => {
    setBusy(true);
    setError("");
    try {
      await operation();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };

  const check = () =>
    perform(async () => {
      setJob(
        await api.request<ManagementJob>(`${environmentPath}/cli-checks`, {
          method: "POST",
          body: {},
        }),
      );
    });

  const save = () =>
    perform(async () => {
      const requirements = extra
        .split("\n")
        .map((x) => x.trim())
        .filter(Boolean)
        .map((line) => {
          const [name, ...range] = line.split(/\s+/);
          return {
            name,
            ...(range.length ? { version: range.join(" ") } : {}),
          };
        });
      const updated = await api.request<Resource>(skillPath, {
        method: "PATCH",
        version: resource.version,
        body: { cli_requirements: requirements },
      });
      onSaved({ ...resource, ...updated });
      setNotice("依赖声明已保存。");
      refresh();
    });

  const configure = (dep: Dependency) =>
    perform(async () => {
      if (dep.binding_id) {
        const binding = await api.request<Resource>(
          api.projectPath(
            `/cli-bindings/${encodeURIComponent(dep.binding_id)}`,
          ),
        );
        setStep({ kind: "binding", resource: binding });
        return;
      }
      const inventory = await api.request<Inventory>(
        `${environmentPath}/cli-tools`,
      );
      const tool = inventory.items.find((item) => item.name === dep.name);
      if (!tool) throw new Error("请先检查软件，确认当前环境能找到该命令。");
      setStep({ kind: "bind", tool, pinned: false });
    });

  if (step?.kind === "install") {
    return (
      <InstallCLI
        api={api}
        dependency={step.name}
        initialEnvironment={env}
        onClose={back}
        onSubmitted={(operation) => {
          setJob(operation);
          back();
        }}
      />
    );
  }
  if (step?.kind === "shared") {
    return (
      <Modal title={`选择公共软件 · ${step.name}`} onClose={back} wide>
        {error && <Notice>{error}</Notice>}
        <SharedSoftware
          api={api}
          name={step.name}
          onSelect={(tool) =>
            perform(async () => {
              const existing = step.bindingId
                ? await api.request<Resource>(
                    api.projectPath(
                      `/cli-bindings/${encodeURIComponent(step.bindingId)}`,
                    ),
                  )
                : undefined;
              setStep({ kind: "bind", tool, pinned: true, existing });
            })
          }
        />
      </Modal>
    );
  }
  if (step?.kind === "bind") {
    return (
      <BindTool
        api={api}
        tool={step.tool}
        environment={env}
        pinned={step.pinned}
        existing={step.existing}
        configureAuth
        onClose={back}
        onSaved={() => {
          back();
          void check();
        }}
      />
    );
  }
  if (step?.kind === "binding") {
    return (
      <ResourceForm
        api={api}
        kind="cli-bindings"
        title="配置 CLI 授权"
        resource={step.resource}
        onClose={back}
        onSaved={back}
      />
    );
  }
  if (step?.kind === "accounts") {
    return (
      <Modal title="连接项目账号" onClose={back} wide>
        <CLIAccounts api={api} />
        <div className="capability-actions">
          <button className="button" onClick={back}>
            返回 Skill 配置
          </button>
        </div>
      </Modal>
    );
  }
  if (step?.kind === "enable") {
    return <EnableSkill api={api} resource={resource} onClose={back} />;
  }

  return (
    <Modal
      title={`Skill 配置 · ${resource.name || resource.id}`}
      subtitle="检查软件和授权，准备好后给 Agent 启用。"
      onClose={onClose}
      wide
    >
      <div className="capability-form">
        <Field label="执行环境">
          <select
            value={env}
            onChange={(event) => {
              setSelected(event.target.value);
              setJob(null);
            }}
          >
            {!envs.items.length && <option value="">未配置执行环境</option>}
            {envs.items.map((item) => (
              <option key={item.id} value={item.id}>
                {item.id} · {String(item.driver || "docker")}
              </option>
            ))}
          </select>
        </Field>
        {(error || envs.error) && <Notice>{error || envs.error}</Notice>}
        {notice && <Notice success>{notice}</Notice>}
        {job && (
          <JobPanel
            api={api}
            initial={job}
            onComplete={(result) => {
              if (
                result.kind === "cli_install" &&
                result.status === "succeeded"
              )
                void check();
              else refresh();
            }}
          />
        )}
        {data === null && !error ? (
          <Loading />
        ) : data?.length ? (
          <div className="capability-candidates">
            {data.map((dep, i) => {
              const available = ["available", "version_unknown"].includes(
                dep.status,
              );
              return (
                <article
                  className="capability-candidate"
                  key={`${dep.name}-${i}`}
                >
                  <strong>{dep.name}</strong>
                  <span className="status-pill">
                    {cliStatusLabel[dep.status] || dep.status}
                  </span>
                  <p>
                    要求 {dep.version || "任意版本"} · 实际{" "}
                    {dep.actual_version || "未知"}
                  </p>
                  <p>
                    {authLabels[dep.authorization_status || ""] ||
                      (dep.authorization_configured
                        ? "已配置授权方式"
                        : "按需配置账号授权")}
                  </p>
                  <div className="button-row">
                    {local && env && (
                      <button
                        className="button"
                        disabled={busy}
                        onClick={() =>
                          setStep({
                            kind: "shared",
                            name: dep.name,
                            bindingId: dep.binding_id,
                          })
                        }
                      >
                        {dep.binding_id ? "切换公共软件" : "选择公共软件"}
                      </button>
                    )}
                    {!available && !dep.binding_id && (
                      <button
                        className="button"
                        disabled={busy || !envs.items.length}
                        onClick={() =>
                          setStep({ kind: "install", name: dep.name })
                        }
                      >
                        安装 CLI
                      </button>
                    )}
                    {(available || dep.binding_id) && (
                      <button
                        className="button"
                        disabled={busy}
                        onClick={() => configure(dep)}
                      >
                        {dep.binding_id ? "配置授权" : "登记与授权"}
                      </button>
                    )}
                    {dep.authorization_status !== "active" && (
                      <button
                        className="button"
                        onClick={() => setStep({ kind: "accounts" })}
                      >
                        连接账号
                      </button>
                    )}
                  </div>
                </article>
              );
            })}
          </div>
        ) : data ? (
          <p>该 Skill 没有声明 CLI 依赖，仍可正常使用。</p>
        ) : null}
        {!resource.platform_ref && (
          <details className="form-subsection" open={!data?.length}>
            <summary>手动补充依赖</summary>
            <Field
              label="补充 CLI 依赖"
              hint="每行填写命令名和可选的版本范围。"
              wide
            >
              <textarea
                aria-label="补充 CLI 依赖"
                rows={4}
                value={extra}
                onChange={(e) => setExtra(e.target.value)}
                placeholder={"lark-cli ^1.0.0\njq >=1.6.0"}
              />
            </Field>
            <button className="button" disabled={busy} onClick={save}>
              保存补充声明
            </button>
          </details>
        )}
        <div className="capability-actions">
          <button
            className="button"
            disabled={busy || envs.loading || !env}
            onClick={check}
          >
            检查软件
          </button>
          {!env && !envs.loading && !!data?.length && (
            <a href={`#/p/${api.tenantId}/environments`}>配置执行环境</a>
          )}
          <button
            className="button primary"
            onClick={() => setStep({ kind: "enable" })}
          >
            给 Agent 启用
          </button>
        </div>
      </div>
    </Modal>
  );
}

function EnableSkill({
  api,
  resource,
  onClose,
}: {
  api: Api;
  resource: Resource;
  onClose: () => void;
}) {
  const agents = useList<Resource>(api, api.projectPath("/agents?limit=100"));
  const [selected, setSelected] = useState("");
  const [enabled, setEnabled] = useState("");
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const save = async () => {
    const agent = agents.items.find((item) => item.id === selected);
    if (!agent) return;
    setSaving(true);
    setError("");
    try {
      const name = String(resource.name || resource.id);
      if (
        Array.isArray(agent.skill_names) &&
        !agent.skill_names.includes(name)
      ) {
        await api.request(
          api.projectPath(`/agents/${encodeURIComponent(agent.id)}`),
          {
            method: "PATCH",
            version: agent.version,
            body: { skill_names: [...agent.skill_names, name] },
          },
        );
      }
      setEnabled(agent.id);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setSaving(false);
    }
  };
  return (
    <Modal title="给 Agent 启用 Skill" onClose={onClose}>
      <div className="capability-form">
        {(agents.error || error) && <Notice>{agents.error || error}</Notice>}
        {enabled ? (
          <Notice success>
            已启用。
            <a
              href={`#/p/${api.tenantId}/workbench?agent=${encodeURIComponent(enabled)}`}
            >
              打开调试工作台
            </a>
          </Notice>
        ) : (
          <>
            <Field label="Agent">
              <select
                value={selected}
                onChange={(e) => setSelected(e.target.value)}
              >
                <option value="">选择 Agent</option>
                {agents.items.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.id} · {String(item.environment_id || "项目默认环境")}
                  </option>
                ))}
              </select>
            </Field>
            {!agents.loading && !agents.items.length && (
              <a href={`#/p/${api.tenantId}/agents`}>先创建 Agent</a>
            )}
            <button
              className="button primary"
              disabled={!selected || saving}
              onClick={save}
            >
              启用 Skill
            </button>
          </>
        )}
      </div>
    </Modal>
  );
}
