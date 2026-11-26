# CLI 安装、账号授权与 Skill 导入设计

日期：2026-11-26。用户已明确要求将讨论的模式全部实现，并要求说明和改善飞书接入体验。延续现有 Go/Hertz/MySQL Core 与独立 React 管理服务，继续当前开发分支；不新增用户账号系统或拆服务。

## 目标与方案

管理后台完成 CLI 安装、授权、检查、绑定，以及 Skill 上传、GitHub 导入、更新、回退。管理员无需 SSH 完成日常工具接入。C 端只调用已配置能力；个人授权有独立入口，不能获取管理权限。采用通用管理任务与按 CLI 适配的授权，不逐个工具扩张 Agent loop。安装管理服务与完整工具市场不适合当前轻量规模；管理任务在现有 Core 内运行。

## 管理任务（Task 1 产出，其余任务消费）

- `core.ManagementJob` 内嵌 `core.Operation`（JSON 字段平铺），增加 `logs` 字符串；私有 `Request json.RawMessage`、租约字段不得通过 HTTP 输出。
- `control.Manager.CreateManagementJob(ctx, principal, kind, target string, request json.RawMessage, key string) (core.ManagementJob, bool, error)`；kind 为 `cli_install`、`skill_import`、`cli_login`/`cli_status`/`cli_logout` 等。
- MySQL 持久队列；有租约、取消、幂等、64 KiB 日志上限、10 分钟执行上限。已开始但丢失结果的管理命令标记 `needs_attention`，不自动重放；重启不能影响原服务数据库。
- `control.ManagementHandler` 为 `func(context.Context, core.ManagementJob, func(string)) (map[string]any, error)`。
- `control.NewManagementWorker(m *Manager)`，`Handle(kind string, handler ManagementHandler)`，`Start(context.Context)`，`Close(context.Context) error`。
- `Manager.DataRoot() (string,error)` 返回部署数据根。
- HTTP：GET `/admin/v1/tenants/{tenant_id}/management-jobs`、GET `.../{job_id}`、POST `.../{job_id}/cancellations`。沿用管理员鉴权、Problem JSON、Idempotency-Key；任务返回 202 和 Location。
- 每个模块提供单独的 HTTP 注册方法，最终集成再接入主路由，避免并行改动同一文件。

## CLI 安装（Task 1）

- POST `/admin/v1/tenants/{tenant_id}/cli-installations`。
- 请求：`id`（CLI 绑定 ID）、`environment_id`、`kind`（npm/pip/command）、`package`、`version`、`install_command`（仅 command）、`executable`（安装目录中的相对命令位置）、`expected_version`（更新已有绑定时必填）。
- local 安装进项目/环境专有的版本目录；npm prefix、Python venv、自定义命令均在受控安装目录运行。使用清理后的环境，不继承平台/模型秘密。记录实际版本/安装来源，发布可执行路径后再更新 CLI 绑定。
- Docker 在所选环境镜像的安装容器中安装到持久目录，运行时以只读挂载提供给 Agent；不修改临时业务任务容器，不要求宿主安装 npm/pip。所选镜像需要提供对应基础运行时，缺失时明确报错。
- `config.CLIBinding` 增加 `installation_id` 与 `auth *core.CLIAuthBinding`，由 Task 3 负责定义授权类型并校验。Task 1 可先只使用 installation_id，协调后添加其他字段。
- CLI 仍由业务侧实现最终业务权限；local 不承诺操作系统隔离。安装动作仅管理端提供。

## Skill 导入（Task 2）

- POST `/admin/v1/tenants/{tenant_id}/skill-imports`：multipart（`file`，ZIP 或单个 SKILL.md）或 JSON `{repository,ref,path,credential_ref?}`。返回 management job。
- GitHub 支持公开/私有 github.com 仓库，仓库子目录和 branch/tag/commit；先解析为实际 commit，再下载，记录来源。仓库有多个 Skill 时返回候选供选择，不自动全部启用。
- job.result 包含 `candidates:[{path,name,description,files,content_version}]` 和来源/commit。只有管理任务创建的 staging path 可以被应用，调用者不能提供服务器路径。
- POST `/admin/v1/tenants/{tenant_id}/skill-imports/{job_id}/skills`：`{path,id,expected_version?}`，导入一个候选；多个可由 UI 逐个应用并报告结果。
- POST `/admin/v1/tenants/{tenant_id}/skills/{resource_id}/restorations`：`{revision_id,expected_version}`。恢复历史不可变包，通过当前 CAS 写入新配置版本。
- 保留现有 Skill 校验与快照：每个文件最多 1 MiB、每包 8 MiB、256 文件；ZIP 上传最多 20 MiB，GitHub 存档下载最多 64 MiB，解压读取上限 128 MiB；拒绝路径穿越、绝对路径、软/硬链接、设备文件、重复条目。
- 导入阶段不执行仓库或 Skill 代码，不执行 git hooks；仅允许官方 GitHub HTTPS 主机，重定向也验证，避免任意地址下载。凭证引用使用项目密钥库，不能返回 Token。
- 新版本成功发布才切换资源，失败保留旧版；已有 Run 继续使用原快照。Agent 按项目资源选择 Skill。

## 账号授权（Task 3）

- CLI 软件、授权账号、Agent 三者分开；一个安装可有多份授权。项目授权与个人授权分别归属，个人授权按可信 Run.UserID 查找；不从提示词选择账号，不使用其他人或管理员授权兜底。
- 以 `core.CLIAuthBinding {provider_id,mode,connection_id?}`（mode=project/user）绑定 CLI。新增 core/config 字段及校验由此任务负责。
- 管理端提供 `/cli-auth-providers`、`/cli-connections` 与 `/cli-auth-sessions`，支持列表、新建、状态检查、撤销/登录。详细响应合同由实现者在独立 contracts 文档记录，第一时间通知协调者供 UI 使用。
- 至少提供三类适配：静态 Token/环境变量；可配置登录/状态/退出命令与独立持久 Profile；飞书 OAuth（浏览器授权、令牌刷新、发送人身份校验）。不支持的桌面专用 CLI 明确标记 unsupported，不能伪装通用登录成功。
- 命令登录在后台运行、展示授权 URL/验证码，持久 Profile 按授权账号隔离；如需交互输入，提供仅管理员可用的任务输入能力，输入不进入日志或明文数据库。不能通过修改全局 HOME 切账号。OAuth Token/刷新 Token 加密存储，前端与模型仅看到状态。
- 个人授权 C 端接口使用现有 app_runtime UserID，不能调用管理 API。飞书未授权时提供短期一次性授权入口；公开 `/connect/v1/...` 仅消费授权会话能力，不接受管理员 Key，state 单次消费、过期、绑定发起人和项目。
- 飞书 OAuth 复用配置的飞书应用信息，使用当前官方 OAuth v3 Token/刷新端点（authorize 保留 authen/v1），校验授权用户身份；运行时注入对应 CLI 的 AppID/UAT 等，不把短期 Token 写入 Run 快照。刷新并发互斥，撤销立即影响后续工具调用。
- 群聊保持原共享上下文，个人凭证不注入群任务；涉及个人授权的工具请求引导到私聊，个人工具数据不得进入群历史。消息入口已记录可信发送人，可复用。
- 新增配置 `public_url`（HTTPS 或回环 HTTP），用于外部授权回调；不得从任意转发头推导可信域名。Web 管理服务可固定代理 `/connect/v1/` 公开授权页，不注入管理员 Key。

## 管理界面与飞书接入（Task 4）

- CLI 页：安装、来源/版本、环境、任务状态/日志、账号授权、检查、退出、绑定；Skill 页：上传/GitHub、候选预览、导入、版本回退。
- 不要求填写服务器目录。不把编译参数和 Core 内部字段作为默认主要操作。
- 飞书接入按后续用户明确要求同时支持官方 SDK WebSocket 长连接与兼容 HTTP 回调：选择 Agent、填写应用凭证、选择接收模式、显示对应配置步骤、订阅事件说明、检查应用连接、展示消息接收与回复诊断。省略 mode 的旧配置保留 webhook；websocket 不要求公网消息回调。两种方式保留私聊/群聊/话题上下文、群 @ 策略与完成后文本回复，不引入流式卡片。飞书 OAuth 是独立的个人授权浏览器流程，即使用长连接接收消息，OAuth 仍需可访问的公开回调地址。
- 页面中文，继续 Cookie/CSRF 管理代理。新增表单与状态有针对性测试。

## 验收与交付

新增接口同步 OpenAPI、标准接口文档与前端 schema 生成。真实 MySQL 队列/幂等/隔离测试，实际临时本地安装与 Profile 测试；GitHub/OAuth 用本地协议夹具验证完整交换，不消耗用户授权、不发送真实业务消息。完整 Go race、前端测试与构建、独立 Web/Core 联调，更新现有 8081/8090 预览，保留原 8080 及原数据库。提交当前开发分支并推送既有 PR，不合并 master。
