import { useEffect, useState } from "react";
import { Field } from "./components";
import { labels, type Schema } from "./resources";

function JsonField({
  name,
  value,
  onChange,
}: {
  name: string;
  value: unknown;
  onChange: (value: unknown) => void;
}) {
  const [text, setText] = useState(() =>
    value === undefined ? "" : JSON.stringify(value, null, 2),
  );
  useEffect(() => {
    setText(value === undefined ? "" : JSON.stringify(value, null, 2));
  }, [value]);
  return (
    <textarea
      className="json-input"
      aria-label={`${labels[name] || name} JSON`}
      value={text}
      placeholder={
        name.includes("ids") || name.includes("names")
          ? '["resource-id"]'
          : "{}"
      }
      onChange={(e) => {
        const next = e.target.value;
        setText(next);
        try {
          const parsed = next.trim() ? JSON.parse(next) : undefined;
          e.target.setCustomValidity("");
          onChange(parsed);
        } catch {
          e.target.setCustomValidity("请输入有效的 JSON");
        }
      }}
    />
  );
}
const options: Record<string, string[]> = {
  protocol: ["openai_chat", "openai_responses"],
  transport: ["http", "stdio"],
  driver: ["docker", "local"],
  kind: ["api", "feishu", "webhook"],
  network: ["none", "bridge"],
  group_policy: ["mentions", "all"],
};
const hints: Record<string, string> = {
  api_key_env: "填写 secret:密钥ID，或启动配置中已允许的环境变量名。",
  path: "填写 Agent 服务所在机器上的 Skill 目录，目录中须包含 SKILL.md。",
  driver: "由部署管理员启用可用模式；项目选择环境，Agent 绑定环境。",
  image: "使用包含 sha256 digest 的镜像地址，例如 python@sha256:…",
  skill_names: "JSON 数组。留空使用租户默认集合，[] 表示不开放。",
  mcp_server_ids: "JSON 数组。留空使用租户默认集合，[] 表示不开放。",
  knowledge_source_ids: "JSON 数组。留空使用租户默认集合，[] 表示不开放。",
  allowed_tools: "JSON 数组。留空允许发现的工具，[] 表示禁止。",
  command: 'JSON 参数数组，例如 ["/usr/local/bin/lark-cli", "search"]。',
  input_template: '例如 {"content":[{"type":"text","text":"请整理今日工作"}]}',
  trigger: "Cron 使用五段表达式；interval 使用 interval_seconds。",
};
export function SchemaFields({
  schema,
  value,
  onChange,
  editing = false,
  depth = 0,
  hide = [],
}: {
  schema: Schema;
  value: Record<string, unknown>;
  onChange: (value: Record<string, unknown>) => void;
  editing?: boolean;
  depth?: number;
  hide?: string[];
}) {
  const execution = !!schema.properties?.image && !!schema.properties?.driver;
  const local = execution && value.driver === "local";
  const containerFields = [
    "image",
    "network",
    "uid",
    "gid",
    "memory_mib",
    "cpu_millis",
    "pids",
    "cli_mounts",
  ];
  const entries = Object.entries(schema.properties || {}).sort(([a], [b]) => {
    const rank = (key: string) => (key === "id" ? 0 : key === "driver" ? 1 : 2);
    return rank(a) - rank(b);
  });
  return (
    <>
      {local && (
        <p className="wide section-note">
          本机执行不提供系统级租户隔离，也不限制 CPU、内存或网络。CLI
          和脚本依赖须预先安装。
        </p>
      )}
      {entries
        .filter(
          ([name]) =>
            !hide.includes(name) && !(local && containerFields.includes(name)),
        )
        .map(([name, property]) => {
          const type = Array.isArray(property.type)
            ? property.type[0]
            : property.type;
          const update = (next: unknown) => {
            if (name === "driver" && execution) {
              const updated: Record<string, unknown> = {
                ...value,
                driver: next,
              };
              if (next === "local")
                for (const key of containerFields) updated[key] = undefined;
              onChange(updated);
            } else if (name === "type" && schema.properties?.interval_seconds) {
              onChange({
                ...value,
                type: next,
                expression: next === "cron" ? "0 9 * * *" : undefined,
                interval_seconds: next === "interval" ? 3600 : undefined,
              });
            } else if (name === "type" && schema.properties?.conversation_id) {
              onChange({
                ...value,
                type: next,
                conversation_id:
                  next === "independent" ? undefined : value.conversation_id,
              });
            } else onChange({ ...value, [name]: next });
          };
          const required =
            (schema.required?.includes(name) && !editing) ||
            (name === "id" && !editing) ||
            (execution &&
              !local &&
              name === "image" &&
              (depth === 0 || Object.keys(value).length > 0));
          const label = (labels[name] || name) + (required ? " *" : "");
          if (
            type === "object" &&
            property.properties &&
            depth === 0 &&
            !["input_template", "limits"].includes(name)
          )
            return (
              <details className="wide form-subsection" key={name}>
                <summary>{labels[name] || name}</summary>
                <div className="form-grid">
                  <SchemaFields
                    schema={property}
                    value={(value[name] as Record<string, unknown>) || {}}
                    onChange={update}
                    editing={
                      editing ||
                      (!schema.required?.includes(name) &&
                        value[name] === undefined)
                    }
                    depth={depth + 1}
                  />
                </div>
              </details>
            );
          const choices = property.enum || options[name];
          const json = type === "object" || type === "array" || !type;
          return (
            <Field
              key={name}
              label={label}
              hint={
                hints[name] ||
                (json ? "使用 JSON 格式；留空移除此可选配置。" : undefined)
              }
              wide={json || name === "system_prompt" || name === "description"}
            >
              {type === "boolean" ? (
                <input
                  type="checkbox"
                  checked={value[name] === true}
                  onChange={(e) => update(e.target.checked)}
                />
              ) : choices ? (
                <select
                  required={required}
                  value={String(
                    value[name] ?? (name === "driver" ? "docker" : ""),
                  )}
                  onChange={(e) => update(e.target.value || undefined)}
                >
                  <option value="">使用默认值</option>
                  {choices.map((choice) => (
                    <option key={choice} value={choice}>
                      {name === "driver"
                        ? choice === "local"
                          ? "local · 本机执行"
                          : "docker · 容器执行"
                        : choice}
                    </option>
                  ))}
                </select>
              ) : json ? (
                <JsonField name={name} value={value[name]} onChange={update} />
              ) : name === "system_prompt" || name === "description" ? (
                <textarea
                  rows={name === "system_prompt" ? 5 : 2}
                  value={String(value[name] ?? "")}
                  required={required}
                  onChange={(e) => update(e.target.value || undefined)}
                />
              ) : (
                <input
                  type={
                    property.writeOnly
                      ? "password"
                      : type === "integer" || type === "number"
                        ? "number"
                        : "text"
                  }
                  required={required}
                  disabled={editing && name === "id"}
                  autoComplete="off"
                  step={type === "number" ? "any" : undefined}
                  min={property.minimum}
                  max={property.maximum}
                  value={value[name] === undefined ? "" : String(value[name])}
                  onChange={(e) =>
                    update(
                      e.target.value === ""
                        ? undefined
                        : type === "integer" || type === "number"
                          ? Number(e.target.value)
                          : e.target.value,
                    )
                  }
                />
              )}
            </Field>
          );
        })}
    </>
  );
}
