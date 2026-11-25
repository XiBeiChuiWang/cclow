# cclow

Go + MySQL 的轻量多租户 Agent 服务核心。每个 AI 应用作为独立租户，使用 Hertz 提供接口，计算、持久状态与执行环境分开演进。

目前可以运行持久化的模型对话：异步提交、同会话串行、跨会话并发、SSE、取消和进程退出恢复。后续接入 CLI、文件与脚本、Skills、MCP、知识检索、飞书、Webhook 和 Cron。完整范围见[实现状态](docs/implementation-status.md)。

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

## 开发与验证

```bash
make test   # 没有测试数据库时会明确跳过 MySQL 集成测试
make vet
make build
# 测试账号需要创建/删除专用测试数据库权限；每条测试生成新的随机库，只删除自己创建的库。
export CCLOW_TEST_MYSQL_DSN='root:password@tcp(127.0.0.1:3306)/mysql?parseTime=true&loc=UTC'
make test-integration
```

验收测试使用本地受控模型 HTTP 服务，不需要真实模型 Key。SIGINT / SIGTERM 会停止当前计算，已提交消息保留；未完成 Run 在租约到期后由新进程接管。它不会把服务退出当作用户取消。

## 架构文档

[飞书架构设计文档（详细版）](https://insi-way.feishu.cn/docx/UKhDdcO6GoxjW5xdaP5cdsIlnKe)包含完整需求、模块边界和 131 项目标接口。仓库保留[设计正文副本](docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md)，当前已实现契约见 [OpenAPI](docs/api/openapi.json)。

默认分支为 `master`。
