import { useEffect, useRef, useState, type FormEvent } from "react";
import { Download, Github, Upload } from "lucide-react";
import { Api, errorText } from "./api";
import { cliStatusLabel, type Inventory, type Tool } from "./CLIInventory";
import { Empty, Field, Loading, Modal, Notice, PageHeading } from "./components";
import { JobPanel, ManagementHistory, type ManagementJob } from "./ManagementJob";
import { SkillImport } from "./SkillImport";
import {
  skillWriteKey,
  type PublicSkillGroup,
  type PublicSkillRef,
} from "./skillGroups";
import type { Resource } from "./types";
import { useList } from "./useLoad";

export type { PublicSkillRef } from "./skillGroups";
const platformJobs = "/admin/v1/management-jobs";

export function PublicSkillPicker({
  api,
  existing,
  onClose,
  onSaved,
}: {
  api: Api;
  existing: Resource[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const list = useList<Resource>(api, "/admin/v1/skills?limit=100");
  const groups = useList<PublicSkillGroup>(
    api,
    "/admin/v1/skill-groups?limit=100",
  );
  const [selected, setSelected] = useState<PublicSkillRef[]>([]);
  const [selectedGroup, setSelectedGroup] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [attached, setAttached] = useState<string[]>([]);
  const writeKeys = useRef(new Map<string, string>());
  const unavailable = (id: string) =>
    attached.includes(id) || existing.some((skill) => skill.id === id);
  const selectGroup = (group: PublicSkillGroup) => {
    setError("");
    const missing = group.skills.filter(
      (ref) =>
        !unavailable(ref.id) && !list.items.some((item) => item.id === ref.id),
    );
    if (missing.length) {
      setSelected([]);
      setSelectedGroup("");
      setError(
        `组内 Skill 不可用，请先更新组成员（${missing.map((ref) => ref.id).join("、")}）。`,
      );
      return;
    }
    const available = group.skills.filter((ref) => !unavailable(ref.id));
    setSelected(available);
    setSelectedGroup(group.id);
    if (!available.length) setError("项目已包含这组 Skills。");
  };
  const pending = selected.filter((ref) => !unavailable(ref.id));
  const save = async () => {
    setBusy(true);
    setError("");
    try {
      for (const ref of pending) {
        const path = api.projectPath("/skills");
        const body = { id: ref.id, platform_ref: ref };
        await api.request(path, {
          method: "POST",
          body,
          idempotencyKey: skillWriteKey(writeKeys.current, [path, body]),
        });
        setAttached((done) => [...done, ref.id]);
      }
      onSaved();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="从公共库选择 Skills"
      subtitle="项目使用所选版本。公共库更新后可按需升级。"
      onClose={onClose}
    >
      <div className="capability-form">
        {(list.error || error) && <Notice>{list.error || error}</Notice>}
        {groups.items.length > 0 && (
          <div>
            <h3>按 Skill 组选用</h3>
            <div className="capability-candidates">
              {groups.items.map((group) => (
                <button
                  className="button"
                  key={group.id}
                  aria-label={`选择组 ${group.name}`}
                  aria-pressed={selectedGroup === group.id}
                  disabled={busy || list.loading}
                  onClick={() => selectGroup(group)}
                >
                  {group.name} · {group.skills.length} 个 Skills
                </button>
              ))}
            </div>
          </div>
        )}
        {list.loading ? (
          <Loading />
        ) : list.items.length === 0 ? (
          <Empty title="公共库还没有 Skill">
            可在公共能力页上传 Skill 或从公开 GitHub 仓库导入。
          </Empty>
        ) : (
          <div className="capability-candidates">
            {list.items.map((item) => {
              const blocked = unavailable(item.id);
              const picked = selected.find((ref) => ref.id === item.id);
              return (
                <label className="capability-candidate check-row" key={item.id}>
                  <input
                    type="checkbox"
                    checked={!!picked || attached.includes(item.id)}
                    disabled={
                      busy || blocked || typeof item.revision_id !== "string"
                    }
                    onChange={(event) => {
                      const ref = {
                        id: item.id,
                        revision_id: String(item.revision_id),
                      };
                      setSelectedGroup("");
                      setSelected((old) =>
                        event.target.checked
                          ? [...old, ref]
                          : old.filter((selected) => selected.id !== item.id),
                      );
                    }}
                  />
                  <span>
                    <strong>
                      {String(item.name || item.id)} ·{" "}
                      {picked && picked.revision_id !== item.revision_id
                        ? "组内修订"
                        : `v${item.version}`}
                    </strong>
                    <br />
                    {blocked
                      ? "项目中已有同名 Skill"
                      : String(item.description || "")}
                  </span>
                </label>
              );
            })}
          </div>
        )}
        <div className="capability-actions">
          <button className="button" onClick={onClose} disabled={busy}>
            关闭
          </button>
          <button
            className="button primary"
            onClick={save}
            disabled={busy || !pending.length}
          >
            {busy ? "添加中…" : "添加到项目"}
          </button>
        </div>
      </div>
    </Modal>
  );
}

export function PublishSkill({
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
  const catalog = useList<Resource>(api, "/admin/v1/skills?limit=100");
  const [id, setId] = useState(resource.id);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const existing = catalog.items.find((item) => item.id === id);
  return (
    <Modal
      title="发布到公共库"
      subtitle="其他项目的管理员可以选择此 Skill。项目中的现有引用保留所选版本。"
      onClose={onClose}
    >
      <form
        className="capability-form"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          setError("");
          try {
            const publication = {
              source_project: api.tenantId,
              source_skill: resource.id,
              source_revision_id: resource.revision_id,
            };
            await api.request(
              existing
                ? `/admin/v1/skills/${encodeURIComponent(existing.id)}`
                : "/admin/v1/skills",
              {
                method: existing ? "PATCH" : "POST",
                version: existing?.version,
                body: existing ? publication : { id, ...publication },
              },
            );
            onSaved();
          } catch (e) {
            setError(errorText(e));
          } finally {
            setBusy(false);
          }
        }}
      >
        {(catalog.error || error) && <Notice>{catalog.error || error}</Notice>}
        <label>
          公共 Skill ID
          <input
            value={id}
            onChange={(e) => setId(e.target.value)}
            required
            pattern="[A-Za-z0-9_\-]{1,96}"
          />
        </label>
        {existing && (
          <p>将从当前项目 Skill 发布公共版本 v{existing.version + 1}。</p>
        )}
        <div className="capability-actions">
          <button
            className="button"
            type="button"
            disabled={busy}
            onClick={onClose}
          >
            取消
          </button>
          <button
            className="button primary"
            disabled={busy || catalog.loading || !!catalog.error}
          >
            {existing ? "发布新版本" : "发布"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function SharedSoftware({
  api,
  name,
  onSelect,
  allowInstallation = false,
}: {
  api: Api;
  name?: string;
  onSelect?: (tool: Tool) => void;
  allowInstallation?: boolean;
}) {
  const [inventory, setInventory] = useState<Inventory | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [installing, setInstalling] = useState(false);
  const [installVersion, setInstallVersion] = useState<string | null>(null);
  const [installError, setInstallError] = useState("");
  const [job, setJob] = useState<ManagementJob | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    void api
      .request<Inventory>("/admin/v1/cli-tools", { signal: controller.signal })
      .then((value) => {
        if (!controller.signal.aborted) setInventory(value);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(errorText(e));
      });
    return () => controller.abort();
  }, [api]);
  const refresh = async () => {
    setBusy(true);
    setError("");
    try {
      setInventory(
        await api.request<Inventory>("/admin/v1/cli-tools/checks", {
          method: "POST",
          body: {},
        }),
      );
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const closeInstall = () => {
    if (!installing) setInstallVersion(null);
  };
  const install = async (event: FormEvent) => {
    event.preventDefault();
    if (installVersion === null || installing) return;
    const version = installVersion.trim();
    setInstalling(true);
    setInstallError("");
    try {
      setJob(
        await api.request<ManagementJob>("/admin/v1/cli-installations", {
          method: "POST",
          body: { id: "lark-cli", ...(version ? { version } : {}) },
        }),
      );
      setInstallVersion(null);
    } catch (e) {
      setInstallError(errorText(e));
      setInstalling(false);
    }
  };
  const items =
    inventory?.items.filter((tool) => !name || tool.name === name) || [];
  return (
    <section className="panel cli-inventory">
      <div className="section-title">
        <h3>公共 CLI 软件</h3>
        <div className="button-row">
          <button
            className="button"
            onClick={refresh}
            disabled={busy || installing || inventory?.status === "disabled"}
          >
            {busy ? "检查中…" : "检查软件"}
          </button>
          {allowInstallation && (
            <button
              className="button primary"
              onClick={() => {
                setInstallError("");
                setInstallVersion("");
              }}
              disabled={
                busy ||
                installing ||
                !inventory ||
                inventory.status === "disabled"
              }
            >
              <Download size={16} />{" "}
              {installing ? "正在安装…" : "安装 lark-cli"}
            </button>
          )}
        </div>
      </div>
      {error && <Notice>{error}</Notice>}
      {inventory?.status === "disabled" && <p>本部署未启用本地执行。</p>}
      {inventory?.cli_root && (
        <p className="capability-help">
          在服务端安装 CLI，将入口放到 <code>{inventory.cli_root}/bin</code>
          。入口可指向软件根目录内的版本目录。
        </p>
      )}
      {inventory?.error_code && <Notice>{inventory.error_code}</Notice>}
      {inventory && inventory.status !== "disabled" && !items.length && (
        <p>
          {inventory.status === "unchecked"
            ? "等待软件检查。"
            : "未检测到匹配的软件。"}
        </p>
      )}
      {items.map((tool) => (
        <article className="cli-inventory-row" key={tool.id}>
          <div>
            <strong>{tool.name}</strong>
            <br />
            <code>{tool.resolved_path || tool.command[0]}</code>
          </div>
          <span>{tool.software_version || "版本未知"}</span>
          <span>{cliStatusLabel[tool.status] || tool.status}</span>
          {onSelect && (
            <button
              className="button"
              disabled={
                tool.status !== "available" ||
                !tool.resolved_path ||
                !tool.software_version
              }
              onClick={() => onSelect(tool)}
            >
              使用此版本
            </button>
          )}
        </article>
      ))}
      {job && (
        <JobPanel
          key={job.id}
          api={api}
          initial={job}
          collectionPath={platformJobs}
          onComplete={(completed) => {
            setInstalling(false);
            if (completed.status === "succeeded") void refresh();
          }}
        />
      )}
      {installVersion !== null && (
        <Modal title="安装 lark-cli" onClose={closeInstall}>
          <form className="capability-form" onSubmit={install}>
            {installError && <Notice>{installError}</Notice>}
            <Field
              label="指定版本（可选）"
              hint="留空时复用现有默认版本，如未安装则安装默认版本。"
            >
              <input
                placeholder="例如 1.2.3"
                value={installVersion}
                maxLength={128}
                disabled={installing}
                onChange={(event) => setInstallVersion(event.target.value)}
              />
            </Field>
            <div className="capability-actions">
              <button
                className="button"
                type="button"
                disabled={installing}
                onClick={closeInstall}
              >
                取消
              </button>
              <button className="button primary" disabled={installing}>
                {installing ? "正在提交…" : "开始安装"}
              </button>
            </div>
          </form>
        </Modal>
      )}
    </section>
  );
}

export function PublicResources({ api }: { api: Api }) {
  const list = useList<Resource>(api, "/admin/v1/skills?limit=100");
  const groups = useList<PublicSkillGroup>(
    api,
    "/admin/v1/skill-groups?limit=100",
  );
  const [importMode, setImportMode] = useState<"upload" | "github" | null>(
    null,
  );
  const [notice, setNotice] = useState("");
  const [groupError, setGroupError] = useState("");
  const openImport = (mode: "upload" | "github") => {
    setNotice("");
    setImportMode(mode);
  };
  const closeImport = () => {
    setImportMode(null);
    list.refresh();
    groups.refresh();
  };
  const retireGroup = async (group: PublicSkillGroup) => {
    if (!window.confirm(`退役 Skill 组「${group.name}」？`)) return;
    setGroupError("");
    try {
      await api.request(
        `/admin/v1/skill-groups/${encodeURIComponent(group.id)}`,
        {
          method: "DELETE",
          version: group.version,
        },
      );
      groups.refresh();
    } catch (e) {
      setGroupError(errorText(e));
    }
  };
  return (
    <>
      <PageHeading
        eyebrow="工作空间"
        title="公共能力"
        description="各项目可选用公共 Skills 和服务器上安装的 CLI 软件。"
      />
      {notice && <Notice success>{notice}</Notice>}
      {list.error && <Notice>{list.error}</Notice>}
      <section className="panel cli-inventory">
        <h3>公共 Skill 组</h3>
        {(groups.error || groupError) && (
          <Notice>{groups.error || groupError}</Notice>
        )}
        {groups.loading ? (
          <Loading />
        ) : groups.items.length ? (
          groups.items.map((group) => (
            <article className="cli-inventory-row" key={group.id}>
              <details>
                <summary>
                  <strong>{group.name}</strong> · {group.skills.length} 个
                  Skills · v{group.version}
                </summary>
                <ul>
                  {group.skills.map((skill) => (
                    <li key={skill.id}>{skill.id}</li>
                  ))}
                </ul>
              </details>
              <button
                className="text-button danger"
                onClick={() => retireGroup(group)}
              >
                退役组
              </button>
            </article>
          ))
        ) : (
          <Empty title="还没有 Skill 组">
            导入一批公共 Skills 时可将所选内容保存为组。
          </Empty>
        )}
      </section>
      <section className="panel cli-inventory">
        <div className="section-title">
          <h3>公共 Skills</h3>
          <div className="button-row">
            <button className="button" onClick={() => openImport("github")}>
              <Github size={16} />从 GitHub 导入
            </button>
            <button
              className="button primary"
              onClick={() => openImport("upload")}
            >
              <Upload size={16} />
              上传 Skill
            </button>
          </div>
        </div>
        {list.loading ? (
          <Loading />
        ) : !list.items.length ? (
          <Empty title="还没有公共 Skill">
            支持上传 ZIP、SKILL.md 或从公开 GitHub 仓库选择 Skill。
          </Empty>
        ) : (
          list.items.map((item) => (
            <article className="cli-inventory-row" key={item.id}>
              <div>
                <strong>{String(item.name || item.id)}</strong>
                <p>{String(item.description || "")}</p>
              </div>
              <span>v{item.version}</span>
            </article>
          ))
        )}
      </section>
      <SharedSoftware api={api} allowInstallation />
      <ManagementHistory api={api} collectionPath={platformJobs} />
      {importMode && (
        <SkillImport
          api={api}
          mode={importMode}
          scope="platform"
          existing={list.items}
          groups={groups.loading || groups.error ? undefined : groups.items}
          onClose={closeImport}
          onSaved={(groupName) => {
            closeImport();
            setNotice(
              groupName
                ? `Skill 组「${groupName}」已发布。`
                : "Skill 已发布到公共库。",
            );
          }}
        />
      )}
    </>
  );
}
