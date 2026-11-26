# Local Execution Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 支持部署显式启用 local/Docker、项目分别配置环境，在无 Docker 的 Linux/macOS 主机执行 CLI、脚本、文件工具和 stdio MCP。

**Architecture:** 通过 environment 驱动分派复用 ToolExecutor 契约，保留 Docker 的既有行为。local 使用服务管理的 Unix 进程组和持久调用标记；未知结果不重放。文件、输入和产物保持既有协议。

**Tech Stack:** Go 标准库、Hertz、MySQL、现有 MCP SDK、React 配置页与静态交互原型。无新增运行服务。

**Spec:** `docs/superpowers/specs/2026-11-26-local-execution-design.md`（已获用户批准）。

## Global Constraints

- 旧配置与旧任务省略 driver 时仍是 Docker；部署省略 enabled_drivers 时仅允许 Docker。
- 不自动降级；租户不能开启部署未允许的驱动；不修改当前运行实例的部署策略或真实 CLI 凭证。
- local 首版仅 Linux/macOS，不提供系统级租户隔离或 CPU/内存/网络限制。
- 服务崩溃后结果未知时返回 EXECUTION_UNKNOWN，不重放，不依据旧 PID 杀进程。
- 继续在当前 codex/agent-core 分支；不合并 master；不开始 Web/Core 拆分或公共模型实现。

## Review Focus

- 旧 Run 空 driver、管理 API 新配置和 stdio MCP 必须经过同一驱动策略；任务 1、3 覆盖。
- local 子进程不得继承服务模型/平台环境变量；HOME/PATH 不得被 CLI 密钥映射覆盖；任务 2 覆盖。
- 取消、超时、重复 Execute 和保存结果前崩溃不能引起第二次业务调用；任务 2 覆盖。
- 本地文件工具的符号链接、输入文件与原子发布行为不能因新增驱动退化；任务 2 覆盖。
- 无 Docker Socket 时配置启动/检查/MCP 均不访问 Docker，检查不宣称容器隔离；任务 3 覆盖。

### Task 1: 驱动配置与策略

**Files:** `internal/core/tools.go`, `internal/config/config.go`, `internal/config/*_test.go`, 新增 `internal/config/execution_drivers.go`。

**Interfaces:** `core.ExecutionConfig.Driver string`；`core.ExecutionDriver(*ExecutionConfig) string`；`config.Environment.EnabledDrivers []string`；配置校验与运行时分派共享 driver 默认约定。

- [ ] 写配置测试：local 无 image/Socket 可解析，未启用 local 拒绝，旧配置仍 Docker，local 拒绝 Docker 专用字段与保留环境名。
- [ ] 运行针对性测试并确认失败，然后实施最小配置变更；local 只应用 timeout 与租户时限，不套 Docker 默认值。
- [ ] 运行 `go test ./internal/config ./internal/core`，通过后提交。

### Task 2: 本地执行器和文件行为

**Files:** 新增 `internal/environment/local*.go`、`local*_test.go`；必要时提取 `files.go`、`inputs.go`、`artifacts.go` 公共存储；新增 `internal/environment/driver.go`。

**Interfaces:** `environment.NewLocal(Options) (*Local,error)`；Local 实现 ToolExecutor、RemoveTask、MCPCommand；`environment.NewExecutor(Options, []string)` 返回拥有相同方法的驱动分派器。

- [ ] 写临时工作区集成测试：Shell、生成 Python 脚本、读写编辑、JSON 进程工具、输入、产物、环境过滤与项目 HOME。
- [ ] 写重复启动/完成结果重读/未知结果不重放、超时与取消、输出截断、路径穿越/符号链接拒绝测试；先运行确认失败。
- [ ] 实现调用摘要与原子准备/启动/完成标记。启动标记独占创建，结果丢失不重放；进程状态仅在当前进程内关联，不持久化 PID 作为身份。
- [ ] 使用 Go 标准库实现本地文件行为和限额日志，进程组仅针对实际持有的子进程终止；CLI 凭证只用于显式环境及日志脱敏，不落入元数据。
- [ ] 运行 `go test -race ./internal/environment`，通过后提交。

### Task 3: CLI、MCP、启动与环境检查

**Files:** `internal/processtool/process.go`, `internal/mcpclient/local.go`, `manager.go`, `internal/control/checks.go`, `cmd/cclow/main.go` 及相关测试。

**Interfaces:** processtool 接受通用执行器；MCP Options 接收部署 EnabledDrivers；CheckRunner 用统一驱动分派；启动只对实际需要的已允许 Docker 配置执行 Docker 探测。

- [ ] 写无 Socket 的 local JSON CLI、stdio MCP 发现/调用/关闭和环境检查测试，先运行确认失败。
- [ ] 替换固定 Docker 依赖；保留现有 Docker MCP 容器和取消逻辑；local 环境检测返回 driver/local 与 isolated_execution=false。
- [ ] 验证主服务在 local-only 配置下可启动并完成文件工具；现有 managed API 不能修改部署允许列表。
- [ ] 运行相关包测试并提交。

### Task 4: 配置入口、说明与最终验证

**Files:** `web/src/config-schema.json`, `web/src/resources.ts`，现有 schema 表单；`docs/prototypes/console-v2/*`；新增 local 配置示例与使用说明。

**Interfaces:** API 延续既有 environments 字段，新增 driver。前端 local 环境不默认携带 Docker 字段；旧环境仍默认 Docker。原型只补充模式展示。

- [ ] 先补必要表单测试，实施驱动选择与条件字段，local 检查文案不得宣称隔离。
- [ ] 完成部署/项目配置示例、依赖、目录和恢复边界说明；不启用真实项目的 local 环境。
- [ ] 运行 `go test ./...`、相关包 race、`go vet ./...`、前端测试与构建、补丁检查；实际浏览器验证环境选择界面。
- [ ] 执行最终独立代码审阅，修复发现后重跑相关检查；提交推送并报告能力及限制。

## 执行方式

用户已明确授权按设计实现，本次由主代理在当前会话直接执行；设计审阅已完成，完成后再进行一次独立代码审阅。计划作为可审阅记录，不再次请求同一实现授权。
