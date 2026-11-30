import { Api, errorText } from "./api";
import schemas from "./config-schema.json";
export interface Schema {
  type?: string | string[];
  properties?: Record<string, Schema>;
  required?: string[];
  enum?: (string | number)[];
  items?: Schema;
  additionalProperties?: boolean | Schema;
  writeOnly?: boolean;
  minimum?: number;
  maximum?: number;
}
export const resourceSchemas = schemas as unknown as Record<string, Schema>;
export const labels: Record<string, string> = {
  id: "资源 ID",
  name: "名称",
  description: "说明",
  enabled: "启用",
  disabled: "停用",
  endpoint: "服务端点",
  protocol: "接口协议",
  api_key_env: "密钥引用",
  model_id: "模型名称",
  context_window: "上下文窗口（Token）",
  max_output_tokens: "最大输出（Token）",
  timeout_seconds: "超时（秒）",
  parameters: "模型参数",
  model_ref: "模型",
  summary_model_ref: "摘要模型",
  credential_ref: "密钥引用",
  scope: "归属",

  system_prompt: "系统提示词",
  max_steps: "最多执行步骤",
  max_attempts: "最多重试次数",
  max_run_seconds: "任务时限（秒）",
  environment_id: "执行环境 ID",
  cli_binding_ids: "CLI 绑定 ID",
  skill_names: "允许的 Skill",
  mcp_server_ids: "允许的 MCP 服务",
  knowledge_source_ids: "允许的知识来源",
  process_tool_ids: "进程工具 ID",
  context: "上下文压缩",
  trigger_ratio: "压缩触发比例",
  keep_recent_tokens: "保留近期 Token",
  summary_tokens: "摘要 Token 上限",
  safety_tokens: "安全预留 Token",
  max_compactions: "每任务最多压缩次数",
  max_summary_attempts: "摘要最多尝试次数",
  kind: "渠道类型",
  agent_id: "默认 Agent ID",
  allowed_agent_ids: "允许的 Agent ID",
  default_output_id: "默认输出 ID",
  allowed_output_ids: "允许的输出 ID",
  feishu: "飞书机器人",
  webhook: "Webhook 接入",
  app_id: "飞书 App ID",
  app_secret_env: "App Secret 引用",
  verification_token_env: "Verification Token 引用",
  encrypt_key_env: "Encrypt Key 引用",
  bot_open_id: "机器人 Open ID",
  tenant_key: "飞书 Tenant Key",
  default_chat_id: "默认会话 ID",
  group_policy: "群消息策略",
  api_base: "飞书 API 地址",
  keys: "签名 Key 引用映射",
  driver: "执行模式",
  image: "容器镜像（含 digest）",
  network: "网络模式",
  cpu_millis: "CPU（毫核）",
  memory_mib: "内存（MiB）",
  pids: "进程数上限",
  uid: "运行 UID",
  gid: "运行 GID",
  cli_env_refs: "CLI 环境变量引用",
  cli_root: "CLI 软件根目录（绝对路径）",
  provides: "提供的 CLI 名称",
  version_args: "版本检查参数",
  version_constraint: "软件版本约束",
  cli_requirements: "补充 CLI 依赖",
  cli_mounts: "CLI 只读挂载",
  command: "启动命令",
  env_refs: "环境变量引用",
  mounts: "只读挂载",
  path: "服务端 Skill 目录",
  alias: "Skill 别名",
  override: "覆盖同名 Skill",
  transport: "传输协议",
  bearer_token_env: "访问 Token 引用",
  allowed_tools: "允许的工具",
  resource_uris: "允许的资源 URI",
  prompt_names: "允许的提示词",
  execution: "标准输入输出执行环境",
  source_ids: "知识来源 ID",
  top_k: "检索条数",
  input_schema: "输入 JSON Schema",
  output_schema: "输出 JSON Schema",
  url: "投递 URL",
  signing_key_env: "签名 Key 引用",
  signing_key_id: "签名 Key ID",
  purpose: "密钥用途",
  value: "密钥值",
  default_model_profile_id: "默认模型 ID",
  default_max_steps: "默认最多步骤",
  default_max_attempts: "默认最多重试次数",
  default_max_run_seconds: "默认时限（秒）",
  default_context: "默认上下文策略",
  limits: "租户容量限制",
  binding_id: "接入渠道 ID",
  trigger: "触发规则",
  expression: "Cron 表达式",
  interval_seconds: "间隔（秒）",
  type: "类型",
  timezone: "时区",
  input_template: "任务输入模板",
  conversation_policy: "会话策略",
  conversation_id: "会话 ID",
  misfire_policy: "错过触发策略",
  overlap_policy: "重叠执行策略",
  delivery_endpoint_id: "输出端点 ID",
  metadata: "自定义元数据",
  content: "输入内容",
};
const object = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === "object" && !Array.isArray(value);
function writable(schema: Schema, value: unknown): unknown {
  if (schema.properties && object(value))
    return Object.fromEntries(
      Object.entries(value)
        .filter(([key, v]) => key in schema.properties! && v !== undefined)
        .map(([key, v]) => [key, writable(schema.properties![key], v)]),
    );
  if (schema.items && Array.isArray(value))
    return value.map((item) => writable(schema.items!, item));
  return value;
}
export function resourceWrite(
  kind: string,
  resource: Record<string, unknown>,
): Record<string, unknown> {
  return writable(resourceSchemas[kind], resource) as Record<string, unknown>;
}
export function makePatch(
  old: Record<string, unknown>,
  next: Record<string, unknown>,
): Record<string, unknown> {
  const result: Record<string, unknown> = {};
  for (const key of new Set([...Object.keys(old), ...Object.keys(next)])) {
    if (JSON.stringify(old[key]) === JSON.stringify(next[key])) continue;
    result[key] =
      next[key] === undefined
        ? null
        : object(old[key]) && object(next[key])
          ? makePatch(old[key], next[key])
          : next[key];
  }
  return result;
}
export const defaults: Record<string, Record<string, unknown>> = {
  "model-profiles": {
    protocol: "openai_chat",
    endpoint: "https://api.deepseek.com",
    model_id: "deepseek-chat",
    context_window: 64000,
    max_output_tokens: 4096,
    timeout_seconds: 120,
  },
  agents: {
    skill_names: [],
    max_steps: 24,
    max_attempts: 3,
    max_run_seconds: 600,
    system_prompt: "你是一个可靠的助手，请清楚地回答问题。",
  },
  "channel-bindings": { kind: "api" },
  environments: {
    driver: "local",
    timeout_seconds: 60,
  },
  "mcp-servers": { transport: "http", timeout_seconds: 30 },
  "knowledge-sources": { top_k: 5, timeout_seconds: 15 },
  secrets: { purpose: "model" },
  tenant: { enabled: true },
  schedules: {
    enabled: true,
    timezone: "Asia/Shanghai",
    trigger: { type: "cron", expression: "0 9 * * *" },
    conversation_policy: { type: "independent" },
    misfire_policy: "coalesce",
    overlap_policy: "skip",
    input_template: { content: [{ type: "text", text: "" }] },
  },
};
export const resourceIdPattern = "[A-Za-z0-9_\\-]{1,96}";
const resourceId = new RegExp(`^${resourceIdPattern}$`);

export interface ModelReference {
  scope: "platform" | "project";
  id: string;
}
export async function saveModel(
  api: Api,
  body: Record<string, unknown>,
  password: string,
  options: {
    version?: number;
    previous?: Record<string, unknown>;
    signal?: AbortSignal;
    scope?: "platform" | "project";
    onSecretSaved?: (ref: ModelReference) => void;
  } = {},
) {
  // Validate before the first write: an invalid model ID must not create an
  // orphaned encrypted credential that the model cannot reference.
  if (typeof body.id !== "string" || !resourceId.test(body.id))
    throw new Error(
      "资源 ID 需为 1–96 个英文字母、数字、连字符或下划线，不能含点号或空格；例如 openai-sol。模型名称可以填写 gpt-6.1-sol。",
    );
  const scope = options.scope || "project",
    base = scope === "platform" ? "/admin/v1" : api.projectPath(),
    values = { ...body };
  let saved = false;
  if (password) {
    const id = `model_${crypto.randomUUID().replaceAll("-", "")}`;
    await api.request(`${base}/secrets`, {
      method: "POST",
      signal: options.signal,
      body: {
        id,
        purpose: "model",
        value: password,
        description: `模型 ${body.id} 的凭证`,
      },
    });
    values.credential_ref = { scope, id };
    delete values.api_key_env;
    saved = true;
    options.onSecretSaved?.(values.credential_ref as ModelReference);
  }

  try {
    return await api.request(
      `${base}/model-profiles${options.version ? "/" + encodeURIComponent(String(values.id)) : ""}`,
      {
        method: options.version ? "PATCH" : "POST",
        version: options.version,
        signal: options.signal,
        body: options.previous ? makePatch(options.previous, values) : values,
      },
    );
  } catch (error) {
    if (saved)
      throw new Error(
        `密钥已加密保存，模型尚未保存。可保留当前表单重试。${errorText(error)}`,
      );
    throw error;
  }
}
