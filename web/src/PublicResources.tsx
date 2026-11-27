import { useEffect, useState } from "react";
import { Api, errorText } from "./api";
import { cliStatusLabel, type Inventory, type Tool } from "./CLIInventory";
import { Empty, Loading, Modal, Notice, PageHeading } from "./components";
import type { Resource } from "./types";
import { useList } from "./useLoad";

export type PublicSkillRef = { id: string; revision_id: string };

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
  const [selected, setSelected] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [attached, setAttached] = useState<string[]>([]);
  const save = async () => {
    setBusy(true);
    setError("");
    try {
      for (const item of list.items.filter(
        (skill) => selected.includes(skill.id) && !attached.includes(skill.id),
      )) {
        await api.request(api.projectPath("/skills"), {
          method: "POST",
          body: {
            id: item.id,
            platform_ref: { id: item.id, revision_id: item.revision_id },
          },
        });
        setAttached((done) => [...done, item.id]);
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
        {list.loading ? (
          <Loading />
        ) : list.items.length === 0 ? (
          <Empty title="公共库还没有 Skill">
            可从已有项目的 Skill 发布到公共库。
          </Empty>
        ) : (
          <div className="capability-candidates">
            {list.items.map((item) => {
              const unavailable =
                attached.includes(item.id) ||
                existing.some((skill) => skill.id === item.id);
              return (
                <label className="capability-candidate check-row" key={item.id}>
                  <input
                    type="checkbox"
                    checked={
                      selected.includes(item.id) || attached.includes(item.id)
                    }
                    disabled={busy || unavailable}
                    onChange={(event) =>
                      setSelected((old) =>
                        event.target.checked
                          ? [...old, item.id]
                          : old.filter((id) => id !== item.id),
                      )
                    }
                  />
                  <span>
                    <strong>
                      {String(item.name || item.id)} · v{item.version}
                    </strong>
                    <br />
                    {unavailable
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
            disabled={busy || !selected.length}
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
}: {
  api: Api;
  name?: string;
  onSelect?: (tool: Tool) => void;
}) {
  const [inventory, setInventory] = useState<Inventory | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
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
  const items =
    inventory?.items.filter((tool) => !name || tool.name === name) || [];
  return (
    <section className="panel cli-inventory">
      <div className="section-title">
        <h3>公共 CLI 软件</h3>
        <button
          className="button"
          onClick={refresh}
          disabled={busy || inventory?.status === "disabled"}
        >
          {busy ? "检查中…" : "检查软件"}
        </button>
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
    </section>
  );
}

export function PublicResources({ api }: { api: Api }) {
  const list = useList<Resource>(api, "/admin/v1/skills?limit=100");
  return (
    <>
      <PageHeading
        eyebrow="工作空间"
        title="公共能力"
        description="各项目可选用公共 Skills 和服务器上安装的 CLI 软件。"
      />
      {list.error && <Notice>{list.error}</Notice>}
      <section className="panel cli-inventory">
        <h3>公共 Skills</h3>
        {list.loading ? (
          <Loading />
        ) : !list.items.length ? (
          <Empty title="还没有公共 Skill">
            在项目中导入 Skill 后，选择「发布到公共库」。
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
      <SharedSoftware api={api} />
    </>
  );
}
