# 部署与使用指南

本指南对应 B/C 分离后的实现，旧版 P/T/A 混合接口说明已被替代。项目=租户；每个项目有多个 Agent，Binding 固定一个 Agent。模型可以来自平台公共池或本项目。

## 服务与配置

Core `cclow` 连接 MySQL、运行队列/调度器/Agent/工具；Web `cclow-web` 独立运行，只负责静态资产、管理员会话和固定 B 端代理。Core 不返回页面。最小启动见[根 README](../README.md)，Web 的 TLS、Cookie 和开发代理见[Web 部署](web-service.md)。

部署配置包含数据库 DSN 环境引用、管理员 Key 引用、主密钥引用、监听/数据目录、容量和可用执行驱动。`config.admin.example.json` 可从空平台启动；其他示例用于首次登记项目资源。首次登记后持久配置以数据库为准，修改文件不会覆盖管理员已保存的资源。`platform_key_env` 仅作为 `admin_key_env` 的旧名称，两者同时出现必须指向同一变量。

AES-GCM 主密钥为 Base64 编码的 32 字节，必须与数据库、数据目录一起备份。启动导入模型环境凭证同样需要主密钥。模型 API Key 通过加密 Secret 保存，浏览器查询只看到元数据与引用。

## 两种身份与最终用户

管理员能管理全部项目，通过 `/admin/v1/*` 配置、查看和处置；不能持管理员凭证调用 C 端。管理浏览器输入部署管理员 Key 登录 Web，后续用 HttpOnly Cookie/CSRF，无需逐项目填 Key。

应用凭证是 `app_runtime`，属于一个项目及稳定 `subject_id`，可用 `allowed_agent_ids` 限制 Agent。省略/null 为全部，[] 为无 Agent。没有 `allowed_binding_ids`。Binding 负责选择渠道与 Agent，不是凭证授权维度。旧 `tenant_config` 或带 Binding 限制的凭证必须显式重签，不能自动升权。

上游 BFF 可以通过受信任的身份解析器接入 JWT 或其他 token，注入 `tenant_id`、`subject_type`、`subject_id`、`user_id` 和 Agent 范围。内核不自带用户登录系统，也不接受 JSON 或任意身份覆盖请求头代替解析器。用户级上下文属于该用户；无 user_id 的服务身份使用应用共享上下文。飞书共享渠道上下文由验签后的渠道身份访问，管理员可通过 B 端观测。

## 接口和调用规范

C 端 30 项运行操作、B 端 131 项管理操作，另有渠道与基础操作，共 167 项 method/path。[接口指南](api/README.md)解释鉴权、错误、条件请求、幂等、分页和文件协议；[应用](api/runtime.md)与[管理](api/admin.md)逐项列出请求/返回类型。不要通过管理 Web 转发 `/v1/*`。

所有创建/命令携带 `Idempotency-Key`。相同身份、目标和键的合法重试返回第一次结果；同键不同输入冲突。配置 PATCH 为 `application/merge-patch+json`，携带读取时的 `If-Match: "vN"`。缺少条件返回 428，过旧返回 412；保留草稿、刷新版本后决定是否重提。删除退役资源，仍有有效依赖时返回 409。ETag 不替代授权。

例如管理员创建项目应用凭证：`POST /admin/v1/tenants/docs/access-keys`，请求 `{"subject_id":"docs-web","purpose":"app_runtime","allowed_agent_ids":["assistant"]}`。新 Key 仅签发/轮换时返回，保存在上游服务；轮换与撤销使用相应 `/rotations`、`/revocations`。轮换保留主体，撤销在后续认证/SSE复核生效，不会撤销已经发生的业务操作。

## 模型和秘密

平台公共模型和平台秘密通过 `/admin/v1/model-profiles`、`/admin/v1/secrets` 管理；项目资源位于 `/admin/v1/tenants/{tenant_id}/*`。项目 `/available-models` 返回两个来源。

Agent 选择 `model_ref: {"scope":"platform","id":"shared"}` 或 `{"scope":"project","id":"own"}`，摘要模型使用 `summary_model_ref`。同 ID 不隐式回退。公共模型只能引用平台的 model-purpose Secret；项目模型只能引用本项目的秘密。秘密支持 model、cli、mcp、retrieval、channel、webhook 用途，禁止跨用途借用。

模型支持 `openai_chat`、`openai_responses`、自定义 endpoint/model_id/参数。端点可为相应基础或完整操作路径，按供应商协议选择。保存模型不会自动替换 Agent 的模型选择。新增模型后先在目标项目运行异步 check，再到调试工作台验证真实任务。

新 Run 固定模型来源、配置修订和模型 Secret 版本，轮换不改变旧 Run。模型凭证尚未配置或不能固定修订时返回 503 MODEL_CREDENTIAL_UNAVAILABLE，不接收排队任务；修好配置后可重试。受信任的 bootstrap 模型环境凭证会导入加密版本库；重启检测到值变化后生成新修订。历史无版本快照的限制见[迁移指南](runtime-admin-migration.md)。其他扩展的凭证生命周期按相应工具适配器规则处理，不应假定所有业务 CLI 都具有模型同样的版本策略。

## 应用运行、SSE 与文件

上游先 `POST /v1/conversations` 选择 API Binding，再提交 `/v1/conversations/{id}/runs`。Run 返回 202 表示持久接收，同会话 FIFO，其他会话可并发。关闭页面/断线不取消任务；显式 POST `/v1/runs/{id}/cancellations`。完整可运行示例见[HTTP/SSE](http-sse-integration.md)。

快照提供消息、Run 和事件边界；SSE 持久事实带 ID，可用 Last-Event-ID 重放，delta 不持久化。最终完整 Message 覆盖临时文本。过期/撤销/资源失权关闭订阅，不停止 Run。反向代理关闭 SSE 缓冲、缓存和 gzip 聚合。

应用输入文件通过 `/v1/files` multipart 上传，最多 20 MiB，按用户/应用作用域授权。Run 使用 `file_ref` 逻辑引用，文件只读挂载，不把全文强塞进上下文。产物为独立不可变副本，`/v1/artifacts/{id}/content` 支持 ETag/单段 Range/If-Range。已经被 Run 或有效计划引用的文件不能删除。底层 blob、工作区、容器和产物需运维显式清理。

## 后台观测与调试

项目运行记录读取生产会话/Run/消息/事件/产物/文件/诊断。管理员可取消、处置 needs_attention 和重投 Delivery；B 端没有向任意生产上下文追加测试输入的通用接口。

调试写入只在 `/admin/v1/tenants/{tenant_id}/debug/*`，服务端生成内部 Binding，固定 debug purpose。调试上下文与附件相互隔离，不产生飞书/Webhook Delivery；使用真实已保存 Agent 与选定环境，业务 CLI 的副作用是真实的。工作台可刷新恢复、停止和下载产物。

## 执行环境、Skill、MCP 与检索

部署 `environment.enabled_drivers` 决定允许的执行方式。省略时保留 Docker。显式允许 local 时，新建项目自动获得本地默认环境，Agent 可通过 `environment_id` 覆盖。local 使用主机 CLI/Shell/Python，按项目/会话建目录，不继承整套服务环境，没有操作系统级沙箱。配置细节见[本地执行](local-execution.md)。

Docker 执行镜像需要固定 digest、预装业务 CLI/stdio MCP；默认非 root、只读根、禁网。可按业务配置网络、专用 cli_env_refs 与只读 cli_mounts；禁止将数据库、管理员、主密钥或模型 Key 作为业务 CLI 环境凭证借用。执行器不要求每个脚本提前上传，Agent 可 write_file、shell、read_file、edit_file 和 publish_artifact。

Skill 登记包含 SKILL.md 的目录，初始提供摘要，按需 skill_read，Run 固定内容快照。自动/手动压缩保留原历史，保守 token 估算通过 TokenCounter 可替换。无法容纳的完整工具组明确失败，不截断成不匹配的 assistant/tool 历史。

MCP 支持 Streamable HTTP 与 stdio；stdio 跟随环境驱动。MCP 声明冻结与 Schema 校验，默认不开放采样/用户交互。Agent 的 Skill/MCP/知识/进程工具集合省略或 null 为有效全集，[] 为禁用，非空为选择；CLI binding 省略或 [] 均不额外挂载。远程/本地结果都是外部数据，不能改变系统身份。

知识库由外部系统维护，内核通过 RetrievalProvider 或只读 HTTP POST 检索接入，宿主注入 tenant_scope/source_ids；对端必须实施相应范围。框架不负责入库、索引或检索质量。

## 长任务与异常结果

SIGTERM/SIGINT 停止当前计算，持久 Run 在租约到期后恢复。已提交消息保留，不把服务退出当用户取消。Docker 可以核对既有容器，local 无法确认的旧进程结果停在 needs_attention，不自动重跑。

处置使用 `POST /admin/v1/tenants/{tenant_id}/runs/{run_id}/resolutions`，携带当前 Run ETag、幂等键、invocation_id、reason/action。confirm_result 填入已观察到的结果；terminate 放弃未确认结果；authorize_retry 明确允许新的执行尝试，可能重复外部效果。原未知结果事实与逻辑 tool_call_id 保留，新尝试有新执行身份。

## 定时与渠道

计划管理在 `/admin/v1/tenants/{tenant_id}/schedules`，支持 Cron/interval、时区、会话策略、人工 firing 和记录。计划执行身份是稳定 schedule 身份，并保存管理员发起审计；人工触发不直接持管理员身份运行 Agent。旧范围无效的计划迁移为暂停，需管理者检查后重新保存/启用。

飞书/Webhook 入口独立验签，不接收应用 token 或任意模型/租户覆盖。私聊一个上下文，群聊共享上下文，话题单独上下文；机器人 Binding 固定 Agent。飞书需要配置 Core 的外部入口 URL，不能使用只代理管理端的 Web URL。

模型结果通过事务 outbox 投递，失败不回滚已完成 Run。管理 `/deliveries`、`/{id}/attempts` 观察，`/{id}/redeliveries` 重发原事件，不重新调用 Agent。飞书分段已确认进度落库，从未确认段续发；远端去重窗口有限，无法保证业务 exactly-once。通用 Webhook 使用时间戳/ID/原始 body HMAC，接收方按事件 ID 去重，不跟随重定向传递凭证。

## 验证和升级

`scripts/acceptance.sh` 要求真实 MySQL，执行 Go race/vet/构建、Web 测试/构建、生成契约检查。真实 Docker 测试需显式提供 socket 与 digest 镜像；local 验收不依赖 Docker。测试使用独立随机数据库和受控模型/渠道，不消耗真实模型额度。真实飞书、MCP、知识服务和业务 CLI 需要部署时联调。

线上升级必须先按[迁移指南](runtime-admin-migration.md)停止旧 worker、备份并只读盘点，不能同时运行新旧公开版本。`cclow-inspect` 只输出身份/状态分类与 ID，不启动迁移、调度或任务。全局默认 20 活跃 Run，跨进程共享 SQL 限制；当前定位为小规模模块化内核，不是跨机器执行调度平台。
