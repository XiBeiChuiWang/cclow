import { useEffect, useState } from "react";
import { Api, errorText } from "./api";
import { Field, Loading, Modal, Notice } from "./components";
import { useList } from "./useLoad";
import { cliStatusLabel } from "./CLIInventory";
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
}
export function SkillDependencies({
  api,
  resource,
  onClose,
  onSaved,
}: {
  api: Api;
  resource: Resource;
  onClose: () => void;
  onSaved: () => void;
}) {
  const envs = useList<Resource>(
    api,
    api.projectPath("/environments?limit=100"),
  );
  const [selected, setSelected] = useState(""),
    [data, setData] = useState<Dependency[] | null>(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [extra, setExtra] = useState(
      ((resource.cli_requirements || []) as Requirement[])
        .map((r) => [r.name, r.version].filter(Boolean).join(" "))
        .join("\n"),
    );
  const env = selected || envs.items[0]?.id || "default";
  useEffect(() => {
    const c = new AbortController();
    setData(null);
    setError("");
    void api
      .request<{ items: Dependency[] }>(
        api.projectPath(
          `/skills/${encodeURIComponent(resource.id)}/dependencies?environment_id=${encodeURIComponent(env)}`,
        ),
        { signal: c.signal },
      )
      .then((v) => {
        if (!c.signal.aborted) setData(v.items);
      })
      .catch((e) => {
        if (!c.signal.aborted) setError(errorText(e));
      });
    return () => c.abort();
  }, [api, resource.id, env]);
  const save = async () => {
    setBusy(true);
    setError("");
    try {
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
      await api.request(
        api.projectPath(`/skills/${encodeURIComponent(resource.id)}`),
        {
          method: "PATCH",
          version: resource.version,
          body: { cli_requirements: requirements },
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
      title={`CLI 依赖 · ${resource.name || resource.id}`}
      subtitle="合并包内 cclow.yaml 与项目补充声明。此处仅查看软件缓存；手动刷新在 CLI 页操作。"
      onClose={onClose}
    >
      <div className="capability-form">
        <Field label="执行环境">
          <select value={env} onChange={(e) => setSelected(e.target.value)}>
            {!envs.items.length && (
              <option value="default">项目默认环境</option>
            )}
            {envs.items.map((x) => (
              <option key={x.id} value={x.id}>
                {x.id} · {String(x.driver || "docker")}
              </option>
            ))}
          </select>
        </Field>
        {(error || envs.error) && <Notice>{error || envs.error}</Notice>}
        {data === null && !error ? (
          <Loading />
        ) : data?.length ? (
          <div className="capability-candidates">
            {data.map((x, i) => (
              <article className="capability-candidate" key={`${x.name}-${i}`}>
                <strong>{x.name}</strong>
                <span className="status-pill">
                  {cliStatusLabel[x.status] || x.status}
                </span>
                <p>
                  要求 {x.version || "任意版本"} · 实际{" "}
                  {x.actual_version || "未知"}
                </p>
                <small>
                  {x.binding_id ? `绑定 ${x.binding_id}` : "目录自动发现"} ·{" "}
                  {x.authorization_configured
                    ? "已配置授权方式，账号状态另查"
                    : "未配置账号授权"}
                </small>
                {x.error_code && <p>{x.error_code}</p>}
              </article>
            ))}
          </div>
        ) : (
          <p className="capability-help">
            该 Skill 没有声明 CLI 依赖，仍可正常使用。
          </p>
        )}
        <Field
          label="补充 CLI 依赖"
          hint="第三方 Skill 没有 cclow.yaml 时在这里补充，每行：命令名 [SemVer 范围]。与包内声明同时生效；留空只删除项目补充，不改包内声明。"
          wide
        >
          <textarea
            aria-label="补充 CLI 依赖"
            rows={5}
            value={extra}
            onChange={(e) => setExtra(e.target.value)}
            placeholder={"lark-cli ^1.0.0\njq >=1.6.0"}
          />
        </Field>
        <p className="capability-help">
          Agent 勾选 Skill 后自动装配 CLI。环境内有多个同名绑定时，可在 Agent
          中显式选择一个。软件检查不代表账号已登录。
        </p>
        <div className="capability-actions">
          <button className="button" onClick={onClose}>
            关闭
          </button>
          <button className="button primary" disabled={busy} onClick={save}>
            {busy ? "保存中…" : "保存补充声明"}
          </button>
        </div>
      </div>
    </Modal>
  );
}
