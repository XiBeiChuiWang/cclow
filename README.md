# cclow

Go + MySQL 的轻量多租户 Agent 服务核心。每个 AI 应用作为独立租户，使用 Hertz 提供接口，计算、持久状态与执行环境分开演进。

目前可以运行持久化的模型对话：异步提交、同会话串行、跨会话并发、SSE、取消和进程退出恢复。已支持 Docker 隔离执行和显式启用的 local 本机执行，以及 CLI / 脚本、工作文件和产物下载。已支持 Skill 按需读取和上下文压缩；已支持本地/远程 MCP 与外部知识检索；已支持飞书 / Webhook 和可靠结果投递；已支持持久配置管理与加密 Secret；已支持 Cron / interval、输入文件、异常处置、异步资源检查和共享容量限制。完整范围见[实现状态](docs/implementation-status.md)。

## 本地启动

需要 Go 1.26+ 和 MySQL 8.4。`go.mod` 指定 Go 1.26.11 工具链，较早的 Go 可以自动下载。示例数据库通过 Docker Compose 启动，也可以使用已有的 MySQL。

```bash
export CCLOW_DB_PASSWORD='replace-with-local-db-password'
export CCLOW_DB_ROOT_PASSWORD='replace-with-local-root-password'
docker compose up -d mysql
cp config.example.json config.local.json
export CCLOW_MYSQL_DSN="cclow:${CCLOW_DB_PASSWORD}@tcp(127.0.0.1:3306)/cclow?parseTime=true&loc=UTC"
export CCLOW_APP_KEY='replace-with-a-random-application-key'
export CCLOW_PLATFORM_KEY='replace-with-a-random-platform-key'
# 仅首次生成并妥善保存；后续启动必须复用同一个主密钥。
export CCLOW_MASTER_KEY="$(openssl rand -base64 32)"
export DEEPSEEK_API_KEY='your-model-key'
go run ./cmd/cclow -config config.local.json
```

请使用 URL 安全字符设置示例数据库密码；使用复杂密码时按 MySQL DSN 格式正确构造连接串。首次启动自动建表。默认只监听 `127.0.0.1:8080`。密钥通过环境变量引用，不写入配置文件和 Git。

`config.local.json` 中可以配置多个租户、多个模型、Agent 和 Binding。模型 `protocol` 支持 `openai_chat` 和 `openai_responses`；`endpoint` 支持基础路径（例如 `https://host/v1`）或相应完整 `/chat/completions`、`/responses` 路径；`model_id` 按供应商设置。官方 `gpt-6.1-sol` 的工具调用选择 `openai_responses`。示例的上下文窗口是本地预算参数，需要按实际模型规格调整。每个应用 Key 绑定稳定的 `subject_id`，轮换 Key 不改变主体身份。当前身份是应用服务，`user_id` 留空。

```bash
# 使用当前环境中的 CCLOW_APP_KEY 完成一次真实模型对话，需要 jq。
./scripts/smoke.sh
# 接口说明
curl http://127.0.0.1:8080/openapi.json
```

提交请求携带 `Authorization: Bearer <application-key>`；POST 还需要 `Idempotency-Key`。先创建 `/v1/conversations`，再提交 `/v1/conversations/{id}/runs`，返回 `202` 后通过 `/v1/runs/{id}`、会话快照或 SSE 查询。SSE 断开不取消 Run；使用 `POST /v1/runs/{id}/cancellations` 显式取消。

SSE 地址为 `/v1/conversations/{id}/events/stream`。持久事件含 `id: conversation_id:seq`，可用 `Last-Event-ID` 恢复；瞬态 delta 没有 ID，最终消息通过快照对齐。部署反向代理时关闭 SSE 缓冲。

对外标准接入采用 **HTTP API + SSE**，暂不开放应用 WebSocket。上游接入流程、curl 示例、事件格式、续传与错误处理见 [HTTP/SSE 接入指南](docs/http-sse-integration.md)。

需要评审完整对外契约时，阅读 [标准接口完整说明（评审版）](docs/api-reference-review.md) 或 [飞书评审文档](https://insi-way.feishu.cn/docx/EwEJdW0R5oa2jmxk8OIcDZZsnog)：逐项覆盖 131 个 HTTP 操作、76 个命名类型、渠道/扩展协议，并单列当前实现与 OpenAPI 的待统一差异。先前评审结论在第 20.2 节；后续简化方向见第 20.3 节。

最新目标为[应用运行与后台管理分离设计](docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md)（[飞书设计评审稿](https://insi-way.feishu.cn/docx/HAgZdAc5soaflqxQ33xc16prnmh)）：B/C 路由、鉴权与契约独立；后台通过专用接口观测/处置线上任务，调试写入仅走 debug 接口；统一管理员，凭证移除 Binding 范围，并覆盖公共模型与独立 Web 进程。当前仅为设计，以下部署方式仍描述现有实现。

## Web 聊天与配置中心

仓库包含 React + TypeScript 控制台。构建后由同一个 Go 服务托管，无需额外的 Node 生产进程：

```bash
npm --prefix web ci
npm --prefix web run build
```

启动上面的 Go 服务后，打开 `http://127.0.0.1:8080/`，在「连接设置」填写相应 Key。聊天支持历史会话、流式回答和停止任务；配置中心可管理模型端点 / API Key、Agent、渠道、CLI、Skills、MCP、检索和定时任务。平台 Key 用于租户与访问 Key 管理，租户配置 Key 用于当前应用配置。

初次示例中的 `CCLOW_APP_KEY` 未指定 purpose，沿用租户配置用途，可以直接填入页面的「租户配置 Key」。需要限制为仅运行时，在启动配置将其 `purpose` 设置为 `app_runtime`，并另配 `tenant_config` Key。Key 默认仅保存在页面内存。更详细的开发、部署与使用说明见 [web/README.md](web/README.md)。

## CLI、脚本和文件

执行环境支持 `docker` 与 `local` 两种驱动。部署管理员通过 `environment.enabled_drivers` 启用允许的集合，项目创建对应环境，Agent 通过 `environment_id` 选择。省略部署开关时仅允许 Docker，环境省略 `driver` 仍解释为 Docker；不会因 Docker 不可用而自动改为本机执行。

无 Docker 部署可以从 [config.local-execution.example.json](config.local-execution.example.json) 开始，数据库使用已有 MySQL 即可。local 直接调用主机安装的 CLI / Shell / Python 等程序，工作区按项目和会话划分；项目 HOME/XDG 配置目录独立，子进程不自动继承服务环境变量。完整配置、限制及示例见 [本地执行说明](docs/local-execution.md)。local 不是安全沙箱，服务账号可访问的文件、网络和秘密也可能被脚本访问；不提供 CPU、内存、进程数和网络隔离。只在信任项目代码的部署中显式开启。


使用 `config.tools.example.json` 配置 Docker 执行。Docker Engine 必须支持 API v1.47，服务使用 Unix Socket 连接；模型和容器内脚本不能访问该 Socket。示例镜像提供 Shell 和 Python。业务 CLI 由你构建的派生镜像预装，再将镜像 digest 配置为 `execution.image`；框架不重新封装每个 CLI 子命令。

模型可以调用 `write_file` 生成脚本、`shell` 执行、`read_file` 检查、`edit_file` 修正，以及 `publish_artifact` 发布结果。每个 Conversation 共享持久工作区，每个工具调用使用独立且稳定命名的容器。默认禁网、非 root、只读根文件系统；按需配置 `network: bridge` 或隔离网络供 CLI 访问业务服务。默认 UID/GID 取服务进程身份（root 宿主使用 UID 1000）；可显式设置与数据目录相符的非 root 身份。

`execution.cli_env_refs` 将容器环境变量映射到专用的宿主环境变量引用，禁止引用平台、数据库和模型 Key。`cli_mounts` 将目标 `/cli/<名称>` 映射到 `data_root/cli/<SHA256(tenant_id)>/<相对路径>` 下的只读配置目录。不要把整个用户目录挂载到容器。CLI 负责自己的业务身份与审批；运行任意脚本的同租户 Agent 可能接触它所需的 CLI 凭证。

产物通过 `/v1/artifacts` 查询、`/v1/artifacts/{id}/content` 鉴权下载，支持单段 Range。发布后修改原工作文件不会改变产物内容。文本输出截断时提供完整输出的产物引用，单个文件上限 20 MiB。容器、工作区和产物默认保留，暂不自动清理，运维需要监控磁盘并显式清理已核对的任务。

若服务退出，运行中的容器继续独立存在；重启后收集原结果。无法核对任务，或者“已授权启动但尚不能确认是否启动”的窗口，会进入 `needs_attention` 并阻塞会话。当前不会自动重跑不确定的业务操作；明确处置 API 随配置管理批次提供。

## Skills 与上下文

`builtin_skills` 和租户 `skills` 登记包含 `SKILL.md` 的资源目录；Agent 的 `skill_names` 选择允许使用的 Skill（缺省为本租户有效集合）。同名包需要显式 `alias` 或 `override`。示例工具配置已登记 `examples/skills/reports`。启动时验证包，新 Run 提交时刷新不可变内容快照；Run 固定包版本，原目录随后变化不会改变旧任务。模型最初只看到摘要，通过 `skill_read` 读取正文和相对资源，脚本通过项目选定的执行环境显式执行。

上下文包含系统指令、Skill 索引、工具声明、已提交摘要与近期完整消息。接近预算时自动总结旧内容，原始消息和工具状态始终保留。默认用 UTF-8 字节作保守 token 估算，可通过 TokenCounter 替换；可能比供应商实际窗口更早压缩。Agent 的 `context` 配置触发比例、近期保留预算、摘要上限、安全预留、每 Run 压缩次数和摘要尝试上限；可用 `summary_model_profile_id` 指定本租户的另一个模型。

手动 `POST /v1/conversations/{id}/compactions`（JSON `{"focus":"保留关键决定和来源"}`）返回 `202 Operation`，按会话队列顺序生成一个摘要检查点。通过 `/v1/operations/{id}` 查询或 `/cancellations` 取消。摘要与维护完成状态一起提交，不创建聊天输入或最终回答；摘要记录的覆盖边界可以从会话 `/compactions` 查询。非常大的既有历史可能需要多个检查点；预算不足或摘要失败会明确返回错误。

## MCP 与外部知识检索

`config.extensions.example.json` 给出远程 MCP 和外部检索配置，示例地址需要替换为自己的服务。Agent 的 `mcp_server_ids` / `knowledge_source_ids` 缺省选择本租户全部配置，显式 `[]` 表示不开放。MCP 的 `allowed_tools` 缺省允许该服务发现的工具，显式 `[]` 禁止工具；资源 URI、提示词名称需要单独列入允许集合。

远程 MCP 使用 Streamable HTTP；固定凭证通过 `bearer_token_env` 引用。请求 MCP 2025-11-25 并由官方 Go SDK 协商，不开放模型采样、用户交互和自动多轮业务调用。每次模型步骤发现并冻结声明，调用前检查版本和 JSON Schema。资源、提示词与工具结果都作为外部数据进入工具结果，保留服务和原始能力名称。模型工具名使用兼容供应商约束的稳定哈希命名空间。

stdio MCP 配置 `transport: stdio`、绝对路径 `command` 和独立 `execution` 策略。`execution.driver: local` 在主机运行该程序，不需要 Docker CLI；默认 Docker 模式的路径指容器内路径，镜像需要预装 MCP 服务。以下容器规则适用于 Docker 模式。它复用 CLI 的资源和挂载规则，但容器随连接连续运行；同租户、同会话、同服务版本复用进程。宿主需要 Docker CLI，仅启动可信的 Docker 客户端；配置的服务程序运行在容器内。平台环境变量不继承，连接关闭/失败会按所属标签清理容器。连接数上限 128，满时回收未使用的最旧连接。普通 MCP 结果若因超时、取消或进程退出无法核对，会进入 `needs_attention`，不隐式重发；取消不表示对端业务已经回滚。

知识检索通过 `core.RetrievalProvider` 扩展，内置只读 HTTP POST 适配器。配置 `knowledge_sources` 的端点、专用凭证引用、允许 `source_ids`、最大 `top_k` 和超时。模型只提供 query、top_k、filters、cursor；tenant_scope 与 source_ids 由宿主注入。对方必须以这些范围实施权限，不能用过滤条件覆盖它们。检索约定为只读，因此崩溃后未提交结果的检索可以重新执行。

外部检索请求：

```json
{"tenant_scope":"docs","source_ids":["published-docs"],"query":"如何配置","top_k":8,"filters":{}}
```

外部检索响应：

```json
{"hits":[{"source_id":"published-docs","document_id":"guide","chunk_id":"section-1","title":"配置说明","snippet":"检索到的原文片段","url":"https://docs.example.com/guide","score":0.9,"source_version":"v2"}],"next_cursor":""}
```

每条命中必须有授权 `source_id` 和 `document_id`。`hits: []` 表示没有依据；命中但 snippet 为空与服务失败分别保留。单条片段最多 16 KiB，响应最多 2 MiB，拒绝越范围来源；不跟随重定向传递凭证。这里只维护接入，不做文档入库、向量索引或相关度保证。

## 渠道与可靠投递

`config.channels.example.json` 包含通用 Webhook 和飞书配置。公开入站绑定 ID 在全平台唯一，普通 API 绑定仍按租户命名。绑定固定租户和 Agent；输入不能指定其他租户、模型、工具或任意回调 URL。网页继续使用 API Conversation 与 SSE。

通用入站为 `POST /ingress/v1/webhooks/{binding_id}/events`，原始 JSON：

```json
{"source_request_id":"event-1","conversation_key":"chat-1","input":{"content":[{"type":"text","text":"请回答问题"}]}}
```

发送 `X-Cclow-Event-Id`（与 source_request_id 相同）、`X-Cclow-Timestamp`（Unix 秒）、`X-Cclow-Key-Id` 和 `X-Cclow-Signature`。签名为 `v1=` 加 HMAC-SHA256 十六进制摘要，入站计算字节为 `"cclow-ingress-v1\n" + timestamp + "\n" + binding_id + "\n" + event_id + "\n" + raw_body`；默认时间容差 300 秒。每个绑定配置专用签名环境变量引用，可登记多个 Key ID 轮换。验证后可靠保存输入与 Run 才返回 `202`；重复事件返回原 Run，同 ID 不同内容返回冲突。

飞书回调地址为 `POST /ingress/v1/feishu/{binding_id}/events`。首版接企业自建应用机器人文本消息，需要在飞书侧开启机器人、订阅 `im.message.receive_v1`、授权接收所需消息范围及发送/回复消息，并发布安装应用。配置 App ID、App Secret、Verification Token、可选 Encrypt Key 与 Bot Open ID；示例保留固定 tenant_key 检查。默认群聊仅回应明确 @ 当前机器人，`group_policy: all` 才处理订阅到的全部用户文本。机器人消息被忽略，防止互相循环。

飞书遵守其 challenge、AES-256-CBC 和签名协议；明文事件和 challenge 核对 Token，加密事件核对原始请求签名。私聊按 chat_id，群聊按 chat_id；群内有明确 thread_id 时独立建上下文，普通 root_id 回复不拆成话题。以 message_id 作为语义输入身份，信封 Event ID 变化不会再次执行同一条消息。飞书身份只作为渠道来源，当前不转成已登录个人用户。首版处理 text 消息，文件使用标准输入文件生命周期接入。

任务进入成功、失败、取消或待处置状态时，在同一事务写入独立 Delivery。入站飞书默认回复原消息；可配置 default_chat_id 供无原消息的计划/手动任务发送。长文本按最多 10,000 UTF-8 字节分段，保持字符完整，每段成功才推进持久游标。重启从未确认段继续，同段使用相同 UUID；[飞书回复 API](https://open.feishu.cn/document/server-docs/im-v1/message/reply) 的 UUID 去重窗口为一小时，整体仍按至少一次投递设计。

出站 Webhook 通过预登记 `webhook_endpoints` 配置，绑定的 allowed_output_ids 限制目标，default_output_id 可指定默认目标。普通 API Run 可传获准的 delivery_endpoint_id，不接收 callback_url。出站事件含 schema_version、event_id、type、occurred_at、tenant_id、conversation_id、run_id 和结果 data，并使用同套 HMAC Header；出站签名字节为 `timestamp + "." + event_id + "." + raw_body`。重试保留事件 ID 和载荷，更新签名时间戳；接收方按 event_id 去重。2xx 成功；网络错误、408、429、5xx 有限退避，Retry-After 最多 300 秒；不跟随重定向。

通过 `/v1/deliveries`、`/{id}`、`/{id}/attempts` 查看状态和安全的发送历史。`POST /v1/deliveries/{id}/redeliveries` 返回 Operation，重发原事件，不重跑模型。正在发送/排队时不能并发重投；已停用或退役目标会 blocked。连续失败或反复进程中断会耗尽预算并保留 failed 记录，成功的分段会重置连续失败次数。失败投递不改变已完成 Run 的结果。当前每个服务进程一个发送者，HTTP 最长 15 秒，发送租约 30 秒。

## 开发与验证

```bash
make test   # 没有测试数据库时会明确跳过 MySQL 集成测试
make vet
make build
# 测试账号需要创建/删除专用测试数据库权限；每条测试生成新的随机库，只删除自己创建的库。
export CCLOW_TEST_MYSQL_DSN='root:password@tcp(127.0.0.1:3306)/mysql?parseTime=true&loc=UTC'
# 可选：真实容器集成测试，使用隔离的测试 Docker daemon。
export CCLOW_TEST_DOCKER_SOCKET='/var/run/docker.sock'
export CCLOW_TEST_EXECUTOR_IMAGE='python:3.12-slim@sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b'
make test-integration
```

验收测试使用本地受控模型 HTTP 服务，不需要真实模型 Key。SIGINT / SIGTERM 会停止当前计算，已提交消息保留；未完成 Run 在租约到期后由新进程接管。它不会把服务退出当作用户取消。

## 架构文档

[飞书架构设计文档（详细版）](https://insi-way.feishu.cn/docx/UKhDdcO6GoxjW5xdaP5cdsIlnKe)包含完整需求、模块边界和 131 项目标接口。仓库保留[设计正文副本](docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md)，当前已实现契约见 [OpenAPI](docs/api/openapi.json)。

默认分支为 `master`。

手工重投失败或阻塞的分段飞书回复时，从首个未确认分段续发；对已全部投递成功的事件主动重投，会重新发送全部分段。飞书入站同时登记 event_id 与 message_id，任一 ID 被复用于不同输入均拒绝。

管理接口沿用同一个 Hertz 服务。部署可配置 `platform_key_env`（平台 P 凭证）和 `master_key_env`（Base64 编码的 32 字节 AES-GCM 主密钥）。现有文件 access_keys 默认 `purpose: "tenant_config"`，应用端应通过平台接口签发 `app_runtime` 凭证；轮换保留 subject_id，撤销及租户禁用在后续认证时立即生效。主密钥不写数据库，需要单独备份。

首次启动把文件资源登记为数据库配置版本，此后数据库版本优先；文件保留部署连接、平台密钥引用和初始配置。配置 API 在 `/v1/config/*`，平台租户和凭证管理在 `/admin/v1/*`。PATCH 使用 `application/merge-patch+json` 和 GET 返回的 `If-Match: "vN"`；写命令带 `Idempotency-Key`。缺少版本返回 428，版本过旧返回 412，合法的幂等重试仍返回第一次结果。DELETE 退役资源；仍有有效依赖时返回 409。

模型、MCP、检索、CLI 和渠道的凭证字段支持 `secret:<id>`，例如模型 `api_key_env: "secret:deepseek-key"`。通过 `/v1/config/secrets` 写入 `{ "id": "deepseek-key", "purpose": "model", "value": "..." }`；查询只返回用途、版本与掩码。受支持用途是 model、cli、mcp、retrieval、channel、webhook，不可跨租户或跨用途引用。Bootstrap 文件中的环境变量只能在原租户和原用途使用；API 不能读取任意主机环境变量。新任务固定配置版本，实际调用解析当前 Secret；MCP 凭证变化会建立新连接并收尾旧空闲会话。

Skill API 的新来源必须位于 `data_root/tenant-resources/<SHA256(tenant_id)>/` 下，提交相对此目录的路径，不允许符号链接；平台预先维护这些资源目录。CLI 挂载继续使用 `data_root/cli/<SHA256(tenant_id)>/` 内的相对路径。租户默认模型及 default_max_steps/default_max_attempts/default_max_run_seconds/default_context 仅供未显式设置这些字段的 Agent 继承。

输入文件通过 `POST /v1/files` 的 multipart `file` 字段上传，最多 20 MiB。可附 `binding_id` 和 `agent_id`，在对应权限范围内共享；不指定时，只对上传主体和租户配置凭证可见。得到 file_id 后，在 Run 输入中传 `{ "type": "file_ref", "file_id": "file_..." }`。文本块和文件块可以混合，最多 32 块。文件不会直接塞进模型上下文；模型获得逻辑引用，使用 `read_file` 的 `inputs/<file_id>` 或 Shell 的 `/inputs/<file_id>` 读取。容器内输入挂载只读；生成脚本仍写入工作区，不需要提前上传脚本。

GET `/v1/files/{id}/content` 下载，DELETE `/v1/files/{id}` 取消未使用输入（带 Idempotency-Key）；已被任务或历史引用时返回 409。引用和提交在一个 SQL 事务内，避免删除与提交同时成功。每个会话最多保留 128 个已接纳文件；取消且尚未接纳的排队输入不会进入后续任务的执行文件集。删除元数据后，未引用的物理 blob 仍需运维按存储保留策略清理。

会话可以用带 If-Match 的 PATCH 修改 title、metadata 或 active/archived 状态；归档阻止新输入，现有任务仍可取消。诊断接口包括 Run 的 model-attempts、tool-invocations，以及 tool-invocations/{id}/logs 和 workspaces。它们返回有界摘要与持久事件投影，不返回私有推理、工具原始参数或主机路径；日志按 offset/next_offset 增量查询。工作区占用是有预算的逻辑字节估算，partial 表示未扫描完或扫描中发生变化。

声明式进程工具通过 `/v1/config/process-tools` 登记 id、name、description、input_schema、可选 output_schema、command argv 和 environment_id。程序预装在指定镜像内，通过 stdin 读取一个 JSON 对象，stdout 输出一个 JSON 值；命令不会在 Go 宿主执行。Agent 的 process_tool_ids 缺省选择本租户全部声明，`[]` 禁用。对模型展示稳定的 process_ 名称及描述，调用固定程序和环境版本，输入校验后才准备执行。

输出 JSON 最多 64 KiB；输出无效或不匹配 Schema 时，记录“已执行但结果不符合协议”，不自动重跑。进程中断沿用 Docker 的核对恢复；不能确认的调用进入 needs_attention。CLI 绑定可以向选定环境补充 env_refs 和只读 mounts；Agent 用 environment_id、cli_binding_ids 选择，命令入口作为提示传给模型。不同绑定不能静默覆盖同名密钥或挂载；模型、数据库、平台和应用认证凭证不能通过 CLI 环境传入容器。

定时计划通过 `/v1/schedules` 管理，凭证用途为 tenant_config。例如：

```json
{
  "id": "daily-report",
  "trigger": {"type": "cron", "expression": "0 9 * * *"},
  "timezone": "Asia/Shanghai",
  "binding_id": "web",
  "input_template": {"content": [{"type": "text", "text": "生成日报"}]},
  "conversation_policy": {"type": "independent"},
  "misfire_policy": "coalesce",
  "overlap_policy": "skip",
  "enabled": true
}
```

Cron 使用标准五字段；interval 可用 `{"type":"interval","interval_seconds":60}`。时区用 IANA 名称，默认 Asia/Shanghai，触发时刻保存为 UTC。独立会话是默认值；已有会话用 `{"type":"existing","conversation_id":"..."}`，Agent 和入口必须一致。重启错过多个触发点时，coalesce 仅执行一次并记录最早未处理点，下一点推进到未来；skip 记录跳过。夏令时按 robfig/cron v3.0.1 的日历 Next 计算，不存在的本地时刻跳过。

firing、Run 和下一触发点同事务提交，同一 scheduled_for 唯一；多个进程不会重复创建该次任务。上次计划任务尚未结束时，后续点记录 overlap 跳过；needs_attention 也算未结束。`POST /v1/schedules/{id}/triggers`（JSON `{}`）手动触发，不消耗正常触发点，仍检查启用、重叠及容量。`/firings` 保留提交、跳过与失败原因；Run 使用同一模型/工具/投递链路。PATCH/DELETE 使用 GET 的 opaque ETag 和 Idempotency-Key，启用状态改变不取消已提交 Run。

计划引用的文件不可删除，引用的 Agent/入口不可退役；先修改或退役计划。飞书计划需要绑定中显式配置 default_chat_id，Webhook 回调仍只能选择获准登记目标。用户的 Run metadata 会持久保存，计划自动添加 schedule_id、firing_id 和 scheduled_for，均不作为身份授权或系统指令。

遇到无法确认的外部执行时，Run 进入 needs_attention，保留非终态并阻塞同会话后续任务。租户配置凭证通过 `POST /v1/runs/{id}/resolutions` 处置，携带当前 Run GET 的 If-Match、Idempotency-Key，并明确 action、invocation_id 和 reason：

- confirm_result：提交实际核对过的有界 result，关闭该次调用并继续原 Run，不再次执行业务操作。
- terminate：结束当前任务，给剩余工具调用记录明确的取消结果；对已启动但未知的操作保留 abandoned 状态，不声称外部回滚。
- authorize_retry：授权新的执行尝试，保留原模型工具调用 ID 和旧执行审计，使用新的容器/输出/产物身份；可能重复产生外部副作用，应由 CLI 核对幂等性后明确调用。

处置的 Operation 成功表示决定已持久提交，原 Run 仍可能继续运行。GET `/v1/runs/{id}/resolutions` 查询记录；工具详情可查看最近 100 次执行尝试的摘要。暂停等待期间不消耗活跃运行时长，但不重置模型步数、重试数或已经耗尽的活跃预算。已有取消意图时禁止授权重试；取消 needs_attention 任务仍保留该状态，直到明确核对或终止。没有无条件 resume 接口，也不会自动重跑未知的业务操作。

扩展执行器应使用 `ToolInvocation.ExecutionID()` 作为一次外部执行的去重/任务身份；`ID` 是稳定的模型工具调用身份。首次执行二者相同，只有显式重试才获得新的执行 ID。恢复时 StartAuthorized=true 的调用仍必须查询原执行结果，无法确认就返回 EXECUTION_UNKNOWN。

资源检查使用 `POST /v1/config/{collection}/{id}/checks`，支持 model-profiles、environments、mcp-servers、knowledge-sources、channel-bindings；Skill 使用 `/refreshes`。携带幂等键与 `{}`，返回可查询、可取消的 Operation。模型是最小推理（可传 `{"probe":"tool_call"}` 观察工具调用能力，不执行该工具）；环境是去除 CLI 凭证和挂载的固定容器探测；MCP 只握手和发现；知识源只读检索，最多一条；飞书只获取 token；Webhook 只检查配置/凭证。检查中断最多恢复三次，可能重复模型计费，不会调用业务工具。普通失败不自动重试业务操作。MCP `/tools` 只读最近成功发现的缓存，标明版本、时间与 stale；先显式发起检查。

`limits` 配置全局活跃 Run、排队 Run、输入文件、计划、检查队列和环境 CPU/内存/PID/时长上限。默认全局 20 个活跃 Run、1000 个排队 Run、1024 个 ready/uploading 输入文件、100 个计划、100 个未结束检查和 2 个活跃检查。MySQL 事务让多个进程共享容量；每个进程的 `max_active` 只是本地工作池大小。P 可通过租户 PATCH 设置更低的限额，T 无权提高；`/v1/info.runtime_limits` 返回生效值。达到接收上限返回 429 和 Retry-After；相同幂等请求仍返回原结果。`min_interval_seconds` 限制 interval 计划的最小间隔。停用租户或 Binding 与任务取消意图一起提交；已发生的外部业务操作由 CLI 核对，未知结果仍需显式处置。

`cors_origins` 可配置精确的 HTTP(S) Origin 白名单，不支持通配符和 Cookie 身份。网页应用建议由自己的 BFF 持有应用 Key，浏览器只连接 BFF。`/metrics` 需要平台用途凭证，仅输出无租户标签的 Run、投递和检查状态数量；健康、就绪返回最小状态。实现自己的 `core.IdentityResolver` 可注入身份映射；不实现用途扩展时默认只能访问应用运行接口。

完整操作、API 请求示例和部署步骤见[部署与使用指南](docs/operations.md)；131 项接口与实际 Hertz 路由/OpenAPI 的一致性由契约测试检查。开发验收运行 `scripts/acceptance.sh`，需要真实 MySQL 和已准备镜像的 Docker；GitHub Actions 会运行同一脚本。
