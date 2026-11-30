# cclow Agent 接手指南

cclow 是给多个上层应用复用的服务端 Agent 核心。一个项目对应一个租户，每个项目可以配置多个 Agent。上层应用通过 HTTP 提交任务，通过 SSE 获取进度和回答。飞书机器人、Webhook 和定时任务也进入同一套持久运行引擎。后台控制台管理模型、Agent、渠道和工具，提供项目调试与自然语言配置助手。

## 快速定位

| 要了解或修改的内容               | 从这里读起                                                                                                                        |
| -------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| 进程如何启动、Worker 如何装配    | [Core 入口](cmd/cclow/main.go)、[管理 Web 入口](cmd/cclow-web/main.go)                                                            |
| 业务 API、应用鉴权、资源归属     | [运行路由](internal/httpapi/runtime_routes.go)、[运行用例](internal/application/runtime.go)、[资源归属](internal/core/access.go)  |
| B 端管理 API、资源版本、配置校验 | [管理路由](internal/httpapi/admin_routes.go)、[配置管理](internal/control/manager.go)、[资源校验](internal/control/validation.go) |
| Agent 执行、模型重试、工具恢复   | [运行循环](internal/agent/runtime.go)、[工具生命周期](internal/agent/tools.go)、[MySQL 租约](internal/store/mysql/runtime.go)     |
| 上下文、模型协议、用量和推理摘要 | [上下文构建](internal/context/builder.go)、[模型适配器](internal/model)、[运行诊断](internal/store/mysql/diagnostics.go)          |
| 飞书、Webhook、定时任务和投递    | [渠道](internal/channel)、[定时 Worker](internal/scheduler/worker.go)、[投递](internal/delivery)                                  |
| CLI 软件、Skill 包、CLI 账号     | [CLI 目录与依赖](docs/api/skill-cli-dependencies.md)、[能力管理接口](docs/api/capability-management.md)                           |
| React 管理控制台、调试和配置助手 | [页面入口](web/src/App.tsx)、[WorkBench](web/src/Workbench.tsx)、[配置助手页面](web/src/admin-assistant/AdminAssistant.tsx)       |

## 进程与模块分层

```mermaid
flowchart LR
    App[业务应用或 BFF] -->|HTTP 和 SSE| RuntimeAPI[应用 API]
    Admin[管理员浏览器] -->|Cookie 和 CSRF| Web[cclow-web]
    Web -->|管理 Bearer| AdminAPI[管理 API]
    Channels[飞书和 Webhook] -->|供应商事件| Ingress[渠道入口]
    RuntimeAPI --> RuntimeUC[业务运行用例]
    AdminAPI --> Manage[配置管理和项目调试]
    AdminAPI --> Assistant[后台配置助手]
    Assistant --> Manage
    Ingress --> Queue[MySQL 中的持久任务]
    RuntimeUC --> Queue
    Manage --> Queue
    Schedule[定时 Worker] --> Queue
    Queue --> Loop[Agent Loop]
    Loop --> Model[模型 API]
    Loop --> Tools[工具路由]
    Tools --> Env[local 或 Docker]
    Tools --> External[MCP 和知识检索]
    Queue --> Delivery[结果投递 Worker]
```

`cclow` 是 Go 和 Hertz Core 进程。入口读取部署配置，初始化 MySQL 并执行迁移，装配密钥解析、配置管理、文件存储、模型客户端和工具路由，再启动 HTTP、Agent Runtime、定时、投递、飞书回执、配置检查、管理任务和飞书连接 Worker。图中的应用 API、管理 API、渠道入口和 Worker 都在这一 Core 进程内。 [Core 入口](cmd/cclow/main.go)

`cclow-web` 是独立的 Go 标准库 HTTP 进程。它托管 React 构建产物、管理员登录会话、同源管理接口代理和公开授权页代理。Core 上游地址由启动参数固定，Web 通过 HTTP 访问 Core。 [Web 入口](cmd/cclow-web/main.go) · [Web 服务](internal/webconsole/server.go) · [独立部署说明](docs/web-service.md)

`cclow-inspect` 读取既有 MySQL 的迁移盘点信息。它适合升级前了解旧凭证、数据归属和待处置任务。 [检查工具入口](cmd/cclow-inspect/main.go) · [升级迁移指南](docs/runtime-admin-migration.md)

| 层             | 目录                                                                                                                                                                         | 主要职责与调用方向                                                                                                                                               |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 领域契约       | [`internal/core`](internal/core)                                                                                                                                             | `Principal`、`AgentConfig`、`Conversation`、`Run` 等领域对象，以及 `Store`、`ModelProvider`、`ToolExecutor` 等接口。HTTP、Worker、数据库和适配器用这些类型协作。 |
| HTTP 适配      | [`internal/httpapi`](internal/httpapi)                                                                                                                                       | Hertz 路由、请求校验、鉴权包装、响应视图、SSE 和文件下载。区分 `runtimeAPI`、`adminAPI` 与渠道入口。                                                             |
| 应用用例       | [`internal/application`](internal/application)                                                                                                                               | 使用可信 `Principal` 执行业务会话和任务操作、管理员观察处置及项目调试。用例依赖配置和存储接口。                                                                  |
| 配置解析       | [`internal/config`](internal/config)                                                                                                                                         | 解析部署配置和项目资源，组合模型、环境、CLI、Skill、MCP、知识源、上下文和预算，生成 `core.AgentConfig`。                                                         |
| 管理编排       | [`internal/control`](internal/control)                                                                                                                                       | 项目和平台资源写入、版本校验、配置快照、在线执行检查、Skill 导入、软件发现安装、账号授权与后台任务。                                                             |
| 身份和密钥     | [`internal/auth`](internal/auth)、[`internal/secret`](internal/secret)                                                                                                       | Key 到 `Principal` 的解析、凭证目的校验、加密保存和按用途读取。模型和适配器按引用取值。                                                                          |
| 业务执行       | [`internal/agent`](internal/agent)、[`internal/context`](internal/context)                                                                                                   | Agent Runtime 负责任务租约、模型调用和工具生命周期。上下文构建器负责消息投影、预算和压缩计划。                                                                   |
| 管理助手       | [`internal/adminassistant`](internal/adminassistant)                                                                                                                         | 管理员对话、公共模型选择、结构化管理动作和进度。动作调用 `control` 管理能力。                                                                                    |
| 模型与工具     | [`internal/model`](internal/model)、[`internal/tools`](internal/tools)、[`internal/tooldefinition`](internal/tooldefinition)                                                 | 模型流式协议适配、工具名称与路由、工具定义和输入校验。                                                                                                           |
| 执行和文件     | [`internal/environment`](internal/environment)、[`internal/artifact`](internal/artifact)                                                                                     | local/Docker 驱动、工作区、运行凭证、进程和文件工具、输入物化和产物文件存储。                                                                                    |
| 领域扩展       | [`internal/skills`](internal/skills)、[`internal/processtool`](internal/processtool)、[`internal/mcpclient`](internal/mcpclient)、[`internal/retrieval`](internal/retrieval) | Skill 验证和按需读取、固定命令工具、MCP 通信、只读外部知识检索。                                                                                                 |
| 外部触发和结果 | [`internal/channel`](internal/channel)、[`internal/scheduler`](internal/scheduler)、[`internal/delivery`](internal/delivery)、[`internal/webhook`](internal/webhook)         | 验证并归一化外部事件，触发持久 Run，向飞书或 Webhook 交付结果。                                                                                                  |
| 持久状态       | [`internal/store/mysql`](internal/store/mysql)                                                                                                                               | SQL 事务、资源归属、幂等、队列租约、运行事件、工具结果、配置修订和投递。                                                                                         |
| 浏览器接入     | [`internal/webconsole`](internal/webconsole)、[`web/src`](web/src)                                                                                                           | Web 登录与代理、React 管理界面、流式订阅和管理资源编辑。                                                                                                         |

## 项目资源与运行对象

| 对象                                        | 归属                         | 用途                                                                                                                         |
| ------------------------------------------- | ---------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `Tenant` / 项目                             | 平台                         | 配置和运行数据的隔离单位。项目 ID 在 Go 类型和 API 中写作 `tenant_id`。                                                      |
| `Agent`                                     | 项目                         | 定义提示词、模型、上下文策略、执行环境及可使用的能力。一个项目可定义多个 Agent。                                             |
| 模型服务                                    | 平台或项目                   | 配置协议、供应商型号、端点、参数和凭证引用。Agent 通过 `model_ref.scope` 与 `model_ref.id` 选择。两个作用域可以有同名模型。  |
| 执行环境                                    | 项目                         | 指定运行文件工具、CLI、脚本或 stdio MCP 的环境。Agent 可以显式选择环境，也可以使用项目默认环境。                             |
| `Binding` / 渠道绑定                        | 项目                         | 连接 API、飞书或 Webhook 入口和 Agent。API Binding 可配置默认 Agent 及允许选择的其他 Agent。一个项目可以有多个飞书 Binding。 |
| `CLIBinding`                                | 项目                         | 把命令、执行环境、软件版本约束和可选账号授权组合起来。与渠道 `Binding` 是两个类型。                                          |
| Skill 和 Skill 组                           | 项目 Skill 或平台公共资源    | 项目 Skill 给 Agent 提供操作说明。公共 Skill 有独立修订。公共 Skill 组保存一批公共 Skill 的修订引用，项目可批量选用。        |
| `Conversation`                              | 项目内的可信主体或渠道上下文 | 持久的会话容器，固定 `binding_id`、`agent_id` 和归属。`external_context_key` 可让业务或渠道重复定位同一会话。                |
| `Run`                                       | 会话                         | 一次用户输入、渠道消息、定时触发或维护动作的执行。创建时保存解析后的 Agent 配置。                                            |
| `Message`、`ModelAttempt`、`ToolInvocation` | 会话或 Run                   | 分别记录对话内容、一次模型调用和一次工具调用的事实。工具有独立的执行尝试和结果。                                             |
| `Compaction`                                | 会话                         | 保存摘要、覆盖到的消息序号和保留区间。构建后续模型上下文时使用。                                                             |
| `Operation`、`ManagementJob`、`Delivery`    | 各自的相关资源               | 运行维护和处置、后台安装或导入、外部结果投递分别拥有独立状态与重试规则。                                                     |

区分配置资源 ID、供应商模型名、运行快照版本和资源修订 ID。例如 `model_ref.id` 是 cclow 中的模型配置 ID，`model_id` 是发送给供应商的型号，Run 的 `config_revision` 对应整份解析配置。管理资源用 `ETag` 返回版本，更新时用 `If-Match` 检查版本，Skill 内容快照使用内容哈希。 [配置解析](internal/config/config.go) · [引用类型](internal/core/references.go) · [资源协议](docs/api/README.md)

## 应用端和管理端的身份与契约

| 入口                                   | 鉴权                            | 使用场景                                                                  |
| -------------------------------------- | ------------------------------- | ------------------------------------------------------------------------- |
| `/v1/*`                                | `app_runtime` 凭证              | 上层应用创建会话、提交任务、订阅事件、管理文件和读取自己的个人 CLI 授权。 |
| `/admin/v1/*`                          | 管理员 Bearer                   | 管理全平台及各项目，配置能力、调试、观察和处置运行。                      |
| `/console/session`                     | Web 登录口令、会话 Cookie、CSRF | 浏览器管理会话。登录后 Web 为管理代理注入 Bearer。                        |
| `/ingress/v1/*`                        | 渠道协议验签和事件校验          | 接收飞书 HTTP 回调或 Webhook。飞书长连接使用同一渠道业务逻辑。            |
| `/connect/v1/*`                        | 短期授权链接或 OAuth state      | 浏览器进入授权和飞书 OAuth 回调。                                         |
| `/healthz`、`/readyz`、`/openapi.json` | 公开                            | 健康检查、MySQL 就绪检查及应用端机器契约。`/metrics` 走管理员鉴权。       |

`Principal` 保存租户、稳定服务主体、可选最终用户 ID、Agent 授权及内部资源归属。上层用户身份来自可信身份解析器，飞书身份由验证过的消息生成。普通应用 Key 表示项目内的服务主体。用户归属、应用归属、渠道归属和调试归属分别校验，读取 Run、事件、附件和工具结果时会关联会话权限。 [HTTP 鉴权](internal/httpapi/authentication.go) · [资源归属](internal/core/access.go) · [边界测试](internal/httpapi/boundary_test.go)

管理员可以跨项目配置与观测。管理浏览器只调用同源 Web，Web 转发白名单中的管理方法与路径。代理从 [管理 OpenAPI](docs/api/admin.json) 生成白名单，转发 `If-Match`、`Idempotency-Key`、`Last-Event-ID`、Range 等协议头。浏览器会话在 Web 进程内存中，重启后需要重新登录。 [管理代理](internal/webconsole/proxy.go) · [管理员会话](internal/webconsole/session.go)

应用端和管理端各自维护 `docs/api/runtime/` 和 `docs/api/admin/` 下的 OpenAPI 源文件。修改路由、响应或 Schema 后，运行 `python3 scripts/generate-api.py` 更新根契约、明细文档及 Web 配置表单 Schema。路由契约测试会同时检查批准路由清单、实际注册和生成契约。 [生成器](scripts/generate-api.py) · [契约测试](internal/httpapi/contract_test.go)

## 业务 Run 从请求到交付

```mermaid
sequenceDiagram
    participant A as 上层应用
    participant H as Runtime API
    participant D as MySQL
    participant W as Agent Runtime
    participant P as 模型或工具
    A->>H: 创建或定位 Conversation
    A->>H: 提交输入与 source_request_id
    H->>D: 保存 Run、配置快照和排队事件
    H-->>A: 返回 Run 身份
    W->>D: 领取会话租约并写入输入消息
    W->>P: 生成模型回复
    P-->>W: 返回文本或工具调用
    W->>D: 提交助手消息和工具调用记录
    W->>P: 执行已获准的工具调用
    W->>D: 保存工具结果并继续模型循环
    A->>H: 通过游标订阅 SSE
    H-->>A: 持久事件和实时文本 delta
    W->>D: 提交终态与可选投递记录
```

1. 上层通过 API Binding 创建或定位 `Conversation`。创建时校验 Agent 与应用身份，重复使用外部会话标识时要保持相同的归属和路由。提交 Run 时携带 `source_request_id` 与请求幂等键。幂等缓存包含租户、调用主体和操作范围，同一键对应不同请求内容时会冲突。 [运行用例](internal/application/runtime.go) · [会话和任务写入](internal/store/mysql/commands.go)
2. 接收任务时，配置管理快照与 `Config.Resolve` 计算本次 `AgentConfig`。Run 固定模型与凭证修订、Skill 内容、能力绑定和执行设置。项目或 Binding 的实时禁用及资源上限仍由执行 Guard 检查。编辑模型、提示词和工具配置后，可以用一条新 Run 查验配置生效。 [配置快照](internal/control/manager.go) · [运行检查](internal/control/guard.go)
3. Worker 通过 MySQL 领取会话上的租约，按会话顺序运行。`owner`、`epoch` 与到期时间共同限制能提交状态的执行者。数据库领取路径同时考虑租户运行上限。排队输入在 `Admit` 阶段写成正式用户消息，恢复时沿用已提交的事实。 [Worker 循环](internal/agent/runtime.go) · [领取和续租](internal/store/mysql/runtime.go)
4. Agent 按快照解析工具定义和上下文，记录 `ModelAttempt`，调用模型。纯回复写入助手消息。模型返回工具调用时，助手消息、调用定义和待执行记录一起提交。工具结果进入会话历史后，模型继续下一步。模型步数、重试次数、运行时间和压缩次数分别有预算。 [运行循环](internal/agent/runtime.go) · [工具执行](internal/agent/tools.go)
5. 工具先 `Prepare`，再由存储写入首次启动授权，之后执行。恢复需要区分未启动、已有持久结果、可确认取消、外部结果未知。结果未知时进入 `needs_attention`，暂停该会话，交给管理员核对与处置。这样能避免重启后自动重跑一条可能已成功的业务命令。 [工具状态](internal/store/mysql/tools.go) · [处置接口](internal/httpapi/resolutions.go)
6. C 端先读快照、消息或已有事件，再用 `Last-Event-ID` 或 `after_event_id` 订阅 SSE。消息提交、工具完成、运行终态等事件可从存储重放，模型文本 delta 通过进程内事件总线发送。重连时以持久消息校正临时草稿。断开业务 SSE 后 Run 继续执行，取消通过独立 HTTP 命令提交。 [事件处理](internal/httpapi/events.go) · [HTTP 与 SSE 接入](docs/http-sse-integration.md)

### 模型与上下文

`openai_chat` 和 `openai_responses` 分别适配 Chat Completions 与 Responses 协议。选定模型的 URL、型号和参数来自模型配置。模型客户端通过 `SecretResolver` 解引用凭证。后台公共模型与项目模型使用显式作用域，运行提交将凭证修订写入快照供后续解引用。 [Chat 适配](internal/model/openai.go) · [Responses 适配](internal/model/responses.go) · [凭证读取](internal/secret/resolve.go)

`ContextState` 读取最近已提交摘要及覆盖范围之后的历史。`Builder.Plan` 将系统提示、CLI 命令索引、Skill 索引、工具定义、可用摘要和需要保留的消息组合成模型请求。它从上下文窗口扣除输出预算与安全余量，按完整消息组判断压缩位置，保持助手工具调用及对应结果的配对。大工具输出先按投影规则进入模型上下文，原结果仍可按权限读取。 [上下文状态](internal/store/mysql/context.go) · [上下文构建器](internal/context/builder.go)

达到压缩阈值、模型报告上下文溢出或收到手动压缩任务时，运行时可以调用摘要模型。Agent 可独立配置 `summary_model_ref`，其余情况使用主模型。压缩保存摘要、覆盖的序号和首条保留消息，并校验提交时读到的消息边界。原始消息历史仍保留。估算器默认以 UTF-8 字节数作为保守预算。 [摘要执行](internal/agent/context.go) · [上下文策略](internal/core/context.go)

## 飞书 Webhook 和定时任务

- **飞书消息接入。** Binding 可以走 SDK WebSocket 长连接或 HTTP 回调。通过校验的文本事件进入 `feishuMessage`，根据群聊策略和是否提及机器人决定接收。私聊、普通群聊和话题会生成各自的上下文键。会话按渠道绑定归属，消息发送人的 `AppID` 与 `open_id` 另用于个人 CLI 身份。 [飞书事件](internal/channel/feishu.go) · [长连接管理](internal/channel/feishu_ws.go)
- **通用 Webhook。** 渠道验签后，用外部请求 ID、会话键和输入构造 `Envelope`。收据、会话幂等和 Run 幂等保护供应商重试。Feishu 与 Webhook 各有各的渠道上下文，业务网页可维护自己的 `external_context_key`。 [Webhook 渠道](internal/channel/webhook.go) · [渠道入队](internal/channel/service.go)
- **定时执行。** Scheduler 从 MySQL 读取到期的 Cron 或 interval 计划，创建 firing，并用计划指定的 Agent、Binding、输入和投递目标产生普通 Run。手动触发及到期触发沿用各自的 firing 记录和幂等规则，业务逻辑仍由 Agent 执行。 [定时 Worker](internal/scheduler/worker.go) · [定时规则](internal/scheduler/rules.go) · [firing 入队](internal/store/mysql/schedule_firings.go)
- **结果与回执。** Run 结束时按目标配置在事务内记录待投递项。Delivery Worker 独立处理飞书回复或 Webhook 签名送达、尝试记录和重试。飞书的处理中表情由专用反馈 Worker 负责，最终回复由投递链路负责。 [出站记录](internal/store/mysql/delivery_outbox.go) · [投递 Worker](internal/delivery/worker.go) · [飞书反馈](internal/delivery/feishu_feedback.go)

从飞书定位故障时，可以依次检查渠道连接、消息范围及 @ 策略、Run 是否入队、模型和工具执行记录、最后的 Delivery/回执状态。业务执行成功、飞书回复成功和 CLI 授权有效是三个可分别观察的事实。 [连接诊断](internal/httpapi/feishu_connection.go) · [投递诊断](internal/httpapi/deliveries.go)

## 工具与执行环境

`tools.Router` 合并可用工具的声明，检查工具名冲突，在工具调用时按冻结的定义或命名空间找到对应执行器。运行时有 shell、文件操作、进程工具、Skill 按需读取、MCP 和知识检索等适配器。MCP 可走 stdio 或 Streamable HTTP，工具、资源、提示词通过 MCP 声明暴露。知识检索由外部系统维护索引和数据，cclow 提供只读查询接口。 [工具路由](internal/tools/router.go) · [MCP 管理](internal/mcpclient/manager.go) · [检索适配](internal/retrieval/http.go)

### local 和 Docker

`environment.enabled_drivers` 控制部署启用的驱动，执行环境选择其中一个。管理员示例配置明确启用 local，启用 local 的新项目会创建默认本地环境。省略部署驱动时的兼容默认值是 Docker。项目是否实际有可用执行环境应从当前配置和值班诊断判断。 [管理员示例](config.admin.example.json) · [驱动默认值](internal/config/execution_drivers.go) · [驱动分发](internal/environment/driver.go)

local 在服务进程所在节点执行，按项目和会话分配工作目录、默认 HOME、XDG 和临时目录。切换到文件式 CLI 账号时，HOME 可以指向账号 Profile。local 下的路径划分和文件工具校验用于组织会话数据，进程可访问范围仍由服务器操作系统账号决定。Docker 使用指定镜像、容器挂载和运行限制，继续通过同一 `Driver` 接口报告结果。 [本地驱动](internal/environment/local.go) · [Docker 驱动](internal/environment/docker.go) · [本地执行说明](docs/local-execution.md)

Agent 可以在任务执行期间生成脚本，写进当前工作区，再用 shell 或已配置的进程工具运行。输入附件使用 `file_ref`，执行时物化为只读输入。通过产物发布得到的文件以 `artifact_id` 从接口查询和下载。 [本地文件工具](internal/environment/local_files.go) · [输入物化](internal/environment/inputs.go) · [文件接口](internal/httpapi/input_files.go)

### Skill 和 CLI 软件

Skill 说明放在 `SKILL.md`，包可以携带脚本和参考资料。命令行软件实际由执行环境提供。可选的 `cclow.yaml` 用 `requires.cli` 声明工具逻辑名和可选 SemVer 范围。依赖也可以由项目管理层补充。加载 Skill 时固定内容版本并建立索引，模型通过 `skill_read` 按需读取内容。缺少声明的历史包也能加载，工具可用性取决于环境已有软件或 Agent 显式绑定。 [Skill 注册](internal/skills/registry.go) · [CLI 依赖解析](internal/config/skill_cli.go)

CLI 依赖优先选择 Agent 显式指定的匹配绑定，其次选择同项目、同环境的唯一匹配绑定，再检查执行环境 `cli_root/bin`。候选歧义、版本不满足或可执行文件变更会产生明确错误。公共软件目录属于节点设施。公共安装入口目前托管 `lark-cli`，项目可以绑定到某个已检查版本。项目安装还可以指定 npm、pip 或受管安装命令。运行时的用法、环境、软件版本和授权账号各有独立配置。 [软件检查](internal/control/cli_inventory.go) · [公共安装](internal/control/shared_cli_installations.go) · [项目安装](internal/control/cli_installations.go)

### CLI 身份和凭证

CLI Binding 的 `auth` 声明 Provider 和使用模式。`project` 固定项目账号连接，适合服务身份与后台任务。`user` 根据 Run 的可信用户选择连接。飞书群聊遇到个人模式会引导私聊。CLI 凭证只在工具执行时解析，型别是环境变量或 Profile 路径。 [领域类型](internal/core/cli_auth.go) · [账号解析](internal/control/cli_auth.go) · [凭证注入](internal/environment/cli_auth.go)

| Provider       | 存储                                                  | 执行方式                                                                     |
| -------------- | ----------------------------------------------------- | ---------------------------------------------------------------------------- |
| `static_env`   | MySQL `cli_auth_connections` 中的加密字段             | 按账号解密环境变量。适合从环境变量读取 Key 或 Token 的 CLI。                 |
| `cli_profile`  | MySQL 记录账号状态，登录文件由 CLI 写入本地的账号目录 | 管理员配置登录、检查、退出命令。登录和使用同一个账号时复用它的 Profile。     |
| `feishu_oauth` | MySQL 加密保存 Access Token、Refresh Token 等         | 平台负责 OAuth v3 换取和刷新，通过环境变量交给官方 `lark-cli` 处理业务调用。 |

飞书个人授权复用渠道 Binding 的 AppID 和 Secret 引用，核对浏览器授权账号与消息发起人。授权链接短期有效，通过 `/connect/v1/callback` 换取 Token。飞书消息走长连接时，账号浏览器授权依然需要设置部署 `public_url` 并在飞书应用登记回调。飞书机器人发消息和 CLI 执行业务分别使用自己的身份。 [飞书 OAuth 实现](internal/control/cli_auth_oauth.go) · [授权流程](docs/api/capability-management.md)

公司内部 CLI 可以根据现有接口复用环境变量或 Profile 账号。对于需要执行前获取短期业务 JWT 的接入，扩展点在 `CLIAuthProvider`、`CLIAuthResolver` 和执行环境的凭证交接。cclow 的应用身份用于确定项目和用户归属，业务 JWT 的签发、续期和授权由公司凭证体系决定。当前内置 Provider 里的浏览器 OAuth 适配针对飞书。 [授权类型](internal/core/cli_auth.go) · [授权适配](internal/control/cli_auth.go)

## 管理操作与两种后台对话

### 项目配置和公共能力

部署 JSON 是启动入口。`control.Manager` 初始化文件中声明的资源，并把 MySQL 中的项目与平台资源合成为实时配置。项目及平台资源使用独立的表和修订记录，创建、更新、退役、回退沿用校验及版本语义。平台公共模型凭证与项目凭证按作用域和用途存取。 [管理编排](internal/control/manager.go) · [平台资源](internal/control/platform.go) · [配置存储](internal/store/mysql/control.go)

安装 CLI、导入 Skill、检查软件与部分账号操作走持久 `ManagementJob`。公共任务使用平台级归属，项目任务使用租户级归属。Skill 导入先从上传或 GitHub 版本准备候选，扫描仓库或选定子目录中的 Skill 包，再选择应用。公共 Skill 组保存固定修订，项目选择组后会获得成员的项目引用。单个 Skill 的内容版本、资源修订和组版本分别追踪。 [管理任务](internal/control/management_jobs.go) · [导入流程](internal/control/skill_imports.go) · [公共 Skill 组](internal/control/skill_groups.go)

### 项目调试工作台

工作台运行指定项目中已保存的 Agent，用与业务运行共用的模型、工具、执行驱动和持久 Run 引擎。它使用管理员调试会话及合成的 `_debug` Binding，提交调试 Run 时清除渠道投递设置。工作区随调试会话隔离，实际业务 CLI 仍按所绑定的环境和凭证执行。 [调试用例](internal/application/debug.go) · [调试 HTTP](internal/httpapi/debug.go)

命令开始、退出码、Skill 读取、文件变化等活动来自工具调用和执行记录。模型推理摘要依赖上游能力与模型配置。前端用 `useConversation` 处理会话消息和 SSE，用 `useRunTrace` 获取诊断，再由 `WorkbenchTurn` 按助手消息和调用关联将活动插入时间顺序。检查器可显示模型调用、工具结果、日志和产物。 [诊断接口](internal/httpapi/diagnostics.go) · [会话订阅](web/src/useConversation.ts) · [调试时间线](web/src/WorkbenchTurn.tsx)

### 后台配置助手

配置助手是平台级管理员入口。`POST /admin/v1/assistant/turns` 接收所选公共模型 ID 和当前对话的可见消息。Core 在本轮开始时选定模型配置，先保存轮次接收记录，再运行管理工具循环。结构化管理动作能够查询或创建项目、修改 Agent、导入 Skill、绑定公共软件、安装 `lark-cli` 和准备飞书授权。动作复用控制层的项目归属、任务和版本校验。 [助手入口](internal/httpapi/admin_assistant.go) · [助手模块](internal/adminassistant) · [轮次幂等](internal/store/mysql/assistant.go)

该页面的聊天文本和活动卡片保存在页面内存中。断开 SSE 会结束当前助手请求，已提交的安装和导入任务在管理历史中持续可查。SSE 用 `assistant.ready`、`assistant.text`、`assistant.activity`、`assistant.done` 和 `assistant.error` 表达进度。同一活动 ID 在原位置更新，后续活动继续向下显示。项目账号授权链接由后台工具生成，在页面相应活动中打开。 [助手流解析](web/src/admin-assistant/stream.ts) · [助手页面](web/src/admin-assistant/AdminAssistant.tsx)

## 持久化、磁盘与并发

| 类型                  | 正式存储                                                                                                                        | 用于排查的入口                                                                    |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| 会话、Run、消息和事件 | MySQL `conversations`、`runs`、`messages`、`session_events`、`request_keys`                                                     | 查输入是否入队、是否真正成为正式消息、消息和事件游标是否一致。                    |
| 模型、工具与摘要      | MySQL `model_attempts`、`tool_invocations`、`tool_execution_attempts`、`compactions`                                            | 查调用快照、实际执行次数、失败阶段、未知结果和历史压缩范围。                      |
| 配置、凭证与审计      | MySQL `control_resources`、`control_revisions`、`platform_resources`、`platform_revisions`、`access_credentials`、`secret_uses` | 查资源当前版本、历史引用、停用记录和密钥使用归属。                                |
| CLI 账号              | MySQL `cli_auth_providers`、`cli_auth_connections`、`cli_auth_sessions`，Profile 文件另在磁盘                                   | 查项目/个人模式、Provider、连接状态与授权回调。                                   |
| 定时与投递            | MySQL `schedules`、`schedule_firings`、`deliveries`、`delivery_attempts`                                                        | 查计划是否触发、外部回复是否进入投递、重投状态与尝试次数。                        |
| 安装、导入、检查      | MySQL `management_jobs`、`check_jobs`、`capability_cache`                                                                       | 查候选预览、安装日志、授权任务和能力诊断。公共 CLI 软件清单还有当前节点内存缓存。 |
| 文件与工作区索引      | MySQL 文件元数据、引用和 `workspaces` 表，内容在文件存储                                                                        | 查 `file_ref` 与产物归属、工作区状态、保留中的文件引用。                          |

以配置中的 `environment.data_root` 为基准，以下是常用的实际目录。表中的哈希是由运行时根据项目、会话或任务身份生成的目录名。 [MySQL 表结构](internal/store/mysql/schema.sql) · [CLI 授权表](internal/store/mysql/cli_auth_schema.sql)

| 目录                                    | 内容与生命周期                                                                     |
| --------------------------------------- | ---------------------------------------------------------------------------------- |
| `workspaces/<项目哈希>/<会话哈希>/`     | 会话工作文件。一个会话中后续 Run 可以继续在同一工作区读写。                        |
| `sessions/<项目哈希>/<会话哈希>/`       | local 默认 HOME、缓存和临时文件。账号式 CLI 可以使用独立 Profile。                 |
| `tasks/<项目哈希>/<执行哈希>/`          | 执行准备、启动标记、结果记录和工具输出。local 与 Docker 各自定义可恢复的执行状态。 |
| `inputs/`、`artifacts/`                 | 文件存储与执行输入的物化区域。MySQL 保存元数据、授权范围与引用。                   |
| `skills/`、`skill-imports/`             | 内容快照、候选暂存和准备结果。历史修订与已排队 Run 可能引用旧版本。                |
| `tools/bin/`、`tools/packages/`         | 公共软件入口与版本目录。部署或执行环境可设置 `cli_root`。                          |
| `cli/<项目哈希>/`、`cli-auth-profiles/` | 项目托管 CLI 安装目录与独立账号 Profile。                                          |

MySQL 协调状态和 Worker 租约，运行状态、消息与对应的持久事件在事务中提交。模型 delta、管理 Web 会话、活动订阅、节点软件缓存和运行中的进程还有节点内存状态。迁移或增加 Core 节点时，需要一起考虑工作区、文件、Skill 版本、CLI 二进制和账号 Profile 的可达性。当前代码的本地执行与文件存储使用节点文件系统。 [工作区检查](internal/environment/workspaces.go) · [文件存储](internal/artifact/local.go)

## 管理前端代码定位

| 区域                     | 主要入口                                                                                                                                                                                             |
| ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 管理登录、全局与项目导航 | [`App.tsx`](web/src/App.tsx)、[`api.ts`](web/src/api.ts)                                                                                                                                             |
| 公共及项目模型、公共能力 | [`Platform.tsx`](web/src/Platform.tsx)、[`PublicResources.tsx`](web/src/PublicResources.tsx)、[`Settings.tsx`](web/src/Settings.tsx)                                                                 |
| 管理表单及接口字段       | [`ResourceForm.tsx`](web/src/ResourceForm.tsx)、[`SchemaFields.tsx`](web/src/SchemaFields.tsx)、[`config-schema.json`](web/src/config-schema.json)                                                   |
| 项目调试与线上运行       | [`Workbench.tsx`](web/src/Workbench.tsx)、[`WorkbenchTurn.tsx`](web/src/WorkbenchTurn.tsx)、[`Monitor.tsx`](web/src/Monitor.tsx)                                                                     |
| Skill 导入、CLI 与账号   | [`SkillImport.tsx`](web/src/SkillImport.tsx)、[`SkillDependencies.tsx`](web/src/SkillDependencies.tsx)、[`CLIInventory.tsx`](web/src/CLIInventory.tsx)、[`CLIAccounts.tsx`](web/src/CLIAccounts.tsx) |
| 管理任务、渠道、计划     | [`ManagementJob.tsx`](web/src/ManagementJob.tsx)、[`FeishuSetup.tsx`](web/src/FeishuSetup.tsx)、[`Schedules.tsx`](web/src/Schedules.tsx)                                                             |
| 配置助手                 | [`web/src/admin-assistant`](web/src/admin-assistant)                                                                                                                                                 |

`Api` 管理项目路径、Cookie 会话、CSRF、版本条件与幂等头。项目级页面使用 `projectPath`，平台公共能力走全局管理路径。流式消息分帧复用 `parseSSE`，工作台和配置助手分别处理自己的事件类型。资源列表依赖 `useList`，选择最新一页的任务历史时应注意分页与日志体量。 [管理请求客户端](web/src/api.ts) · [SSE 解析](web/src/sse.ts)

## 本地开发与验证

后端工具链版本以 `go.mod` 为准，基础数据库使用 MySQL，管理页面使用 React、TypeScript 和 Vite。仓库提供空平台、示例项目、渠道、执行和工具配置。配置文件中的 `*_env` 字段引用部署变量，当前部署实例的值由各自环境提供。 [Go 工具链](go.mod) · [Web 脚本](web/package.json) · [本地启动](README.md) · [示例配置](config.admin.example.json)

```sh
go test ./...
go vet ./...
npm --prefix web test
python3 scripts/generate-api.py --check
```

运行真实 MySQL 集成测试时，用能创建和删除独立测试 schema 的专用数据库账号设置 `CCLOW_TEST_MYSQL_DSN`。完整的 `scripts/acceptance.sh` 会运行带 race 检查的 Go 测试、静态检查、三个二进制构建、前端测试与构建、API 契约检查。Docker 真实验收另外设置 `CCLOW_TEST_DOCKER_SOCKET` 与带 digest 的 `CCLOW_TEST_EXECUTOR_IMAGE`。普通 Go 测试缺少对应依赖配置时会跳过相关集成用例。 [验收脚本](scripts/acceptance.sh) · [测试数据库工具](internal/testutil)

| 改动类型                       | 对照的回归入口                                                                                                                                                                         |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| HTTP 路由、鉴权与资源归属      | [契约测试](internal/httpapi/contract_test.go)、[边界测试](internal/httpapi/boundary_test.go)、[Web 代理测试](internal/webconsole/server_test.go)                                       |
| 队列、模型失败、工具取消与恢复 | [Runtime 测试](internal/agent/runtime_test.go)、[存储测试](internal/store/mysql/store_test.go)、[本地执行测试](internal/environment/local_test.go)                                     |
| 飞书接入、回复与个人授权       | [渠道 HTTP 测试](internal/httpapi/feishu_test.go)、[授权联测](internal/httpapi/cli_auth_feishu_test.go)、[投递测试](internal/delivery/feishu_test.go)                                  |
| 公共能力、安装与后台助手       | [Skill 组测试](internal/httpapi/skill_groups_test.go)、[公共安装测试](internal/control/shared_cli_installations_test.go)、[配置助手接口测试](internal/httpapi/admin_assistant_test.go) |
| 助手和调试时间线               | [助手页面测试](web/src/admin-assistant/AdminAssistant.test.tsx)、[调试工作台测试](web/src/Workbench.test.tsx)                                                                          |

## 常见排查入口

| 现象                                   | 首先确认的状态                                                                                            |
| -------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| 浏览器收到 HTML，正在解析 JSON 时失败  | 请求是否打到正确的 Web/Core 服务、管理路径是否在生成契约白名单、前端和 Web 是否来自同一版本。             |
| Agent 有模型名称，任务报模型凭证不可用 | 实际 `model_ref` 指向的作用域、资源及启用状态，模型凭证用途与修订，Run 的配置快照和实际失败阶段。         |
| 模型改了，旧 Run 还是用旧配置          | Run 接收时的配置版本。新建 Run 后看晚于配置保存的快照和模型调用。                                         |
| 对话出现暂时缺字或重复内容             | SSE 游标是否续传，临时 delta 是否与已提交消息合并，对话是否切换了会话。                                   |
| 群聊机器人能回，个人 CLI 操作提示授权  | CLI Binding 的模式、机器人私聊上下文、当前用户的账号连接及部署的 `public_url`。                           |
| Skill 已导入，CLI 命令仍不可用         | 项目是否选用了 Skill 及目标 Agent，软件是否在同一执行环境可见，依赖范围、绑定或 `cli_root/bin` 是否匹配。 |
| 命令跑过，运行显示 `needs_attention`   | 工具执行尝试、磁盘启动和结果记录、外部业务系统的实际状态。依据事实决定处置，避免盲目重跑。                |
| 调试工作台能跑，线上没有回复           | 线上渠道绑定、触发源、会话归属、群策略，以及 Run 和 Delivery 的各自状态。                                 |
| 文档站需要增加业务能力                 | 先确认 C 端公开契约和业务 BFF 的身份范围，再选择 Agent、Skill、CLI 或检索扩展。管理接口由 B 端使用。      |

接口字段以 [运行契约](docs/api/runtime.json) 与 [管理契约](docs/api/admin.json) 为准。部署、配置和术语的进一步说明见 [接口概览](docs/api/README.md)、[能力管理](docs/api/capability-management.md)、[运维指南](docs/operations.md) 和 [已批准的分端设计](docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md)。
