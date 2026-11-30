# Capability Management Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 完成后台 CLI 安装/授权、Skill 上传/GitHub 导入与飞书多人身份运行闭环。

**Architecture:** 通用持久管理任务提供安装和导入；授权适配独立管理凭证，并以可信任务发起人解析。Agent Loop 继续共用执行核心，Web 与 Core 边界保持隔离。

**Tech Stack:** Go/Hertz/MySQL、React/TypeScript/Vite。

**Spec:** docs/superpowers/specs/2026-11-26-capability-management-design.md

## Global Constraints

- 继续当前 codex/agent-core 分支，不修改原 8080 数据库/配置，不合并 master。
- 管理动作只开放 /admin/v1；个人授权有独立 C 端/一次性 connect 入口，不授予管理权限。
- 每个文件最多 1 MiB、每个 Skill 包 8 MiB/256 文件；上传 20 MiB、GitHub 下载 64 MiB、解压读取 128 MiB。
- 管理命令日志最多 64 KiB、最多执行 10 分钟；结果不明不自动重放。
- 凭证不进入模型、HTTP 日志或 Run 快照，项目/用户账号不能串用；个人工具结果不进入群上下文。
- 本地执行不承诺操作系统隔离；Docker 安装与登录态需要持久存储。

## Review Focus

- ZIP 穿越/链接/压缩炸弹/重复条目、GitHub 重定向和私有凭证泄露。
- 并发管理请求的 CAS、重复安装、重启未知执行状态、取消后的半成品发布。
- 张三/李四同时操作时的凭证/Profile 串用、授权账号与飞书发送人不一致。
- 群聊授权工具泄露个人数据、过期/撤销凭证和在途刷新并发。
- UI 真实 HTTP 路由、生成契约、Web 公开 connect 代理不携带管理 Key。

### Task 1: 持久管理任务与 CLI 安装

**Files:** Create internal/core/management_jobs.go; internal/store/mysql/management_jobs.go; internal/control/management_jobs.go; internal/control/cli_installations.go; internal/environment/management.go; internal/httpapi/management_jobs.go; associated tests. Modify schema.sql (only append dedicated tables) and config/resources.go installation_id (coordinate auth fields).

**Interfaces:** Produces spec 管理任务接口，以及 adminAPI.registerManagement(h)、CLI 安装 API。Host wiring belongs to Task 4; do not modify cmd/cclow/main.go/admin_routes.go or frontend. Record contracts in data/capability-management-2026-11-26/cli-contracts.md.

- [x] Write failing real MySQL tests for idempotent jobs, tenant scope, cancellation, lost lease -> needs_attention, no replay; installation tests assert actual created executable, clean child env and unchanged old binding on failure.
- [x] Run targeted tests and record expected RED.
- [x] Implement jobs, worker and npm/pip/custom local and Docker installation using managed version directories; publish by CAS only after verification.
- [x] Run affected package tests including existing tests; record results in task report.
- [x] Commit only owned files; report exact API JSON and host registration commands.

### Task 2: Skill 上传、GitHub 导入及回退

**Files:** Create internal/control/skill_imports.go; internal/skills/imports.go and tests; internal/httpapi/skill_imports.go and tests. Extend core.SkillSource provenance metadata in its existing file only after coordination. Do not modify main routes or UI.

**Interfaces:** Consumes Task 1 ManagementJob contract. Produces Manager.RunSkillImport(ctx,job,log) handler and adminAPI.registerSkillImports(h); API shapes are fixed by spec. Record contracts in data/capability-management-2026-11-26/skill-contracts.md.

- [x] Write RED tests for ZIP and SKILL.md upload; real local GitHub HTTP fixture resolution of ref to commit and multi-Skill discovery; failure to import cross-tenant staging; private token absent from outputs; traversal, links, repeated entries and all exact limits.
- [x] Observe expected RED before implementation.
- [x] Implement staged immutable imports, preview/apply CAS and restoration of prior Skill resource revision.
- [x] Verify existing Skill snapshots and new imports/update/revert work; report exact command/results.
- [x] Commit only owned files.

### Task 3: CLI 账号托管与飞书个人授权

**Files:** Create internal/core/cli_auth.go; internal/store/mysql/cli_auth.go; internal/control/cli_auth*.go; internal/httpapi/cli_auth.go and tests; adapt secret resolution, config.CLIBinding, channel and execution integration as required. Append auth schema tables only. Avoid Task 1/2 owned new files and frontend. Coordinate tiny shared schema/core changes before editing.

**Interfaces:** Produces adminAPI.registerCLIAuth(h), runtimeAPI.registerCLIAuth(h), dependencies.registerConnect(h), per-call trusted identity credential resolution, Manager auth initialization/runtime hooks. Record all final request/response JSON in data/capability-management-2026-11-26/auth-contracts.md early, notify coordinator for UI. Uses ManagementJob for optional CLI command authorization jobs.

- [x] Verify official Feishu OAuth authorize/token/userinfo/refresh semantics from primary docs; inspect current verified sender and CallScope plumbing.
- [x] Write RED tests for two users sharing CLI with distinct credentials/Profile; private account scope; revoked/expired session; OAuth state replay, wrong owner identity and refresh races; group tasks cannot load personal credentials; runtime credential cannot use admin APIs.
- [x] Implement encrypted connections, static/CLI-profile/Feishu OAuth adapters, own-user runtime routes and one-time public auth flow, CLI login/status/logout commands with managed per-account Profile.
- [x] Verify real MySQL and deterministic OAuth/CLI fixtures; preserve normal project CLI behavior, schedules and debug runs.
- [x] Commit owned changes with host/API wiring instructions and report.

### Task 4: 后台界面、飞书引导与整体集成

**Files:** web/src/CapabilityManagement.tsx, associated tests, Settings.tsx/ResourceForm.tsx/api.ts as needed; internal/httpapi/{admin,runtime}_routes.go; server.go; cmd/cclow/main.go; internal/webconsole connect proxy; docs/api generation sources and README.

**Interfaces:** Consumes Task 1-3 contracts. Separate UI components avoid expanding ResourceForm with another generic JSON editor. Register worker and all handlers, ensure clean shutdown.

- [x] Write focused failing UI tests for upload preview/apply, GitHub source, CLI installation and logged-out/authorized states; tests use real form submissions via HTTP fixtures.
- [x] Implement user-facing workflows and explain callback URL/permissions/verification in Feishu channel setup. Add connection status and first-message diagnostic using existing run/delivery metadata.
- [x] Integrate new routes under existing auth wrappers and connect-only proxy; write protocol tests for B/C isolation and multipart CSRF/idempotency behavior.
- [x] Regenerate standard contracts/OpenAPI/schema; run real MySQL go test -race ./..., go vet, frontend full tests and build.
- [x] Review whole feature branch, fix substantive findings with RED→GREEN; run independent Web/Core acceptance and browser proof. Gracefully update existing preview using its current DB; commit/push feature branch.

### Task 5: 飞书长连接（用户补充确认）

**Goal:** 新建机器人默认 WebSocket 长连接；已有未声明模式的配置继续 webhook，避免旧部署行为突变。
**Files:** internal/channel/feishu_ws.go/tests; channel service hooks; config/core Feishu mode/status; host integration by Task 4; UI/OpenAPI by Task 4.

- [x] 官方 Go SDK 建连、重连、退出生命周期；每个 App 由持久租约选一个服务持有，避免多实例重复接收；消息复用现有幂等接入/Run 流程。
- [x] 配置模式 websocket/webhook，旧字段缺省视作 webhook；新 UI 默认 websocket，只有 webhook 要求 Verification Token/Encrypt Key。
- [x] 管理端只读连接状态，显示 connecting/connected/reconnecting/error/disabled 等实际状态，不把凭证写入日志。
- [x] 真实协议 fixture 验证收到事件、快速入队、重复消息、断线重连、配置改变/停用、关机释放与多实例 fencing。
