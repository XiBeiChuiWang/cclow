# 标准接口：应用运行与后台管理

核心服务仍是一个 Go 进程，两个 HTTP 边界在路由、身份、处理逻辑、视图和契约上独立。两端通过内部应用服务调用同一套 Agent 引擎和 MySQL；管理端不请求应用端 HTTP。

- 应用：`GET /openapi.json`，对应 [runtime.json](runtime.json)，41 项操作（业务运行 30、个人授权 4、渠道入口 2、公开 OAuth 能力 2、公开健康/契约 3）。
- 管理：`GET /admin/v1/openapi.json`，管理员鉴权，对应 [admin.json](admin.json)，148 项操作（管理 147、受保护 metrics 1）。
- 合计 189 项 Core 操作；独立 Web 的 `/console/session` GET/POST/DELETE 另外计算。

源声明分别放在 `runtime/`、`admin/`，不引用另一份 OpenAPI。`python3 scripts/generate-api.py` 生成两份契约、兼容文件 `openapi.json` 和管理表单 Schema；`--check` 检查产物是否过期。路由测试同时核对已批准的 131 项旧操作映射、189 项目标操作、实际 Hertz 路由和所有 Schema 引用。

## 身份与数据归属

C 端只接受 `app_runtime`，身份包含项目、稳定调用应用主体、可选最终用户、可选 Agent 范围。身份必须来自可信凭证适配器，不能由请求体或用户请求头指定。内建 Key 是无最终用户的服务身份；后续 JWT 适配器在验证签名、算法、发行者、受众和有效期后建立用户身份。

B 端只接受统一 `admin`，可以管理全部项目。路径中的 `tenant_id` 必须与目标对象一致。旧平台部署 Key 配置作为管理员配置别名，旧 T Key 和带 Binding 授权的受限 Key 必须显式迁移。新 Key 不接受 `allowed_binding_ids`。

项目内资源根据可信归属区分用户、应用、渠道、定时任务和管理调试。外部会话标识是调用方的业务关联字符串，不是授权凭证。不同用户使用相同 external_context_key 或幂等 Key 也不会共享会话、文件、缓存与分页游标。飞书私聊、群聊、话题分别映射上下文；群内不同发送者共享群上下文，但每个 Run 保留经过验证的发送者身份。

## HTTP 协议

请求体为 UTF-8 JSON 对象，写入不得传未知字段；上传使用 multipart。错误采用 `application/problem+json`，字段含 `type/title/status/detail/code/request_id/retryable/stage`。客户端应依赖稳定 code；不要把错误文字作为状态机。

命令携带 `Idempotency-Key`（1–256 个字母、数字、点、冒号、下划线或连字符）。同身份、操作和 Key 的相同输入重放原结果，并返回 `Idempotency-Replayed: true`；不同输入返回 409。当前已保存配置的 `/validations` 不创建副作用，不要求幂等头。授权会话创建每次生成新一次性 capability，临时登录 stdin 不持久保存，两者也不要求幂等键且不重放；Provider/Connection 创建、撤销、账号 jobs 虽持久幂等，当前不输出 Idempotency-Replayed 标记，详见[能力接入指南](capability-management.md#与现有标准协议的差异)。异步命令返回 202 与管理域或应用域自身的 Location，202 仅表示已接收。

配置详情返回强 ETag `"vN"`，PATCH/DELETE 必须带原值 `If-Match`；缺失返回 428，版本不符返回 412。PATCH 使用 `application/merge-patch+json`，null 表示移除并恢复该字段的默认语义，随后校验完整候选配置。定时任务使用自己的 `"sN-gN"` 标签。条件读取在资源授权之后进行，匹配 If-None-Match 返回 304。

可分页列表使用 `limit`（默认 20，上限 100）与不透明 `cursor`，响应为 `items/has_more/next_cursor`。客户端原样回传 cursor；更换身份、项目或过滤条件时从第一页开始。不可见资源在 SQL 分页前过滤，不能以取满一页后再剔除替代。管理端会话、任务及文件可按 purpose 区分 business/debug。授权 Provider/Connection 当前一次返回按 ID 排序的全部可见记录，has_more=false，不接受 limit/cursor。

文件内容接口支持强 ETag、If-None-Match、单段 `Range: bytes=start-end`（含后缀和开放结束范围）与 If-Range。返回 206 时提供 Content-Range；不支持多段或不可满足范围返回 416 和 `bytes */size`。下载均先鉴权。允许的 CORS 来源通过部署配置明确列举，浏览器可读取 ETag、Location、请求/重放和 Range 响应头。

## HTTP + SSE

输入由 POST 提交，取消通过独立 cancellations 命令，订阅 `GET .../events/stream`。订阅断线、浏览器关闭、凭证过期都不会取消持久 Run。

事实事件携带 `schema_version=1`、`id/type/tenant_id/conversation_id/run_id/seq/occurred_at/data`；ID 为 `conversation_id:seq`，seq 为十进制字符串。重连使用 Last-Event-ID 或 after_event_id；两者同时存在必须相同。先订阅再回放，补齐持久事件后继续实时推送。

`message.delta` 等瞬态增量不写入持久日志，没有可重放 ID；`message.committed` 的完整消息覆盖临时文本。`stream.ready`、`stream.error` 也不是持久事件。心跳每 10 秒重新校验凭证与资源访问；失效发 `AUTHENTICATION_EXPIRED` 后关闭。客户端重新登录/认证再重连，不应盲目重提同一业务输入。凭证和模型 Key 不进入 SSE。

## 模型与扩展

平台模型和平台模型秘密分别存放在专属表，平台不是伪造项目。项目 `available-models` 返回带 scope 的可选模型。Agent 必须使用 `model_ref: {scope: "platform" | "project", id}`，摘要模型可使用 summary_model_ref。同 ID 不回退。公共模型只引用平台 model-purpose 秘密，项目模型只引用本项目秘密；平台秘密不能给 CLI、MCP 或渠道借用。

任务接收时保存模型来源、模型修订和加密秘密的版本引用，运行中/排队任务继续使用原版本。轮换的秘密供新任务使用；旧密文修订在恢复仍需要时保留。受信任启动配置登记的项目模型环境凭证在启动时导入加密版本库，需要部署主密钥；接收任务时不能固定模型凭证版本会返回 503 MODEL_CREDENTIAL_UNAVAILABLE，不写入队列；环境值在重启时变化会产生新 Secret 修订，新任务使用新版本，已接收任务保留旧版本。升级前已经保存且没有版本信息的历史快照无法还原当时凭证，迁移限制见[升级指南](../runtime-admin-migration.md)。

`allowed_tools`（MCP）省略/null 是全部、[] 是禁用、非空数组是指定工具。Agent 的 MCP/知识来源/进程工具/Skill 来源同样保留 null 与 [] 的区别；CLI binding 省略或 [] 均不额外挂载 CLI。执行环境可以选择部署启用的 local 或 Docker；local 按项目/会话建立工作目录，不提供系统级租户隔离。

知识维护属于外部系统，本核提供检索扩展接口；业务变更仍通过业务 CLI。计划、人工触发、飞书/Webhook 入口、调试都提交到共享持久执行队列，不各自复制 Agent Loop。外部命令结果未知时保留 needs_attention，不因重启或迁移自动重跑。

## 能力安装、账号授权、Skill 与飞书

软件安装、授权 Provider、账号 Connection 和 Agent CLI Binding 分开管理。安装与导入通过持久管理任务执行，成功后 CAS 发布；Skill 更新/恢复保留已接收 Run 的原快照。个人账号在实际调用时按可信用户解析，群任务不注入个人凭证，撤销立即影响后续调用。飞书消息接收支持官方 SDK WebSocket 与兼容 webhook；个人 OAuth 浏览器入口独立于消息接收模式，并使用公开短期能力与 OAuth v3 Token 交换。

完整字段、逐接口输入输出、安装和 GitHub 示例、OAuth/私群限制、标准协议例外与飞书诊断见[能力接入指南](capability-management.md)。新增接口同样逐项列入两份独立 OpenAPI、[应用明细](runtime.md)和[管理明细](admin.md)。

## 管理观测与调试

管理端可以读取线上会话/任务/消息/事件/文件/产物/诊断并取消任务、处理未知结果、重投 Delivery；不提供向线上会话追加测试输入的通用命令。

真实调试只通过 `/admin/v1/tenants/{tenant_id}/debug/*` 创建上下文、提交 Run 和上传/删除附件。服务端选择 `_debug` 内部 Binding、固定 purpose=debug、禁用外部 Delivery，执行已保存 Agent。线上 ID、其他调试上下文的附件及伪造 metadata 都不能改变目标域。CLI 按选定真实环境执行，业务副作用也是真实的。

独立管理 Web 使用同源 Cookie 会话访问 B 端代理，模型 Key、管理员 Key 和应用 Key 不保存在浏览器存储中。Web 的登录口令即部署管理员 Key；登录后不再按项目切换管理 Key。

## 旧接口迁移

完整 131 项逐条映射见 [批准设计附录 A](../superpowers/specs/2026-11-26-runtime-admin-boundary-design.md#附录-a-分端接口清单与旧接口迁移)。原 `/v1/config/*` 和已迁走的管理入口返回 410；普通业务运行的 30 项路径保留。不要用旧管理 Key 调用 C 端或让后台回调 C 端。

两份机器契约含每项接口的作用、路径参数、请求 Schema、返回 Schema、状态码、请求头及鉴权。对应详细目录：[应用接口](runtime.md)、[管理接口](admin.md)。
