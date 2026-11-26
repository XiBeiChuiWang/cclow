import { useEffect, useRef, useState } from "react";
import {
  Check,
  Copy,
  KeyRound,
  Layers3,
  Plus,
  RefreshCw,
  RotateCw,
  Trash2,
} from "lucide-react";
import { Api, errorText } from "./api";
import {
  Field,
  Modal,
  Notice,
  PageHeading,
  Empty,
  Loading,
} from "./components";
import { useConnections, blankConnection } from "./connection";
import { ResourceForm } from "./ResourceForm";
import { useList } from "./useLoad";
import type { Resource } from "./types";

export function Platform({ api }: { api: Api }) {
  const data = useList<Resource>(
    api,
    "/admin/v1/tenants?limit=100",
    "platform",
  );
  const [editor, setEditor] = useState<Resource | "new" | null>(null),
    [keys, setKeys] = useState<Resource | null>(null);
  return (
    <div className="settings-page">
      <PageHeading
        eyebrow="平台管理"
        title="租户管理"
        description="每个租户对应一个独立的 AI 应用，资源和上下文相互隔离。"
        action={
          <>
            <button className="button" onClick={data.refresh}>
              <RefreshCw size={15} />
              刷新
            </button>
            <button className="button primary" onClick={() => setEditor("new")}>
              <Plus size={16} />
              添加租户
            </button>
          </>
        }
      />
      {data.error && <Notice>{data.error}</Notice>}
      <section className="panel">
        {data.loading ? (
          <Loading />
        ) : !data.items.length ? (
          <Empty icon={<Layers3 size={26} />} title="添加你的第一个应用租户" />
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>应用</th>
                  <th>说明</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((tenant) => (
                  <tr key={tenant.id}>
                    <td>
                      <div className="resource-name">
                        <span className="resource-icon">
                          <Layers3 size={18} />
                        </span>
                        <div>
                          <strong>{String(tenant.name || tenant.id)}</strong>
                          <small>{tenant.id}</small>
                        </div>
                      </div>
                    </td>
                    <td>
                      <span className="cell-description">
                        {String(tenant.description || "—")}
                      </span>
                    </td>
                    <td>
                      <span className="badge">
                        {tenant.enabled === false ? "已停用" : "已启用"}
                      </span>
                    </td>
                    <td>
                      <div className="table-actions">
                        <button
                          className="text-button"
                          onClick={() => setKeys(tenant)}
                        >
                          <KeyRound size={14} />
                          访问 Key
                        </button>
                        <button
                          className="text-button"
                          onClick={() => setEditor(tenant)}
                        >
                          编辑
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      {editor && (
        <ResourceForm
          api={api}
          kind="tenant"
          title="租户"
          resource={editor === "new" ? undefined : editor}
          basePath="/admin/v1/tenants"
          purpose="platform"
          onClose={() => setEditor(null)}
          onSaved={() => {
            setEditor(null);
            data.refresh();
          }}
        />
      )}{" "}
      {keys && (
        <AccessKeys api={api} tenant={keys} onClose={() => setKeys(null)} />
      )}
    </div>
  );
}
interface Credential extends Resource {
  subject_id: string;
  purpose: string;
  revoked_at?: string;
  expires_at?: string;
}
function AccessKeys({
  api,
  tenant,
  onClose,
}: {
  api: Api;
  tenant: Resource;
  onClose: () => void;
}) {
  const base = `/admin/v1/tenants/${encodeURIComponent(tenant.id)}/access-keys`;
  const data = useList<Credential>(api, base + "?limit=100", "platform");
  const { current, connections, save, remember } = useConnections();
  const [subject, setSubject] = useState("web-console"),
    [purpose, setPurpose] = useState("tenant_config"),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [issued, setIssued] = useState<{
      credential: Credential;
      key: string;
    } | null>(null),
    [copied, setCopied] = useState(false);
  const controller = useRef(new AbortController());
  useEffect(() => {
    const next = new AbortController();
    controller.current = next;
    return () => next.abort();
  }, []);
  const mutate = async (
    action: "issue" | "rotate" | "revoke",
    item?: Credential,
  ) => {
    if (
      action !== "issue" &&
      !window.confirm(
        action === "revoke"
          ? `撤销 ${item!.subject_id} 的 Key？`
          : `轮换 ${item!.subject_id} 的 Key？旧 Key 将保留 5 分钟过渡期。`,
      )
    )
      return;
    setError("");
    setBusy(true);
    setIssued(null);
    const signal = controller.current.signal;
    try {
      const result = await api.request<{ credential: Credential; key: string }>(
        base +
          (item
            ? `/${encodeURIComponent(item.id)}/${action === "rotate" ? "rotations" : "revocations"}`
            : ""),
        {
          purpose: "platform",
          method: "POST",
          signal,
          body:
            action === "issue"
              ? { subject_id: subject, purpose }
              : action === "rotate"
                ? { grace_seconds: 300 }
                : {},
        },
      );
      if (signal.aborted) return;
      if (action !== "revoke") setIssued(result);
      data.refresh();
    } catch (e) {
      if (!signal.aborted) setError(errorText(e));
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  };
  const useKey = () => {
    if (!issued) return;
    const existing = connections.find(
      (v) => v.tenantId === tenant.id && v.baseUrl === current.baseUrl,
    );
    const connection = {
      ...(existing || blankConnection()),
      tenantId: tenant.id,
      name: String(tenant.name || tenant.id),
      baseUrl: current.baseUrl || "",
      platformKey: current.platformKey,
    };
    if (issued.credential.purpose === "tenant_config")
      connection.configKey = issued.key;
    else connection.appKey = issued.key;
    save(connection, remember);
    onClose();
  };
  return (
    <Modal
      title="访问 Key"
      subtitle={`应用 ${tenant.id} · 平台 Key 用于签发，租户 Key 用于实际访问。`}
      onClose={() => {
        if (!busy) onClose();
      }}
      wide
    >
      <div className="modal-body">
        {(error || data.error) && <Notice>{error || data.error}</Notice>}
        {issued ? (
          <>
            <Notice success>新 Key 仅在此次签发结果中展示，请妥善保存。</Notice>
            <div className="secret-value">{issued.key}</div>
            <div className="button-row" style={{ marginTop: 16 }}>
              <button
                className="button"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(issued.key);
                    setCopied(true);
                  } catch {
                    setError("复制失败，请手动保存 Key。");
                  }
                }}
              >
                {copied ? <Check size={15} /> : <Copy size={15} />}复制 Key
              </button>
              <button className="button primary" onClick={useKey}>
                用于当前浏览器
              </button>
              <button className="text-button" onClick={() => setIssued(null)}>
                继续管理
              </button>
            </div>
          </>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void mutate("issue");
            }}
          >
            <div className="form-grid">
              <Field label="服务身份 ID">
                <input
                  required
                  value={subject}
                  onChange={(e) => setSubject(e.target.value)}
                  placeholder="docs-web"
                />
              </Field>
              <Field label="Key 用途">
                <select
                  value={purpose}
                  onChange={(e) => setPurpose(e.target.value)}
                >
                  <option value="tenant_config">租户配置 · 管理本应用</option>
                  <option value="app_runtime">应用运行 · 提交与查看任务</option>
                </select>
              </Field>
            </div>
            <div className="button-row" style={{ marginTop: 18 }}>
              <button type="submit" className="button primary" disabled={busy}>
                <Plus size={15} />
                签发 Key
              </button>
            </div>
          </form>
        )}
        {data.loading ? (
          <Loading />
        ) : (
          <div className="table-wrap" style={{ marginTop: 24 }}>
            <table className="data-table">
              <thead>
                <tr>
                  <th>身份</th>
                  <th>用途</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((item) => (
                  <tr key={item.id}>
                    <td>
                      <strong>{item.subject_id}</strong>
                      <small className="cell-description">
                        {item.revoked_at
                          ? "已撤销"
                          : item.expires_at &&
                              new Date(item.expires_at) <= new Date()
                            ? "已过期"
                            : "有效"}
                      </small>
                    </td>
                    <td>
                      <span className="badge">
                        {item.purpose === "tenant_config"
                          ? "租户配置"
                          : "应用运行"}
                      </span>
                    </td>
                    <td>
                      <div className="table-actions">
                        <button
                          className="icon-button"
                          aria-label={`轮换 ${item.subject_id}`}
                          disabled={busy || !!item.revoked_at}
                          onClick={() => mutate("rotate", item)}
                        >
                          <RotateCw size={15} />
                        </button>
                        <button
                          className="icon-button"
                          aria-label={`撤销 ${item.subject_id}`}
                          disabled={busy || !!item.revoked_at}
                          onClick={() => mutate("revoke", item)}
                        >
                          <Trash2 size={15} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  );
}
