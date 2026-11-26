import { useState } from "react";
import { Cable, Loader2 } from "lucide-react";
import { Api, errorText } from "./api";
import { blankConnection, useConnections } from "./connection";
import { Field, Modal, Notice } from "./components";
import type { Connection } from "./types";

export function ConnectionDialog({
  onClose,
  create = false,
}: {
  onClose: () => void;
  create?: boolean;
}) {
  const { current, save, remove, remember } = useConnections();
  const [draft, setDraft] = useState<Connection>(() =>
    create ? { ...blankConnection(), name: "新应用" } : { ...current },
  );
  const [keep, setKeep] = useState(remember);
  const [error, setError] = useState(""),
    [success, setSuccess] = useState(""),
    [checking, setChecking] = useState(false);
  const field = (
    name: keyof Connection,
    label: string,
    placeholder = "",
    type = "text",
    hint?: string,
  ) => (
    <Field label={label} hint={hint}>
      <input
        type={type}
        value={draft[name]}
        onChange={(e) => setDraft({ ...draft, [name]: e.target.value })}
        placeholder={placeholder}
        autoComplete="off"
        spellCheck={false}
      />
    </Field>
  );
  const check = async () => {
    setChecking(true);
    setError("");
    setSuccess("");
    try {
      const api = new Api(draft);
      const ready = await fetch(api.url("/readyz"), {
        cache: "no-store",
        credentials: "omit",
      });
      if (!ready.ok) throw new Error("服务尚未就绪");
      if (draft.configKey) {
        const tenant = await api.request<{ id: string }>("/v1/config/tenant", {
          purpose: "config",
        });
        if (tenant.id !== draft.tenantId)
          throw new Error(
            `配置 Key 属于应用 ${tenant.id}，与填写的应用 ID 不一致`,
          );
      }
      if (draft.appKey) await api.request("/v1/info");
      if (draft.platformKey)
        await api.request("/admin/v1/tenants?limit=1", { purpose: "platform" });
      setSuccess("服务连接正常，已填写的 Key 验证通过。");
    } catch (e) {
      setError(errorText(e));
    } finally {
      setChecking(false);
    }
  };
  return (
    <Modal
      title={create ? "添加应用连接" : "连接设置"}
      subtitle="连接你的 Agent 服务，进入工作空间。"
      onClose={onClose}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          try {
            new Api(draft).url("/healthz");
            save(
              {
                ...draft,
                name: draft.name.trim() || draft.tenantId,
                baseUrl: draft.baseUrl.trim().replace(/\/+$/, ""),
              },
              keep,
            );
            onClose();
          } catch (e) {
            setError(errorText(e));
          }
        }}
      >
        <div className="modal-body">
          <div className="form-grid">
            {field("name", "显示名称", "例如：文档助手")}
            {field("tenantId", "应用 ID", "docs")}
            <div className="wide">
              {field(
                "baseUrl",
                "服务地址",
                "留空，使用当前站点",
                "url",
                "本地开发默认通过同源代理连接 127.0.0.1:8080。",
              )}
            </div>
            <div className="wide">
              {field(
                "configKey",
                "租户配置 Key",
                "用于管理本应用，也可用于聊天",
                "password",
              )}
            </div>
            <div className="wide">
              {field(
                "appKey",
                "应用 Key（可选）",
                "专门用于聊天；留空时使用配置 Key",
                "password",
              )}
            </div>
            <details className="wide">
              <summary>平台管理</summary>
              {field(
                "platformKey",
                "平台 Key（可选）",
                "用于添加租户和签发 Key",
                "password",
              )}
            </details>
          </div>
          <label className="checkbox">
            <input
              type="checkbox"
              checked={keep}
              onChange={(e) => setKeep(e.target.checked)}
            />
            在当前标签页记住连接和 Key
          </label>
          <p className="field-hint">
            默认仅在内存中使用 Key。记住后存入
            sessionStorage，关闭标签页后清除。
          </p>
          {error && <Notice>{error}</Notice>}
          {success && <Notice success>{success}</Notice>}
        </div>
        <footer className="modal-footer">
          <div>
            {!create && (
              <button
                type="button"
                className="text-button danger"
                onClick={() => {
                  if (
                    window.confirm("移除此浏览器连接？服务端数据不会改变。")
                  ) {
                    remove(current.id);
                    onClose();
                  }
                }}
              >
                移除连接
              </button>
            )}
          </div>
          <div className="button-row">
            <button
              type="button"
              className="button"
              disabled={checking}
              onClick={check}
            >
              {checking ? (
                <Loader2 size={16} className="spin" />
              ) : (
                <Cable size={16} />
              )}
              测试连接
            </button>
            <button type="submit" className="button primary">
              保存连接
            </button>
          </div>
        </footer>
      </form>
    </Modal>
  );
}
