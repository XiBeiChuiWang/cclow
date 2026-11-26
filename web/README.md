# cclow 管理控制台

React + TypeScript + Vite 管理界面，由独立 `cclow-web` 进程提供静态页面、管理员会话和固定 B 端代理。Core 不提供 SPA，不需要 Node 生产进程。部署命令及 Cookie/CSRF/代理规则见[独立 Web 服务](../docs/web-service.md)。

## 构建与开发

```sh
npm --prefix web ci
npm --prefix web test
npm --prefix web run build
```

先启动 Core 8080，再启动 Web 8090。正式构建访问 Web 8090。开发模式运行 `npm --prefix web run dev`，访问 5173；此时 Web 的 `-origin` 应为 `http://127.0.0.1:5173` 并显式启用 `-allow-http`。Vite 仅代理 `/console`、`/admin` 到 Web，不代理 C 端。

## 使用流程

使用部署管理员 Key 登录，然后选择项目。管理员不必为项目逐个填写 Key；刷新依靠 Cookie 恢复会话。Web 重启或会话到期后重新登录。Key 不写入 localStorage、sessionStorage、URL 或构建资产；旧版连接缓存会清除。

平台页面管理项目和公共模型。项目页面提供概览、Agent、模型、渠道、执行环境、CLI/Skill/MCP/检索等能力、定时任务、凭证和设置。模型输入 Key 会先创建新的加密 Secret，再以版本条件保存模型，避免影响共享旧 Secret 的模型。失败时保留草稿和已创建秘密引用，明文不回显。

Agent 明确选择“公共”或“本项目”模型，同名 ID 不隐式回退。执行环境展示部署允许的 local/Docker，项目环境不改变部署开关。复杂配置可展开高级 JSON；null/省略与 [] 的能力选择语义保留。

调试工作台选择已保存 Agent，创建独立调试上下文，查看流式消息、模型与工具步骤、文件、产物和错误。刷新后 URL 可恢复上下文。建会话或 Run 响应丢失时，同一草稿重试复用原请求标识与幂等键；明确修改输入或新建上下文才形成新的逻辑提交。调试不创建飞书/Webhook 投递，CLI 对业务系统的操作仍真实执行。

运行记录读取生产会话、任务与投递，提供管理取消、未知结果处置和重投入口。后台不会向线上会话追加测试输入。关闭页面、注销和 SSE 断开都不会取消持久任务。

配置飞书时填写 Core 对外的渠道入口地址；管理 Web 不代理 `/ingress/*` 或 `/v1/*`。飞书平台与具体业务 CLI 仍需实际凭证联调。

## 验证与维护

`npm test` 验证会话/CSRF、独立管理 API、表单、模型秘密保存、幂等/CAS、SSE 和调试历史恢复。`npm run build` 执行 TypeScript 检查与构建。实际 Core + Web + MySQL 验收位于 `internal/httpapi/console_acceptance_test.go`；浏览器验收记录见 [UI 评审](../docs/reviews/2026-11-26-runtime-admin-ui.md)。

`src/config-schema.json` 从管理契约的写入 Schema 生成。修改领域源文件后运行 `python3 scripts/generate-api.py`；`--check` 验证生成内容。Vitest worker 禁用 Node 原生 Web Storage，避免与 jsdom 冲突。C 端示例单独位于 `examples/runtime-client.mjs`，不进入管理包。
