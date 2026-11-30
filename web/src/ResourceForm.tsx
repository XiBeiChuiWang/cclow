import { useEffect, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import { Api, errorText } from "./api";
import { Field, Modal, Notice } from "./components";
import {
  defaults,
  makePatch,
  resourceSchemas,
  resourceIdPattern,
  resourceWrite,
  saveModel,
  type ModelReference,
} from "./resources";
import { CLIAuthFields } from "./CLIAccounts";
import type { AuthBinding } from "./CLIAccounts";
import { SchemaFields } from "./SchemaFields";
import type { Resource } from "./types";

const sourceFields = [
  { field: "cli_binding_ids", kind: "cli-bindings", label: "CLI" },
  { field: "skill_names", kind: "skills", label: "Skills" },
  { field: "mcp_server_ids", kind: "mcp-servers", label: "MCP" },
  {
    field: "knowledge_source_ids",
    kind: "knowledge-sources",
    label: "知识检索",
  },
  { field: "process_tool_ids", kind: "process-tools", label: "进程工具" },
];
type Choices = Record<string, Resource[]>;
export function ResourceForm({
  api,
  kind,
  title,
  resource,
  onClose,
  onSaved,
  scope = "project",
  basePath,
  enabledDrivers,
}: {
  api: Api;
  kind: string;
  title: string;
  resource?: Resource;
  onClose: () => void;
  onSaved: () => void;
  scope?: "project" | "platform";
  basePath?: string;
  enabledDrivers?: string[];
}) {
  const original = resource ? resourceWrite(kind, resource) : undefined;
  const [values, setValues] = useState<Record<string, unknown>>(
      () => original || { ...defaults[kind] },
    ),
    [password, setPassword] = useState(""),
    [channelSecrets, setChannelSecrets] = useState<Record<string, string>>({}),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [choices, setChoices] = useState<Choices>({});
  const controller = useRef(new AbortController());
  useEffect(() => {
    const next = new AbortController();
    controller.current = next;
    if (
      kind === "agents" ||
      kind === "channel-bindings" ||
      kind === "schedules" ||
      kind === "cli-bindings"
    ) {
      const kinds =
        kind === "agents"
          ? [
              "available-models",
              "environments",
              ...sourceFields.map((s) => s.kind),
            ]
          : kind === "cli-bindings"
            ? ["environments"]
            : kind === "schedules"
              ? ["agents", "channel-bindings"]
              : ["agents"];
      void Promise.all(
        kinds.map(
          async (k) =>
            [
              k,
              await api.all<Resource>(
                api.projectPath(`/${k}?limit=100`),
                next.signal,
              ),
            ] as const,
        ),
      )
        .then((entries) => {
          if (!next.signal.aborted) setChoices(Object.fromEntries(entries));
        })
        .catch((e) => {
          if (!next.signal.aborted) setError(errorText(e));
        });
    }
    return () => next.abort();
  }, [api, kind]);
  useEffect(() => {
    if (kind === "environments" && !resource && enabledDrivers?.length)
      setValues((v) => {
        if (enabledDrivers.includes(String(v.driver))) return v;
        const next: Record<string, unknown> = {
          ...v,
          driver: enabledDrivers[0],
        };
        if (next.driver === "local")
          for (const key of [
            "image",
            "network",
            "uid",
            "gid",
            "memory_mib",
            "cpu_millis",
            "pids",
            "cli_mounts",
          ])
            delete next[key];
        return next;
      });
  }, [kind, resource, enabledDrivers]);
  const update = (key: string, value: unknown) =>
    setValues((v) => ({ ...v, [key]: value }));
  const reference = values.model_ref as ModelReference | undefined;
  const submit = async () => {
    setBusy(true);
    setError("");
    const signal = controller.current.signal;
    try {
      let body = resourceWrite(kind, values);
      if (kind === "model-profiles") {
        if (!password && !body.credential_ref && !body.api_key_env)
          throw new Error("请填写模型 API Key");
        await saveModel(api, body, password, {
          scope,
          version: resource?.version,
          previous: original,
          signal,
          onSecretSaved: (ref) => {
            setValues((v) => ({
              ...v,
              credential_ref: ref,
              api_key_env: undefined,
            }));
            setPassword("");
          },
        });
      } else {
        if (kind === "agents" && !reference)
          throw new Error("请先选择一个公共或项目模型");
        if (kind === "channel-bindings" && body.kind === "feishu") {
          const feishu = {
            ...((body.feishu as Record<string, unknown>) || {}),
          };
          for (const [field, value] of Object.entries(channelSecrets)) {
            if (!value) continue;
            const id = `channel_${crypto.randomUUID().replaceAll("-", "")}`;
            await api.request(api.projectPath("/secrets"), {
              method: "POST",
              body: { id, purpose: "channel", value },
              signal,
            });
            feishu[field] = `secret:${id}`;
            setChannelSecrets((v) => ({ ...v, [field]: "" }));
            setValues((v) => ({
              ...v,
              feishu: {
                ...((v.feishu as Record<string, unknown>) || {}),
                [field]: `secret:${id}`,
              },
            }));
          }
          body = { ...body, feishu };
        }
        const base =
          basePath ||
          (scope === "platform"
            ? `/admin/v1/${kind}`
            : api.projectPath(`/${kind}`));
        const version =
          kind === "schedules" && resource
            ? `"s${resource.version}-g${resource.generation}"`
            : resource?.version;
        await api.request(
          resource ? `${base}/${encodeURIComponent(resource.id)}` : base,
          {
            method: resource ? "PATCH" : "POST",
            body: original ? makePatch(original, body) : body,
            version,
            signal,
          },
        );
      }
      if (!signal.aborted) onSaved();
    } catch (e) {
      if (!signal.aborted) setError(errorText(e));
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  };
  const parameters = (values.parameters || {}) as Record<string, unknown>;
  const reasoning =
    parameters.reasoning && typeof parameters.reasoning === "object"
      ? (parameters.reasoning as Record<string, unknown>)
      : {};
  const responsesProtocol = values.protocol === "openai_responses";
  const updateReasoning = (field: "effort" | "summary", value: string) => {
    const next = { ...parameters };
    if (!responsesProtocol) {
      if (value) next.reasoning_effort = value;
      else delete next.reasoning_effort;
    } else {
      const options = { ...reasoning };
      if (value) options[field] = value;
      else delete options[field];
      if (Object.keys(options).length) next.reasoning = options;
      else delete next.reasoning;
    }
    update("parameters", next);
  };
  const commonId = (
    <Field
      label="资源 ID *"
      hint={
        kind === "model-profiles"
          ? "配置标识，例如 openai-sol；1–96 个英文字母、数字、连字符或下划线，不支持点号。供应商型号填写在模型名称中。"
          : "1–96 个英文字母、数字、连字符或下划线；创建后保持不变。"
      }
    >
      <input
        required
        disabled={!!resource}
        pattern={resourceIdPattern}
        maxLength={96}
        title="资源 ID 只能包含英文字母、数字、连字符或下划线，不能含点号或空格。"
        value={String(values.id || "")}
        onChange={(e) => update("id", e.target.value)}
        placeholder={
          kind === "agents"
            ? "docs-assistant"
            : kind === "model-profiles"
              ? "openai-sol"
              : "my-resource"
        }
      />
    </Field>
  );
  const agentSelect = (key: string, label: string) => (
    <Field label={label}>
      <select
        required
        value={String(values[key] || "")}
        onChange={(e) => update(key, e.target.value)}
      >
        <option value="">请选择已保存的 Agent</option>
        {choices.agents?.map((a) => (
          <option key={a.id} value={a.id}>
            {a.id}
          </option>
        ))}
      </select>
    </Field>
  );
  return (
    <Modal
      title={`${resource ? "编辑" : "新建"}${title}`}
      subtitle={
        resource
          ? `${resource.id} · v${resource.version}`
          : "使用已保存的配置，新任务会采用最新版本。"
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
          <div className="form-grid">
            {kind === "tenant" ? (
              <>
                {commonId}
                <Field label="项目名称">
                  <input
                    value={String(values.name || "")}
                    onChange={(e) =>
                      update("name", e.target.value || undefined)
                    }
                    placeholder="例如：文档助手"
                  />
                </Field>
                <Field label="项目说明" wide>
                  <textarea
                    rows={3}
                    value={String(values.description || "")}
                    onChange={(e) =>
                      update("description", e.target.value || undefined)
                    }
                    placeholder="这个应用为谁提供什么能力"
                  />
                </Field>
                <label className="check-row wide">
                  <input
                    type="checkbox"
                    checked={values.enabled !== false}
                    onChange={(e) => update("enabled", e.target.checked)}
                  />
                  启用项目
                </label>
                <details className="wide form-subsection">
                  <summary>高级：默认运行限制与容量</summary>
                  <div className="form-grid">
                    <SchemaFields
                      schema={resourceSchemas.tenant}
                      value={values}
                      onChange={setValues}
                      editing={!!resource}
                      hide={[
                        "id",
                        "name",
                        "description",
                        "enabled",
                        "default_model_profile_id",
                      ]}
                    />
                  </div>
                </details>
              </>
            ) : kind === "model-profiles" ? (
              <>
                {commonId}
                <Field label="模型归属">
                  <input
                    disabled
                    value={
                      scope === "platform"
                        ? "平台公共 · 所有项目可选"
                        : "项目自建 · 仅当前项目"
                    }
                  />
                </Field>
                <Field label="接口协议 *">
                  <select
                    value={String(values.protocol || "openai_chat")}
                    onChange={(e) => update("protocol", e.target.value)}
                  >
                    <option value="openai_chat">
                      OpenAI Chat Completions 兼容
                    </option>
                    <option value="openai_responses">OpenAI Responses</option>
                  </select>
                </Field>
                <Field
                  label="模型名称 *"
                  hint="供应商提供的完整型号，例如 gpt-6.1-sol，允许包含点号。"
                >
                  <input
                    required
                    value={String(values.model_id || "")}
                    onChange={(e) => update("model_id", e.target.value)}
                    placeholder="模型供应商提供的完整型号"
                  />
                </Field>
                <Field
                  label="服务端点 *"
                  hint="填写供应商的 API 基础地址，例如 https://api.openai.com/v1"
                  wide
                >
                  <input
                    type="url"
                    required
                    value={String(values.endpoint || "")}
                    onChange={(e) => update("endpoint", e.target.value)}
                  />
                </Field>
                <Field
                  label={resource ? "新的 API Key（留空保留）" : "API Key *"}
                  hint="保存到服务端加密密钥库，浏览器不持久保存。"
                  wide
                >
                  <input
                    type="password"
                    autoComplete="new-password"
                    required={
                      !resource && !values.credential_ref && !values.api_key_env
                    }
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                  />
                </Field>
                <Field label="推理强度" hint="可选档位由模型提供方决定。">
                  <select
                    value={String(
                      (responsesProtocol
                        ? reasoning.effort
                        : parameters.reasoning_effort) || "",
                    )}
                    onChange={(e) => updateReasoning("effort", e.target.value)}
                  >
                    <option value="">模型默认</option>
                    {Array.from(
                      new Set([
                        "none",
                        "minimal",
                        "low",
                        "medium",
                        "high",
                        "xhigh",
                        "max",
                        String(
                          (responsesProtocol
                            ? reasoning.effort
                            : parameters.reasoning_effort) || "",
                        ),
                      ]),
                    )
                      .filter(Boolean)
                      .map((v) => (
                        <option key={v} value={v}>
                          {v}
                        </option>
                      ))}
                  </select>
                </Field>
                {responsesProtocol && (
                  <Field
                    label="调试推理摘要"
                    hint="需要模型及账号支持，仅在调试任务请求摘要。"
                  >
                    <select
                      value={String(reasoning.summary || "")}
                      onChange={(e) =>
                        updateReasoning("summary", e.target.value)
                      }
                    >
                      <option value="">关闭</option>
                      <option value="auto">自动</option>
                      <option value="concise">简洁</option>
                      <option value="detailed">详细</option>
                    </select>
                  </Field>
                )}
                <details className="wide form-subsection">
                  <summary>生成参数与上下文预算</summary>
                  <div className="form-grid">
                    <SchemaFields
                      schema={resourceSchemas[kind]}
                      value={values}
                      onChange={setValues}
                      editing={!!resource}
                      hide={[
                        "id",
                        "protocol",
                        "model_id",
                        "endpoint",
                        "api_key_env",
                        "credential_ref",
                      ]}
                    />
                  </div>
                </details>
              </>
            ) : kind === "agents" ? (
              <>
                {commonId}
                <Field label="模型 *">
                  <select
                    required
                    value={
                      reference ? `${reference.scope}:${reference.id}` : ""
                    }
                    onChange={(e) => {
                      const [scope, id] = e.target.value.split(":");
                      update("model_ref", id ? { scope, id } : undefined);
                    }}
                  >
                    <option value="">请选择模型</option>
                    {choices["available-models"]?.map((m) => (
                      <option
                        key={`${m.scope}:${m.id}`}
                        value={`${m.scope}:${m.id}`}
                      >
                        {m.scope === "platform" ? "公共" : "项目"} ·{" "}
                        {String(m.model_id || m.id)} ({m.id})
                      </option>
                    ))}
                  </select>
                </Field>
                <Field
                  label="执行环境"
                  hint="CLI、脚本和 stdio MCP 使用此环境。纯模型问答可不选。"
                >
                  <select
                    value={String(values.environment_id || "")}
                    onChange={(e) =>
                      update("environment_id", e.target.value || undefined)
                    }
                  >
                    <option value="">继承项目默认环境</option>
                    {choices.environments?.map((env) => (
                      <option key={env.id} value={env.id}>
                        {env.id} · {String(env.driver || "docker")}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field label="系统提示词" wide>
                  <textarea
                    rows={5}
                    value={String(values.system_prompt || "")}
                    onChange={(e) => update("system_prompt", e.target.value)}
                  />
                </Field>
                <div className="wide capability-grid">
                  {sourceFields.map((source) => {
                    const selected = values[source.field] as
                        string[] | null | undefined,
                      all =
                        source.field !== "cli_binding_ids" && selected == null;
                    return (
                      <fieldset key={source.field}>
                        <legend>{source.label}</legend>
                        {source.field === "cli_binding_ids" && (
                          <p className="capability-help">
                            Skill 声明的 CLI
                            会自动装配。这里可添加其他工具，或显式选择同名依赖的绑定与账号。
                          </p>
                        )}
                        {source.field !== "cli_binding_ids" && (
                          <label className="check-row">
                            <input
                              type="checkbox"
                              checked={all}
                              onChange={(e) =>
                                update(
                                  source.field,
                                  e.target.checked ? null : [],
                                )
                              }
                            />
                            使用全部已配置来源
                          </label>
                        )}
                        {(choices[source.kind] || []).length === 0 ? (
                          <small>项目尚未添加</small>
                        ) : (
                          choices[source.kind]?.map((item) => {
                            const id =
                              source.kind === "skills"
                                ? String(item.name || item.alias || item.id)
                                : item.id;
                            return (
                              <label className="check-row" key={item.id}>
                                <input
                                  type="checkbox"
                                  disabled={all}
                                  checked={
                                    all || selected?.includes(id) || false
                                  }
                                  onChange={(e) =>
                                    update(
                                      source.field,
                                      e.target.checked
                                        ? [...(selected || []), id]
                                        : (selected || []).filter(
                                            (v) => v !== id,
                                          ),
                                    )
                                  }
                                />
                                {id}
                              </label>
                            );
                          })
                        )}
                      </fieldset>
                    );
                  })}
                </div>
                <details className="wide form-subsection">
                  <summary>上下文压缩、摘要模型与运行限制</summary>
                  <div className="form-grid">
                    <Field label="摘要模型">
                      <select
                        value={
                          values.summary_model_ref
                            ? `${(values.summary_model_ref as ModelReference).scope}:${(values.summary_model_ref as ModelReference).id}`
                            : ""
                        }
                        onChange={(e) => {
                          const [scope, id] = e.target.value.split(":");
                          update(
                            "summary_model_ref",
                            id ? { scope, id } : undefined,
                          );
                        }}
                      >
                        <option value="">使用当前 Agent 模型</option>
                        {choices["available-models"]?.map((m) => (
                          <option
                            key={`${m.scope}:${m.id}`}
                            value={`${m.scope}:${m.id}`}
                          >
                            {String(m.scope)} · {String(m.model_id || m.id)}
                          </option>
                        ))}
                      </select>
                    </Field>
                    <SchemaFields
                      schema={resourceSchemas.agents}
                      value={values}
                      onChange={setValues}
                      editing={!!resource}
                      hide={[
                        "id",
                        "model_ref",
                        "summary_model_ref",
                        "environment_id",
                        "system_prompt",
                        ...sourceFields.map((s) => s.field),
                      ]}
                    />
                  </div>
                </details>
              </>
            ) : kind === "cli-bindings" ? (
              <>
                {commonId}
                <Field
                  label="执行环境 *"
                  hint="应与使用此 CLI 的 Agent 执行环境一致。"
                >
                  <select
                    required
                    value={String(values.environment_id || "")}
                    onChange={(e) => update("environment_id", e.target.value)}
                  >
                    <option value="">请选择环境</option>
                    {choices.environments?.map((env) => (
                      <option key={env.id} value={env.id}>
                        {env.id} · {String(env.driver || "docker")}
                      </option>
                    ))}
                  </select>
                </Field>
                <Field
                  label="执行命令 *"
                  hint="每行一个参数。第一行是可执行文件；不按 Shell 解析。"
                  wide
                >
                  <textarea
                    required
                    rows={4}
                    value={((values.command as string[]) || []).join("\n")}
                    onChange={(e) =>
                      update("command", e.target.value.split("\n"))
                    }
                  />
                </Field>
                <CLIAuthFields
                  api={api}
                  value={values.auth as AuthBinding | undefined}
                  onChange={(value) => update("auth", value)}
                />
                <details className="wide form-subsection">
                  <summary>其他执行选项</summary>
                  <div className="form-grid">
                    <SchemaFields
                      schema={resourceSchemas[kind]}
                      value={values}
                      onChange={setValues}
                      editing={!!resource}
                      hide={[
                        "id",
                        "environment_id",
                        "command",
                        "auth",
                        "installation_id",
                      ]}
                    />
                  </div>
                </details>
              </>
            ) : kind === "channel-bindings" ? (
              <>
                {commonId}
                <Field label="接入类型">
                  <select
                    value={String(values.kind || "api")}
                    onChange={(e) => {
                      update("kind", e.target.value);
                      if (e.target.value === "feishu")
                        setValues((v) => ({
                          ...v,
                          kind: "feishu",
                          feishu: {
                            mode: "websocket",
                            group_policy: "mentions",
                            ...((v.feishu as object) || {}),
                          },
                        }));
                    }}
                  >
                    <option value="api">网页 / 应用 API</option>
                    <option value="feishu">飞书机器人</option>
                    <option value="webhook">Webhook 入站</option>
                  </select>
                </Field>
                {agentSelect("agent_id", "关联 Agent *")}
                {values.kind === "feishu" ? (
                  <>
                    <div className="wide setup-note">
                      选择 Agent → 填写应用凭证 →
                      保存。长连接无需公网回调地址，再到飞书订阅消息事件并发布应用。
                    </div>
                    <Field label="消息接收方式">
                      <select
                        value={String(
                          (values.feishu as Record<string, unknown>)?.mode ||
                            "webhook",
                        )}
                        onChange={(e) =>
                          update("feishu", {
                            ...((values.feishu as object) || {}),
                            mode: e.target.value,
                          })
                        }
                      >
                        <option value="websocket">
                          长连接（推荐，无需公网回调）
                        </option>
                        <option value="webhook">HTTP 回调</option>
                      </select>
                    </Field>
                    {[
                      ["app_id", "App ID"],
                      [
                        "bot_open_id",
                        "机器人 Open ID（长连接自动获取，可选覆盖）",
                      ],
                      ["tenant_key", "飞书组织 Tenant Key（可选）"],
                      ["default_chat_id", "定时通知的默认 Chat ID（可选）"],
                    ].map(([field, label]) => (
                      <Field
                        label={label + (field === "app_id" ? " *" : "")}
                        key={field}
                      >
                        <input
                          required={
                            field === "app_id" ||
                            (field === "bot_open_id" &&
                              (values.feishu as Record<string, unknown>)
                                ?.mode !== "websocket" &&
                              (values.feishu as Record<string, unknown>)
                                ?.group_policy !== "all")
                          }
                          value={String(
                            ((values.feishu as Record<string, unknown>) || {})[
                              field
                            ] || "",
                          )}
                          onChange={(e) =>
                            update("feishu", {
                              ...((values.feishu as object) || {}),
                              [field]: e.target.value || undefined,
                            })
                          }
                        />
                      </Field>
                    ))}
                    {[
                      ["app_secret_env", "App Secret"],
                      ["verification_token_env", "Verification Token"],
                      ["encrypt_key_env", "Encrypt Key（可选）"],
                    ]
                      .filter(
                        ([field]) =>
                          field === "app_secret_env" ||
                          (values.feishu as Record<string, unknown>)?.mode !==
                            "websocket",
                      )
                      .map(([field, label]) => (
                        <Field
                          key={field}
                          label={label + (resource ? "（留空保留）" : "")}
                          hint="新值自动存入项目密钥库。"
                        >
                          <input
                            type="password"
                            autoComplete="new-password"
                            required={
                              !resource &&
                              field !== "encrypt_key_env" &&
                              !((values.feishu as Record<string, unknown>) ||
                                {})[field]
                            }
                            value={channelSecrets[field] || ""}
                            onChange={(e) =>
                              setChannelSecrets((v) => ({
                                ...v,
                                [field]: e.target.value,
                              }))
                            }
                          />
                        </Field>
                      ))}
                    <Field label="群聊响应方式">
                      <select
                        value={String(
                          ((values.feishu as Record<string, unknown>) || {})
                            .group_policy || "mentions",
                        )}
                        onChange={(e) =>
                          update("feishu", {
                            ...((values.feishu as object) || {}),
                            group_policy: e.target.value,
                          })
                        }
                      >
                        <option value="mentions">被 @ 时响应</option>
                        <option value="all">响应所有用户消息</option>
                      </select>
                    </Field>
                  </>
                ) : (
                  <SchemaFields
                    schema={resourceSchemas[kind]}
                    value={values}
                    onChange={setValues}
                    editing={!!resource}
                    hide={["id", "kind", "agent_id", "feishu"]}
                  />
                )}
              </>
            ) : kind === "schedules" ? (
              <>
                {commonId}
                <Field label="计划名称">
                  <input
                    value={String(values.name || "")}
                    onChange={(e) =>
                      update("name", e.target.value || undefined)
                    }
                  />
                </Field>
                {agentSelect("agent_id", "执行 Agent *")}
                <Field
                  label="接入渠道 *"
                  hint="需与所选 Agent 的路由关系一致。飞书定时推送需要配置默认 Chat ID。"
                >
                  <select
                    required
                    value={String(values.binding_id || "")}
                    onChange={(e) => update("binding_id", e.target.value)}
                  >
                    <option value="">请选择接入</option>
                    {choices["channel-bindings"]
                      ?.filter(
                        (b) =>
                          !values.agent_id ||
                          b.agent_id === values.agent_id ||
                          (
                            b.allowed_agent_ids as string[] | undefined
                          )?.includes(String(values.agent_id)),
                      )
                      .map((b) => (
                        <option key={b.id} value={b.id}>
                          {b.id} · {String(b.kind)}
                        </option>
                      ))}
                  </select>
                </Field>
                <Field label="任务内容 *" wide>
                  <textarea
                    required
                    rows={4}
                    value={String(
                      ((
                        values.input_template as {
                          content?: { text?: string }[];
                        }
                      )?.content || [])[0]?.text || "",
                    )}
                    onChange={(e) =>
                      update("input_template", {
                        content: [{ type: "text", text: e.target.value }],
                      })
                    }
                  />
                </Field>
                <SchemaFields
                  schema={resourceSchemas.schedules}
                  value={values}
                  onChange={setValues}
                  editing={!!resource}
                  hide={[
                    "id",
                    "name",
                    "agent_id",
                    "binding_id",
                    "input_template",
                  ]}
                />
              </>
            ) : (
              <SchemaFields
                schema={
                  kind === "environments" && enabledDrivers
                    ? {
                        ...resourceSchemas[kind],
                        properties: {
                          ...resourceSchemas[kind].properties,
                          driver: { type: "string", enum: enabledDrivers },
                        },
                      }
                    : resourceSchemas[kind]
                }
                value={values}
                onChange={setValues}
                editing={!!resource}
                hide={
                  scope === "platform" && kind === "secrets" ? ["purpose"] : []
                }
              />
            )}
          </div>
          {error && <Notice>{error}</Notice>}
        </div>
        <footer className="modal-footer">
          <button
            type="button"
            className="button"
            onClick={onClose}
            disabled={busy}
          >
            取消
          </button>
          <button className="button primary" type="submit" disabled={busy}>
            {busy && <Loader2 size={15} className="spin" />}保存
            {kind === "agents" ? " Agent" : "配置"}
          </button>
        </footer>
      </form>
    </Modal>
  );
}
