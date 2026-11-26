import { useEffect, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import { Api, errorText, type Purpose } from "./api";
import { Field, Modal, Notice } from "./components";
import {
  defaults,
  makePatch,
  resourceSchemas,
  resourceWrite,
  saveModel,
} from "./resources";
import { SchemaFields } from "./SchemaFields";
import type { Resource } from "./types";

export function ResourceForm({
  api,
  kind,
  title,
  resource,
  onClose,
  onSaved,
  basePath,
  purpose = "config",
}: {
  api: Api;
  kind: string;
  title: string;
  resource?: Resource;
  onClose: () => void;
  onSaved: () => void;
  basePath?: string;
  purpose?: Purpose;
}) {
  const original = resource ? resourceWrite(kind, resource) : undefined;
  const [values, setValues] = useState<Record<string, unknown>>(
    () => original || { ...defaults[kind] },
  );
  const [password, setPassword] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const controller = useRef(new AbortController());
  useEffect(() => {
    const next = new AbortController();
    controller.current = next;
    return () => next.abort();
  }, []);
  const submit = async () => {
    setBusy(true);
    setError("");
    const signal = controller.current.signal;
    try {
      const body = resourceWrite(kind, values);
      if (kind === "model-profiles") {
        if (!password && !body.api_key_env)
          throw new Error("请填写 API Key，或提供有效的密钥引用。");
        await saveModel(api, body, password, {
          version: resource?.version,
          previous: original,
          signal,
          onSecretSaved: (ref) => {
            if (!signal.aborted) {
              setValues((v) => ({ ...v, api_key_env: ref }));
              setPassword("");
            }
          },
        });
      } else {
        const base =
          basePath ||
          (kind === "schedules" ? "/v1/schedules" : `/v1/config/${kind}`);
        const single = kind === "tenant" && !base.startsWith("/admin");
        const endpoint =
          resource && !single
            ? `${base}/${encodeURIComponent(resource.id)}`
            : base;
        const version =
          resource && kind === "schedules"
            ? `"s${resource.version}-g${resource.generation}"`
            : resource?.version;
        await api.request(endpoint, {
          method: resource ? "PATCH" : "POST",
          body: original ? makePatch(original, body) : body,
          purpose,
          version,
          signal,
        });
      }
      if (!signal.aborted) onSaved();
    } catch (e) {
      if (!signal.aborted) setError(errorText(e));
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  };
  return (
    <Modal
      title={`${resource ? "编辑" : "添加"}${title}`}
      subtitle={
        resource
          ? `资源 ${resource.id} · 版本 v${resource.version}`
          : "保存后立即供新任务使用。"
      }
      onClose={() => {
        if (!busy) onClose();
      }}
      wide
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <div className="modal-body">
          {kind === "model-profiles" && (
            <p className="section-note">
              OpenAI 官方 GPT-6.1 Sol：接口协议选 openai_responses，服务端点填
              https://api.openai.com/v1，模型名称填 gpt-6.1-sol。保存后，到
              Agent 配置中将「模型配置 ID」设为此模型的资源 ID。
            </p>
          )}
          <div className="form-grid">
            <SchemaFields
              schema={resourceSchemas[kind]}
              value={values}
              onChange={setValues}
              editing={!!resource}
              hide={
                kind === "model-profiles"
                  ? ["api_key_env"]
                  : kind === "tenant" && purpose !== "platform"
                    ? ["id", "enabled", "limits"]
                    : []
              }
            />
            {kind === "model-profiles" && (
              <>
                <div className="form-section-title">模型凭证</div>
                <Field
                  label={resource ? "新的 API Key（可选）" : "API Key"}
                  hint={
                    resource
                      ? "留空保留现有密钥。填写新值将保存到服务端加密密钥库。"
                      : "密钥会保存到服务端加密密钥库，不写入前端配置。"
                  }
                  wide
                >
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="sk-…"
                  />
                </Field>
                <Field
                  label="密钥引用（可选）"
                  hint="已有托管 Secret 填写 secret:ID；也可沿用启动配置已允许的环境变量。"
                  wide
                >
                  <input
                    value={String(values.api_key_env || "")}
                    onChange={(e) =>
                      setValues((v) => ({ ...v, api_key_env: e.target.value }))
                    }
                    placeholder="secret:my-model-key 或 DEEPSEEK_API_KEY"
                  />
                </Field>
              </>
            )}
          </div>
          {kind === "skills" && resource && (
            <p className="section-note">
              服务端不会回传 Skill
              原目录。修改来源时请重新填写完整目录；留空保留当前快照。
            </p>
          )}
          {error && <Notice>{error}</Notice>}
        </div>
        <footer className="modal-footer">
          <div>
            {resource && (
              <span className="field-hint">使用版本检查保护现有配置</span>
            )}
          </div>
          <div className="button-row">
            <button
              type="button"
              className="button"
              disabled={busy}
              onClick={onClose}
            >
              取消
            </button>
            <button type="submit" className="button primary" disabled={busy}>
              {busy && <Loader2 size={16} className="spin" />}保存配置
            </button>
          </div>
        </footer>
      </form>
    </Modal>
  );
}
