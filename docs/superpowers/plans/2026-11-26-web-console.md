# Web Console Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为多租户 Agent 核心提供可直接运行的中文聊天与配置控制台。

**Architecture:** React SPA 放在 web/，统一类型化 API 客户端连接现有 Hertz API。Hertz 可托管构建目录，开发使用 Vite 同源代理。沿用三种用途的 Key，不增加账号服务。

**Tech Stack:** React, TypeScript, Vite, Vitest, Testing Library, Go/Hertz, MySQL.

**Spec:** docs/superpowers/specs/2026-11-26-web-console-design.md

## Global Constraints

- 继续在用户当前打开的 `codex/agent-core` 分支实现，不合并 master，不部署到公共托管平台。
- 密钥默认仅在内存；明确选择后允许 sessionStorage，不写 localStorage、URL 或源码。
- 保留 131 项业务 API 契约；静态页面路由单独验证。
- PATCH 带 If-Match，写请求带 Idempotency-Key，不静默覆盖冲突。
- 正文 16px、标签至少 14px；移动端可用，页面数据来自真实 API。

## Review Focus

- 同一页面切换工作空间 / Key 后，旧网络响应不得显示到新租户。
- SSE 跨 UTF-8 chunk、重复 delta、断线重连不能丢消息或重复最终回答。
- 编辑配置响应含只读元数据，必须只提交 write schema 字段；冲突保留草稿。
- 模型新密钥保存和模型保存两阶段失败必须可见且不丢失已有引用。
- 静态托管不能把 API 404 变成 HTML；同源 Origin 放行不得放宽任意外站。

### Task 1: 前端工程、连接状态和 API 客户端

**Files:** Create web/package.json, web/tsconfig.json, web/vite.config.ts, web/index.html, web/src/api.ts, web/src/types.ts, web/src/connection.tsx, web/src/api.test.ts, web/src/sse.ts, web/src/sse.test.ts.

**Interfaces:** Produces `Api.request<T>(path, options)`, `Api.all<T>(path, signal)`, `parseSSE(stream, onEvent)`, `Connection` / `ConnectionProvider`；后续页面只通过它们请求。请求支持 AbortSignal、用途 Key 和 expectedVersion。

- [ ] 添加依赖与空实现，先写测试：实际 HTTP 测试服务验证 Authorization、每次写入独立 Idempotency-Key、merge-patch / If-Match、Problem 错误、分页。
- [ ] 写 SSE 测试：拆分中文 UTF-8 / CRLF、多行 data、持久 ID 与无 ID delta。
- [ ] 运行 `npm --prefix web test`，确认缺失行为导致 RED。
- [ ] 实现 API、SSE、连接编辑与可选当前标签页记忆；切换连接用组件 key 和 AbortSignal 清除旧状态。
- [ ] 运行 `npm --prefix web test`，预期 PASS；提交 feat: add web console client foundation。

### Task 2: 聊天工作空间

**Files:** Create web/src/App.tsx, web/src/Chat.tsx, web/src/useConversation.ts, web/src/components.tsx, web/src/styles.css, web/src/main.tsx, web/src/Chat.test.tsx.

**Interfaces:** Consumes Api / Connection / parseSSE；produces Chat 页面与共享 Shell、Modal、Field、Notice，配置页复用。

- [ ] 写页面行为测试：未连接引导、新建会话 / 发送文本、恢复历史、停止已接受任务、切换连接不显示旧响应。
- [ ] 运行聊天测试，观察 RED；实现中文导航、会话列表 / 筛选、Agent 和 Binding 选择、Markdown 消息、状态与工具记录。
- [ ] 实现快照 + 全部分页历史恢复、fetch SSE / 取消订阅 / 有界退避重连、durable 消息替代 delta。
- [ ] 运行 `npm --prefix web test` 和 `npm --prefix web run build`，预期 PASS；提交 feat: add streaming chat workspace。

### Task 3: 配置中心与平台管理

**Files:** Create web/src/config-schema.json, web/src/resources.ts, web/src/Settings.tsx, web/src/ResourceForm.tsx, web/src/Platform.tsx, web/src/Schedules.tsx, web/src/Settings.test.tsx.

**Interfaces:** Consumes API helpers and shared components；schema 从现有 OpenAPI write schema 提取，resourceWrite(kind, resource) 过滤响应字段；编辑使用 version 构造 If-Match。

- [ ] 写测试：只提交可写字段、数组 / JSON 正确解析、模型 Key 留空保留引用、先存 Secret 再保存模型、412 保留草稿。
- [ ] 运行配置测试观察 RED；实现全部 11 种资源和租户默认值，常用表单及复杂 JSON 字段、CRUD / 验证 / 连接检查。
- [ ] 实现平台租户列表 / 创建 / 修改、签发 Key 并明确一次性展示；配置和运行 Key 各自使用。
- [ ] 实现 cron / interval 列表、编辑、启停、手动触发与删除。
- [ ] 运行 `npm --prefix web test` 和 `npm --prefix web run build`，预期 PASS；提交 feat: add configuration and tenant console。

### Task 4: 同源托管、联调与交付

**Files:** Create internal/httpapi/web.go, internal/httpapi/web_test.go；Modify internal/httpapi/server.go, internal/httpapi/operations_policy.go, internal/httpapi/contract_test.go, README.md, .gitignore, .github/workflows/acceptance.yml；Create web/README.md。

**Interfaces:** registerWeb(h) 单独注册 UI 路由；不改变业务 API 鉴权。CORS 对实际 host / scheme 同源请求放行，其他保留白名单。

- [ ] 写托管 / Origin 测试：静态首页 / 资产可读，缺失资产和未知 API 返回正确 404；同源 POST Origin 可用，恶意 Origin 被拒。
- [ ] 使用 Docker MySQL 运行针对性 Go 测试，观察 RED；实现静态文件托管和同源 Origin 判断。
- [ ] 更新文档、前端 CI，准备忽略的本地启动配置，启动 Go 和前端并做浏览器桌面 / 移动端 QA。
- [ ] 运行前端全部测试 / 构建和 Go 全部测试 / vet / build；对实际 MySQL + 标准 API 做会话与配置 smoke 验证。
- [ ] 提交 feat: serve and verify web console；执行一次独立整体代码审查，修复重要问题并保存审查记录。
