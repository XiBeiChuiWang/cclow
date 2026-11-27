import { useState, type FormEvent } from "react";
import { BookOpen, Github, Plus, RefreshCw, Upload } from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Field, Loading, Modal, Notice } from "./components";
import {
  JobPanel,
  ManagementHistory,
  type ManagementJob,
} from "./ManagementJob";
import {
  PublicSkillPicker,
  PublishSkill,
  type PublicSkillRef,
} from "./PublicResources";
import { SkillDependencies } from "./SkillDependencies";
import { useList } from "./useLoad";
import type { Resource } from "./types";
interface Candidate {
  path: string;
  name: string;
  description: string;
  files: Record<string, string>;
  content_version: string;
}
export function SkillManagement({ api }: { api: Api }) {
  const list = useList<Resource>(api, api.projectPath("/skills?limit=100"));
  const [source, setSource] = useState<"upload" | "github" | null>(null),
    [notice, setNotice] = useState(""),
    [error, setError] = useState(""),
    [history, setHistory] = useState<Resource | null>(null),
    [dependency, setDependency] = useState<Resource | null>(null),
    [publicPicker, setPublicPicker] = useState(false),
    [publication, setPublication] = useState<Resource | null>(null),
    [update, setUpdate] = useState<Resource | undefined>();
  const open = (mode: "upload" | "github", target?: Resource) => {
    setUpdate(target);
    setSource(mode);
  };
  const retire = async (item: Resource) => {
    if (!window.confirm(`退役 Skill「${item.id}」？`)) return;
    try {
      await api.request(api.projectPath(`/skills/${item.id}`), {
        method: "DELETE",
        version: item.version,
      });
      list.refresh();
    } catch (e) {
      setError(errorText(e));
    }
  };
  const upgrade = async (item: Resource) => {
    setError("");
    try {
      const ref = item.platform_ref as PublicSkillRef;
      const current = await api.request<Resource>(
        `/admin/v1/skills/${encodeURIComponent(ref.id)}`,
      );
      if (current.revision_id === ref.revision_id) {
        setNotice("已使用最新公共版本。");
        return;
      }
      if (
        !window.confirm(
          `将「${item.name || item.id}」更新至公共版本 v${current.version}？`,
        )
      )
        return;
      await api.request(
        api.projectPath(`/skills/${encodeURIComponent(item.id)}`),
        {
          method: "PATCH",
          version: item.version,
          body: {
            platform_ref: { id: current.id, revision_id: current.revision_id },
          },
        },
      );
      list.refresh();
      setNotice("公共 Skill 已升级，新任务生效。");
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <>
      <div className="capability-intro">
        <div>
          <h2>把工作方法交给 Agent</h2>
          <p>
            上传 Skill 文件包，或从 GitHub 选择导入。项目统一保存版本，Agent
            按需使用。
          </p>
        </div>
        <div className="button-row">
          <button className="button" onClick={() => setPublicPicker(true)}>
            从公共库选择
          </button>
          <button className="button" onClick={() => open("github")}>
            <Github size={16} />从 GitHub 导入
          </button>
          <button className="button primary" onClick={() => open("upload")}>
            <Upload size={16} />
            上传 Skill
          </button>
        </div>
      </div>
      {notice && <Notice success>{notice}</Notice>}
      {(error || list.error) && <Notice>{error || list.error}</Notice>}
      <div className="section-title">
        <h2>项目 Skills</h2>
        <button className="button" onClick={list.refresh}>
          <RefreshCw size={15} />
          刷新
        </button>
      </div>
      {list.loading ? (
        <Loading />
      ) : !list.items.length ? (
        <section className="panel">
          <Empty icon={<BookOpen size={28} />} title="还没有 Skill">
            支持 ZIP 包或单个 SKILL.md，也可以从仓库中发现多个 Skill。
          </Empty>
        </section>
      ) : (
        <div className="resource-grid">
          {list.items.map((item) => (
            <article className="resource-card" key={item.id}>
              <div className="resource-card-head">
                <span className="resource-icon">
                  <BookOpen size={20} />
                </span>
                <span className="status-pill">
                  {item.platform_ref ? "公共引用" : "已导入"}
                </span>
              </div>
              <h3>{String(item.name || item.id)}</h3>
              <p>{String(item.description || "可在 Agent 中勾选使用。")}</p>
              <div className="capability-meta">
                {item.provenance && typeof item.provenance === "object"
                  ? String(
                      (item.provenance as Record<string, unknown>).repository ||
                        "上传文件",
                    )
                  : "项目 Skill"}
                <br />
                配置 v{item.version} · 内容{" "}
                {String(item.content_version || "").slice(0, 12) || "已保存"}
              </div>
              <footer>
                <small>{item.id}</small>
                <div>
                  <button
                    className="text-button"
                    onClick={() => setDependency(item)}
                  >
                    配置与启用
                  </button>
                  {item.platform_ref ? (
                    <button
                      className="text-button"
                      onClick={() => upgrade(item)}
                    >
                      升级公共版本
                    </button>
                  ) : (
                    <>
                      <button
                        className="text-button"
                        onClick={() => open("upload", item)}
                      >
                        更新
                      </button>
                      <button
                        className="text-button"
                        onClick={() => setPublication(item)}
                      >
                        发布到公共库
                      </button>
                    </>
                  )}
                  <button
                    className="text-button"
                    onClick={() => setHistory(item)}
                  >
                    版本记录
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
          ))}
        </div>
      )}
      <ManagementHistory api={api} />
      {publicPicker && (
        <PublicSkillPicker
          api={api}
          existing={list.items}
          onClose={() => {
            setPublicPicker(false);
            list.refresh();
          }}
          onSaved={() => {
            setPublicPicker(false);
            list.refresh();
            setNotice("公共 Skill 已添加，可在 Agent 中选择。");
          }}
        />
      )}
      {publication && (
        <PublishSkill
          api={api}
          resource={publication}
          onClose={() => setPublication(null)}
          onSaved={() => {
            setPublication(null);
            setNotice("已发布到公共能力库。");
          }}
        />
      )}
      {source && (
        <SkillImport
          api={api}
          mode={source}
          existing={list.items}
          target={update}
          onClose={() => setSource(null)}
          onSaved={() => {
            setSource(null);
            setNotice("Skill 已导入项目，可在 Agent 中选择。");
            list.refresh();
          }}
        />
      )}
      {dependency && (
        <SkillDependencies
          api={api}
          resource={dependency}
          onClose={() => setDependency(null)}
          onSaved={(resource) => {
            setDependency(resource);
            list.refresh();
          }}
        />
      )}
      {history && (
        <SkillVersions
          api={api}
          resource={history}
          onClose={() => setHistory(null)}
          onSaved={() => {
            setHistory(null);
            setNotice("已恢复历史内容，新任务将使用恢复后的版本。");
            list.refresh();
          }}
        />
      )}
    </>
  );
}
function SkillImport({
  api,
  mode,
  existing,
  target,
  onClose,
  onSaved,
}: {
  api: Api;
  mode: "upload" | "github";
  existing: Resource[];
  target?: Resource;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [file, setFile] = useState<File | null>(null),
    [repository, setRepository] = useState(""),
    [ref, setRef] = useState(""),
    [path, setPath] = useState(""),
    [credential, setCredential] = useState(""),
    [job, setJob] = useState<ManagementJob | null>(null),
    [candidates, setCandidates] = useState<Candidate[]>([]),
    [selected, setSelected] = useState<Record<string, boolean>>({}),
    [ids, setIds] = useState<Record<string, string>>({}),
    [confirmed, setConfirmed] = useState<Record<string, boolean>>({}),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const parse = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    setCandidates([]);
    try {
      let body: FormData | Record<string, string>;
      if (mode === "upload") {
        if (!file) throw new Error("请选择 Skill 文件");
        body = new FormData();
        body.set("file", file);
      } else
        body = {
          repository,
          ...(ref ? { ref } : {}),
          ...(path ? { path } : {}),
          ...(credential ? { credential_ref: credential } : {}),
        };
      setJob(
        await api.request<ManagementJob>(api.projectPath("/skill-imports"), {
          method: "POST",
          body,
        }),
      );
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const completed = (value: ManagementJob) => {
    if (value.status !== "succeeded") return;
    const items = (value.result?.candidates || []) as Candidate[];
    setCandidates(items);
    setSelected(Object.fromEntries(items.map((c) => [c.path, true])));
    setIds(
      Object.fromEntries(
        items.map((c, i) => [c.path, target && i === 0 ? target.id : c.name]),
      ),
    );
  };
  const chosen = candidates.filter((c) => selected[c.path]);
  const apply = async () => {
    setBusy(true);
    setError("");
    try {
      for (const c of chosen) {
        const old = existing.find((r) => r.id === ids[c.path]);
        await api.request(api.projectPath(`/skill-imports/${job!.id}/skills`), {
          method: "POST",
          body: {
            path: c.path,
            id: ids[c.path],
            ...(old ? { expected_version: old.version } : {}),
          },
        });
      }
      onSaved();
    } catch (e) {
      setError(errorText(e) + "；已成功导入的项目会保留，请刷新后检查。");
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title={
        target
          ? `更新 Skill · ${target.id}`
          : mode === "upload"
            ? "上传 Skill"
            : "从 GitHub 导入"
      }
      subtitle="先解析和预览，再选择要导入的 Skill。导入不会执行其中的脚本。"
      onClose={onClose}
    >
      <div className="capability-form">
        {error && <Notice>{error}</Notice>}
        <form onSubmit={parse} className="form-grid">
          {mode === "upload" ? (
            <Field
              label="Skill 文件"
              hint="ZIP 包或 SKILL.md，上传不超过 20 MiB。"
              wide
            >
              <input
                type="file"
                accept=".zip,.md"
                required
                onChange={(e) => setFile(e.target.files?.[0] || null)}
              />
            </Field>
          ) : (
            <>
              <Field label="GitHub 仓库地址" wide>
                <input
                  required
                  placeholder="https://github.com/组织/仓库"
                  value={repository}
                  onChange={(e) => setRepository(e.target.value)}
                />
              </Field>
              <Field label="分支、Tag 或 Commit">
                <input
                  placeholder="留空使用默认分支"
                  value={ref}
                  onChange={(e) => setRef(e.target.value)}
                />
              </Field>
              <Field label="仓库子目录">
                <input
                  placeholder="例如 skills；留空扫描仓库"
                  value={path}
                  onChange={(e) => setPath(e.target.value)}
                />
              </Field>
              <Field
                label="私有仓库凭证"
                hint="可选，填写已保存的项目 CLI 密钥引用，例如 secret:github-token。"
                wide
              >
                <input
                  value={credential}
                  onChange={(e) => setCredential(e.target.value)}
                  placeholder="公开仓库无需凭证"
                />
              </Field>
            </>
          )}
          <div className="wide button-row">
            <button className="button primary" disabled={busy}>
              {busy ? "正在提交…" : mode === "upload" ? "解析文件" : "解析仓库"}
            </button>
          </div>
        </form>
        {job && <JobPanel api={api} initial={job} onComplete={completed} />}
        {!!candidates.length && (
          <>
            <div>
              <h3>选择要导入的 Skill</h3>
              <p className="capability-help">
                新版本只影响后续任务；同名配置需要明确确认替换。
              </p>
            </div>
            <div className="capability-candidates">
              {candidates.map((c) => {
                const old = existing.find((r) => r.id === ids[c.path]);
                return (
                  <div className="capability-candidate" key={c.path}>
                    <label className="capability-candidate-head">
                      <input
                        type="checkbox"
                        checked={!!selected[c.path]}
                        onChange={(e) =>
                          setSelected((v) => ({
                            ...v,
                            [c.path]: e.target.checked,
                          }))
                        }
                      />
                      <strong>{c.name}</strong>
                    </label>
                    <p>{c.description}</p>
                    <small className="capability-meta">
                      {c.path} · {Object.keys(c.files).length} 个文件 ·{" "}
                      {c.content_version.slice(0, 12)}
                    </small>
                    <input
                      aria-label={`${c.name} 的项目名称`}
                      required
                      pattern="[A-Za-z0-9_\-]{1,96}"
                      value={ids[c.path] || ""}
                      onChange={(e) =>
                        setIds((v) => ({ ...v, [c.path]: e.target.value }))
                      }
                    />
                    {old && (
                      <label className="capability-candidate-head">
                        <input
                          type="checkbox"
                          checked={!!confirmed[c.path]}
                          onChange={(e) =>
                            setConfirmed((v) => ({
                              ...v,
                              [c.path]: e.target.checked,
                            }))
                          }
                        />
                        替换现有配置（版本 v{old.version}）
                      </label>
                    )}
                  </div>
                );
              })}
            </div>
            <div className="capability-actions">
              <button className="button" onClick={onClose}>
                取消
              </button>
              <button
                className="button primary"
                onClick={apply}
                disabled={
                  busy ||
                  !chosen.length ||
                  chosen.some(
                    (c) =>
                      !ids[c.path] ||
                      (existing.some((r) => r.id === ids[c.path]) &&
                        !confirmed[c.path]),
                  )
                }
              >
                <Plus size={15} />
                {busy ? "正在导入…" : "导入所选 Skill"}
              </button>
            </div>
          </>
        )}
      </div>
    </Modal>
  );
}
function SkillVersions({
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
  const data = useList<Resource>(
    api,
    api.projectPath(
      `/revisions?resource_kind=skills&resource_id=${encodeURIComponent(resource.id)}`,
    ),
  );
  const [busy, setBusy] = useState(""),
    [error, setError] = useState("");
  const restore = async (item: Resource) => {
    setBusy(item.id);
    try {
      await api.request(
        api.projectPath(`/skills/${resource.id}/restorations`),
        {
          method: "POST",
          body: {
            revision_id: item.revision_id || item.id,
            expected_version: resource.version,
          },
        },
      );
      onSaved();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy("");
    }
  };
  return (
    <Modal title={`版本记录 · ${resource.id}`} onClose={onClose}>
      <div className="capability-form">
        {(error || data.error) && <Notice>{error || data.error}</Notice>}
        {data.loading ? (
          <Loading />
        ) : (
          data.items.map((item) => (
            <div key={item.id} className="capability-version-row">
              <span>
                v{item.version}
                <br />
                <small>
                  {String(item.created_at || item.updated_at || "")}
                </small>
              </span>
              <button
                className="button"
                disabled={!!busy || item.version === resource.version}
                onClick={() => restore(item)}
              >
                {busy === item.id ? "恢复中…" : "恢复此版本"}
              </button>
            </div>
          ))
        )}
      </div>
    </Modal>
  );
}
