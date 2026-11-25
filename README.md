# cclow

Go + MySQL 的轻量多租户 Agent 服务核心。每个 AI 应用作为独立租户，使用 Hertz 提供接口，计算、持久状态与执行环境分开演进。

目前可以运行持久化的模型对话：异步提交、同会话串行、跨会话并发、SSE、取消和进程退出恢复。已支持隔离的 CLI / 脚本、工作文件和产物下载。已支持 Skill 按需读取和上下文压缩；后续接入 MCP、知识检索、飞书、Webhook 和 Cron。完整范围见[实现状态](docs/implementation-status.md)。

## 本地启动

需要 Go 1.26+ 和 MySQL 8.4。`go.mod` 指定 Go 1.26.11 工具链，较早的 Go 可以自动下载。示例数据库通过 Docker Compose 启动，也可以使用已有的 MySQL。

```bash
export CCLOW_DB_PASSWORD='replace-with-local-db-password'
export CCLOW_DB_ROOT_PASSWORD='replace-with-local-root-password'
docker compose up -d mysql
cp config.example.json config.local.json
export CCLOW_MYSQL_DSN="cclow:${CCLOW_DB_PASSWORD}@tcp(127.0.0.1:3306)/cclow?parseTime=true&loc=UTC"
export CCLOW_APP_KEY='replace-with-a-random-application-key'
export DEEPSEEK_API_KEY='your-model-key'
go run ./cmd/cclow -config config.local.json
```

请使用 URL 安全字符设置示例数据库密码；使用复杂密码时按 MySQL DSN 格式正确构造连接串。首次启动自动建表。默认只监听 `127.0.0.1:8080`。密钥通过环境变量引用，不写入配置文件和 Git。

`config.local.json` 中可以配置多个租户、多个模型、Agent 和 Binding。模型 `endpoint` 支持基础路径（例如 `https://host/v1`）或完整 `/chat/completions` 路径；`model_id` 按供应商设置。示例的上下文窗口是本地预算参数，需要按实际模型规格调整。每个应用 Key 绑定稳定的 `subject_id`，轮换 Key 不改变主体身份。当前身份是应用服务，`user_id` 留空。

```bash
# 使用当前环境中的 CCLOW_APP_KEY 完成一次真实模型对话，需要 jq。
./scripts/smoke.sh
# 接口说明
curl http://127.0.0.1:8080/openapi.json
```

提交请求携带 `Authorization: Bearer <application-key>`；POST 还需要 `Idempotency-Key`。先创建 `/v1/conversations`，再提交 `/v1/conversations/{id}/runs`，返回 `202` 后通过 `/v1/runs/{id}`、会话快照或 SSE 查询。SSE 断开不取消 Run；使用 `POST /v1/runs/{id}/cancellations` 显式取消。

SSE 地址为 `/v1/conversations/{id}/events/stream`。持久事件含 `id: conversation_id:seq`，可用 `Last-Event-ID` 恢复；瞬态 delta 没有 ID，最终消息通过快照对齐。部署反向代理时关闭 SSE 缓冲。

## CLI、脚本和文件

使用 `config.tools.example.json` 配置 Docker 执行。Docker Engine 必须支持 API v1.47，服务使用 Unix Socket 连接；模型和容器内脚本不能访问该 Socket。示例镜像提供 Shell 和 Python。业务 CLI 由你构建的派生镜像预装，再将镜像 digest 配置为 `execution.image`；框架不重新封装每个 CLI 子命令。

模型可以调用 `write_file` 生成脚本、`shell` 执行、`read_file` 检查、`edit_file` 修正，以及 `publish_artifact` 发布结果。每个 Conversation 共享持久工作区，每个工具调用使用独立且稳定命名的容器。默认禁网、非 root、只读根文件系统；按需配置 `network: bridge` 或隔离网络供 CLI 访问业务服务。默认 UID/GID 取服务进程身份（root 宿主使用 UID 1000）；可显式设置与数据目录相符的非 root 身份。

`execution.cli_env_refs` 将容器环境变量映射到专用的宿主环境变量引用，禁止引用平台、数据库和模型 Key。`cli_mounts` 将目标 `/cli/<名称>` 映射到 `data_root/cli/<SHA256(tenant_id)>/<相对路径>` 下的只读配置目录。不要把整个用户目录挂载到容器。CLI 负责自己的业务身份与审批；运行任意脚本的同租户 Agent 可能接触它所需的 CLI 凭证。

产物通过 `/v1/artifacts` 查询、`/v1/artifacts/{id}/content` 鉴权下载，支持单段 Range。发布后修改原工作文件不会改变产物内容。文本输出截断时提供完整输出的产物引用，单个文件上限 20 MiB。容器、工作区和产物默认保留，暂不自动清理，运维需要监控磁盘并显式清理已核对的任务。

若服务退出，运行中的容器继续独立存在；重启后收集原结果。无法核对任务，或者“已授权启动但尚不能确认是否启动”的窗口，会进入 `needs_attention` 并阻塞会话。当前不会自动重跑不确定的业务操作；明确处置 API 随配置管理批次提供。

## Skills 与上下文

`builtin_skills` 和租户 `skills` 登记包含 `SKILL.md` 的资源目录；Agent 的 `skill_names` 选择允许使用的 Skill（缺省为本租户有效集合）。同名包需要显式 `alias` 或 `override`。示例工具配置已登记 `examples/skills/reports`。启动时生成不可变内容快照，Run 固定包版本，原目录随后变化不会改变旧任务。模型最初只看到摘要，通过 `skill_read` 读取正文和相对资源，脚本仍通过 Docker 显式执行。

上下文包含系统指令、Skill 索引、工具声明、已提交摘要与近期完整消息。接近预算时自动总结旧内容，原始消息和工具状态始终保留。默认用 UTF-8 字节作保守 token 估算，可通过 TokenCounter 替换；可能比供应商实际窗口更早压缩。Agent 的 `context` 配置触发比例、近期保留预算、摘要上限、安全预留、每 Run 压缩次数和摘要尝试上限；可用 `summary_model_profile_id` 指定本租户的另一个模型。

手动 `POST /v1/conversations/{id}/compactions`（JSON `{"focus":"保留关键决定和来源"}`）返回 `202 Operation`，按会话队列顺序生成一个摘要检查点。通过 `/v1/operations/{id}` 查询或 `/cancellations` 取消。摘要与维护完成状态一起提交，不创建聊天输入或最终回答；摘要记录的覆盖边界可以从会话 `/compactions` 查询。非常大的既有历史可能需要多个检查点；预算不足或摘要失败会明确返回错误。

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
