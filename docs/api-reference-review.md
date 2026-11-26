# cclow 标准接口完整说明（评审版）

## 1. 评审导读与当前范围

本文是 cclow 标准接口完整说明的评审版，面向平台开发者、上游 AI 应用接入方和后台实现者。依据 2026-11-26 的实际代码、OpenAPI 与路由编写，代码基线 520e7bb；不把原型中出现的能力视为已实现接口。

**最新设计方向（2026-11-26）。** 后续已确认应用运行与后台管理分离：`/v1/*` 仅供应用运行，`/admin/v1/*` 由统一管理员管理全部项目；合并原 T/P，移除凭证 `allowed_binding_ids`，保留 Binding 的渠道与路由作用。详见[分离设计评审稿](superpowers/specs/2026-11-26-runtime-admin-boundary-design.md)与[飞书设计文档](https://insi-way.feishu.cn/docx/HAgZdAc5soaflqxQ33xc16prnmh)。该设计尚未实施，本文各接口仍是旧代码基线的事实说明。

当前共有 85 个业务路径、131 个 HTTP method/path 操作，字段字典覆盖 OpenAPI 的 76 个命名类型及其内嵌字段。静态首页/资源、CORS OPTIONS 预检不计入这 131 项。外部输出 Webhook、飞书回调、CLI、MCP、知识检索及模型适配协议另设章节说明。本文不逐一列举 Go 内部函数。

建议先看第 2、3、6、7、10、12、15 章，理解组织关系、标准协议、任务、事件、渠道、配置和调度，再按需要查接口与第 19 章字段字典。第 20 章列出已发现的契约差异和建议评审决策。本轮只整理文档，不因文档评审修改代码行为。

| 能力 | 当前事实 |
| --- | --- |
| 标准传输 | HTTP 命令/查询 + SSE；未开放应用 WebSocket |
| 租户组织 | 一个项目=一个租户；每项目多个 Agent、多个渠道/机器人 |
| 模型归属 | 实际 ModelProfile 仍归项目；平台公共模型尚未实现 |
| 工具与环境 | CLI、脚本、文件、Skill、MCP、外部检索；部署显式启用 local/Docker，Agent 绑定项目环境 |
| 定时/结果 | Cron/interval + 独立 Delivery，可通过飞书/预配置 Webhook 推送 |
| 界面 | 旧配置后台可用；新版后台与调试工作台是模拟原型 |
| 边界 | 无最终用户登录/RBAC、审批产品、知识索引或浏览器自动化；业务权限由 CLI/工具实现 |

本地开发 Base URL 示例为 http://127.0.0.1:8080；正式接入使用部署方提供的 HTTPS Base URL。路径中的大括号是占位参数，不包含在实际 URL。API 当前 v1，SSE 事实 schema_version=1；供应商模型协议与本服务 HTTP API 是两层不同协议。

## 2. 组织关系、身份与生命周期

| 对象 | 定义 | 关系与隔离 |
| --- | --- | --- |
| Tenant / 项目 | 独立 AI 应用的配置与数据边界 | 所有运行时资源归属一个项目；tenant_id 由 Key 或固定渠道注入 |
| ModelProfile | 端点、协议、模型名、秘密引用和预算 | 当前只在项目内可被多个 Agent 复用 |
| Agent | 系统提示词、主/摘要模型、预算及工具选择 | 一个项目多个 Agent；每个 Agent 选择执行环境 |
| Binding | API/Webhook/飞书入口的配置 | 固定默认 Agent；可配置允许的其他 Agent 与输出端点 |
| Conversation | 连续上下文与串行队列 | 固定项目+Binding+Agent；可用外部上下文键解析 |
| Run | 一份输入驱动的持久异步任务 | 同会话 FIFO，不同会话并发；独立于 HTTP/SSE 连接 |
| Operation | 压缩、检查、刷新、重投或处置等管理动作 | 完成表示该管理动作完成，不保证关联 Run/Delivery 已结束 |
| Delivery | 将已产生结果发送给飞书/Webhook | 与 Run 独立状态机；重投不会重新运行 Agent |
| Schedule / Firing | 计划定义 / 某次计划处理记录 | 一次 firing 可创建 Run，也可记录跳过/失败 |
| InputFile / Artifact | 上传输入 / 不可变输出副本 | 按项目及主体/Agent/Binding 作用域鉴权 |
| Secret / AccessKey | 外部系统专用凭证 / 访问本服务的凭证 | 二者不是一回事，不可互换 |

### 2.1 访问身份与 Key

访问 Key 是不透明字符串：服务端解析/查询其绑定的 tenant_id、subject_id、purpose 和允许范围。不要依赖 Key 具有 JWT 结构，也不要从字符串中自行解析租户/用户。当前 subject_type=application，user_id 预留但未落地。轮换 Key 保留 subject_id，因此幂等身份与资源主体不会因换 Key 改变。

| 代号 | purpose | 可访问范围 |
| --- | --- | --- |
| P | platform | /admin/v1/*、/metrics；不能拿平台 Key 直接调用某项目 /v1 业务接口 |
| T | tenant_config | 当前项目配置、计划、诊断、投递及运行时；/v1/config/* 要求不带 Agent/Binding 限制 |
| A | app_runtime | 会话、任务、事件、消息、文件/产物及可见工具摘要；不能管理配置/计划或列举全部 Operations |

运行时 A 的 allowed_agent_ids / allowed_binding_ids：缺省或 null 为不限，显式 [] 为无权限。新签发 T 不允许配置这两种范围。跨租户或不满足作用域的对象查询常返回 404，以免泄露对象存在性；用途不符返回 403。配置 Secret 的用途另有 model/cli/mcp/retrieval/channel/webhook 六类。

### 2.2 会话识别

API 会话可传 external_context_key；数据库按 tenant_id + binding_id + external_context_key 唯一解析，不包含 subject_id。同一个外部键不能在同 Binding 内改绑另一个 Agent。上游如果代多个最终用户调用，需在业务键中编码自己的用户/对话空间，例如 customer:42:chat:918；本核目前不会自动补充最终用户身份。

飞书按私聊/群聊的 chat_id 建上下文；群聊明确 thread_id 单独上下文，普通回复 root_id 不自动拆分。不同 Binding 是不同入口上下文，不提供飞书、Webhook、网页之间自动延续同一任务。一个项目可配置多个飞书 App；同一 App ID 不可跨项目共用。

### 2.3 Run 状态与取消

| 状态 | 含义 | 接入方处理 |
| --- | --- | --- |
| queued | 输入已持久化，尚未获准执行 | 继续观察，不重复提交新输入 |
| running | 模型/任务步骤正在运行 | 显示进度，允许明确取消 |
| waiting_tool | 正在处理工具执行 | 显示工具阶段，允许明确取消 |
| canceling | 已登记取消意图，等待停止/核对 | 继续查询，不能当成已结束 |
| succeeded | 成功终态 | 读取 final_message_ids / artifacts |
| failed | 失败终态 | 读取持久 error，按业务决定是否新任务 |
| canceled | 已确认取消的终态 | 保留既有历史及已经发生的业务效果 |
| needs_attention | 外部工具是否执行/结果无法核对 | 会话阻塞；T 通过 resolutions 核对，不自动重放 |

needs_attention 不是普通终态，服务会阻塞同会话的后续工作。等待核对时间从活跃时长预算中扣除，但不重置已经消耗的模型步数/尝试次数。服务恢复不保证模型计费或外部业务操作恰好一次。

## 3. HTTP 通用协议与接入约定

### 3.1 编码、媒体类型与版本

业务 JSON 使用 UTF-8。普通写请求为 application/json；配置/会话/计划 PATCH 为 application/merge-patch+json；文件上传为 multipart/form-data；SSE 为 text/event-stream；二进制下载使用对象 MIME；metrics 为 Prometheus 文本。普通成功 JSON 直接返回对象或分页对象，没有统一的 code/data 外壳。

PATCH 参照 JSON Merge Patch：未传字段保持，null 删除可选项，对象递归合并，数组整体替换。会话 PATCH 的 null 另有显式规则。字段被删除后仍须通过最终配置校验，所以不能用 null 绕过必填/依赖约束。协议来源：RFC 7396，https://www.rfc-editor.org/rfc/rfc7396 。

### 3.2 请求头与响应头

| 头 | 方向 | 约定 |
| --- | --- | --- |
| Authorization: Bearer <key> | 请求 | 普通业务 API 必需；公共健康/契约和渠道 ingress 例外 |
| Content-Type | 请求 | 必须与操作支持的媒体类型一致，不接受用 text/plain 冒充 JSON |
| Idempotency-Key | 写请求 | 1–256 个 [A-Za-z0-9_.:-]；重试同一逻辑写入保留原键与原载荷 |
| If-Match | 条件写请求 | 携带上次 GET 的完整 ETag；缺失通常 428，失配通常 412 |
| If-None-Match | 条件读请求 | 只在实现实体协商的接口生效；相同实体返回 304 |
| X-Request-ID | 双向 | 可提交 1–128 个安全字符；不合法则服务生成；响应始终返回 |
| ETag | 响应 | 实体/配置版本校验值；必须当作不透明整体保存 |
| Location | 创建/异步响应 | 后续资源 URL；不是所有 201/202 都具有，逐项看实际响应 |
| Idempotency-Replayed: true | 响应 | 命中已有请求结果时返回；不能据缺失推断发生重复操作 |
| Retry-After | 429 响应 | 本服务容量 429 当前提示 1 秒；不代表业务一定在一秒后可运行 |
| Cache-Control: no-store | 响应 | 默认禁止中间缓存，不妨碍显式 ETag 协商 |
| Last-Event-ID | 事件请求 | 仅事件/SSE 使用的排他恢复边界，不是 HTTP 实体 ETag |

ETag 有三种常见格式：通用实体为内容摘要；配置资源为 "vN"；Schedule 为 "sN-gM"，包含版本和动态调度代数。不能把配置 vN 用到 Run/会话的 If-Match，也不要自己拼接版本。

### 3.3 幂等、语义去重与安全重试

标准幂等作用域包含稳定主体、租户和操作；同键同载荷重放原响应，同键不同载荷返回 409。请求结果保留到显式清理，不承诺固定短 TTL。source_request_id 是业务输入的语义标识，与 HTTP 幂等键作用不同；建议都稳定生成并保存。渠道按绑定和消息/协议事件去重。网络超时后先按原幂等键重试或查询，不能因没有收到响应就生成新键。

当前撤销 Key 和配置 validations 存在实现差异，见第 20 章；不要把“所有 POST 都具备完全相同的幂等缓存”当成已实现保证。外部 CLI/MCP 发生未知结果时尤其不能自动重跑。

### 3.4 分页

普通分页请求 limit 默认 20、范围 1–100，响应通常 {items,has_more,next_cursor}；next_cursor 可能省略。游标应原样保存，不跨租户、接口或过滤条件复用。持久事件改用 next_after_event_id；工具日志改用 next_offset。Agent catalog 和当前 Key 列表是一次返回集合的例外；MCP 工具缓存游标绑定缓存修订。

```json
{
  "items": [],
  "has_more": false
}
```

### 3.5 错误格式

HTTP 失败使用 application/problem+json，遵循 RFC 9457 的 Problem Details，并扩展 code、request_id、retryable、stage。持久 Run.error 等使用 Error（message/status），与 HTTP Problem（detail/status）不是同一对象。来源：https://www.rfc-editor.org/rfc/rfc9457 。

```json
{
  "type": "urn:cclow:problem:invalid_event_cursor",
  "title": "Bad Request",
  "status": 400,
  "detail": "event cursor belongs to another conversation or is malformed",
  "code": "INVALID_EVENT_CURSOR",
  "request_id": "req_example",
  "retryable": false
}
```

| HTTP | 含义 | 处理 |
| --- | --- | --- |
| 400 | 字段/枚举/引用/游标不合法 | 修正请求，不盲重试 |
| 401 | Key 缺失或失效 | 检查 Key；含 WWW-Authenticate |
| 403 | 用途或渠道认证/Origin 不允许 | 检查凭证用途与入口 |
| 404 | 对象不存在或不可见 | 检查项目/Agent/Binding 范围 |
| 405 | 方法不支持 | 核对 method/path |
| 409 | 状态/依赖/幂等冲突 | 读取当前对象，判断下一动作 |
| 412 / 428 | 版本失配 / 缺少条件头 | 重新 GET、人工/业务合并后重试 |
| 413 / 415 | 载荷太大 / 媒体类型不支持 | 修正内容或上传方式 |
| 416 | 产物 Range 不可满足 | 修正单段 Range |
| 429 | 共享或项目容量达到上限 | 按 Retry-After 退避，不无限排队 |
| 500 / 502 / 503 | 内部/外部依赖/管理存储不可用 | 结合 retryable 与任务持久状态处理 |

### 3.6 限额、CORS 与长连接

常规 JSON 上限 1 MiB；输入文字总计 256 KiB；单个上传/产物 20 MiB；输入块 1–32 个；metadata 16 KiB。服务还有共享容量与项目限额，实际值读取 /v1/info，不把文档默认值当成固定部署值。默认平台活跃 Run=20、排队 Run=1000、检查并发=2。

跨 Origin 浏览器请求必须进入 cors_origins 精确白名单；当前不支持 Cookie 身份和通配符 Origin。允许 Authorization、Content-Type、Idempotency-Key、If-Match、If-None-Match、Last-Event-ID、X-Request-ID、ngrok-skip-browser-warning；预检方法 GET/POST/PATCH/DELETE/OPTIONS。当前跨域自定义 Range/If-Range 未列入允许头，是需评审的下载限制。

SSE 代理关闭缓冲/缓存，读取超时给约 10 秒心跳留余量；优先同源和 HTTP/2。浏览器 fetch 可以携带 Bearer；不要把 Key 放进 URL。SSE 原始帧语法依据 HTML 标准：https://html.spec.whatwg.org/multipage/server-sent-events.html 。

## 4. 服务发现与运维接口

#### GET /healthz

作用：探测 HTTP 进程是否存活；不检查模型或数据库。

鉴权：公开，无 Bearer；仍建议按部署保护运维入口

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 status:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /readyz

作用：探测 MySQL 是否可用；数据库探测超时 2 秒，不代表全部外部依赖已配置。

鉴权：公开，无 Bearer；仍建议按部署保护运维入口

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 status:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /openapi.json

作用：获取与二进制一同发布的 OpenAPI 3.1 JSON 契约。

鉴权：公开，无 Bearer；仍建议按部署保护运维入口

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/info

作用：读取当前 API/事件版本、功能集合及项目生效限额，供接入端做能力发现。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Info |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/catalog/agents

作用：列出当前凭证实际可调用的 Agent 和对应 Binding；不是可编辑的 Agent 配置列表。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Agent>, has_more:boolean, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/catalog/agents/{agent_id}

作用：读取一个可调用 Agent 的摘要、允许 Binding、输入类型和预算。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| agent_id | 路径 | 必填 | string；Agent ID；创建会话/计划时可使用渠道默认值 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Agent |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /metrics

作用：读取平台级 Prometheus 文本状态计数，只有 status 标签，不暴露租户/输入内容。

鉴权：P（platform）

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | text/plain / string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

## 5. 会话与历史接口

#### POST /v1/conversations

作用：创建会话，或按外部会话标识解析已有会话；固定 Binding 和 Agent。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：必需。application/json；类型 CreateConversation；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Conversation |

行为与边界：唯一解析键为 tenant_id + binding_id + external_context_key；不包含 subject_id。多个最终用户共用服务 Key 时，上游必须自行为外部会话标识加用户/业务隔离前缀。已有外部上下文绑定另一个 Agent 时返回 CONVERSATION_BINDING_CONFLICT。仅允许 kind=api 的 Binding。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations

作用：分页查询当前凭证可见的会话，供会话列表、历史入口使用。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |
| status | 查询 | 可选 | string；当前状态，取值和迁移见对应章节 |
| external_context_key | 查询 | 可选 | string；调用方外部会话标识，最多 512 字节；在租户+Binding 下解析同一会话 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ConversationPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}

作用：读取会话元数据、状态和版本化 ETag。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Conversation |
| 304 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/conversations/{conversation_id}

作用：修改标题/业务 metadata，或归档/恢复 active；不支持更换既有会话的 Agent。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 ConversationPatch；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Conversation |

行为与边界：title=null 清空标题，metadata=null 清空 metadata，status=null 被拒绝；If-Match 使用会话实体 ETag，不是配置版本 vN。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}/messages

作用：按消息序号升序分页读取已提交完整消息，不返回尚未提交的 token delta。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / MessagePage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}/snapshot

作用：获得一致性快照：最近消息、待执行任务和同一事务观察到的事件边界。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Snapshot |

行为与边界：messages 是最近 limit 条，不是全部历史；pending_runs 当前最多 100 条。严谨恢复全部任务时应同时分页查询 /v1/runs。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 5.1 创建会话示例

```json
{
  "binding_id": "web",
  "agent_id": "assistant",
  "external_context_key": "customer:42:chat:918",
  "title": "文档问答",
  "metadata": {
    "source": "docs-site"
  }
}
```

接入方保存返回的 id 作为 conversation_id。新话题创建新外部键或省略外部键创建新会话；继续同一话题复用同一会话。原会话不可通过 PATCH 更换 Agent，需要创建新会话。

## 6. 任务提交、查询与取消接口

#### POST /v1/conversations/{conversation_id}/runs

作用：把一份新输入可靠接收为异步 Run；202 返回时已持久化，尚不代表推理已开始或完成。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：必需。application/json；类型 CreateRun；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Run |

行为与边界：同一会话 FIFO 执行，后续输入在正式接纳前不混入上一任务上下文。配置在提交时固定；秘密值在实际调用时解析。可指定的 delivery_endpoint_id 必须是 Binding 允许的预配置端点。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/runs

作用：分页查询当前凭证可见任务，可按会话、状态、Binding、Agent 过滤。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| conversation_id | 查询 | 可选 | string；持久会话 ID |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |
| status | 查询 | 可选 | string；当前状态，取值和迁移见对应章节 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / RunPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/runs/{run_id}

作用：读取一个任务的当前状态、用量、产物和最终消息 ID。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Run |
| 304 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/runs/{run_id}/cancellations

作用：登记持久取消意图；执行器异步停止，不谎称已发生的外部副作用回滚。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：可省略。application/json；{}，不接受其他字段

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Run |

行为与边界：请求体可省略或为 {}；若为 needs_attention，取消只登记意图，需要显式核对/终止后才结束。断开 HTTP/SSE 连接不会代替此接口。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 6.1 输入示例

```json
{
  "source_request_id": "msg-order-918-001",
  "input": {
    "content": [
      {
        "type": "text",
        "text": "检索部署文档，解释如何配置飞书机器人。"
      }
    ]
  },
  "metadata": {
    "caller": "docs-site"
  }
}
```

任务不接受客户端直接指定系统提示词、任意模型/工具列表、宿主路径或任意回调 URL；这些来自项目 Agent/Binding 配置。上游可通过创建不同 Agent 承接不同业务能力。

## 7. 事件查询与 SSE 协议

#### GET /v1/conversations/{conversation_id}/events

作用：从排他游标开始分页补取已持久化的会话事实事件。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| after_event_id | 查询 | 可选 | string；SSE/事件重放的排他起始边界 |
| Last-Event-ID | 请求头 | 可选 | string；最后成功处理的持久事件 ID；恢复从其后开始 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / EventPage |

行为与边界：返回 EventPage.next_after_event_id，不使用普通 next_cursor；同样支持 Last-Event-ID，虽然当前 OpenAPI 的该操作参数表未列出。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}/events/stream

作用：从历史边界重放事实，并保持 SSE 连接接收实时事实和尽力推送的回答片段。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| after_event_id | 查询 | 可选 | string；SSE/事件重放的排他起始边界 |
| Last-Event-ID | 请求头 | 可选 | string；最后成功处理的持久事件 ID；恢复从其后开始 |
| Accept | 请求头 | 可选 | string；建议 text/event-stream；固定 "text/event-stream" |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | text/event-stream / string |

行为与边界：流建立前失败返回 problem JSON；建立后用 stream.error 控制帧。持久事件按会话有序，delta 与事实之间不承诺全局有序。约 10 秒一次注释心跳，任务完成后会话连接保持。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 7.1 帧结构与类型

```text
event: stream.ready
data: {"conversation_id":"conv_example","after_event_id":"conv_example:7"}

id: conv_example:8
event: message.committed
data: {"schema_version":1,"id":"conv_example:8","type":"message.committed","tenant_id":"docs","conversation_id":"conv_example","run_id":"run_example","seq":"8","occurred_at":"2026-11-26T06:00:00Z","data":{"id":"msg_example","conversation_id":"conv_example","run_id":"run_example","role":"assistant","seq":"8","content":[{"type":"text","text":"完整回答"}],"created_at":"2026-11-26T06:00:00Z"}}

event: assistant.delta
data: {"type":"assistant.delta","conversation_id":"conv_example","run_id":"run_example","attempt_id":"attempt_example","message_id":"msg_next","delta_index":0,"text":"下一片段"}
```

帧由空行结束；LF/CRLF/CR 都可解析，UTF-8 字符允许跨网络块拆分。持久事件的 SSE id 等于 JSON id，SSE event 等于 JSON type。瞬态 delta 和 stream 控制帧不带持久 id。一个会话流可包含多个 Run，按 run_id 分流展示。

| 类型 | 持久 | 载荷含义 |
| --- | --- | --- |
| run.queued / run.started / run.status_changed | 是 | 任务入队、开始、状态/取消意图变化 |
| message.committed | 是 | data 是完整 Message；覆盖对应临时文本 |
| input.admitted | 是 | 输入正式进入模型历史 |
| tool.invocation_started / tool.invocation_finished | 是 | 工具调用开始/结束，标识及结果 |
| context.compacted | 是 | 压缩检查点及覆盖范围 |
| run.completed / run.failed / run.canceled / run.needs_attention | 是 | 任务结果、final_message_ids 和 error；completed 对应 Run.status=succeeded |
| conversation.updated / run.resolved / delivery.status_changed | 是 | 会话/处置/投递事实 |
| assistant.delta | 否 | 直接为 AssistantDelta，不再包 Event.data |
| stream.ready / stream.error | 否 | 连接起始边界 / RECONNECT_REQUIRED 恢复指令 |
| : 注释心跳 | 否 | 保持连接；不产生业务事件 |

### 7.2 恢复与一致性

界面恢复：加载 snapshot 并应用其中消息/待执行任务，然后从 last_event_id 订阅；历史消息用 /messages 分页补齐。审计消费者恢复：从自己最后成功处理的持久事件游标重放，成功消费后再保存游标；不能跳到新快照边界冒充中间事件已处理。相同事件可能重放，按 id 去重。

Last-Event-ID 和 after_event_id 是等价的排他游标，同时提供须完全一致；另一会话、负数/格式错误或超前游标返回 INVALID_EVENT_CURSOR。seq 以十进制字符串传输，JS 使用 BigInt。delta 按 message_id + attempt_id + delta_index 去重；新 attempt 替换旧临时内容，缺片段时等待最终完整消息。

原生 EventSource 的 lastEventId 可能继承上一个持久 ID，不能只凭该属性把 delta 认成持久事件；当前 fetch 原始帧解析器按显式 ID 处理。瞬态片段不持久化，断线可能失去字符级进度，但已提交结果可恢复。

### 7.3 错误与连接生命周期

HTTP 400/401/403/404 等在流建立前返回 Problem；流建立后无法再返回另一份 JSON 错误，使用 stream.error 或关闭连接。stream.error 不等于 Run 失败。网络/408/429/5xx 可退避重连，其他 4xx 应先纠正请求。当前网页采用 1/2/4/8/10 秒封顶，稳定至少 10 秒才重置失败计数。

页面关闭、AbortController 或 reader.cancel 只终止观察，不取消 Run；明确停止任务调用 HTTP cancellations。解析/消费异常要取消 reader 再释放锁，避免留下旧订阅。任务完成后 SSE 仍保持，因为订阅对象是会话。完整 curl 流程见仓库 docs/http-sse-integration.md。

## 8. 上下文压缩与异步 Operation 接口

自动压缩由 Agent.context 预算触发；手动压缩通过下列接口排入同一会话队列。压缩保留近期完整消息/工具组并生成检查点，原始历史不删除；token 计数当前是保守估算，可替换 TokenCounter。摘要模型可使用同项目其他 ModelProfile。

#### POST /v1/conversations/{conversation_id}/compactions

作用：向会话 FIFO 队列提交一个显式摘要检查点，返回可查询的 Operation。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：必需。application/json；类型 CreateCompaction；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

行为与边界：请求 JSON 至少 {}；压缩是会话队列内维护任务，不新增一条普通聊天输入或最终回答，不删除原始消息。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}/compactions

作用：分页读取已提交的摘要检查点及覆盖边界；原始消息不会删除。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / CompactionPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/conversations/{conversation_id}/compactions/{compaction_id}

作用：读取指定检查点摘要、覆盖范围、模型尝试和用量。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| conversation_id | 路径 | 必填 | string；持久会话 ID |
| compaction_id | 路径 | 必填 | string；不可变上下文压缩检查点 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Compaction |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/operations

作用：查询可见的异步管理/维护操作列表；当前仅 tenant_config 可列举。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| kind | 查询 | 可选 | string；操作/渠道/产物种类，详见对应对象 |
| status | 查询 | 可选 | string；当前状态，取值和迁移见对应章节 |
| target_ref | 查询 | 可选 | string；按目标对象引用过滤，语义依 Operation kind |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / OperationPage |

行为与边界：普通 A Key 可单读自己可见的运行时 Operation，但当前不能列举 /v1/operations；资源检查/刷新类操作只供无限制 T。target_ref 的实际含义依 kind：压缩常为会话，重投为 Delivery，检查/刷新为资源引用。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/operations/{operation_id}

作用：轮询操作状态与 result；资源检查/Skill 刷新还要求无限制 tenant_config。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| operation_id | 路径 | 必填 | string；异步管理/维护操作 ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Operation |
| 304 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/operations/{operation_id}/cancellations

作用：取消可取消的压缩或检查/刷新操作；其他 kind 返回不支持取消的冲突。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| operation_id | 路径 | 必填 | string；异步管理/维护操作 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：可省略。application/json；{}，不接受其他字段

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

行为与边界：支持 compaction、resource_check、skill_refresh；其他 kind 返回 OPERATION_NOT_CANCELLABLE。已完成处置或已经发生的发送不能通过这里回滚。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

| Operation kind | 目标与结果 | 取消 |
| --- | --- | --- |
| compaction | target_ref 为会话；result 指向摘要检查点 | 支持，走同一会话队列的取消逻辑 |
| resource_check | 模型/环境/MCP/检索/渠道资源检查 | 支持；只允许无限制 T 查询/取消 |
| skill_refresh | 受管理 Skill 内容版本刷新 | 支持；只允许无限制 T 查询/取消 |
| resolution | 未知工具结果处置决定，提交时常已 succeeded | 不提供回滚已提交决定 |
| 结果重投操作 | 重投安排与 Delivery 相关；以实际 kind/result 为准 | 不通过 Operation 无条件撤回已发送消息 |

不是每个 Operation 都包含一个真正的 Run；不适用的运行时关联字段可能为空字符串。接入方应按 kind 理解 result，不把 Operation 当作另一份聊天任务。

## 9. 输入文件与产物接口

输入文件来自上传，产物来自执行输出的不可变副本。任务中自动生成脚本不需要事先上传脚本；Agent 使用工作区写文件再执行。两种公开文件接口都不接受宿主绝对路径。

#### GET /v1/artifacts

作用：分页查询可见产物，可按会话、Run、MIME 类型、Binding、Agent 过滤。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| conversation_id | 查询 | 可选 | string；持久会话 ID |
| run_id | 查询 | 可选 | string；后台任务 Run ID |
| media_type | 查询 | 可选 | string；内容 MIME 类型 |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ArtifactPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/artifacts/{artifact_id}

作用：读取不可变产物元数据及摘要，不返回宿主机文件路径。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| artifact_id | 路径 | 必填 | string；不可变产物 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Artifact |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/artifacts/{artifact_id}/content

作用：鉴权下载不可变产物字节；支持 ETag、单段 Range 和 If-Range。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| artifact_id | 路径 | 必填 | string；不可变产物 ID |
| Range | 请求头 | 可选 | string；单段 bytes 范围，如 bytes=0-1023 |
| If-Range | 请求头 | 可选 | string；仅与产物 SHA-256 ETag 完全匹配时采用 Range |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/octet-stream / string |
| 206 | application/octet-stream / string |
| 304 | 无响应体 |

行为与边界：只支持一个 bytes Range；多段/越界返回 416 并附 Content-Range: bytes */size。If-Range 不匹配时返回完整 200；If-None-Match 命中返回 304。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/files

作用：通过 multipart 上传单个不可变输入文件；先预留容量，再发布字节，201 只返回 ready 文件。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

| 请求体字段 | 类型 | Schema 必填 | 定义/约束 |
| --- | --- | --- | --- |
| file | string | 是 | multipart 的单个带文件名二进制字段，最多 20 MiB；编码 "binary" |
| binding_id | string | 否 | 接入渠道绑定 ID |
| agent_id | string | 否 | Agent ID；创建会话/计划时可使用渠道默认值 |

请求体：必需。multipart/form-data；字段如下

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / InputFile |

行为与边界：文件字段只能 file，另外最多 binding_id/agent_id。只有 agent_id 没 binding_id 会拒绝；media_type 根据字节嗅探，filename 会安全化。429 不发布 blob；uploading 占用预留，原键/文件名/内容可继续上传。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/files

作用：分页列出可见 ready 文件与 uploading 预留项。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<InputFile>, has_more:boolean, next_cursor:string |

行为与边界：无显式共享范围时由上传主体和无限制 T 访问；指定 Binding/Agent 后受其作用域保护。当前 handler 也传递通用 agent_id/binding_id 过滤，但 OpenAPI 文件列表未完整声明。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/files/{file_id}

作用：读取输入文件元数据，支持实体 ETag/If-None-Match。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| file_id | 路径 | 必填 | string；上传输入文件 ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / InputFile |
| 304 | 实体 ETag 命中；无响应体（当前 OpenAPI 未列出） |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/files/{file_id}

作用：删除未被历史任务/未退休计划引用的文件元数据，或取消上传预留；不是 blob 物理清理。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| file_id | 路径 | 必填 | string；上传输入文件 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

行为与边界：任务或未退休计划引用时拒绝删除；逻辑删除不自动回收底层 blob。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/files/{file_id}/content

作用：下载 ready 输入文件原始字节；当前不实现产物下载接口那套 Range 语义。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| file_id | 路径 | 必填 | string；上传输入文件 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/octet-stream / string |

行为与边界：仅 ready 可下载，uploading 返回 FILE_NOT_READY；返回 Content-Disposition、ETag、nosniff。当前不处理 If-None-Match/Range，勿与产物接口混用。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 9.1 带文件的任务输入

```json
{
  "source_request_id": "msg-with-file-001",
  "input": {
    "content": [
      {
        "type": "text",
        "text": "阅读附件，整理部署要点。"
      },
      {
        "type": "file_ref",
        "file_id": "file_example"
      }
    ]
  }
}
```

模型接收逻辑文件引用，不会把整份文件自动塞进上下文。工具通过只读 inputs/file_id 路径访问；Docker shell 可见 /inputs/file_id。每会话累计引用文件数有约束，已接纳历史/排队输入与计划引用会限制删除。公开文件、产物、工作区和容器当前不自动物理清理。

## 10. Webhook 与飞书入站协议

#### POST /ingress/v1/webhooks/{binding_id}/events

作用：接收签名的标准渠道输入，解析外部上下文并持久创建/复用 Run。

鉴权：渠道专用鉴权，见入站协议；不使用平台/应用 Bearer Key

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| binding_id | 路径 | 必填 | string；接入渠道绑定 ID |
| X-Cclow-Event-Id | 请求头 | 必填 | string；协议事件 ID，必须等于请求体 source_request_id |
| X-Cclow-Timestamp | 请求头 | 必填 | string；UTC Unix 秒数字符串，允许偏差 300 秒 |
| X-Cclow-Key-Id | 请求头 | 必填 | string；配置中选择签名秘密引用的公开标识 |
| X-Cclow-Signature | 请求头 | 必填 | string；v1= 前缀加 HMAC-SHA256 十六进制签名 |

请求体：必需。application/json；类型 WebhookEnvelope；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Run |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /ingress/v1/feishu/{binding_id}/events

作用：处理飞书回调地址校验和 v2 消息事件；同步返回供应商 ACK，异步执行并回复。

鉴权：渠道专用鉴权，见入站协议；不使用平台/应用 Bearer Key

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| binding_id | 路径 | 必填 | string；接入渠道绑定 ID |
| X-Lark-Request-Timestamp | 请求头 | 可选 | string；飞书签名 Unix 秒时间戳；加密正式事件必须验证 |
| X-Lark-Request-Nonce | 请求头 | 可选 | string；飞书签名随机串 |
| X-Lark-Signature | 请求头 | 可选 | string；飞书 SHA-256 签名，加密正式事件要求提供 |

请求体：必需。application/json；按渠道原生事件结构，见该协议章节

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object \| object |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 10.1 标准 Webhook 信封与签名

```json
{
  "source_request_id": "evt_order_1001",
  "conversation_key": "customer:42:inspection",
  "input": {
    "content": [
      {
        "type": "text",
        "text": "检查服务运行状态并生成报告。"
      }
    ]
  },
  "metadata": {
    "source": "inspection-system"
  }
}
```

Binding 在平台上唯一定位入站租户/Agent，调用方不能覆写 tenant_id、模型、系统提示词或任意回调 URL。协议事件头 X-Cclow-Event-Id 必须等于 source_request_id，输入原始 JSON 字节参与签名，修改空格/排序后必须重新签名。

```text
signing_bytes = UTF8("cclow-ingress-v1\n" + timestamp + "\n" + binding_id + "\n" + event_id + "\n") + raw_body
signature = "v1=" + HEX_LOWER(HMAC_SHA256(secret, signing_bytes))
```

上式 \n 表示真实换行字节，不是两个字符。timestamp 为 Unix 秒；服务器允许正负 300 秒。X-Cclow-Key-Id 在 Binding.webhook.keys 中选择 secret 引用。event_id 最长 256 字节；会话键最长 512 字节。鉴权失败返回 403 CHANNEL_AUTH_FAILED；事件头与请求体不符返回 EVENT_ID_MISMATCH。响应 202 为持久 Run，而不是立刻回答。

### 10.2 飞书回调

当前支持企业自建应用机器人 im.message.receive_v1 文本事件，不是群自定义 Webhook 机器人协议。先在飞书配置机器人能力、事件订阅/消息权限、发布安装，再把回调地址指向 /ingress/v1/feishu/{binding_id}/events。当前为 HTTP 回调接入，没有实现飞书长连接事件接收。

```json
{
  "type": "url_verification",
  "token": "<verification-token>",
  "challenge": "<challenge>"
}
```

地址校验验证 token 后同步返回 {"challenge":"<challenge>"}。正式处理或忽略事件同步返回 {"code":0}，后续回答经独立 Delivery 发送；这里不是本服务普通 JSON 成功外壳。非用户消息、非 text 消息、未配置允许的群消息会被忽略，避免机器人互相触发。

```json
{
  "schema": "2.0",
  "header": {
    "event_id": "<event-id>",
    "event_type": "im.message.receive_v1",
    "app_id": "<app-id>",
    "tenant_key": "<feishu-tenant-key>",
    "token": "<verification-token>"
  },
  "event": {
    "sender": {
      "sender_type": "user",
      "sender_id": {
        "open_id": "<user-open-id>"
      }
    },
    "message": {
      "message_id": "<message-id>",
      "chat_id": "<chat-id>",
      "chat_type": "p2p",
      "message_type": "text",
      "content": "{\"text\":\"你好\"}"
    }
  }
}
```

配置 Encrypt Key 时，请求体为 {"encrypt":"<base64>"}，正式事件必须带 X-Lark-Request-Timestamp、X-Lark-Request-Nonce、X-Lark-Signature；签名为 SHA256(timestamp + nonce + encrypt_key + 原始请求体) 的十六进制。按 SHA256(encrypt_key) 派生 AES-256 key，取密文字节首 16 字节为 IV，AES-CBC 解密并检查填充。challenge 分支以 Verification Token 校验；正式事件同时检查 app_id 和可选 tenant_key。描述的是当前适配器接受方式，不能代替飞书全部事件协议。

私聊/群聊按 chat_id 保持上下文，群明确 thread_id 另建上下文；默认 group_policy=mention，需要 Bot Open ID 验证 @。事件去重同时考虑协议事件与语义 message_id：相同消息即使收到另一个事件信封，也不应创建第二条输入。一个飞书 App ID 只能属于一个项目，同项目可以多个 Binding 复用，但不跨项目复用。

## 11. 结果投递与出站 Webhook 协议

#### GET /v1/deliveries

作用：查询独立结果投递任务，不等同于 Agent Run。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 查询 | 可选 | string；后台任务 Run ID |
| status | 查询 | 可选 | string；当前状态，取值和迁移见对应章节 |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |
| endpoint_id | 查询 | 可选 | string；预配置的输出端点 ID |
| conversation_id | 查询 | 可选 | string；持久会话 ID |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / DeliveryPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/deliveries/{delivery_id}

作用：读取投递状态、分段进度、目标摘要、错误及远端消息 ID。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| delivery_id | 路径 | 必填 | string；一次独立结果投递 ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Delivery |
| 304 | 实体 ETag 命中；无响应体（当前 OpenAPI 未列出） |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/deliveries/{delivery_id}/attempts

作用：分页查询一次结果投递的实际发送尝试，排查失败和重试。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| delivery_id | 路径 | 必填 | string；一次独立结果投递 ID |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / DeliveryAttemptPage |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/deliveries/{delivery_id}/redeliveries

作用：重新安排原始结果事件的发送；不重新运行 Agent，不重新执行 CLI。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| delivery_id | 路径 | 必填 | string；一次独立结果投递 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最短 1；最长 256 |

请求体：可省略。application/json；{}，不接受其他字段

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

行为与边界：请求体可省略或为 {}。返回 Operation 只表示重新安排发送，查询 Delivery/attempts 才能判断远端接收。整体至少一次，接收端应按 event_id 去重。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 11.1 投递语义与状态

Run 产生成功/失败/取消/待核对结果时，同一数据库事务写入独立 Delivery，再由发送 worker 处理。Run 已完成不代表通知已送达；Delivery 失败也不代表要重新执行业务。当前有 pending/retry/delivered/failed/blocked 等状态，以实际响应为准；凭证不可用等情况可能 blocked。

飞书有原消息时回复原消息；定时/手动无原消息时使用 default_chat_id。长文字按最多 10000 UTF-8 字节分段，同一段保持稳定 UUID，确认成功后推进游标。供应商去重窗口有限，整体仍是至少一次投递。

### 11.2 出站 Webhook 载荷

```json
{
  "schema_version": 1,
  "event_id": "evt_outcome_example",
  "type": "run.completed",
  "occurred_at": "2026-11-26T06:00:00Z",
  "tenant_id": "docs",
  "conversation_id": "conv_example",
  "run_id": "run_example",
  "data": {
    "status": "succeeded",
    "text": "巡检完成，服务正常。",
    "final_message_ids": [
      "msg_example"
    ],
    "artifact_ids": [],
    "error": null
  }
}
```

出站载荷有 event_id，不是会话事件信封中的 id=conversation_id:seq。接收端按 event_id 去重，在可靠接收后尽快返回任意 2xx；响应体不参与业务处理。输出目标只来自已配置 WebhookEndpoint，不接受 Run 输入中任意 URL。

```text
signing_bytes = UTF8(timestamp + "." + event_id + ".") + raw_body
signature = "v1=" + HEX_LOWER(HMAC_SHA256(secret, signing_bytes))
```

出站头同样有 X-Cclow-Event-Id、X-Cclow-Timestamp、X-Cclow-Key-Id、X-Cclow-Signature，但签名字节与入站不同，不能混用验签函数。408/429/5xx 或无法确认接收的网络错误会重试，其他非 2xx 通常失败；Retry-After 采用秒数或 HTTP 日期，最长计入 300 秒；不跟随重定向，发送超时 15 秒。

## 12. 项目配置资源接口

以下 11 类资源分别具备完整 CRUD，共 55 个操作。配置按项目隔离；P 只能管理项目及 Key，不能替代 T 直接编辑 /v1/config/*。每次成功修改产生新 revision/version，读取响应平铺配置字段与 id/tenant_id/revision_id/version/retired/created_at/updated_at，不是把配置包在 configuration 字段里。

POST 可显式提供 id，缺省时按当前稳定主体、集合和幂等键派生 ID。PATCH/DELETE 先 GET 取 ETag，使用 If-Match 和 Idempotency-Key；PATCH 为 Merge Patch，读取字段如 tenant_id/revision_id/version 不应原样带回写请求。DELETE 是退休资源并校验引用，不自动销毁旧任务历史。写入前会检查整个配置快照与秘密所有权。

### 12.1 模型服务

ModelProfile 保存 protocol/endpoint/model_id/api_key_env、token 预算和参数。官方 Responses 选 openai_responses，兼容 Chat Completions 选 openai_chat；不同协议不能只换模型名。api_key_env 为 secret:ID 或部署登记的环境变量引用。当前模型归项目，无平台公共模型选择 API。

创建/修改字段类型：ModelProfileWrite；读取对象：ModelProfile。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/model-profiles

作用：创建本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 ModelProfileWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / ModelProfile |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/model-profiles

作用：分页列出本项目的模型服务配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ModelProfile>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/model-profiles/{resource_id}

作用：读取详情本项目的模型服务配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ModelProfile |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/model-profiles/{resource_id}

作用：合并更新本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 ModelProfileWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ModelProfile |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/model-profiles/{resource_id}

作用：退休本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.2 加密秘密

创建需要 purpose 和 value；数据库 AES-GCM 加密，主密钥由部署持久保存。读取返回 mask，不回显 value；更新秘密值有版本，实际调用时记录版本。不通过此接口保存访问本服务的 A/T Key。

创建/修改字段类型：SecretWrite；读取对象：Secret。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/secrets

作用：创建本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 SecretWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Secret |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/secrets

作用：分页列出本项目的加密秘密配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Secret>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/secrets/{resource_id}

作用：读取详情本项目的加密秘密配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Secret |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/secrets/{resource_id}

作用：合并更新本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 SecretWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Secret |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/secrets/{resource_id}

作用：退休本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.3 执行环境

driver=docker/local；部署管理员启用可用模式，项目再选择。Docker 需要摘要固定镜像，默认 network=none/内存256MiB/CPU1000/PIDs64/超时120秒；local 仅支持主机进程，不支持 image/network/UID/GID/CPU/内存/PIDs/mounts，不能当成租户安全沙箱。无 Docker 时不会自动回退 local。

创建/修改字段类型：EnvironmentWrite；读取对象：Environment。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/environments

作用：创建本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 EnvironmentWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Environment |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/environments

作用：分页列出本项目的执行环境配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Environment>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/environments/{resource_id}

作用：读取详情本项目的执行环境配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Environment |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/environments/{resource_id}

作用：合并更新本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 EnvironmentWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Environment |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/environments/{resource_id}

作用：退休本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.4 CLI 绑定

command 是 argv 数组，首项为所选环境中的绝对可执行路径，例如 /usr/local/bin/lark-cli；environment_id 指定执行环境。可挂专用 env_refs 和 Docker mounts，不能继承整套 Core/数据库/模型秘密。local 使用服务管理的项目/会话目录和独立 HOME/XDG。

创建/修改字段类型：CLIBindingWrite；读取对象：CLIBinding。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/cli-bindings

作用：创建本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CLIBindingWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / CLIBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/cli-bindings

作用：分页列出本项目的CLI 绑定配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<CLIBinding>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/cli-bindings/{resource_id}

作用：读取详情本项目的CLI 绑定配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / CLIBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/cli-bindings/{resource_id}

作用：合并更新本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 CLIBindingWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / CLIBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/cli-bindings/{resource_id}

作用：退休本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.5 Skill 包

API 只登记服务端已经存在的 Skill 包路径，不是上传脚本接口。路径位于 data_root/tenant-resources/SHA256(tenant_id) 内的受管理相对目录，拒绝软链接逃逸；GET/list 隐藏 path，返回 source=managed、内容版本和文件清单。刷新只做内容快照，执行包中代码必须经过执行工具。

创建/修改字段类型：SkillWrite；读取对象：Skill。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/skills

作用：创建本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 SkillWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Skill |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/skills

作用：分页列出本项目的Skill 包配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Skill>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/skills/{resource_id}

作用：读取详情本项目的Skill 包配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Skill |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/skills/{resource_id}

作用：合并更新本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 SkillWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Skill |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/skills/{resource_id}

作用：退休本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.6 MCP 服务

transport=http 使用 Streamable HTTP；transport=stdio 使用 command + execution。允许工具、资源 URI、prompt 名称独立管理。allowed_tools 在运行配置中省略为全部、[] 为无，但当前 OpenAPI 写 Schema 将该字段列为必填，建议明确填写并评审统一。

创建/修改字段类型：MCPServerWrite；读取对象：MCPServer。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/mcp-servers

作用：创建本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 MCPServerWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / MCPServer |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/mcp-servers

作用：分页列出本项目的MCP 服务配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<MCPServer>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/mcp-servers/{resource_id}

作用：读取详情本项目的MCP 服务配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / MCPServer |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/mcp-servers/{resource_id}

作用：合并更新本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 MCPServerWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / MCPServer |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/mcp-servers/{resource_id}

作用：退休本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.7 知识检索来源

只配置外部只读检索接口，非知识库上传/索引。endpoint/source_ids 必需；top_k 默认8、最大50；timeout默认30秒、1–300。api_key_env 需 retrieval 用途。真正的检索请求注入 tenant_scope 和 source_ids，模型不能修改它们。

创建/修改字段类型：KnowledgeSourceWrite；读取对象：KnowledgeSource。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/knowledge-sources

作用：创建本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 KnowledgeSourceWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / KnowledgeSource |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/knowledge-sources

作用：分页列出本项目的知识检索来源配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<KnowledgeSource>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/knowledge-sources/{resource_id}

作用：读取详情本项目的知识检索来源配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / KnowledgeSource |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/knowledge-sources/{resource_id}

作用：合并更新本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 KnowledgeSourceWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / KnowledgeSource |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/knowledge-sources/{resource_id}

作用：退休本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.8 声明式进程工具

把固定 argv 的可执行程序声明为模型工具；输入从 stdin 传一个 JSON 值，stdout 输出一个 JSON 值。input_schema 必需，output_schema 可选，environment_id 固定执行策略；不额外通过 shell 拼接参数。

创建/修改字段类型：ProcessToolWrite；读取对象：ProcessTool。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/process-tools

作用：创建本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 ProcessToolWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / ProcessTool |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/process-tools

作用：分页列出本项目的声明式进程工具配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ProcessTool>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/process-tools/{resource_id}

作用：读取详情本项目的声明式进程工具配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ProcessTool |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/process-tools/{resource_id}

作用：合并更新本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 ProcessToolWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ProcessTool |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/process-tools/{resource_id}

作用：退休本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.9 Agent 定义

Agent 选择主/摘要模型、环境和 Skill/CLI/MCP/检索/进程工具集合，预算从 Agent/项目/部署归一化。集合字段省略与 [] 不等价：对 Skill、MCP、知识来源、进程工具，省略沿用本租户有效集合，[] 禁用该能力；CLI 绑定应明确选取。已建立会话不会因配置修改自动更换其 Agent。

创建/修改字段类型：AgentDefinitionWrite；读取对象：AgentDefinition。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/agents

作用：创建本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 AgentDefinitionWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / AgentDefinition |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/agents

作用：分页列出本项目的Agent 定义配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<AgentDefinition>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/agents/{resource_id}

作用：读取详情本项目的Agent 定义配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / AgentDefinition |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/agents/{resource_id}

作用：合并更新本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 AgentDefinitionWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / AgentDefinition |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/agents/{resource_id}

作用：退休本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.10 渠道绑定

kind=api/webhook/feishu；agent_id 是默认 Agent，allowed_agent_ids 允许 API 入口显式选择其他 Agent。Webhook/飞书入站使用固定 Agent；输出只能从 allowed_output_ids 里选择，default_output_id 选默认。所有公开 ingress Binding ID 平台唯一。

创建/修改字段类型：ChannelBindingWrite；读取对象：ChannelBinding。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/channel-bindings

作用：创建本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 ChannelBindingWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / ChannelBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/channel-bindings

作用：分页列出本项目的渠道绑定配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ChannelBinding>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/channel-bindings/{resource_id}

作用：读取详情本项目的渠道绑定配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ChannelBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/channel-bindings/{resource_id}

作用：合并更新本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 ChannelBindingWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ChannelBinding |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/channel-bindings/{resource_id}

作用：退休本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.11 Webhook 输出端点

预配置结果投递 URL、公开 signing_key_id、webhook 专用秘密引用和尝试预算；与 Webhook 输入 Binding 是两个独立对象。停用端点不代表外部已经收到的通知被撤回。

创建/修改字段类型：WebhookEndpointWrite；读取对象：WebhookEndpoint。完整字段及嵌套约束见第 19 章。

#### POST /v1/config/webhook-endpoints

作用：创建本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 WebhookEndpointWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / WebhookEndpoint |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/webhook-endpoints

作用：分页列出本项目的Webhook 输出端点配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<WebhookEndpoint>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/webhook-endpoints/{resource_id}

作用：读取详情本项目的Webhook 输出端点配置。读取不触发模型推理或工具执行。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / WebhookEndpoint |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/webhook-endpoints/{resource_id}

作用：合并更新本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 WebhookEndpointWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / WebhookEndpoint |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/config/webhook-endpoints/{resource_id}

作用：退休本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 12.12 最小配置示例

```json
{
  "id": "deepseek",
  "protocol": "openai_chat",
  "endpoint": "https://api.deepseek.com",
  "model_id": "deepseek-chat",
  "api_key_env": "secret:model-key",
  "context_window": 64000,
  "max_output_tokens": 4096,
  "timeout_seconds": 120
}
```

```json
{
  "id": "assistant",
  "model_profile_id": "deepseek",
  "system_prompt": "你是文档助手，回答时给出来源。",
  "max_steps": 24,
  "max_attempts": 3,
  "max_run_seconds": 600,
  "mcp_server_ids": [],
  "knowledge_source_ids": [],
  "process_tool_ids": []
}
```

```json
{
  "id": "web",
  "kind": "api",
  "agent_id": "assistant"
}
```

以上是三个不同 POST 的请求体，按 Secret → ModelProfile → Agent → Binding 的依赖顺序创建。真实 model-key 应先通过 Secret 接口写入，而不是把 API Key 明文放进 api_key_env。

## 13. 项目默认配置、历史修订与校验接口

#### GET /v1/config/tenant

作用：读取当前 Key 所属项目的配置和默认值，不需要在 URL 指定租户。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Tenant |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/config/tenant

作用：修改本项目名称、说明和默认模型/预算；不能用租户凭证改 id、enabled、limits。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 TenantWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Tenant |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/validations

作用：重新验证当前配置快照的 Schema、引用、限额和受管理路径；不接受待提交草稿、不执行外部连通性检查。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；{}，不接受其他字段

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 valid:string, tenant_id:string, checks:array<string> |

行为与边界：当前 handler 不读取 Idempotency-Key；OpenAPI 标为必填是契约待对齐项。此调用只验证当前整体配置，不保存任何配置草稿。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/revisions

作用：按资源集合和资源 ID 查询不可变历史配置修订记录。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/revisions/{revision_id}

作用：读取一个历史修订的配置内容和版本信息；不是回滚接口。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| revision_id | 路径 | 必填 | string；不可变配置修订 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

配置文件只负责首次引导和部署能力。首次登记到数据库后，持久配置以数据库为准；修改旧启动配置不等于更新已管理资源。校验接口检查当前整体快照，历史修订接口提供查询，没有任意版本一键回滚的现成 API。

## 14. 平台项目与访问 Key 管理接口

#### POST /admin/v1/tenants

作用：创建项目/租户及基础默认配置；租户 ID 必须显式提供。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 TenantWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Tenant |

行为与边界：TenantWrite 的 Schema 没声明 id 必填，但当前运行时缺少 id 会返回 TENANT_ID_REQUIRED。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /admin/v1/tenants

作用：分页列出平台管理的项目/租户配置。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Tenant>, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /admin/v1/tenants/{tenant_id}

作用：读取指定项目配置及管理版本 ETag。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Tenant |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /admin/v1/tenants/{tenant_id}

作用：以平台权限修改项目配置、启停状态和限额；限额不得越过部署上限。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 TenantWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Tenant |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /admin/v1/tenants/{tenant_id}/access-keys

作用：签发绑定稳定主体的 tenant_config 或 app_runtime Key；只在写响应中返回明文。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 AccessKeyWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / IssuedAccessKey |

行为与边界：新签发必须有 subject_id、purpose；Secret 主密钥未配置则不可签发。tenant_config 不接受作用域约束；app_runtime 支持允许 Agent/Binding 数组，省略为不限、[] 为无权限。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /admin/v1/tenants/{tenant_id}/access-keys

作用：读取该项目全部 Key 元数据；当前实现没有使用 limit/cursor 分页。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<AccessCredential>, next_cursor:string |

行为与边界：OpenAPI 虽列 limit/cursor，handler 实际一次返回全部 Items，has_more=false。不能依赖分页限制生效。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /admin/v1/tenants/{tenant_id}/access-keys/{key_id}

作用：读取 Key 用途、主体、作用域、到期和撤销信息，不返回明文。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| key_id | 路径 | 必填 | string；访问 Key 的元数据 ID；不是 Key 明文 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / AccessCredential |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations

作用：轮换 Key，保留 subject_id、purpose 和允许范围，可设置旧 Key 宽限期。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| key_id | 路径 | 必填 | string；访问 Key 的元数据 ID；不是 Key 明文 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 AccessKeyWrite；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / IssuedAccessKey |

行为与边界：subject_id/purpose 不得改变；即使传入允许数组，实际会沿用旧 Key 的范围。grace_seconds 最大 86400；Key 明文可在同幂等重放中再次返回，普通 GET 永不返回。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/revocations

作用：立即撤销指定 Key；后续鉴权失效，不主动回滚已运行的业务副作用。

鉴权：P（platform）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| tenant_id | 路径 | 必填 | string；项目/租户标识，由凭证或已绑定渠道确定 |
| key_id | 路径 | 必填 | string；访问 Key 的元数据 ID；不是 Key 明文 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / AccessCredential |

行为与边界：需要合法 Idempotency-Key，但当前 handler 不为撤销实现与签发相同的请求结果缓存；不要假设一定有 Idempotency-Replayed。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /admin/v1/openapi.json

作用：平台鉴权读取同一份完整 OpenAPI；与公共 /openapi.json 不分成两套契约。

鉴权：P（platform）

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 14.1 新签发应用 Key 请求示例

```json
{
  "subject_id": "docs-site",
  "purpose": "app_runtime",
  "allowed_agent_ids": [
    "assistant"
  ],
  "allowed_binding_ids": [
    "web"
  ]
}
```

响应为 {credential:AccessCredential,key:<明文>}。不要将明文写进日志或前端构建产物。客户端通过原幂等键恢复丢失的签发响应；普通查询只能拿到元数据。平台根 Key 在部署环境中配置，本 API 不提供签发新的 platform 根 Key。

## 15. 定时任务接口与调度协议

计划使用持久 SQL 调度，不依赖单进程内存 timer。支持标准五字段 Cron 与 interval，默认 Asia/Shanghai；不支持秒字段、@daily 等描述符、在表达式内覆盖时区或 Quartz 特有语法。时区必须是 IANA 名称，不能写 Local。

#### POST /v1/schedules

作用：创建 Cron/interval 持久定时计划；自动触发按明确上下文策略创建 Run。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 ScheduleDefinition；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 201 | application/json / Schedule |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/schedules

作用：分页查询计划，可按 enabled、Agent、Binding 过滤。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |
| enabled | 查询 | 可选 | boolean；是否启用；计划创建省略时 true |
| agent_id | 查询 | 可选 | string；Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | 查询 | 可选 | string；接入渠道绑定 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Schedule>, next_cursor:string, has_more:boolean |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/schedules/{schedule_id}

作用：读取计划及动态调度 ETag，供编辑与缓存协商使用。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| schedule_id | 路径 | 必填 | string；定时计划 ID |
| If-None-Match | 请求头 | 可选 | string；实体缓存协商，命中时返回 304（仅已实现该能力的接口） |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Schedule |
| 304 | 实体 ETag 命中；无响应体（当前 OpenAPI 未列出） |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### PATCH /v1/schedules/{schedule_id}

作用：CAS 修改计划定义/启停；版本含调度代数，定时推进也可能让旧 ETag 失效。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| schedule_id | 路径 | 必填 | string；定时计划 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：必需。application/merge-patch+json；Merge Patch，允许修改字段见 ScheduleDefinition；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Schedule |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### DELETE /v1/schedules/{schedule_id}

作用：退休计划并停止未来自动触发，保留历史 firing 和 Run。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| schedule_id | 路径 | 必填 | string；定时计划 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 204 | 无响应体 |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/schedules/{schedule_id}/triggers

作用：手动触发一次，返回 Run；遵守启用、重叠和容量限制，不推进下一自动时间点。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| schedule_id | 路径 | 必填 | string；定时计划 ID |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；{}，不接受其他字段

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Run |

行为与边界：实际写路径是 /triggers；/firings 仅 GET 读取。暂停/退休、重叠、容量超限时不执行；手动失败可返回 409/429。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/schedules/{schedule_id}/firings

作用：读取计划实际触发/跳过/失败记录，以及关联的 Run/会话。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| schedule_id | 路径 | 必填 | string；定时计划 ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ScheduleFiring>, next_cursor:string, has_more:boolean |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 15.1 创建计划示例

```json
{
  "id": "daily-inspection",
  "name": "每日巡检",
  "enabled": true,
  "binding_id": "feishu-inspection",
  "agent_id": "inspector",
  "trigger": {
    "type": "cron",
    "expression": "0 9 * * *"
  },
  "timezone": "Asia/Shanghai",
  "conversation_policy": {
    "type": "independent"
  },
  "input_template": {
    "content": [
      {
        "type": "text",
        "text": "运行巡检 CLI，汇总异常并发送报告。"
      }
    ]
  },
  "misfire_policy": "coalesce",
  "overlap_policy": "skip"
}
```

Binding/Agent 必须预先存在；飞书主动推送还需要该渠道 default_chat_id。independent 每次创建独立上下文；existing 指定已有 conversation_id 并进入同会话 FIFO。interval_seconds 最大 31536000，且不低于平台/项目有效最小值。

错过时间点：coalesce 合并为一次，skip 留跳过记录；不无限补跑。重叠：当前只支持 skip，上次 queued/running/needs_attention 都视为仍占用。自动触发容量不足记 skipped，不无限堆积；手动触发返回冲突/429，不消耗下一自动时间点。多进程靠事务与唯一键防止同一计划时间点创建两个 Run。

## 16. 任务、工具和工作区诊断接口

#### GET /v1/runs/{run_id}/model-attempts

作用：分页读取模型尝试的安全诊断摘要，包括预算、用量、错误码和秘密版本 ID。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ModelAttemptView>, has_more:boolean, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/runs/{run_id}/tool-invocations

作用：分页读取 Run 下的工具调用安全视图，不回显原始参数、stdout 或主机路径。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ToolInvocationView>, has_more:boolean, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/tool-invocations/{invocation_id}

作用：读取单个工具调用及最近最多 100 次执行尝试历史。

鉴权：A 或 T；还须满足对象 Agent/Binding 作用域

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| invocation_id | 路径 | 必填 | string；逻辑工具调用 ID |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ToolInvocationView |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/tool-invocations/{invocation_id}/logs

作用：按 offset 增量读取工具事件日志投影与结果摘要，不是原始 stdout/stderr 下载。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| invocation_id | 路径 | 必填 | string；逻辑工具调用 ID |
| offset | 查询 | 可选 | integer；诊断日志的增量偏移，不是操作系统日志文件字节地址；默认 0；最小 0 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / ToolLogPage |

行为与边界：items 为调用开始/结束等持久事件的投影，不是任意实时执行日志。完整输出若有产物引用，使用鉴权产物下载接口。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/workspaces

作用：分页列出可见工作区和有预算的逻辑容量统计。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Workspace>, has_more:boolean, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/workspaces/{workspace_id}

作用：读取工作区摘要及 partial 容量统计，不提供任意主机文件浏览。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| workspace_id | 路径 | 必填 | string；受管理工作区标识，不是文件系统路径 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / Workspace |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/runs/{run_id}/resolutions

作用：明确核对 needs_attention 的未知工具执行结果，或终止/授权新尝试。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| If-Match | 请求头 | 必填 | string；先 GET 获得的完整 ETag，含双引号，不能自行拼出 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 ResolutionCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

行为与边界：请求使用当前 Run 的实体 ETag。confirm_result 需要已观察到的结果；terminate 明确放弃；authorize_retry 新建执行尝试，存在重复业务副作用风险。Operation 成功表示处置决定已提交，原 Run 可继续排队/运行。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/runs/{run_id}/resolutions

作用：分页查询人工处置审计记录，不返回私有工具执行快照。

鉴权：T（tenant_config）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| run_id | 路径 | 必填 | string；后台任务 Run ID |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<Resolution>, next_cursor:string, has_more:boolean |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

诊断视图保留需要排障的状态、用量、标识、边界和错误码，不返回模型私有推理、原始工具参数或主机路径。工具日志是持久事件投影，不等价于实时 tail -f。底层完整输出如果发布为 Artifact，需用产物接口按作用域下载。

### 16.1 未知结果的显式处置

| action | 请求要求 | 结果与代价 |
| --- | --- | --- |
| confirm_result | invocation_id + reason + 已真实观察的 ToolResult | 确认原执行结果，补齐 assistant/tool 配对，可继续任务 |
| terminate | invocation_id + reason | 明确放弃未核对结果并结束相关工作，不声称业务回滚 |
| authorize_retry | invocation_id + reason | 明确授权全新执行尝试；保留逻辑调用 ID，可能重复外部业务效果 |

先 GET Run 取实体 ETag，再 POST resolutions。已有 cancel_requested 时禁止授权重试。处置不提供无条件 resume，不重置已耗尽的模型/时间预算。Operation 成功仅表示管理决定已持久提交，之后还需观察原 Run。

## 17. 连通性检查、能力发现与 Skill 刷新接口

这些检查均为持久异步 Operation，202 是提交成功而非检查通过。作业会取得租约，允许取消，恢复认领有界（最多 3 次），因此只读探测可能重复。检查结果放在 Operation.result，不能据资源保存成功推断真实连通性。

#### POST /v1/config/model-profiles/{resource_id}/checks

作用：执行最小模型推理，probe省略或tool_call；tool_call 只观察模型是否发起工具调用，不执行工具。可能消耗模型额度。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/environments/{resource_id}/checks

作用：执行固定环境探针并验证执行策略；local 返回 isolated_execution=false，Docker 验证非 root/只读/资源策略，不调用业务 CLI。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/mcp-servers/{resource_id}/checks

作用：只进行初始化和能力发现，不调用业务工具、资源读取或 prompt。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/knowledge-sources/{resource_id}/checks

作用：以固定来源范围执行 top_k=1 的只读检索，query 由检查请求提供；不创建知识索引。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/channel-bindings/{resource_id}/checks

作用：检查渠道配置/凭证；飞书获取 tenant token，不发送聊天消息。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### POST /v1/config/skills/{resource_id}/refreshes

作用：重新读取受管理 Skill 包并生成内容版本/清单，不执行包内代码。 返回可轮询/取消的持久 Operation。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| Idempotency-Key | 请求头 | 必填 | string；幂等键，1–256 个字母/数字/点/冒号/下划线/连字符；同一次重试原样复用；最长 256 |

请求体：必需。application/json；类型 CheckCommand；见第 19 章字段字典

| 成功状态 | 响应定义 |
| --- | --- |
| 202 | application/json / Operation |

执行边界：检查作业有租约、取消及最多 3 次恢复认领；恢复可能重复只读探测。查询 /v1/operations/{operation_id}，不要把提交 202 当作检查通过。

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

#### GET /v1/config/mcp-servers/{resource_id}/tools

作用：读取最近成功发现的 MCP 工具声明缓存；GET 不访问外部服务，未发现前返回 404。

鉴权：无限制 T（tenant_config，Agent/Binding 作用域须均未限制）

| 参数 | 位置 | 要求 | 定义 |
| --- | --- | --- | --- |
| resource_id | 路径 | 必填 | string；按资源 ID 过滤修订 |
| limit | 查询 | 可选 | integer；分页大小，通常默认 20，范围 1–100；默认 20；最小 1；最大 100 |
| cursor | 查询 | 可选 | string；服务端返回的分页游标，不能跨接口/过滤条件复用 |

请求体：无。

| 成功状态 | 响应定义 |
| --- | --- |
| 200 | application/json / object；字段 items:array<ToolDefinition>, resource_revision:string, discovered_at:string, stale:boolean, has_more:boolean, next_cursor:string |

失败响应：统一 application/problem+json（第 3 章）。鉴权/作用域可返回 401/403/404；输入或引用错误 400；状态/依赖/幂等冲突 409；适用 CAS 接口可返回 412/428；容量受限可返回 429；依赖不可用可返回 503。仅把与本接口实际动作相关的状态作为可发生情况，不表示每个操作都会产生全部错误。

### 17.1 检查请求示例

```json
{}
```

```json
{
  "probe": "tool_call"
}
```

```json
{
  "query": "部署指南"
}
```

三个例子分别是默认检查、模型工具调用能力检查、知识检索检查。probe 仅模型资源支持 tool_call，默认空值进行普通最小文本探测；不能填写 text/tool。query 只允许知识来源检查。其他资源不接受不适用的 probe/query。MCP GET /tools 只读缓存，配置变更后 stale=true，游标绑定缓存版本，需重新发检查刷新缓存。

## 18. 外部能力扩展协议

### 18.1 CLI、脚本与声明式进程工具

CLI 绑定是对可执行路径、参数和凭证的登记，不要求把所有子命令再包装为业务 HTTP API。Agent 可用 shell 动态生成并执行脚本，read_file/write_file/edit_file 管理工作文件，publish_artifact 导出结果。业务身份、修改数据和审批由你们的 CLI 负责。当前没有单独的任意 /v1/cli/exec HTTP 接口。

声明式 ProcessTool 使用固定 argv，不额外 shell 拼接。stdin 是一个符合 input_schema 的 JSON 值；stdout 必须恰好一个 JSON 值，可按 output_schema 校验；日志应进入 stderr，超大输出按执行层策略截断/发布产物；JSON 大整数保持原始精度。失败/超时/未知结果按工具执行状态处理，不把程序启动等同于业务成功。

```text
# stdin
{"service":"docs-api","check":"health"}
# stdout
{"healthy":true,"issues":[]}
```

local 的工作目录按项目/会话管理，HOME/XDG 按项目分开，显式传 CLI 秘密，不继承整个 Core 环境；HOME、PATH、XDG_*、CCLOW_* 不允许被 CLI 环境引用覆盖。这是目录与进程管理，不是操作系统级租户隔离。Docker 镜像由部署预装 CLI，镜像按摘要固定，默认禁网且无 Docker Socket。

### 18.2 Skill 协议

Skill 是包含 SKILL.md 和相对资源的目录包。最初只给模型摘要索引，按需读取正文；每个新 Run 固定不可变内容版本。脚本执行通过同一执行环境，而不是读取 Skill 后直接在平台进程中执行。Skill 的配置/刷新 API 不是任意代码上传部署服务。

### 18.3 MCP 协议

内置官方 Go SDK，支持 Streamable HTTP（配置 transport=http）与 stdio（配置 transport=stdio，选择 local/Docker execution）。连接初始化协商 MCP 版本，当前实现请求 2025-11-25；不开放模型采样、用户交互和自动多轮业务调用。声明在每模型步骤发现并冻结；调用前核验版本、JSON Schema 和允许范围。

工具名称经宿主命名空间处理，模型不能选择另一个租户；resource URI 和 prompt 名称须单独允许。远程服务 Bearer 从 mcp 专用引用解析。工具/资源/prompt 结果作为外部数据进入工具上下文；结果未知的业务调用会停在 needs_attention，不隐式重发。

### 18.4 外部知识检索 HTTP 协议

核心只接只读检索，不维护索引或文档上传。KnowledgeSource.endpoint 接收 JSON POST，凭证由 retrieval 引用提供；宿主注入 tenant_scope 与配置的 source_ids，外部服务必须实际执行这些权限范围，不允许 filters 覆盖。检索是只读契约，所以恢复可以重复尚未提交结果的查询。

```json
{
  "tenant_scope": "docs",
  "source_ids": [
    "published-docs"
  ],
  "query": "如何接入飞书",
  "top_k": 8,
  "filters": {}
}
```

```json
{
  "hits": [
    {
      "source_id": "published-docs",
      "document_id": "feishu-setup",
      "chunk_id": "section-2",
      "title": "飞书机器人接入",
      "snippet": "在事件订阅中配置回调地址。",
      "url": "https://docs.example.com/feishu",
      "score": 0.92,
      "source_version": "v3"
    }
  ],
  "next_cursor": ""
}
```

必需响应 hits 数组，条数不得超过 top_k，每项 source_id 必须来自允许集合；document_id/title/snippet 是结果核心字段。query 最长 8192 字节、cursor 最长 2048 字节；可选 URL/score/source_version。当前内置 HTTP 适配器不跟随重定向，限制响应体和超时；其他后端实现 core.RetrievalProvider。没有公开 /v1/knowledge/search 业务路由，Agent 在任务内部调用检索工具。

### 18.5 模型与秘密协议

模型通过 ModelProvider 接口适配，当前 openai_chat 对应兼容 Chat Completions 流，openai_responses 对应 Responses 流和工具输出续接。endpoint 支持基础 URL 或匹配的完整路径；parameters 为供应商参数对象，不意味着允许覆盖平台的工具/身份约束。每个项目保存自己的 ModelProfile，主/摘要模型可不同。

模型 Key 使用 model 专用 Secret，CLI/MCP/检索/渠道/Webhook 各用专用用途。API 字段名虽然包含 _env，当前也允许 secret:ID；原始环境变量引用必须由部署先登记允许，不接受租户在 API 上任意读平台环境。Secret 明文不进入公开诊断/前端回显。

## 19. 请求与响应字段字典

本章完整覆盖当前 OpenAPI 的 76 个命名 Schema。表内“Schema 必填”表示该层对象的 required 声明，不代表所有运行时条件；分支与条件必填以该类型说明/接口行为为准。父对象可选时，其子字段的“是”表示只有父对象出现时才要求。请求 Write 类型不接受未声明字段；响应中的只读元数据不要复制回写请求。Schema 与实际条件不一致的项在第 20 章明确列出。

### 19.1 Principal

当前是应用服务身份；user_id 仅预留。用途和允许范围是凭证解析结果，不由业务请求指定。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| subject_type | string | 是 | 身份类型，当前为 application；固定 "application" |
| subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |

### 19.2 Conversation

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| external_context_key | string | 否 | 调用方外部会话标识，最多 512 字节；在租户+Binding 下解析同一会话 |
| title | string | 否 | 会话或文档标题；会话标题最多 512 UTF-8 字节 |
| status | string | 是 | active 或 archived；归档阻止新输入，不删除历史 |
| seq | string | 是 | 会话单调序号，以十进制字符串传输，不能当作 JS Number |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| updated_at | string | 是 | 最近更新时间，RFC3339 UTC |
| blocked | boolean | 是 | 会话是否因未知工具结果而阻塞 |
| created_by | Principal | 是 | 创建会话时的 Principal |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |

### 19.3 Run

needs_attention 保持可核对状态并阻塞会话；只有 succeeded/failed/canceled 是普通终态。最终回答按 final_message_ids 查询消息。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| artifact_ids | array<string> | 是 | 任务生成的产物 ID 数组 |
| attempt_count | integer | 是 | 模型尝试总数 |
| attention_since | string | 否 | 进入待人工核对状态的时间；编码 "date-time" |
| binding_id | string | 是 | 接入渠道绑定 ID |
| cancel_requested | boolean | 是 | 是否已有明确取消意图，不等于外部操作已回滚 |
| compaction_count | integer | 是 | 该任务已进行的上下文压缩次数 |
| config_revision | string | 是 | Run/工作区固定的配置修订标识 |
| context_overflow_recoveries | integer | 是 | 上下文超限后的受控恢复次数 |
| conversation_id | string | 是 | 持久会话 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| error | object | 否 | 持久错误对象 Error；成功时可不返回或为 null；拒绝未声明字段 |
| error.code | string | 是 | 机器可识别错误码；不要解析中文/英文错误文字做分支 |
| error.message | string | 是 | 持久 Error 的可读错误信息 |
| error.retryable | boolean | 是 | 是否允许按策略重试；不代表可以重放未知业务副作用 |
| error.stage | string | 否 | 发生错误的处理阶段 |
| error.status | integer | 是 | queued/running/waiting_tool/canceling/succeeded/failed/canceled/needs_attention |
| final_message_ids | array<string> | 是 | 任务最终已提交消息的 ID 数组 |
| finished_at | string | 否 | 结束时间，尚未结束可不返回；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| initiated_by | object | 是 | 发起任务/操作/处置时的 Principal；拒绝未声明字段 |
| initiated_by.subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| initiated_by.subject_type | string | 是 | 身份类型，当前为 application |
| initiated_by.tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| initiated_by.user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |
| input | object | 是 | 结构化输入 Input；拒绝未声明字段 |
| input.content | array<object> | 是 | 内容块数组；输入要求 1–32 个块 |
| input.content[].file_id | string | 否 | 上传输入文件 ID |
| input.content[].text | string | 否 | 文字内容；输入非空，全部输入文字合计最多 256 KiB |
| input.content[].type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |
| model_step_count | integer | 是 | 已执行的模型逻辑步骤数 |
| paused_milliseconds | integer | 否 | 等待未知结果核对时累计暂停的毫秒数 |
| source_request_id | string | 是 | 业务输入唯一标识，1–256 字节；用于语义去重 |
| started_at | string | 否 | 开始时间，尚未开始可不返回；编码 "date-time" |
| status | string | 是 | queued/running/waiting_tool/canceling/succeeded/failed/canceled/needs_attention |
| step_attempt_count | integer | 是 | 当前模型步骤尝试数 |
| summary_attempt_count | integer | 是 | 摘要模型尝试次数 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| trigger_type | string | 是 | 任务/触发来源，如 api、webhook、feishu、schedule 或 compaction，具体以响应为准 |
| usage | object | 是 | 模型用量汇总 Usage；拒绝未声明字段 |
| usage.input_tokens | integer | 是 | 输入 token 数（供应商报告） |
| usage.output_tokens | integer | 是 | 输出 token 数（供应商报告） |
| usage.total_tokens | integer | 是 | 总 token 数（供应商报告） |

### 19.4 Message

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| conversation_id | string | 是 | 持久会话 ID |
| run_id | string | 是 | 后台任务 Run ID |
| role | string | 是 | 消息角色：user、assistant 或 tool |
| seq | string | 是 | 会话单调序号，以十进制字符串传输，不能当作 JS Number |
| tool_call_id | string | 否 | 模型协议的 tool_call 标识 |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| content | array<ContentBlock> | 是 | 内容块数组；输入要求 1–32 个块 |
| tool_calls | array<object> | 否 | 模型提交的工具调用数组 |

### 19.5 Event

持久 SSE 信封，data 按事件 type 定义。tenant_id 当前也会返回。消息提交的 data 直接是 Message。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| tenant_id | string | 否 | 项目/租户标识，由凭证或已绑定渠道确定 |
| conversation_id | string | 是 | 持久会话 ID |
| run_id | string | 否 | 后台任务 Run ID |
| seq | string | 是 | 会话单调序号，以十进制字符串传输，不能当作 JS Number；格式 "^[0-9]+$" |
| occurred_at | string | 是 | 事件发生时间，RFC3339 UTC |
| schema_version | integer | 是 | 事件/载荷版本，当前为 1 |
| data | object | 是 | 类型相关的业务载荷；其结构由事件类型决定 |

### 19.6 ContentBlock

严格二选一：{type:"text",text:<非空文字>} 或 {type:"file_ref",file_id:<file_...>}。当前不支持图片/音频等模型多模态输入。

分支：type=text

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| type | string | 是 | 对象/事件/策略类型，按具体上下文取值；固定 "text" |
| text | string | 是 | 文字内容；输入非空，全部输入文字合计最多 256 KiB；最短 1 |

分支：type=file_ref

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| type | string | 是 | 对象/事件/策略类型，按具体上下文取值；固定 "file_ref" |
| file_id | string | 是 | 上传输入文件 ID；格式 "^file_[A-Za-z0-9_-]+$" |

### 19.7 Usage

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| input_tokens | integer | 是 | 输入 token 数（供应商报告） |
| output_tokens | integer | 是 | 输出 token 数（供应商报告） |
| total_tokens | integer | 是 | 总 token 数（供应商报告） |

### 19.8 Error

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| code | string | 是 | 机器可识别错误码；不要解析中文/英文错误文字做分支 |
| message | string | 是 | 持久 Error 的可读错误信息 |
| status | integer | 是 | 当前状态，取值和迁移见对应章节 |
| stage | string | 否 | 发生错误的处理阶段 |
| retryable | boolean | 是 | 是否允许按策略重试；不代表可以重放未知业务副作用 |

### 19.9 Problem

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| title | string | 是 | 会话或文档标题；会话标题最多 512 UTF-8 字节 |
| status | integer | 是 | 当前状态，取值和迁移见对应章节 |
| detail | string | 是 | HTTP Problem 的可读错误详情 |
| code | string | 是 | 机器可识别错误码；不要解析中文/英文错误文字做分支 |
| request_id | string | 是 | HTTP 请求追踪 ID，对应 X-Request-ID |
| stage | string | 否 | 发生错误的处理阶段 |
| retryable | boolean | 是 | 是否允许按策略重试；不代表可以重放未知业务副作用 |

### 19.10 Input

content 数组 1–32 项；文字非空且总计最多 256 KiB。file_ref 必须可见且 ready；不同类型字段不可混用。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| content | array<ContentBlock> | 是 | 内容块数组；输入要求 1–32 个块 |

### 19.11 CreateConversation

binding_id 必需；agent_id 可使用 Binding 默认值。external_context_key 在租户+Binding 下解析会话；标题/外部键最多 512 字节。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| binding_id | string | 是 | 接入渠道绑定 ID |
| agent_id | string | 否 | Agent ID；创建会话/计划时可使用渠道默认值 |
| external_context_key | string | 否 | 调用方外部会话标识，最多 512 字节；在租户+Binding 下解析同一会话；最长 512 |
| title | string | 否 | 会话或文档标题；会话标题最多 512 UTF-8 字节；最长 512 |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |

### 19.12 CreateRun

source_request_id 与 input 必需；不支持从请求指定任意模型、系统提示词或外部回调 URL。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| source_request_id | string | 是 | 业务输入唯一标识，1–256 字节；用于语义去重；最短 1；最长 256 |
| input | Input | 是 | 结构化输入 Input |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |
| delivery_endpoint_id | string | 否 | 本次任务/计划选择的预配置输出端点 ID，不能传任意回调 URL |

### 19.13 ConversationPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Conversation> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.14 RunPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Run> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.15 MessagePage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Message> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.16 EventPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Event> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_after_event_id | string | 是 | 下一次持久事件读取的排他游标 |

### 19.17 Snapshot

messages 是最近 limit 条完整消息；pending_runs 当前最多100条，up_to_seq/last_event_id 与同一只读事务快照一致。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| conversation | Conversation | 是 | 快照中的完整 Conversation 元数据 |
| messages | array<Message> | 是 | 快照内最近的已提交完整消息 |
| pending_runs | array<Run> | 是 | 快照内待执行/执行中/待核对任务，当前最多 100 条 |
| up_to_seq | string | 是 | 快照所覆盖的会话序号上界 |
| last_event_id | string | 是 | 与该快照一致的持久事件边界 |

### 19.18 Agent

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| binding_ids | array<string> | 是 | 该 Agent 对当前凭证开放的 Binding ID 数组 |
| input_types | array<string> | 是 | Agent catalog 公布的输入类型，当前 text/file_ref |
| max_steps | integer | 是 | 每 Run 最大模型逻辑步骤数 |
| max_run_seconds | integer | 是 | 每 Run 活跃运行时间预算（秒） |

### 19.19 Info

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| api_version | string | 是 | HTTP API 版本，当前 v1；可选 ["v1"] |
| event_schema_version | integer | 是 | 事件 Schema 版本，当前 1；可选 [1] |
| features | array<string> | 是 | 当前部署实际提供的能力名称 |
| subject_types | array<string> | 是 | 当前支持的调用主体类型 |
| pagination | object | 是 | 分页默认值与上限 |
| pagination.default_limit | integer | 否 | 普通分页默认条数 20 |
| pagination.max_limit | integer | 否 | 普通分页最大条数 100 |
| idempotency_retention | string | 是 | 幂等记录保留约定，当前 until_explicit_cleanup |
| limits | map<string,integer> | 是 | 项目有效运行限额；项目配置 T 不可修改，由平台 P 设置 |
| runtime_limits | RuntimeLimits | 是 | 当前项目生效的容量和执行上限 |

### 19.20 Artifact

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| conversation_id | string | 是 | 持久会话 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| execution_attempt_id | string | 否 | 一次实际工具执行尝试 ID |
| filename | string | 是 | 安全化后的文件名 |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| invocation_id | string | 是 | 逻辑工具调用 ID |
| kind | string | 是 | 操作/渠道/产物种类，详见对应对象 |
| media_type | string | 是 | 内容 MIME 类型 |
| run_id | string | 是 | 后台任务 Run ID |
| sha256 | string | 是 | 内容 SHA-256 摘要 |
| size | integer | 是 | 字节数 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |

### 19.21 ArtifactPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Artifact> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.22 Compaction

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| conversation_id | string | 是 | 持久会话 ID |
| run_id | string | 是 | 后台任务 Run ID |
| summary | string | 是 | 已提交摘要文字 |
| covered_until_seq | string | 是 | 摘要覆盖到的历史消息序号 |
| first_kept_seq | string | 是 | 摘要后保留的近期消息起点 |
| base_compaction_id | string | 否 | 基于哪个已有压缩检查点继续压缩 |
| source_config_version | string | 是 | 压缩时固定的配置版本 |
| model_attempt_id | string | 是 | 生成该摘要的模型尝试 ID |
| strategy_version | string | 是 | 上下文压缩策略版本 |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| usage | Usage | 是 | 模型用量汇总 Usage |
| estimated_input_tokens | integer | 否 | 应用估算的摘要输入 token 数 |
| estimated_summary_tokens | integer | 否 | 应用估算的摘要 token 数 |

### 19.23 Operation

result 因 kind 而异；不适用的会话/Run 关联字段可能为空。某些 Operation 在创建时即 succeeded，含义是管理决定已提交。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| conversation_id | string | 是 | 持久会话 ID |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| run_id | string | 是 | 后台任务 Run ID |
| kind | string | 是 | 操作/渠道/产物种类，详见对应对象 |
| target_ref | string | 是 | 目标对象引用；不同 Operation kind 的含义不同 |
| status | string | 是 | 操作状态；完成只表示该操作完成，关联 Run 不一定结束 |
| focus | string | 否 | 手动压缩的关注点 |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| started_at | string | 否 | 开始时间，尚未开始可不返回 |
| finished_at | string | 否 | 结束时间，尚未结束可不返回 |
| initiated_by | Principal | 是 | 发起任务/操作/处置时的 Principal |
| error | Error | 否 | 持久错误对象 Error；成功时可不返回或为 null |
| result | object | 否 | 操作结果或工具结果，类型随操作而异 |

### 19.24 CompactionPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Compaction> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.25 OperationPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Operation> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.26 CreateCompaction

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| focus | string | 否 | 手动压缩的关注点；最长 4096 |

### 19.27 Delivery

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| conversation_id | string | 是 | 持久会话 ID |
| run_id | string | 是 | 后台任务 Run ID |
| binding_id | string | 是 | 接入渠道绑定 ID |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| endpoint_id | string | 否 | 预配置的输出端点 ID |
| target_kind | string | 是 | 结果投递目标种类 webhook/feishu |
| target_summary | string | 是 | 脱敏后的投递目标摘要 |
| event_id | string | 是 | 结果通知的事件 ID，与会话事件 ID 不是同一命名体系 |
| event_type | string | 是 | 触发投递的业务事件类型 |
| status | string | 是 | 当前状态，取值和迁移见对应章节 |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| updated_at | string | 是 | 最近更新时间，RFC3339 UTC |
| next_attempt_at | string | 否 | 下次投递重试时间 |
| finished_at | string | 否 | 结束时间，尚未结束可不返回 |
| attempts | integer | 是 | 累计投递尝试次数 |
| consecutive_failures | integer | 是 | 连续失败次数 |
| next_part | integer | 是 | 下一待发送分段序号 |
| part_count | integer | 是 | 分段总数 |
| error | Error | 否 | 持久错误对象 Error；成功时可不返回或为 null |
| remote_ids | array<string> | 否 | 供应商确认的消息/结果 ID |

### 19.28 DeliveryAttempt

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| delivery_id | string | 是 | 一次独立结果投递 ID |
| status | string | 是 | 当前状态，取值和迁移见对应章节 |
| remote_id | string | 否 | 当前段远端消息 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC |
| finished_at | string | 否 | 结束时间，尚未结束可不返回 |
| part | integer | 是 | 当前投递分段编号 |
| number | integer | 是 | 当前尝试编号 |
| http_status | integer | 否 | 外部接收端 HTTP 状态码 |
| error | Error | 否 | 持久错误对象 Error；成功时可不返回或为 null |

### 19.29 DeliveryPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<Delivery> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.30 DeliveryAttemptPage

标准分页包装；条目类型按 items 引用展开。has_more=true 时使用 next_cursor；事件和日志类型例外。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| items | array<DeliveryAttempt> | 是 | 当前页条目数组 |
| has_more | boolean | 是 | 是否仍有下一页 |
| next_cursor | string | 否 | 下一页游标；缺失或空表示已到末尾 |

### 19.31 WebhookEnvelope

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| source_request_id | string | 是 | 业务输入唯一标识，1–256 字节；用于语义去重；最短 1；最长 256 |
| conversation_key | string | 是 | Webhook 外部会话标识，1–512 字节；最短 1；最长 512 |
| input | Input | 是 | 结构化输入 Input |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |

### 19.32 AccessCredential

普通 GET/list 永不返回明文 Key。allowed_agent_ids/binding_ids 的 null 表示不限，[] 表示无。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| allowed_agent_ids | array<string> | 是 | 凭证/渠道允许的 Agent ID 集合；默认和空数组语义见章节 |
| allowed_binding_ids | array<string> | 是 | 应用凭证允许的 Binding 集合；省略为不限，[] 为无权限 |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| expires_at | string | 否 | 过期时间，RFC3339；发 Key 时必须晚于当前时间；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| purpose | string | 是 | 秘密用途或访问 Key 用途，二者枚举不同，见章节 |
| revoked_at | string | 否 | 撤销/失效时间；编码 "date-time" |
| rotated_from | string | 否 | 轮换前的 Key 元数据 ID |
| subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |

### 19.33 AgentDefinitionWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| cli_binding_ids | array<string> | 否 | 开放给 Agent 的 CLI 绑定 ID 数组 |
| context | object | 否 | 上下文压缩策略对象；拒绝未声明字段 |
| context.keep_recent_tokens | integer | 否 | 压缩时保留近期完整消息预算；默认窗口的 1/4 |
| context.max_compactions | integer | 否 | 每 Run 最大压缩次数，默认 8，范围 1–64 |
| context.max_summary_attempts | integer | 否 | 摘要最大尝试数，默认 2，范围 1–5 |
| context.safety_tokens | integer | 否 | 安全预留预算；默认 min(1024,窗口/10) |
| context.summary_tokens | integer | 否 | 摘要预算；默认 min(2048,窗口/8) |
| context.trigger_ratio | number | 否 | 达到可用上下文预算的该比例时压缩，默认 0.8，范围 0.5–0.95 |
| environment_id | string | 否 | 本项目执行环境配置 ID |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| knowledge_source_ids | array<string> | 否 | 开放给 Agent 的知识检索来源配置 ID 数组 |
| max_attempts | integer | 否 | 最大尝试次数，按对象语义解释 |
| max_run_seconds | integer | 否 | 每 Run 活跃运行时间预算（秒） |
| max_steps | integer | 否 | 每 Run 最大模型逻辑步骤数 |
| mcp_server_ids | array<string> | 否 | 开放给 Agent 的 MCP 服务 ID 数组 |
| model_profile_id | string | 否 | 本项目模型配置 ID |
| process_tool_ids | array<string> | 否 | 开放给 Agent 的声明式进程工具 ID 数组 |
| skill_names | array<string> | 否 | 开放给 Agent 的 Skill 名称数组 |
| summary_model_profile_id | string | 否 | 本项目摘要模型配置 ID；省略使用主模型 |
| system_prompt | string | 是 | Agent 系统提示词 |

### 19.34 AgentDefinition

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 AgentDefinitionWrite 相同的字段沿用上节定义：cli_binding_ids, context, environment_id, id, knowledge_source_ids, max_attempts, max_run_seconds, max_steps, mcp_server_ids, model_profile_id, skill_names, summary_model_profile_id, system_prompt。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| process_tool_ids | array<string> | 否 | 开放给 Agent 的声明式进程工具 ID 数组 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.35 CLIBindingWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| command | array<string> | 是 | 可执行文件及参数组成的 argv 数组；首项应为绝对路径 |
| env_refs | map<string,string> | 否 | 当前 CLI 绑定附加的专用环境变量引用 |
| environment_id | string | 是 | 本项目执行环境配置 ID |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| mounts | map<string,string> | 否 | 当前 CLI 的只读挂载映射，受所选环境限制 |

### 19.36 CLIBinding

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 CLIBindingWrite 相同的字段沿用上节定义：command, env_refs, environment_id, id, mounts。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.37 ChannelBindingWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| allowed_agent_ids | array<string> | 否 | 凭证/渠道允许的 Agent ID 集合；默认和空数组语义见章节 |
| allowed_output_ids | array<string> | 否 | Binding 允许选择的输出端点集合 |
| default_output_id | string | 否 | 该 Binding 默认输出端点 ID |
| disabled | boolean | 否 | 是否停用；省略为 false |
| feishu | object | 否 | 飞书机器人接入配置；拒绝未声明字段 |
| feishu.api_base | string | 否 | 飞书供应商 API 基址，默认 https://open.feishu.cn |
| feishu.app_id | string | 是 | 飞书企业自建应用 App ID |
| feishu.app_secret_env | string | 是 | 飞书 App Secret 的 channel 专用引用 |
| feishu.bot_open_id | string | 否 | 机器人 open_id，用于群聊 @ 判断 |
| feishu.default_chat_id | string | 否 | 无原始消息时主动推送的飞书 chat_id |
| feishu.encrypt_key_env | string | 否 | 可选飞书 Encrypt Key 的 channel 专用引用 |
| feishu.group_policy | string | 否 | 飞书群聊策略 mention 或 all，默认 mention |
| feishu.tenant_key | string | 否 | 可选的飞书企业 tenant_key 固定校验值，不等于本服务 tenant_id |
| feishu.verification_token_env | string | 是 | 飞书 Verification Token 的 channel 专用引用 |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| kind | string | 是 | 操作/渠道/产物种类，详见对应对象 |
| webhook | object | 否 | 标准 Webhook 入站鉴权配置；拒绝未声明字段 |
| webhook.keys | map<string,string> | 是 | 签名 key_id → webhook 专用秘密引用 |

### 19.38 ChannelBinding

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 ChannelBindingWrite 相同的字段沿用上节定义：agent_id, allowed_agent_ids, allowed_output_ids, default_output_id, disabled, feishu, id, kind, webhook。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.39 EnvironmentWrite

driver 缺省=docker，timeout默认120秒。Docker必须有sha256固定镜像；local显式启用且拒绝容器/资源/mount字段，超时和输出管理不等于系统沙箱。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| cli_env_refs | map<string,string> | 否 | 子进程环境变量名 → CLI 专用秘密引用 |
| cli_mounts | map<string,string> | 否 | Docker CLI 只读挂载目标 → 租户受管理相对路径；local 不适用 |
| cpu_millis | integer | 否 | Docker CPU 配额，1000 约等于 1 CPU，默认 1000；local 不支持 |
| gid | integer | 否 | Docker 用户组 ID；local 不适用 |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| image | string | 否 | Docker 镜像，必须用 @sha256:固定摘要；local 不适用 |
| memory_mib | integer | 否 | Docker 内存上限 MiB，默认 256；local 不支持 |
| network | string | 否 | Docker 网络策略，默认 none；禁止 host；local 不适用 |
| pids | integer | 否 | Docker 进程数上限，默认 64；local 不支持 |
| timeout_seconds | integer | 否 | 调用/命令超时秒数，具体默认值依资源而异 |
| uid | integer | 否 | Docker 非 root 用户 ID；local 不适用 |
| driver | string | 否 | 执行驱动 docker/local；省略为 docker，local 需要部署显式允许；可选 ["docker","local"] |

### 19.40 Environment

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 EnvironmentWrite 相同的字段沿用上节定义：cli_env_refs, cli_mounts, cpu_millis, driver, gid, id, image, memory_mib, network, pids, timeout_seconds, uid。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.41 KnowledgeSourceWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| api_key_env | string | 否 | 专用凭证引用：已注册环境变量名或 secret:ID；不是 Key 明文 |
| endpoint | string | 是 | 模型/MCP/检索服务地址，按资源解释 |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| source_ids | array<string> | 是 | 外部检索端允许访问的知识来源集合 |
| timeout_seconds | integer | 否 | 调用/命令超时秒数，具体默认值依资源而异 |
| top_k | integer | 否 | 检索条数上限 |

### 19.42 KnowledgeSource

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 KnowledgeSourceWrite 相同的字段沿用上节定义：api_key_env, endpoint, id, source_ids, timeout_seconds, top_k。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.43 MCPServerWrite

http需要endpoint，stdio需要command和execution。allowed_tools省略为全部/[]为无的运行配置语义与当前Schema required存在差异。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| allowed_tools | array<string> | 是 | 允许的 MCP 工具名称；省略表示全部，显式 [] 表示无工具 |
| bearer_token_env | string | 否 | MCP 专用 Bearer 凭证引用 |
| command | array<string> | 否 | 可执行文件及参数组成的 argv 数组；首项应为绝对路径 |
| endpoint | string | 否 | 模型/MCP/检索服务地址，按资源解释 |
| execution | object | 否 | stdio MCP 使用的执行环境内联策略；拒绝未声明字段 |
| execution.cli_env_refs | map<string,string> | 否 | 子进程环境变量名 → CLI 专用秘密引用 |
| execution.cli_mounts | map<string,string> | 否 | Docker CLI 只读挂载目标 → 租户受管理相对路径；local 不适用 |
| execution.cpu_millis | integer | 否 | Docker CPU 配额，1000 约等于 1 CPU，默认 1000；local 不支持 |
| execution.gid | integer | 否 | Docker 用户组 ID；local 不适用 |
| execution.image | string | 否 | Docker 镜像，必须用 @sha256:固定摘要；local 不适用 |
| execution.memory_mib | integer | 否 | Docker 内存上限 MiB，默认 256；local 不支持 |
| execution.network | string | 否 | Docker 网络策略，默认 none；禁止 host；local 不适用 |
| execution.pids | integer | 否 | Docker 进程数上限，默认 64；local 不支持 |
| execution.timeout_seconds | integer | 否 | 调用/命令超时秒数，具体默认值依资源而异 |
| execution.uid | integer | 否 | Docker 非 root 用户 ID；local 不适用 |
| execution.driver | string | 否 | 执行驱动 docker/local；省略为 docker，local 需要部署显式允许；可选 ["docker","local"] |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| prompt_names | array<string> | 否 | 明确允许获取的 MCP prompt 名称 |
| resource_uris | array<string> | 否 | 明确允许读取的 MCP resource URI |
| timeout_seconds | integer | 否 | 调用/命令超时秒数，具体默认值依资源而异 |
| transport | string | 是 | MCP 传输方式 http 或 stdio |

### 19.44 MCPServer

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 MCPServerWrite 相同的字段沿用上节定义：allowed_tools, bearer_token_env, command, endpoint, execution, id, prompt_names, resource_uris, timeout_seconds, transport。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.45 ModelProfileWrite

api_key_env 必须是专用引用；官方 Responses 使用 openai_responses，DeepSeek 等兼容服务使用 openai_chat。模型参数细节依供应商协议。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| api_key_env | string | 是 | 专用凭证引用：已注册环境变量名或 secret:ID；不是 Key 明文 |
| context_window | integer | 否 | 应用允许的上下文 token 预算；0 默认 64000 |
| endpoint | string | 是 | 模型/MCP/检索服务地址，按资源解释 |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| max_output_tokens | integer | 否 | 单次输出预算；省略时按窗口预算归一化 |
| model_id | string | 是 | 供应商要求的完整模型名称 |
| parameters | object | 否 | 模型供应商参数对象，按所选协议解释 |
| protocol | string | 否 | 模型协议：openai_chat 或 openai_responses |
| timeout_seconds | integer | 否 | 模型请求超时秒数，省略采用配置默认值 |

### 19.46 ModelProfile

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 ModelProfileWrite 相同的字段沿用上节定义：api_key_env, context_window, endpoint, id, max_output_tokens, model_id, parameters, protocol, timeout_seconds。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.47 ProcessToolWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| command | array<string> | 是 | 可执行文件及参数组成的 argv 数组；首项应为绝对路径 |
| description | string | 是 | 说明文字 |
| environment_id | string | 是 | 本项目执行环境配置 ID |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| input_schema | any | 是 | 进程工具 JSON 输入 Schema |
| name | string | 是 | 名称 |
| output_schema | any | 否 | 可选的 JSON 输出 Schema |

### 19.48 ProcessTool

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 ProcessToolWrite 相同的字段沿用上节定义：command, description, environment_id, id, input_schema, name, output_schema。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.49 SkillWrite

path 为服务端受管理包路径，仅登记，不上传；读取 Skill 对象不返回该路径。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| alias | string | 否 | Skill 对外别名，用于避免同名冲突 |
| override | boolean | 否 | 是否明确覆盖同名 Skill |
| path | string | 是 | 服务端已存在的 Skill 包相对路径；不支持由请求写入任意宿主路径 |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |

### 19.50 Skill

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| alias | string | 否 | Skill 对外别名，用于避免同名冲突 |
| override | boolean | 否 | 是否明确覆盖同名 Skill |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |
| source | string | 否 | Skill 来源描述，管理接口返回 managed；可选 ["managed"] |
| content_version | string | 否 | Skill 内容的不可变版本哈希 |
| name | string | 否 | 名称 |
| description | string | 否 | 说明文字 |
| files | map<string,string> | 否 | Skill 包文件清单 |

### 19.51 WebhookEndpointWrite

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| disabled | boolean | 否 | 是否停用；省略为 false |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| max_attempts | integer | 否 | 最大尝试次数，按对象语义解释 |
| signing_key_env | string | 是 | webhook 专用签名秘密引用 |
| signing_key_id | string | 是 | 对外暴露的签名 Key 版本/标识 |
| url | string | 是 | 预配置的 Webhook 接收 URL |

### 19.52 WebhookEndpoint

读取对象 Schema 中必定存在的字段：id, tenant_id, revision_id, version, retired。

与 WebhookEndpointWrite 相同的字段沿用上节定义：disabled, id, max_attempts, signing_key_env, signing_key_id, url。这些字段在读取对象中的必填性以读取响应 Schema 为准；下表仅展开新增/不同字段。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 是 | 不可变配置修订 ID |
| version | integer | 是 | 资源乐观锁版本号 |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.53 TenantWrite

平台创建必须有 id；租户 T PATCH 不能含 id、enabled、limits。预算0表示使用既有默认归一化，不是0秒或0步执行。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| name | string | 否 | 名称 |
| description | string | 否 | 说明文字 |
| enabled | boolean | 否 | 是否启用；计划创建省略时 true |
| default_model_profile_id | string | 否 | 本项目默认模型配置 ID |
| default_max_steps | integer | 否 | 项目默认 Run 模型步骤预算；0 使用全局默认；最小 0；最大 1000 |
| default_max_attempts | integer | 否 | 项目默认每步骤尝试预算；0 使用全局默认；最小 0；最大 10 |
| default_max_run_seconds | integer | 否 | 项目默认 Run 活跃时长预算；0 使用全局默认；最小 0；最大 86400 |
| default_context | object | 否 | 项目默认上下文压缩策略；拒绝未声明字段 |
| default_context.keep_recent_tokens | integer | 否 | 压缩时保留近期完整消息预算；默认窗口的 1/4 |
| default_context.max_compactions | integer | 否 | 每 Run 最大压缩次数，默认 8，范围 1–64 |
| default_context.max_summary_attempts | integer | 否 | 摘要最大尝试数，默认 2，范围 1–5 |
| default_context.safety_tokens | integer | 否 | 安全预留预算；默认 min(1024,窗口/10) |
| default_context.summary_tokens | integer | 否 | 摘要预算；默认 min(2048,窗口/8) |
| default_context.trigger_ratio | number | 否 | 达到可用上下文预算的该比例时压缩，默认 0.8，范围 0.5–0.95 |
| limits | RuntimeLimits | 否 | 项目有效运行限额；项目配置 T 不可修改，由平台 P 设置 |

### 19.54 Tenant

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| name | string | 否 | 名称 |
| description | string | 否 | 说明文字 |
| enabled | boolean | 否 | 是否启用；计划创建省略时 true |
| default_model_profile_id | string | 否 | 本项目默认模型配置 ID |
| tenant_id | string | 否 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 否 | 不可变配置修订 ID |
| version | integer | 否 | 资源乐观锁版本号 |
| retired | boolean | 否 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |
| default_max_steps | integer | 否 | 项目默认 Run 模型步骤预算；0 使用全局默认；最小 0；最大 1000 |
| default_max_attempts | integer | 否 | 项目默认每步骤尝试预算；0 使用全局默认；最小 0；最大 10 |
| default_max_run_seconds | integer | 否 | 项目默认 Run 活跃时长预算；0 使用全局默认；最小 0；最大 86400 |
| default_context | object | 否 | 项目默认上下文压缩策略；拒绝未声明字段 |
| default_context.keep_recent_tokens | integer | 否 | 压缩时保留近期完整消息预算；默认窗口的 1/4 |
| default_context.max_compactions | integer | 否 | 每 Run 最大压缩次数，默认 8，范围 1–64 |
| default_context.max_summary_attempts | integer | 否 | 摘要最大尝试数，默认 2，范围 1–5 |
| default_context.safety_tokens | integer | 否 | 安全预留预算；默认 min(1024,窗口/10) |
| default_context.summary_tokens | integer | 否 | 摘要预算；默认 min(2048,窗口/8) |
| default_context.trigger_ratio | number | 否 | 达到可用上下文预算的该比例时压缩，默认 0.8，范围 0.5–0.95 |
| limits | RuntimeLimits | 否 | 项目有效运行限额；项目配置 T 不可修改，由平台 P 设置 |

### 19.55 SecretWrite

创建 value/purpose 必需，更新可保留旧明文；value 仅写入。purpose 与访问 Key 的 purpose 不同。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| purpose | string | 是 | model/cli/mcp/retrieval/channel/webhook 中的一项；可选 ["model","cli","mcp","retrieval","channel","webhook"] |
| value | string | 是 | 仅写入的 Secret 明文；读取永不回显；最短 1；最长 65536 |
| description | string | 否 | 说明文字 |
| disabled | boolean | 否 | 是否停用；省略为 false |

### 19.56 Secret

无 value 字段；mask 不是可用于调用外部模型的 Key。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| purpose | string | 否 | 秘密用途或访问 Key 用途，二者枚举不同，见章节；可选 ["model","cli","mcp","retrieval","channel","webhook"] |
| description | string | 否 | 说明文字 |
| disabled | boolean | 否 | 是否停用；省略为 false |
| tenant_id | string | 否 | 项目/租户标识，由凭证或已绑定渠道确定 |
| revision_id | string | 否 | 不可变配置修订 ID |
| version | integer | 否 | 资源乐观锁版本号 |
| retired | boolean | 否 | 配置是否已退休；退休不等于清理历史文件 |
| created_at | string | 否 | 创建时间，RFC3339 UTC；编码 "date-time" |
| updated_at | string | 否 | 最近更新时间，RFC3339 UTC；编码 "date-time" |
| mask | string | 否 | Secret 的脱敏占位值，不是可用凭证 |

### 19.57 AccessKeyWrite

签发时 subject_id/purpose 实际必需；轮换时可省略，沿用旧身份/用途/作用域。expires_at 必须在未来。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| subject_id | string | 否 | 稳定调用主体标识，换 Key 后仍保留 |
| purpose | string | 否 | app_runtime 或 tenant_config；新签发必填，轮换时沿用旧值；可选 ["tenant_config","app_runtime"] |
| allowed_agent_ids | array<string> | 否 | 凭证/渠道允许的 Agent ID 集合；默认和空数组语义见章节 |
| allowed_binding_ids | array<string> | 否 | 应用凭证允许的 Binding 集合；省略为不限，[] 为无权限 |
| expires_at | string | 否 | 过期时间，RFC3339；发 Key 时必须晚于当前时间；编码 "date-time" |
| grace_seconds | integer | 否 | 旧 Key 宽限期秒数，范围 0–86400；最小 0；最大 86400 |

### 19.58 IssuedAccessKey

只有签发/轮换写响应和同一幂等写重放返回 key 明文。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| credential | AccessCredential | 是 | 访问 Key 的元数据 AccessCredential |
| key | string | 是 | 新签发/轮换的访问 Key 明文，只在该写响应及同幂等重放中返回 |

### 19.59 InputFile

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 否 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 否 | 接入渠道绑定 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| expires_at | string | 否 | 过期时间，RFC3339；发 Key 时必须晚于当前时间；编码 "date-time" |
| filename | string | 是 | 安全化后的文件名 |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| media_type | string | 是 | 内容 MIME 类型 |
| sha256 | string | 是 | 内容 SHA-256 摘要 |
| size | integer | 是 | 字节数 |
| state | string | 是 | uploading 或 ready；只有 ready 可以下载/进入任务；可选 ["uploading","ready","deleted"] |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| uploaded_by | object | 是 | 上传主体标识；拒绝未声明字段 |
| uploaded_by.subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| uploaded_by.subject_type | string | 是 | 身份类型，当前为 application |
| uploaded_by.tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| uploaded_by.user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |

### 19.60 ConversationPatch

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| metadata | ['object', 'null'] | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |
| status | string | 否 | 当前状态，取值和迁移见对应章节；可选 ["active","archived"] |
| title | ['string', 'null'] | 否 | 会话或文档标题；会话标题最多 512 UTF-8 字节 |

### 19.61 ModelAttemptView

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| attempt_number | integer | 是 | 模型尝试编号 |
| context_boundary | object | 否 | 该次模型调用的上下文覆盖范围；拒绝未声明字段 |
| context_boundary.base_compaction_id | string | 否 | 基于哪个已有压缩检查点继续压缩 |
| context_boundary.first_message_seq | string | 否 | 上下文第一条消息序号 |
| context_boundary.last_message_seq | string | 否 | 上下文最后一条消息序号 |
| error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| finished_at | string | 否 | 结束时间，尚未结束可不返回；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| message_count | integer | 是 | 该模型请求的上下文消息数 |
| model_id | string | 是 | 供应商要求的完整模型名称 |
| model_profile_id | string | 是 | 本项目模型配置 ID |
| purpose | string | 是 | 秘密用途或访问 Key 用途，二者枚举不同，见章节 |
| run_id | string | 是 | 后台任务 Run ID |
| secret_version_ids | array<string> | 是 | 调用时固定/记录的 Secret 版本标识，不含明文 |
| started_at | string | 是 | 开始时间，尚未开始可不返回；编码 "date-time" |
| status | string | 是 | 当前状态，取值和迁移见对应章节 |
| tool_count | integer | 是 | 该模型请求可见工具数 |
| usage | object | 是 | 模型用量汇总 Usage；拒绝未声明字段 |
| usage.input_tokens | integer | 是 | 输入 token 数（供应商报告） |
| usage.output_tokens | integer | 是 | 输出 token 数（供应商报告） |
| usage.total_tokens | integer | 是 | 总 token 数（供应商报告） |

### 19.62 ToolInvocationView

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| attempt_history_limited | boolean | 否 | 执行尝试历史是否达到返回数量上限 |
| attempt_id | string | 是 | 模型尝试 ID |
| confirmation | string | 是 | 结果核对状态：pending/in_progress/uncertain/confirmed/terminated 等 |
| conversation_id | string | 是 | 持久会话 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| execution_attempt_id | string | 是 | 一次实际工具执行尝试 ID |
| execution_attempts | array<object> | 否 | 最近最多 100 次工具执行尝试摘要 |
| execution_attempts[].authorization_resolution_id | string | 否 | 授权此次执行重试的处置记录 ID |
| execution_attempts[].confirmation | string | 是 | 结果核对状态：pending/in_progress/uncertain/confirmed/terminated 等 |
| execution_attempts[].created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| execution_attempts[].id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| execution_attempts[].invocation_id | string | 是 | 逻辑工具调用 ID |
| execution_attempts[].result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| execution_attempts[].result.artifact_refs | array<string> | 是 | 完整日志/结果的受控产物引用 |
| execution_attempts[].result.canceled | boolean | 是 | 工具是否已知被取消 |
| execution_attempts[].result.error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| execution_attempts[].result.exit_code | integer | 是 | 进程退出码 |
| execution_attempts[].result.timed_out | boolean | 是 | 工具是否已知超时 |
| execution_attempts[].result.total_bytes | integer | 是 | 工具输出总字节数 |
| execution_attempts[].result.truncated | boolean | 是 | 可见输出是否被截断 |
| execution_attempts[].run_id | string | 是 | 后台任务 Run ID |
| execution_attempts[].start_authorized | boolean | 是 | 是否已持久化允许启动的决定 |
| execution_attempts[].state | string | 是 | 当前对象状态，取值见对应章节 |
| execution_attempts[].updated_at | string | 是 | 最近更新时间，RFC3339 UTC；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| result.artifact_refs | array<string> | 是 | 完整日志/结果的受控产物引用 |
| result.canceled | boolean | 是 | 工具是否已知被取消 |
| result.error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| result.exit_code | integer | 是 | 进程退出码 |
| result.timed_out | boolean | 是 | 工具是否已知超时 |
| result.total_bytes | integer | 是 | 工具输出总字节数 |
| result.truncated | boolean | 是 | 可见输出是否被截断 |
| run_id | string | 是 | 后台任务 Run ID |
| start_authorized | boolean | 是 | 是否已持久化允许启动的决定 |
| state | string | 是 | 当前对象状态，取值见对应章节 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| tool_call_id | string | 是 | 模型协议的 tool_call 标识 |
| tool_name | string | 是 | 宿主确认的工具名称 |

### 19.63 ToolLogPage

offset是持久诊断事件投影的增量位置；result是安全摘要，原始stdout/stderr不在此返回。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| has_more | boolean | 是 | 是否仍有下一页 |
| items | array<object> | 是 | 当前页条目数组 |
| items[].execution_attempt_id | string | 否 | 一次实际工具执行尝试 ID |
| items[].offset | integer | 是 | 诊断日志的增量偏移，不是操作系统日志文件字节地址 |
| items[].result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| items[].result.artifact_refs | array<string> | 是 | 完整日志/结果的受控产物引用 |
| items[].result.canceled | boolean | 是 | 工具是否已知被取消 |
| items[].result.error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| items[].result.exit_code | integer | 是 | 进程退出码 |
| items[].result.timed_out | boolean | 是 | 工具是否已知超时 |
| items[].result.total_bytes | integer | 是 | 工具输出总字节数 |
| items[].result.truncated | boolean | 是 | 可见输出是否被截断 |
| items[].timestamp | string | 是 | 日志记录时间；编码 "date-time" |
| items[].type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| next_offset | integer | 是 | 下一次读取诊断日志的偏移 |

### 19.64 Workspace

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 是 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| config_revision | string | 是 | Run/工作区固定的配置修订标识 |
| conversation_id | string | 是 | 持久会话 ID |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| storage | object | 否 | 有预算的工作区占用统计；不是完整文件树；拒绝未声明字段 |
| storage.file_count | integer | 是 | 已扫描普通文件数量 |
| storage.logical_bytes | integer | 是 | 已扫描文件逻辑字节数 |
| storage.partial | boolean | 是 | 扫描是否不完整或期间目录发生变化 |
| storage.state | string | 是 | 当前对象状态，取值见对应章节 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| updated_at | string | 是 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.65 Schedule

ETag 为版本与动态调度代数的组合，自动触发也可使旧编辑版本失效。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 否 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| conversation_policy | object | 否 | 定时任务的上下文复用策略；拒绝未声明字段 |
| conversation_policy.conversation_id | string | 否 | 持久会话 ID |
| conversation_policy.type | string | 否 | 对象/事件/策略类型，按具体上下文取值；可选 ["independent","existing"]；默认 "independent" |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| delivery_endpoint_id | string | 否 | 本次任务/计划选择的预配置输出端点 ID，不能传任意回调 URL |
| enabled | boolean | 是 | 是否启用；计划创建省略时 true；默认 true |
| generation | integer | 是 | 计划动态调度代数，与 version 一同组成 ETag |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| initiated_by | object | 是 | 发起任务/操作/处置时的 Principal；拒绝未声明字段 |
| initiated_by.subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| initiated_by.subject_type | string | 是 | 身份类型，当前为 application |
| initiated_by.tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| initiated_by.user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |
| input_template | object | 是 | 每次计划触发时使用的输入模板；拒绝未声明字段 |
| input_template.content | array<object> | 是 | 内容块数组；输入要求 1–32 个块 |
| input_template.content[].file_id | string | 否 | 上传输入文件 ID |
| input_template.content[].text | string | 否 | 文字内容；输入非空，全部输入文字合计最多 256 KiB |
| input_template.content[].type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| last_firing_id | string | 否 | 最近触发记录 ID |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |
| misfire_policy | string | 否 | 错过触发点处理：coalesce 合并一次或 skip 跳过；可选 ["coalesce","skip"]；默认 "coalesce" |
| name | string | 否 | 名称 |
| next_run_at | string | 是 | 计划下一自动触发时间；编码 "date-time" |
| overlap_policy | string | 否 | 重叠处理，当前只支持 skip；可选 ["skip"]；默认 "skip" |
| retired | boolean | 是 | 配置是否已退休；退休不等于清理历史文件 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| timezone | string | 否 | IANA 时区名称，默认 Asia/Shanghai；不支持 Local；默认 "Asia/Shanghai" |
| trigger | object | 是 | 定时任务触发器；拒绝未声明字段 |
| trigger.expression | string | 否 | 标准五字段 Cron 表达式（分钟、小时、日、月、星期） |
| trigger.interval_seconds | integer | 否 | interval 周期秒数，1–31536000 且不低于部署有效下限 |
| trigger.type | string | 是 | 对象/事件/策略类型，按具体上下文取值；可选 ["cron","interval"] |
| updated_at | string | 是 | 最近更新时间，RFC3339 UTC；编码 "date-time" |
| version | integer | 是 | 资源乐观锁版本号 |

### 19.66 ScheduleDefinition

cron要求expression，interval要求interval_seconds，两个分支字段不能同时混用。enabled省略true；默认独立上下文、Asia/Shanghai、coalesce、skip。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| agent_id | string | 否 | Agent ID；创建会话/计划时可使用渠道默认值 |
| binding_id | string | 是 | 接入渠道绑定 ID |
| conversation_policy | object | 否 | 定时任务的上下文复用策略；拒绝未声明字段 |
| conversation_policy.conversation_id | string | 否 | 持久会话 ID |
| conversation_policy.type | string | 否 | 对象/事件/策略类型，按具体上下文取值；可选 ["independent","existing"]；默认 "independent" |
| delivery_endpoint_id | string | 否 | 本次任务/计划选择的预配置输出端点 ID，不能传任意回调 URL |
| enabled | boolean | 否 | 是否启用；计划创建省略时 true；默认 true |
| id | string | 否 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| input_template | object | 是 | 每次计划触发时使用的输入模板；拒绝未声明字段 |
| input_template.content | array<object> | 是 | 内容块数组；输入要求 1–32 个块 |
| input_template.content[].file_id | string | 否 | 上传输入文件 ID |
| input_template.content[].text | string | 否 | 文字内容；输入非空，全部输入文字合计最多 256 KiB |
| input_template.content[].type | string | 是 | 对象/事件/策略类型，按具体上下文取值 |
| metadata | object | 否 | 业务附加 JSON 对象，常规请求最多 16 KiB，不参与越权授权 |
| misfire_policy | string | 否 | 错过触发点处理：coalesce 合并一次或 skip 跳过；可选 ["coalesce","skip"]；默认 "coalesce" |
| name | string | 否 | 名称 |
| overlap_policy | string | 否 | 重叠处理，当前只支持 skip；可选 ["skip"]；默认 "skip" |
| timezone | string | 否 | IANA 时区名称，默认 Asia/Shanghai；不支持 Local；默认 "Asia/Shanghai" |
| trigger | object | 是 | 定时任务触发器；拒绝未声明字段 |
| trigger.expression | string | 否 | 标准五字段 Cron 表达式（分钟、小时、日、月、星期） |
| trigger.interval_seconds | integer | 否 | interval 周期秒数，1–31536000 且不低于部署有效下限 |
| trigger.type | string | 是 | 对象/事件/策略类型，按具体上下文取值；可选 ["cron","interval"] |

### 19.67 ScheduleFiring

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| conversation_id | string | 否 | 持久会话 ID |
| error | object | 否 | 持久错误对象 Error；成功时可不返回或为 null；拒绝未声明字段 |
| error.code | string | 是 | 机器可识别错误码；不要解析中文/英文错误文字做分支 |
| error.message | string | 是 | 持久 Error 的可读错误信息 |
| error.retryable | boolean | 是 | 是否允许按策略重试；不代表可以重放未知业务副作用 |
| error.stage | string | 否 | 发生错误的处理阶段 |
| error.status | integer | 是 | 当前状态，取值和迁移见对应章节 |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| initiated_by | object | 是 | 发起任务/操作/处置时的 Principal；拒绝未声明字段 |
| initiated_by.subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| initiated_by.subject_type | string | 是 | 身份类型，当前为 application |
| initiated_by.tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| initiated_by.user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |
| misfire | boolean | 是 | 是否属于错过时间点后的处理 |
| occurred_at | string | 是 | 事件发生时间，RFC3339 UTC；编码 "date-time" |
| reason | string | 否 | 处置或跳过原因 |
| run_id | string | 否 | 后台任务 Run ID |
| schedule_id | string | 是 | 定时计划 ID |
| schedule_version | integer | 是 | 该次触发使用的计划版本 |
| scheduled_for | string | 否 | 计划原本应触发的时间点；编码 "date-time" |
| status | string | 是 | 当前状态，取值和迁移见对应章节；可选 ["submitted","skipped","failed"] |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| trigger_type | string | 是 | 任务/触发来源，如 api、webhook、feishu、schedule 或 compaction，具体以响应为准；可选 ["scheduled","manual"] |

### 19.68 ResolutionCommand

confirm_result 条件必填 result；terminate/authorize_retry 不用提供伪造结果。使用当前 Run ETag，已有取消意图不能授权重试。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| action | string | 是 | 未知工具结果处置动作：confirm_result/terminate/authorize_retry；可选 ["confirm_result","terminate","authorize_retry"] |
| invocation_id | string | 是 | 逻辑工具调用 ID |
| reason | string | 是 | 处置或跳过原因；最短 1；最长 4096 |
| result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| result.artifact_refs | array<string> | 否 | 完整日志/结果的受控产物引用 |
| result.canceled | boolean | 是 | 工具是否已知被取消 |
| result.data | any | 否 | 类型相关的业务载荷；其结构由事件类型决定 |
| result.error | object | 否 | 持久错误对象 Error；成功时可不返回或为 null；拒绝未声明字段 |
| result.error.code | string | 是 | 机器可识别错误码；不要解析中文/英文错误文字做分支 |
| result.error.message | string | 是 | 持久 Error 的可读错误信息 |
| result.error.retryable | boolean | 是 | 是否允许按策略重试；不代表可以重放未知业务副作用 |
| result.error.stage | string | 否 | 发生错误的处理阶段 |
| result.error.status | integer | 是 | 当前状态，取值和迁移见对应章节 |
| result.exit_code | integer | 是 | 进程退出码 |
| result.sources | array<object> | 否 | 工具结果携带的外部证据引用，不包含宿主路径 |
| result.sources[].document_id | string | 否 | 外部知识文档标识 |
| result.sources[].source_id | string | 否 | 检索来源标识，必须属于宿主允许的 source_ids |
| result.sources[].title | string | 否 | 会话或文档标题；会话标题最多 512 UTF-8 字节 |
| result.sources[].url | string | 是 | 预配置的 Webhook 接收 URL |
| result.stderr | string | 是 | 工具已捕获的标准错误输出；不属于普通诊断日志API的原始输出 |
| result.stdout | string | 是 | 工具已捕获的标准输出；只在适用 ToolResult 协议中传输 |
| result.timed_out | boolean | 是 | 工具是否已知超时 |
| result.total_bytes | integer | 是 | 工具输出总字节数 |
| result.truncated | boolean | 是 | 可见输出是否被截断 |

### 19.69 Resolution

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| action | string | 是 | 未知工具结果处置动作：confirm_result/terminate/authorize_retry |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| execution_attempt_id | string | 是 | 一次实际工具执行尝试 ID |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| initiated_by | object | 是 | 发起任务/操作/处置时的 Principal；拒绝未声明字段 |
| initiated_by.subject_id | string | 是 | 稳定调用主体标识，换 Key 后仍保留 |
| initiated_by.subject_type | string | 是 | 身份类型，当前为 application |
| initiated_by.tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |
| initiated_by.user_id | string | 否 | 预留最终用户标识，当前不实现用户登录 |
| invocation_id | string | 是 | 逻辑工具调用 ID |
| new_execution_attempt_id | string | 否 | 明确授权重试后创建的全新执行尝试 ID |
| operation_id | string | 是 | 异步管理/维护操作 ID |
| reason | string | 是 | 处置或跳过原因 |
| result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| result.artifact_refs | array<string> | 是 | 完整日志/结果的受控产物引用 |
| result.canceled | boolean | 是 | 工具是否已知被取消 |
| result.error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| result.exit_code | integer | 是 | 进程退出码 |
| result.timed_out | boolean | 是 | 工具是否已知超时 |
| result.total_bytes | integer | 是 | 工具输出总字节数 |
| result.truncated | boolean | 是 | 可见输出是否被截断 |
| run_id | string | 是 | 后台任务 Run ID |
| run_status | string | 是 | 处置决定提交时原 Run 的状态，不保证为终态 |
| tenant_id | string | 是 | 项目/租户标识，由凭证或已绑定渠道确定 |

### 19.70 ToolExecutionAttempt

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| authorization_resolution_id | string | 否 | 授权此次执行重试的处置记录 ID |
| confirmation | string | 是 | 结果核对状态：pending/in_progress/uncertain/confirmed/terminated 等 |
| created_at | string | 是 | 创建时间，RFC3339 UTC；编码 "date-time" |
| id | string | 是 | 当前对象标识；资源创建时是否可省略以接口说明为准 |
| invocation_id | string | 是 | 逻辑工具调用 ID |
| result | object | 否 | 操作结果或工具结果，类型随操作而异；拒绝未声明字段 |
| result.artifact_refs | array<string> | 是 | 完整日志/结果的受控产物引用 |
| result.canceled | boolean | 是 | 工具是否已知被取消 |
| result.error_code | string | 否 | 诊断视图中的错误码，不回显原始秘密 |
| result.exit_code | integer | 是 | 进程退出码 |
| result.timed_out | boolean | 是 | 工具是否已知超时 |
| result.total_bytes | integer | 是 | 工具输出总字节数 |
| result.truncated | boolean | 是 | 可见输出是否被截断 |
| run_id | string | 是 | 后台任务 Run ID |
| start_authorized | boolean | 是 | 是否已持久化允许启动的决定 |
| state | string | 是 | 当前对象状态，取值见对应章节 |
| updated_at | string | 是 | 最近更新时间，RFC3339 UTC；编码 "date-time" |

### 19.71 CheckCommand

默认{}；模型仅支持probe="tool_call"，空值为普通文本探测；query仅知识检索检查可用，最长8192字节。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| probe | string | 否 | 模型检查仅允许空值/tool_call；tool 仅观察工具调用、不实际执行；可选 ["tool_call"] |
| query | string | 否 | 检索词或检查时的最小查询词；最长 8192 |

### 19.72 RuntimeLimits

项目0/省略继承平台；项目不得提高容量/资源上限，min_interval_seconds只能比平台更严格。部署默认值不是固定对外承诺，读取/v1/info获取当前值。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| max_active_checks | integer | 否 | 同时执行的检查上限；平台默认 2 |
| max_active_runs | integer | 否 | 允许同时活跃的 Run 上限；平台默认 20 |
| max_check_jobs | integer | 否 | 未完成检查作业容量；平台默认 100 |
| max_environment_cpu_millis | integer | 否 | Docker CPU 策略上限；平台默认 8000 |
| max_environment_memory_mib | integer | 否 | Docker 内存策略上限；平台默认 4096 MiB |
| max_environment_pids | integer | 否 | Docker 进程数策略上限；平台默认 512 |
| max_environment_seconds | integer | 否 | 执行超时策略上限；平台默认 86400 秒 |
| max_queued_runs | integer | 否 | 排队 Run 上限；平台默认 1000 |
| max_ready_files | integer | 否 | 输入文件容量；平台默认 1024，uploading 预留也占用 |
| max_schedules | integer | 否 | 未退休计划上限；平台默认 100 |
| min_interval_seconds | integer | 否 | interval 计划最小间隔；平台默认 1 秒 |

### 19.73 ToolDefinition

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| description | string | 是 | 说明文字 |
| name | string | 是 | 名称 |
| parameters | any | 是 | 模型供应商参数对象，按所选协议解释 |
| route | object | 否 | 工具声明的宿主路由信息，不由模型选择租户；拒绝未声明字段 |
| route.adapter | string | 是 | 工具适配器名称 |
| route.kind | string | 是 | 操作/渠道/产物种类，详见对应对象 |
| route.name | string | 是 | 名称 |
| route.server_id | string | 是 | MCP/检索服务配置标识 |
| route.version | string | 是 | 资源乐观锁版本号 |

### 19.74 AssistantDelta

没有持久 SSE ID，不可用于更新恢复游标；按消息/attempt/index 去重，缺失片段等待完整提交结果。

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| type | string | 是 | 对象/事件/策略类型，按具体上下文取值；固定 "assistant.delta" |
| conversation_id | string | 是 | 持久会话 ID |
| run_id | string | 是 | 后台任务 Run ID |
| attempt_id | string | 是 | 模型尝试 ID |
| message_id | string | 是 | 消息 ID |
| delta_index | integer | 是 | 同一消息、同一模型 attempt 内从 0 开始的片段序号；最小 0 |
| text | string | 否 | 文字内容；输入非空，全部输入文字合计最多 256 KiB |

### 19.75 StreamReady

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| conversation_id | string | 是 | 持久会话 ID |
| after_event_id | string | 是 | SSE/事件重放的排他起始边界 |

### 19.76 StreamError

| 字段 | 类型 | Schema 必填 | 含义与约束 |
| --- | --- | --- | --- |
| code | string | 是 | 固定 RECONNECT_REQUIRED；只表示需要恢复连接；固定 "RECONNECT_REQUIRED" |

## 20. 评审重点、契约差异与后续边界

本章把“运行时已经如此”和“标准接口仍需统一”分开。以下是本轮源码核对发现的已确认差异；文档没有擅自修复源代码，也不将这份评审版当成已发布的 v2 契约。

| 项 | 当前实际行为 | 评审/后续建议 |
| --- | --- | --- |
| 公共模型 | ModelProfile 仍按项目管理；没有平台公共模型资源接口 | 确认后续平台公共模型+项目私有模型的资源归属和选择方式 |
| 手动计划触发路径 | POST /v1/schedules/{id}/triggers；/firings 仅 GET | 统一旧示例中将 POST 写成 /firings 的地方，避免客户端误接 |
| Key 列表分页 | OpenAPI列limit/cursor，但handler返回全部Key，has_more=false | 决定实现分页还是从契约移除无效参数 |
| 创建的条件必填 | TenantWrite未要求id；AccessKeyWrite未要求subject_id/purpose，但新建实际需要 | 补齐创建/轮换不同请求Schema，而不是让接入方试错 |
| 配置校验幂等头 | OpenAPI要求Idempotency-Key；实际只校验当前快照、不读取此头 | 决定保持只读检查语义还是统一写协议 |
| Key 撤销幂等 | 检查合法幂等键；重复撤销同对象是稳定无效果，但无按键缓存重放 | 明确与签发/轮换不同的保证，或补统一请求缓存 |
| ETag与304声明 | 部分文件/计划/投递读取实际支持304，但OpenAPI未完整列出条件头/状态 | 把实现已有的条件读准确补到机器契约 |
| 事件查询头 | /events与/stream实际共用Last-Event-ID解析；/events参数未列该头 | 统一两个事件入口的恢复声明 |
| InputFile列表过滤 | handler可传通用Agent/Binding过滤，OpenAPI主要列分页 | 按最终承诺补参数或限制实现 |
| 环境检查说明 | OpenAPI旧描述强调固定隔离探针；local实际非隔离，返回driver/isolated_execution | 按驱动准确描述能力，不能把local展示成隔离检查通过 |
| MCP允许工具字段 | 运行配置可省略allowed_tools为全部；写Schema要求该字段 | 确定安全默认及统一缺省/空数组语义 |
| 跨域Range下载 | 产物支持Range/If-Range；CORS允许头未包含这两项 | 若网页要跨源分段下载，需对齐CORS与暴露头 |
| Operation target_ref说明 | 不同kind目标不都为Conversation；部分描述过于单一 | 按kind定义目标/结果Schema，避免客户端硬编码错误对象 |
| 最终用户会话隔离 | 外部会话唯一键不含subject_id，更无自动user_id | 上游先明确业务键；未来用户系统落地时再定义身份边界 |
| 接口覆盖与语义 | 路由/OpenAPI清单131项已对齐，不等于所有字段约束已完全一致 | 在正式冻结SDK前优先统一本章差异并增加相应行为契约验收 |

### 20.1 建议你重点 review 的决策

- [x] 项目=租户、模型/Agent/Binding/Conversation/Run/Delivery 的组织关系是否满足后续多应用复用。
- [x] 运行时 A、租户配置 T、平台 P 的接口划分是否足够清楚；是否需要调整 Operation 列举等细粒度权限。
- [x] HTTP + SSE 的输入/取消/重放方式、事件信封与瞬态delta语义是否能成为上游稳定接入标准。
- [x] 是否接受当前的配置CRUD、CAS/幂等、条件字段和路径命名；第20章差异哪些要在正式接入前先修。
- [ ] 是否需要在下一批为平台公共模型、新后台真实调试增加接口；哪些能力继续保留为工具扩展而不扩张HTTP核。

预留扩展不等于提前公开空接口：当前不承诺 WebSocket、公共模型、用户登录/RBAC、任意文件浏览、直接工具执行、审批或知识索引 API。新增能力应先定义契约和权限，再更新 OpenAPI 与实际路由。

### 20.2 已确认的评审结论与修正方向

**后续变更。** 本节保留先前评审记录；其中 A/T/P 三种用途及凭证 `allowed_binding_ids` 已被第 20.3 节的新方向替代，尚未修改运行代码。

2026-11-26 评审已确认前四项；勾选表示设计决策通过，不表示待落地能力已经实现。本文前面各章仍描述代码基线 520e7bb 的实际契约。第五项的平台公共模型接口、新后台真实调试及扩展边界继续单独评审。

**组织关系。** 保留项目=租户；同一业务的网页与飞书可以作为同项目的不同 Binding，复用 Agent、模型配置和工具配置。Conversation 固定项目、Binding 和 Agent；不同入口不自动接续上下文。模型归属已选定平台公共模型+项目自建模型，公共模型接口与引用方式尚待落地。

**身份与授权。** 保留 A/app_runtime、T/tenant_config、P/platform 三种凭证用途；A 保留 allowed_agent_ids、allowed_binding_ids 范围，Operation 列举维持 T 专用。统一身份包含 tenant_id、subject_type、subject_id、可选 user_id；subject_id 表示调用主体，user_id 表示代表的最终用户。JWT 可携带身份与范围，不透明 Token 由服务端保存映射，均通过可信身份解析转换为内部 Principal；请求体或 metadata 不能直接授予用户身份或权限。签发用户凭证时不得超出调用方与用户可用的授权范围。

**用户接入边界。** 文档站负责自己的登录，核心预留可信用户身份解析与授权扩展，不建设完整账号系统。个人会话需检查用户归属；群聊/话题按成员或业务共享策略访问，每次 Run 单独保留发起人身份。历史、SSE、文件和产物沿用对应资源的访问策略。飞书由验证后的事件识别发送人，映射为稳定 user_id 并建立内部身份，无需为了回调强制签发 JWT；当前 sender_open_id 仅存于 metadata，尚未接通 Principal.UserID 和用户授权。新用户进入已有群聊时继续群聊上下文；独立 thread_id 解析为独立上下文。网页与飞书账号是否为同一人由身份映射决定，不按显示名自动合并。

**HTTP/SSE。** HTTP 提交、查询和取消 Run；SSE 按 Conversation 订阅并通过 run_id 区分任务。持久事件支持游标重放与去重，瞬态 delta 尽力推送；断线期间的逐字片段可能丢失，已提交完整结果可通过持久消息/快照恢复。重放事件不重跑模型或 CLI；断开订阅不取消任务，取消需显式调用接口并确认最终状态。网页恢复使用快照+后续事件；审计消费者从最后成功处理的持久事件继续，不跳过中间事实。

**配置修改。** 保留现有资源路径、POST/GET/PATCH/DELETE、JSON Merge Patch、ETag/If-Match 与 Idempotency-Key。过期版本返回 412，接入方重新读取并核对修改，不自动覆盖；同一操作重试保留原 Key、请求内容及条件头，修改内容后重新提交使用新 Key。同会话已提交任务保留提交时的配置快照；配置退役检查有效依赖并保留历史。

**正式接入前的契约修正。** 手动计划触发统一为 POST /v1/schedules/{id}/triggers，firings 只查询记录；创建与轮换拆分请求 Schema 并补齐实际必填条件；Key 列表实现真实分页；当前配置校验按只读检查语义，不强制 Idempotency-Key；Key 撤销补齐完整幂等重放。补齐条件读取、Last-Event-ID、文件列表过滤、跨域 Range 下载与 Operation 类型相关目标/结果声明。统一 MCP 工具选择的缺省、null、空数组语义与 Schema，local 环境检查准确报告 driver 和非隔离事实。修正须同步代码、OpenAPI、示例和行为契约验收，当前均作为待实现项跟踪。

### 20.3 应用与管理分离的最新设计

用户已确认：C 端应用接口与 B 端管理接口完全区分；后台统一管理员可管理全部项目，不实现细粒度管理权限；合并旧 T/P，应用身份保留项目、调用主体、可选最终用户及 Agent 范围，移除凭证 `allowed_binding_ids`。Binding 本身及 `binding_id` 继续用于渠道配置、路由与上下文归属。核心保持一个 Go 进程，管理 Web 独立进程。 用户进一步确认 B/C 接口完全隔离，同时 B 端可以查看线上会话/任务并进行运维处置。两个端分别维护路由、鉴权、handler、Schema 与 OpenAPI；取消全量运行接口镜像，B 端独立定义运行观测/处置接口，调试写入只接受自己的 debug 会话和文件。

具体资源可见性、简单管理登录、公共模型、项目调试、旧 Key/历史资源迁移和 131 项接口映射见[本地设计评审稿](superpowers/specs/2026-11-26-runtime-admin-boundary-design.md)及[飞书设计文档](https://insi-way.feishu.cn/docx/HAgZdAc5soaflqxQ33xc16prnmh)。这些具体方案处于设计评审阶段；旧服务与本文代码事实尚未迁移，不能将目标路径视为已经可用。

## 21. 完整接口索引与来源

| 编号 | 方法与路径 | 用途 |
| --- | --- | --- |
| 1 | GET /healthz | 探测 HTTP 进程是否存活；不检查模型或数据库。 |
| 2 | GET /readyz | 探测 MySQL 是否可用；数据库探测超时 2 秒，不代表全部外部依赖已配置。 |
| 3 | GET /openapi.json | 获取与二进制一同发布的 OpenAPI 3.1 JSON 契约。 |
| 4 | GET /v1/info | 读取当前 API/事件版本、功能集合及项目生效限额，供接入端做能力发现。 |
| 5 | GET /v1/catalog/agents | 列出当前凭证实际可调用的 Agent 和对应 Binding；不是可编辑的 Agent 配置列表。 |
| 6 | GET /v1/catalog/agents/{agent_id} | 读取一个可调用 Agent 的摘要、允许 Binding、输入类型和预算。 |
| 7 | POST /v1/conversations | 创建会话，或按外部会话标识解析已有会话；固定 Binding 和 Agent。 |
| 8 | GET /v1/conversations | 分页查询当前凭证可见的会话，供会话列表、历史入口使用。 |
| 9 | GET /v1/conversations/{conversation_id} | 读取会话元数据、状态和版本化 ETag。 |
| 10 | PATCH /v1/conversations/{conversation_id} | 修改标题/业务 metadata，或归档/恢复 active；不支持更换既有会话的 Agent。 |
| 11 | GET /v1/conversations/{conversation_id}/messages | 按消息序号升序分页读取已提交完整消息，不返回尚未提交的 token delta。 |
| 12 | GET /v1/conversations/{conversation_id}/snapshot | 获得一致性快照：最近消息、待执行任务和同一事务观察到的事件边界。 |
| 13 | POST /v1/conversations/{conversation_id}/runs | 把一份新输入可靠接收为异步 Run；202 返回时已持久化，尚不代表推理已开始或完成。 |
| 14 | GET /v1/runs | 分页查询当前凭证可见任务，可按会话、状态、Binding、Agent 过滤。 |
| 15 | GET /v1/runs/{run_id} | 读取一个任务的当前状态、用量、产物和最终消息 ID。 |
| 16 | POST /v1/runs/{run_id}/cancellations | 登记持久取消意图；执行器异步停止，不谎称已发生的外部副作用回滚。 |
| 17 | GET /v1/conversations/{conversation_id}/events | 从排他游标开始分页补取已持久化的会话事实事件。 |
| 18 | GET /v1/conversations/{conversation_id}/events/stream | 从历史边界重放事实，并保持 SSE 连接接收实时事实和尽力推送的回答片段。 |
| 19 | GET /v1/artifacts | 分页查询可见产物，可按会话、Run、MIME 类型、Binding、Agent 过滤。 |
| 20 | GET /v1/artifacts/{artifact_id} | 读取不可变产物元数据及摘要，不返回宿主机文件路径。 |
| 21 | GET /v1/artifacts/{artifact_id}/content | 鉴权下载不可变产物字节；支持 ETag、单段 Range 和 If-Range。 |
| 22 | POST /v1/conversations/{conversation_id}/compactions | 向会话 FIFO 队列提交一个显式摘要检查点，返回可查询的 Operation。 |
| 23 | GET /v1/conversations/{conversation_id}/compactions | 分页读取已提交的摘要检查点及覆盖边界；原始消息不会删除。 |
| 24 | GET /v1/conversations/{conversation_id}/compactions/{compaction_id} | 读取指定检查点摘要、覆盖范围、模型尝试和用量。 |
| 25 | GET /v1/operations | 查询可见的异步管理/维护操作列表；当前仅 tenant_config 可列举。 |
| 26 | GET /v1/operations/{operation_id} | 轮询操作状态与 result；资源检查/Skill 刷新还要求无限制 tenant_config。 |
| 27 | POST /v1/operations/{operation_id}/cancellations | 取消可取消的压缩或检查/刷新操作；其他 kind 返回不支持取消的冲突。 |
| 28 | GET /v1/deliveries | 查询独立结果投递任务，不等同于 Agent Run。 |
| 29 | GET /v1/deliveries/{delivery_id} | 读取投递状态、分段进度、目标摘要、错误及远端消息 ID。 |
| 30 | GET /v1/deliveries/{delivery_id}/attempts | 分页查询一次结果投递的实际发送尝试，排查失败和重试。 |
| 31 | POST /v1/deliveries/{delivery_id}/redeliveries | 重新安排原始结果事件的发送；不重新运行 Agent，不重新执行 CLI。 |
| 32 | POST /ingress/v1/webhooks/{binding_id}/events | 接收签名的标准渠道输入，解析外部上下文并持久创建/复用 Run。 |
| 33 | POST /ingress/v1/feishu/{binding_id}/events | 处理飞书回调地址校验和 v2 消息事件；同步返回供应商 ACK，异步执行并回复。 |
| 34 | POST /v1/config/model-profiles | 创建本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 35 | GET /v1/config/model-profiles | 分页列出本项目的模型服务配置。读取不触发模型推理或工具执行。 |

| 编号 | 方法与路径 | 用途 |
| --- | --- | --- |
| 36 | GET /v1/config/model-profiles/{resource_id} | 读取详情本项目的模型服务配置。读取不触发模型推理或工具执行。 |
| 37 | PATCH /v1/config/model-profiles/{resource_id} | 合并更新本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 38 | DELETE /v1/config/model-profiles/{resource_id} | 退休本项目的模型服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 39 | POST /v1/config/secrets | 创建本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 40 | GET /v1/config/secrets | 分页列出本项目的加密秘密配置。读取不触发模型推理或工具执行。 |
| 41 | GET /v1/config/secrets/{resource_id} | 读取详情本项目的加密秘密配置。读取不触发模型推理或工具执行。 |
| 42 | PATCH /v1/config/secrets/{resource_id} | 合并更新本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 43 | DELETE /v1/config/secrets/{resource_id} | 退休本项目的加密秘密配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 44 | POST /v1/config/environments | 创建本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 45 | GET /v1/config/environments | 分页列出本项目的执行环境配置。读取不触发模型推理或工具执行。 |
| 46 | GET /v1/config/environments/{resource_id} | 读取详情本项目的执行环境配置。读取不触发模型推理或工具执行。 |
| 47 | PATCH /v1/config/environments/{resource_id} | 合并更新本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 48 | DELETE /v1/config/environments/{resource_id} | 退休本项目的执行环境配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 49 | POST /v1/config/cli-bindings | 创建本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 50 | GET /v1/config/cli-bindings | 分页列出本项目的CLI 绑定配置。读取不触发模型推理或工具执行。 |
| 51 | GET /v1/config/cli-bindings/{resource_id} | 读取详情本项目的CLI 绑定配置。读取不触发模型推理或工具执行。 |
| 52 | PATCH /v1/config/cli-bindings/{resource_id} | 合并更新本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 53 | DELETE /v1/config/cli-bindings/{resource_id} | 退休本项目的CLI 绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 54 | POST /v1/config/skills | 创建本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 55 | GET /v1/config/skills | 分页列出本项目的Skill 包配置。读取不触发模型推理或工具执行。 |
| 56 | GET /v1/config/skills/{resource_id} | 读取详情本项目的Skill 包配置。读取不触发模型推理或工具执行。 |
| 57 | PATCH /v1/config/skills/{resource_id} | 合并更新本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 58 | DELETE /v1/config/skills/{resource_id} | 退休本项目的Skill 包配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 59 | POST /v1/config/mcp-servers | 创建本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 60 | GET /v1/config/mcp-servers | 分页列出本项目的MCP 服务配置。读取不触发模型推理或工具执行。 |
| 61 | GET /v1/config/mcp-servers/{resource_id} | 读取详情本项目的MCP 服务配置。读取不触发模型推理或工具执行。 |
| 62 | PATCH /v1/config/mcp-servers/{resource_id} | 合并更新本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 63 | DELETE /v1/config/mcp-servers/{resource_id} | 退休本项目的MCP 服务配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 64 | POST /v1/config/knowledge-sources | 创建本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 65 | GET /v1/config/knowledge-sources | 分页列出本项目的知识检索来源配置。读取不触发模型推理或工具执行。 |
| 66 | GET /v1/config/knowledge-sources/{resource_id} | 读取详情本项目的知识检索来源配置。读取不触发模型推理或工具执行。 |
| 67 | PATCH /v1/config/knowledge-sources/{resource_id} | 合并更新本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 68 | DELETE /v1/config/knowledge-sources/{resource_id} | 退休本项目的知识检索来源配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 69 | POST /v1/config/process-tools | 创建本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 70 | GET /v1/config/process-tools | 分页列出本项目的声明式进程工具配置。读取不触发模型推理或工具执行。 |

| 编号 | 方法与路径 | 用途 |
| --- | --- | --- |
| 71 | GET /v1/config/process-tools/{resource_id} | 读取详情本项目的声明式进程工具配置。读取不触发模型推理或工具执行。 |
| 72 | PATCH /v1/config/process-tools/{resource_id} | 合并更新本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 73 | DELETE /v1/config/process-tools/{resource_id} | 退休本项目的声明式进程工具配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 74 | POST /v1/config/agents | 创建本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 75 | GET /v1/config/agents | 分页列出本项目的Agent 定义配置。读取不触发模型推理或工具执行。 |
| 76 | GET /v1/config/agents/{resource_id} | 读取详情本项目的Agent 定义配置。读取不触发模型推理或工具执行。 |
| 77 | PATCH /v1/config/agents/{resource_id} | 合并更新本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 78 | DELETE /v1/config/agents/{resource_id} | 退休本项目的Agent 定义配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 79 | POST /v1/config/channel-bindings | 创建本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 80 | GET /v1/config/channel-bindings | 分页列出本项目的渠道绑定配置。读取不触发模型推理或工具执行。 |
| 81 | GET /v1/config/channel-bindings/{resource_id} | 读取详情本项目的渠道绑定配置。读取不触发模型推理或工具执行。 |
| 82 | PATCH /v1/config/channel-bindings/{resource_id} | 合并更新本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 83 | DELETE /v1/config/channel-bindings/{resource_id} | 退休本项目的渠道绑定配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 84 | POST /v1/config/webhook-endpoints | 创建本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 85 | GET /v1/config/webhook-endpoints | 分页列出本项目的Webhook 输出端点配置。读取不触发模型推理或工具执行。 |
| 86 | GET /v1/config/webhook-endpoints/{resource_id} | 读取详情本项目的Webhook 输出端点配置。读取不触发模型推理或工具执行。 |
| 87 | PATCH /v1/config/webhook-endpoints/{resource_id} | 合并更新本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 88 | DELETE /v1/config/webhook-endpoints/{resource_id} | 退休本项目的Webhook 输出端点配置。修改前检查依赖与版本；新 Run 使用新配置，既有 Run 固定原快照。 |
| 89 | GET /v1/config/tenant | 读取当前 Key 所属项目的配置和默认值，不需要在 URL 指定租户。 |
| 90 | PATCH /v1/config/tenant | 修改本项目名称、说明和默认模型/预算；不能用租户凭证改 id、enabled、limits。 |
| 91 | POST /v1/config/validations | 重新验证当前配置快照的 Schema、引用、限额和受管理路径；不接受待提交草稿、不执行外部连通性检查。 |
| 92 | GET /v1/config/revisions | 按资源集合和资源 ID 查询不可变历史配置修订记录。 |
| 93 | GET /v1/config/revisions/{revision_id} | 读取一个历史修订的配置内容和版本信息；不是回滚接口。 |
| 94 | POST /admin/v1/tenants | 创建项目/租户及基础默认配置；租户 ID 必须显式提供。 |
| 95 | GET /admin/v1/tenants | 分页列出平台管理的项目/租户配置。 |
| 96 | GET /admin/v1/tenants/{tenant_id} | 读取指定项目配置及管理版本 ETag。 |
| 97 | PATCH /admin/v1/tenants/{tenant_id} | 以平台权限修改项目配置、启停状态和限额；限额不得越过部署上限。 |
| 98 | POST /admin/v1/tenants/{tenant_id}/access-keys | 签发绑定稳定主体的 tenant_config 或 app_runtime Key；只在写响应中返回明文。 |
| 99 | GET /admin/v1/tenants/{tenant_id}/access-keys | 读取该项目全部 Key 元数据；当前实现没有使用 limit/cursor 分页。 |
| 100 | GET /admin/v1/tenants/{tenant_id}/access-keys/{key_id} | 读取 Key 用途、主体、作用域、到期和撤销信息，不返回明文。 |
| 101 | POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations | 轮换 Key，保留 subject_id、purpose 和允许范围，可设置旧 Key 宽限期。 |
| 102 | POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/revocations | 立即撤销指定 Key；后续鉴权失效，不主动回滚已运行的业务副作用。 |
| 103 | GET /admin/v1/openapi.json | 平台鉴权读取同一份完整 OpenAPI；与公共 /openapi.json 不分成两套契约。 |
| 104 | POST /v1/files | 通过 multipart 上传单个不可变输入文件；先预留容量，再发布字节，201 只返回 ready 文件。 |
| 105 | GET /v1/files | 分页列出可见 ready 文件与 uploading 预留项。 |

| 编号 | 方法与路径 | 用途 |
| --- | --- | --- |
| 106 | GET /v1/files/{file_id} | 读取输入文件元数据，支持实体 ETag/If-None-Match。 |
| 107 | DELETE /v1/files/{file_id} | 删除未被历史任务/未退休计划引用的文件元数据，或取消上传预留；不是 blob 物理清理。 |
| 108 | GET /v1/files/{file_id}/content | 下载 ready 输入文件原始字节；当前不实现产物下载接口那套 Range 语义。 |
| 109 | GET /v1/runs/{run_id}/model-attempts | 分页读取模型尝试的安全诊断摘要，包括预算、用量、错误码和秘密版本 ID。 |
| 110 | GET /v1/runs/{run_id}/tool-invocations | 分页读取 Run 下的工具调用安全视图，不回显原始参数、stdout 或主机路径。 |
| 111 | GET /v1/tool-invocations/{invocation_id} | 读取单个工具调用及最近最多 100 次执行尝试历史。 |
| 112 | GET /v1/tool-invocations/{invocation_id}/logs | 按 offset 增量读取工具事件日志投影与结果摘要，不是原始 stdout/stderr 下载。 |
| 113 | GET /v1/workspaces | 分页列出可见工作区和有预算的逻辑容量统计。 |
| 114 | GET /v1/workspaces/{workspace_id} | 读取工作区摘要及 partial 容量统计，不提供任意主机文件浏览。 |
| 115 | POST /v1/schedules | 创建 Cron/interval 持久定时计划；自动触发按明确上下文策略创建 Run。 |
| 116 | GET /v1/schedules | 分页查询计划，可按 enabled、Agent、Binding 过滤。 |
| 117 | GET /v1/schedules/{schedule_id} | 读取计划及动态调度 ETag，供编辑与缓存协商使用。 |
| 118 | PATCH /v1/schedules/{schedule_id} | CAS 修改计划定义/启停；版本含调度代数，定时推进也可能让旧 ETag 失效。 |
| 119 | DELETE /v1/schedules/{schedule_id} | 退休计划并停止未来自动触发，保留历史 firing 和 Run。 |
| 120 | POST /v1/schedules/{schedule_id}/triggers | 手动触发一次，返回 Run；遵守启用、重叠和容量限制，不推进下一自动时间点。 |
| 121 | GET /v1/schedules/{schedule_id}/firings | 读取计划实际触发/跳过/失败记录，以及关联的 Run/会话。 |
| 122 | POST /v1/runs/{run_id}/resolutions | 明确核对 needs_attention 的未知工具执行结果，或终止/授权新尝试。 |
| 123 | GET /v1/runs/{run_id}/resolutions | 分页查询人工处置审计记录，不返回私有工具执行快照。 |
| 124 | POST /v1/config/model-profiles/{resource_id}/checks | 执行最小模型推理，probe省略或tool_call；tool_call 只观察模型是否发起工具调用，不执行工具。可能消耗模型额度。 返回可轮询/取消的持久 Operation。 |
| 125 | POST /v1/config/environments/{resource_id}/checks | 执行固定环境探针并验证执行策略；local 返回 isolated_execution=false，Docker 验证非 root/只读/资源策略，不调用业务 CLI。 返回可轮询/取消的持久 Operation。 |
| 126 | POST /v1/config/mcp-servers/{resource_id}/checks | 只进行初始化和能力发现，不调用业务工具、资源读取或 prompt。 返回可轮询/取消的持久 Operation。 |
| 127 | POST /v1/config/knowledge-sources/{resource_id}/checks | 以固定来源范围执行 top_k=1 的只读检索，query 由检查请求提供；不创建知识索引。 返回可轮询/取消的持久 Operation。 |
| 128 | POST /v1/config/channel-bindings/{resource_id}/checks | 检查渠道配置/凭证；飞书获取 tenant token，不发送聊天消息。 返回可轮询/取消的持久 Operation。 |
| 129 | POST /v1/config/skills/{resource_id}/refreshes | 重新读取受管理 Skill 包并生成内容版本/清单，不执行包内代码。 返回可轮询/取消的持久 Operation。 |
| 130 | GET /v1/config/mcp-servers/{resource_id}/tools | 读取最近成功发现的 MCP 工具声明缓存；GET 不访问外部服务，未发现前返回 404。 |
| 131 | GET /metrics | 读取平台级 Prometheus 文本状态计数，只有 status 标签，不暴露租户/输入内容。 |

事实来源：仓库 docs/api/openapi.json、internal/httpapi 各路由/handler、internal/core 类型、internal/control 校验、internal/channel 和 internal/delivery 的渠道协议、internal/store/mysql 的事务/恢复实现。本文代码基线520e7bb；接口契约仍以部署的 /openapi.json 加第20章已确认差异为准。

参考文档：原架构设计 https://insi-way.feishu.cn/docx/UKhDdcO6GoxjW5xdaP5cdsIlnKe ；仓库HTTP/SSE接入指南 docs/http-sse-integration.md；执行模式说明 docs/local-execution.md。协议引用：RFC9457、RFC7396及HTML Server-sent events标准；供应商协议细节按当前适配器和所部署SDK版本验收。

