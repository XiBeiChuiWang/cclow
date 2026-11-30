import { useRef, useState, type FormEvent } from "react";
import { Plus } from "lucide-react";
import { Api, errorText } from "./api";
import { Field, Modal, Notice } from "./components";
import { JobPanel, type ManagementJob } from "./ManagementJob";
import { skillWriteKey, type PublicSkillGroup } from "./skillGroups";
import type { Resource } from "./types";

interface Candidate {
  path: string;
  name: string;
  description: string;
  files: Record<string, string>;
  content_version: string;
}
interface ImportIssue {
  path: string;
  message: string;
}
export function SkillImport({
  api,
  mode,
  existing,
  groups,
  target,
  scope = "project",
  onClose,
  onSaved,
}: {
  api: Api;
  mode: "upload" | "github";
  existing: Resource[];
  groups?: PublicSkillGroup[];
  target?: Resource;
  scope?: "project" | "platform";
  onClose: () => void;
  onSaved: (groupName?: string) => void;
}) {
  const platform = scope === "platform";
  const root = platform ? "/admin/v1" : api.projectPath();
  const [file, setFile] = useState<File | null>(null),
    [repository, setRepository] = useState(""),
    [ref, setRef] = useState(""),
    [path, setPath] = useState(""),
    [credential, setCredential] = useState(""),
    [job, setJob] = useState<ManagementJob | null>(null),
    [candidates, setCandidates] = useState<Candidate[]>([]),
    [skipped, setSkipped] = useState<ImportIssue[]>([]),
    [selected, setSelected] = useState<Record<string, boolean>>({}),
    [ids, setIds] = useState<Record<string, string>>({}),
    [confirmed, setConfirmed] = useState<Record<string, boolean>>({}),
    [applied, setApplied] = useState(() => new Map<string, Resource>()),
    [saveGroup, setSaveGroup] = useState(false),
    [groupId, setGroupId] = useState(""),
    [groupName, setGroupName] = useState(""),
    [replaceGroup, setReplaceGroup] = useState(false),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const writeKeys = useRef(new Map<string, string>());
  const group = groups?.find((item) => item.id === groupId);
  const validId = /^[A-Za-z0-9_-]{1,96}$/;
  const parse = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    setJob(null);
    setCandidates([]);
    setSkipped([]);
    setConfirmed({});
    setApplied(new Map());
    setReplaceGroup(false);
    writeKeys.current.clear();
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
          ...(!platform && credential ? { credential_ref: credential } : {}),
        };
      setJob(
        await api.request<ManagementJob>(`${root}/skill-imports`, {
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
    setSkipped((value.result?.skipped || []) as ImportIssue[]);
    setSelected(Object.fromEntries(items.map((c) => [c.path, true])));
    setIds(
      Object.fromEntries(
        items.map((c, i) => [c.path, target && i === 0 ? target.id : c.name]),
      ),
    );
    const sourceRepository =
      (value.result?.source as { repository?: string } | undefined)
        ?.repository || repository;
    const suggested =
      mode === "github"
        ? sourceRepository
            .replace(/^https:\/\/github\.com\//i, "")
            .replace(/\.git\/?$/, "")
        : `${items[0]?.name || "skills"}-group`;
    const suggestedId = suggested
      .trim()
      .replace(/[^A-Za-z0-9_-]+/g, "-")
      .replace(/^-|-$/g, "")
      .slice(0, 96);
    setGroupId(suggestedId);
    setGroupName(suggestedId);
  };
  const useGroup = platform && saveGroup;
  const chosen = candidates.filter((c) => selected[c.path]);
  const pending = chosen.filter((c) => !applied.has(c.path));
  const duplicateIds =
    new Set(chosen.map((c) => ids[c.path])).size !== chosen.length;
  const existingFor = (c: Candidate) =>
    existing.find((r) => r.id === ids[c.path]);
  const reusable = (c: Candidate, old: Resource | undefined) =>
    useGroup &&
    old &&
    typeof old.revision_id === "string" &&
    (old.content_version === c.content_version ||
      (old.provenance as { content_version?: string } | undefined)
        ?.content_version === c.content_version);
  const apply = async () => {
    setBusy(true);
    setError("");
    try {
      const completed = new Map(applied);
      for (const c of pending) {
        const old = existingFor(c);
        const path = `${root}/skill-imports/${job!.id}/skills`;
        const body = {
          path: c.path,
          id: ids[c.path],
          ...(old ? { expected_version: old.version } : {}),
        };
        const saved =
          old && reusable(c, old)
            ? old
            : await api.request<Resource>(path, {
                method: "POST",
                body,
                idempotencyKey: skillWriteKey(writeKeys.current, [path, body]),
              });
        completed.set(c.path, saved);
        setApplied(new Map(completed));
      }
      if (useGroup) {
        const skills = chosen.map((candidate) => {
          const saved = completed.get(candidate.path);
          if (!saved?.id || typeof saved.revision_id !== "string")
            throw new Error("发布结果缺少 Skill 修订号，请检查公共库后重试。");
          return { id: saved.id, revision_id: saved.revision_id };
        });
        const path = group
          ? `/admin/v1/skill-groups/${encodeURIComponent(groupId)}`
          : "/admin/v1/skill-groups";
        const body = { id: groupId, name: groupName.trim(), skills };
        await api.request(path, {
          method: group ? "PATCH" : "POST",
          body,
          version: group?.version,
          idempotencyKey: skillWriteKey(writeKeys.current, [
            path,
            group?.version,
            body,
          ]),
        });
      }
      onSaved(useGroup ? groupName.trim() : undefined);
    } catch (e) {
      setError(errorText(e));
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
            ? platform
              ? "上传公共 Skill"
              : "上传 Skill"
            : "从 GitHub 导入"
      }
      subtitle={
        platform
          ? "预览后选择发布到公共库的 Skill。项目可按需选用发布的版本。"
          : "先解析和预览，再选择要导入的 Skill。导入不会执行其中的脚本。"
      }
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
              <Field
                label={platform ? "公开 GitHub 仓库地址" : "GitHub 仓库地址"}
                wide
              >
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
                  placeholder="例如 skills/lark-doc，留空递归扫描整个仓库"
                  value={path}
                  onChange={(e) => setPath(e.target.value)}
                />
              </Field>
              {!platform && (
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
              )}
            </>
          )}
          <div className="wide button-row">
            <button className="button primary" disabled={busy}>
              {busy ? "正在提交…" : mode === "upload" ? "解析文件" : "解析仓库"}
            </button>
          </div>
        </form>
        {job && (
          <JobPanel
            api={api}
            collectionPath={`${root}/management-jobs`}
            initial={job}
            onComplete={completed}
          />
        )}
        {skipped.length > 0 && (
          <details className="panel capability-job">
            <summary>未通过校验的 SKILL.md（{skipped.length}）</summary>
            <ul>
              {skipped.map((issue) => (
                <li key={issue.path}>
                  <code>{issue.path}</code>
                  <p className="capability-help">{issue.message}</p>
                </li>
              ))}
            </ul>
          </details>
        )}
        {!!candidates.length && (
          <>
            <div>
              <h3>{platform ? "选择要发布的 Skill" : "选择要导入的 Skill"}</h3>
              <p className="capability-help">
                {platform
                  ? "项目会继续使用已选修订。更新同 ID 的 Skill 需要确认。"
                  : "新版本只影响后续任务；同名配置需要明确确认替换。"}
              </p>
            </div>
            {groups && (
              <section className="panel capability-job">
                <label className="check-row">
                  <input
                    type="checkbox"
                    checked={saveGroup}
                    disabled={busy}
                    onChange={(event) => setSaveGroup(event.target.checked)}
                  />
                  保存为 Skill 组
                </label>
                {saveGroup && (
                  <div className="form-grid">
                    <Field label="Skill 组名称">
                      <input
                        value={groupName}
                        maxLength={128}
                        disabled={busy}
                        onChange={(event) => setGroupName(event.target.value)}
                      />
                    </Field>
                    <Field label="Skill 组 ID">
                      <input
                        value={groupId}
                        maxLength={96}
                        disabled={busy}
                        onChange={(event) => {
                          setGroupId(event.target.value);
                          setReplaceGroup(false);
                        }}
                      />
                    </Field>
                    {group && (
                      <label className="check-row wide">
                        <input
                          type="checkbox"
                          checked={replaceGroup}
                          disabled={busy}
                          onChange={(event) =>
                            setReplaceGroup(event.target.checked)
                          }
                        />
                        更新现有 Skill 组（版本 v{group.version}）
                      </label>
                    )}
                  </div>
                )}
              </section>
            )}
            {duplicateIds && (
              <Notice>所选 Skill 有重复 ID，请调整 ID 或选择范围。</Notice>
            )}
            <div className="capability-candidates">
              {candidates.map((c) => {
                const old = existingFor(c);
                const saved = applied.has(c.path);
                return (
                  <div className="capability-candidate" key={c.path}>
                    <label className="capability-candidate-head">
                      <input
                        type="checkbox"
                        checked={!!selected[c.path]}
                        disabled={busy || saved}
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
                      aria-label={`${c.name} 的${platform ? "公共 Skill ID" : "项目名称"}`}
                      required
                      pattern="[A-Za-z0-9_\-]{1,96}"
                      value={ids[c.path] || ""}
                      disabled={busy || saved}
                      onChange={(e) => {
                        setIds((v) => ({ ...v, [c.path]: e.target.value }));
                        setConfirmed((v) => ({ ...v, [c.path]: false }));
                      }}
                    />
                    {saved ? (
                      <small>{platform ? "已发布" : "已导入"}</small>
                    ) : reusable(c, old) ? (
                      <small>复用已发布版本</small>
                    ) : (
                      old && (
                        <label className="capability-candidate-head">
                          <input
                            type="checkbox"
                            checked={!!confirmed[c.path]}
                            disabled={busy}
                            onChange={(e) =>
                              setConfirmed((v) => ({
                                ...v,
                                [c.path]: e.target.checked,
                              }))
                            }
                          />
                          替换现有配置（版本 v{old.version}）
                        </label>
                      )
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
                  duplicateIds ||
                  (!pending.length && (!useGroup || !chosen.length)) ||
                  (useGroup &&
                    (!validId.test(groupId) ||
                      !groupName.trim() ||
                      (group && !replaceGroup))) ||
                  pending.some((c) => {
                    const old = existingFor(c);
                    return (
                      !validId.test(ids[c.path] || "") ||
                      (old && !reusable(c, old) && !confirmed[c.path])
                    );
                  })
                }
              >
                <Plus size={15} />
                {platform
                  ? busy
                    ? "正在发布…"
                    : useGroup
                      ? "发布 Skill 组"
                      : "发布所选 Skill"
                  : busy
                    ? "正在导入…"
                    : "导入所选 Skill"}
              </button>
            </div>
          </>
        )}
      </div>
    </Modal>
  );
}
