import { useState } from "react";
import { BookOpen, Github, RefreshCw, Upload } from "lucide-react";
import { Api, errorText } from "./api";
import { Empty, Loading, Modal, Notice } from "./components";
import { ManagementHistory } from "./ManagementJob";
import {
  PublicSkillPicker,
  PublishSkill,
  type PublicSkillRef,
} from "./PublicResources";
import { SkillDependencies } from "./SkillDependencies";
import { SkillImport } from "./SkillImport";
import { useList } from "./useLoad";
import type { Resource } from "./types";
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
