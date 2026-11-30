# CLI、Skill、账号授权与飞书接入

本指南补充 [标准协议](README.md)，示例直接调用 Core 管理接口；浏览器管理页面通过独立 Web 的 Cookie/CSRF 代理调用。`tenant_id` 表示项目。不要向 C 端分发管理员 Key，或把应用身份放进提示词模拟用户。

## 开始前

运行 Core 和管理 Web，设置稳定的 `CCLOW_MASTER_KEY`；静态账号与 OAuth Token 需要该主密钥加密。项目先建立执行环境：`local` 在本机执行且不提供操作系统隔离，Docker 使用项目选定镜像及持久安装目录。部署在 environment.enabled_drivers 中允许 local 后，新建项目自动获得本地默认环境。Agent 可显式覆盖，已有项目继续使用原环境。

CLI 软件版本、授权 Provider、授权 Connection、Agent 的 CLI Binding 是四个对象。安装成功只证明可执行文件已发布，不能代表业务账号已经登录。CLI 自己仍负责业务权限及审批。

以下示例使用部署环境变量，不把 Key 写进 URL：

```sh
export CORE_URL='http://127.0.0.1:8080'
export PROJECT_ID='demo'
# ADMIN_KEY 使用现有安全注入方式提供，不提交到仓库。
```

## 管理任务：接收、轮询、取消

`POST` 安装、Skill 导入、账号命令返回 `202` 与 `Location: /admin/v1/tenants/{tenant_id}/management-jobs/{job_id}`。202 只表示接受排队。任务以 `Operation` 字段平铺输出，增加 `logs`；不返回内部请求、Token、owner、epoch 或租约。公开 result 的序列化 UTF-8 JSON 上限为 8 MiB，超限终态 failed/MANAGEMENT_RESULT_TOO_LARGE，不截断结果。`result` 根据 kind 选择安装结果、Skill 候选或公开账号元数据。

| 接口 | 输入 | 输出与关键语义 |
| --- | --- | --- |
| `GET /admin/v1/tenants/{tenant_id}/management-jobs` | `limit=1..100`，默认 20；可选 `cursor`、`status` | `{items,has_more,next_cursor?}`，按创建时间/ID 倒序，游标不能跨项目或改变筛选条件复用 |
| `GET .../management-jobs/{job_id}` | 本项目任务 ID | 200，完整公开任务、结果和最多 64 KiB 日志；跨项目 404 |
| `POST .../management-jobs/{job_id}/cancellations` | `Idempotency-Key`；无请求体 | 202，登记取消；不能保证已产生的外部副作用被撤销 |

状态依次为 `queued`、`running`，可经 `canceling` 到 `canceled`，正常终态为 `succeeded` 或 `failed`。已开始但执行租约/结果丢失时进入 `needs_attention`；不要自动创建新 Key 重放未知结果命令，应先核对外部状态。每项管理任务最长十分钟。队列满时创建命令返回 429 MANAGEMENT_QUEUE_FULL、retryable=true 及 Retry-After:1，可稍后使用同一幂等键重试。日志只供管理员阅读，登录 URL/验证码也可能出现在登录日志中。

```sh
curl -fsS "$CORE_URL/admin/v1/tenants/$PROJECT_ID/management-jobs?limit=20&status=running" \
  -H "Authorization: Bearer $ADMIN_KEY"
curl -fsS "$CORE_URL/admin/v1/tenants/$PROJECT_ID/management-jobs/$JOB_ID" \
  -H "Authorization: Bearer $ADMIN_KEY"
```

## 安装与更新 CLI

`POST /admin/v1/tenants/{tenant_id}/cli-installations`，要求 `Idempotency-Key`。

| 字段 | 规则 |
| --- | --- |
| `id` | 目标 CLI Binding ID，1–96 个 ASCII 字母、数字、`-` 或 `_` |
| `environment_id` | 已存在的项目环境 ID；安装与运行必须选择正确环境 |
| `kind` | `npm`、`pip` 或 `command` |
| `package`、`version` | npm/pip 必须提供 package；version 可选，生产建议固定 |
| `install_command` | command 必填 argv 数组，无隐式 shell；工作目录是新的安装版本目录 |
| `executable` | 安装目录中的相对命令路径，不能逃逸目录；npm 例 `bin/tool`，pip 的 venv 直接建在安装根，通常同样为 `bin/tool` |
| `expected_version` | 创建省略/0；更新必须等于当前 CLI Binding 的 `version` |

npm 示例（软件包及版本换成经过确认的实际值）：

```sh
curl -fsS -X POST "$CORE_URL/admin/v1/tenants/$PROJECT_ID/cli-installations" \
  -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: install-report-cli-v1' \
  -d '{"id":"reports","environment_id":"sandbox","kind":"npm","package":"@example/report-cli","version":"1.2.3","executable":"bin/report-cli"}'
```

pip 使用 `kind:"pip"` 与软件包版本，命令安装可显式调用 shell：

```json
{"id":"custom","environment_id":"local-tools","kind":"command","install_command":["/bin/sh","-c","mkdir -p bin && printf '#!/bin/sh\nprintf \"fixture\\n\"\n' > bin/custom && chmod 700 bin/custom"],"executable":"bin/custom"}
```

上述只是临时安装验证命令，不会调用真实业务操作。执行安装时应使用可信来源；服务不会继承部署的模型/平台秘密。Docker 镜像必须包含 npm/Python 等对应基础运行时，安装容器只写新版本目录，业务 Agent 以只读挂载使用。安装命令失败或可执行路径校验失败时不切换旧绑定。

成功结果是 `{installation_id,binding_id,environment_id,kind,package,version,actual_version,executable}`。`actual_version` 来自最多五秒的尽力 `--version` 探测；不支持时为空并有警告，不能将空字符串当作安装失败。更新时重新 POST 并携带当前 `expected_version`，成功后绑定指向新安装版本，保留原绑定的授权设置。

## Skill 上传、GitHub 预览、应用与恢复

导入从不执行仓库代码或 git hooks。默认流程不用填写服务器目录。

| 接口 | 输入 | 输出 |
| --- | --- | --- |
| `POST /admin/v1/tenants/{tenant_id}/skill-imports` | 幂等键；multipart 单个 file 或 JSON GitHub 请求 | 202 管理任务，成功结果为候选列表和来源 |
| `POST .../skill-imports/{job_id}/skills` | 幂等键；`{path,id,expected_version?}` | 创建 201、更新 200；Skill 资源、ETag、Location |
| `POST .../skills/{resource_id}/restorations` | 幂等键；`{revision_id,expected_version}` | 200 新资源修订，恢复历史包内容 |

上传 ZIP 或单独文件：

```sh
curl -fsS -X POST "$CORE_URL/admin/v1/tenants/$PROJECT_ID/skill-imports" \
  -H "Authorization: Bearer $ADMIN_KEY" -H 'Idempotency-Key: upload-skills-v1' \
  -F 'file=@./skills.zip'
# 单个文件必须命名为 SKILL.md，可用 -F 'file=@./SKILL.md'。
```

GitHub JSON 为 `{repository,ref?,path?,credential_ref?}`。repository 接受 `owner/repo` 或规范 `https://github.com/owner/repo`。ref 支持分支、标签、commit，包括 `feature/foo`；空值采用默认 HEAD。path 是仓库相对子目录，不能使用服务器路径。先解析实际 commit，再下载其存档，来源记录该 commit。仅允许官方 GitHub HTTPS 主机及已验证重定向，不接受 GitHub Enterprise 或任意 ZIP URL。

私有仓库先在本项目密钥库保存 purpose=`cli` 的 GitHub Token，导入请求只传 `credential_ref:"secret:github_read"`。需要仓库 Contents 读取权限；Token 不进任务结果、日志、来源或前端。不能传原始 Token、平台密钥或环境变量名称。

```sh
curl -fsS -X POST "$CORE_URL/admin/v1/tenants/$PROJECT_ID/skill-imports" \
  -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: github-skills-v2' \
  -d '{"repository":"acme/agent-skills","ref":"release/v2","path":"skills","credential_ref":"secret:github_read"}'
```

成功导入任务的公开结果：

```json
{"candidates":[{"path":"reports","name":"reports","description":"制作报告","files":{"SKILL.md":"<sha256>"},"content_version":"<sha256>"}],"source":{"kind":"github","repository":"https://github.com/acme/agent-skills","ref":"release/v2","commit":"<actual-commit>","path":"skills","import_job_id":"management_..."}}
```

`files` 是相对路径到内容校验值的映射，不返回文件正文。根目录候选的 path 为 `.`。多个 Skill 不会自动启用；每次应用一个候选，path 必须与预览一致。只有同项目成功管理任务创建的暂存包可应用。

```sh
curl -fsS -X POST "$CORE_URL/admin/v1/tenants/$PROJECT_ID/skill-imports/$JOB_ID/skills" \
  -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: apply-reports-v2' \
  -d '{"path":"reports","id":"reports","expected_version":2}'
```

`version` 是配置资源 CAS 计数；`content_version` 是不可变内容哈希；`revision_id` 是历史配置修订 ID，三者不能混用。更新保留 alias/override；内容成功发布、CAS 成功后才切换资源。已有 Run 仍读取原快照。服务器检测导入包内容漂移时拒绝重新快照或恢复，不能通过篡改目录静默替换版本。

历史修订从 `GET .../revisions?resource_kind=skills&resource_id=reports` 获取。恢复是显式命令，使用请求体 `expected_version`，不使用 `If-Match`：

```json
{"revision_id":"rev_previous","expected_version":3}
```

该 revision 必须属于同项目、同 Skill ID，并引用导入的不可变包。恢复产生新修订，历史不被覆盖。旧的手工目录型 Skill 可继续使用兼容配置，但没有可验证导入包的历史修订不能走此恢复接口。

安全上限：每文件 1 MiB、每包 8 MiB/256 文件；ZIP 上传 20 MiB、GitHub 下载 64 MiB、解压总读取 128 MiB、最多 128 个候选。拒绝路径穿越、绝对路径、软/硬链接、设备文件和重复条目；归档结构最多 32768 条目。全部候选及文件校验映射合成的公开任务结果序列化为 UTF-8 JSON 后最多 8 MiB；超限任务明确 failed、error.code=MANAGEMENT_RESULT_TOO_LARGE，且无 result，不会截断候选或停留 running。应缩小 GitHub 子目录或拆分导入。边界等于上限允许，超过拒绝。暂存与历史内容目前无自动回收，不应手工删除仍被快照/历史引用的包。

## Provider、Connection 与 Binding

管理员接口前缀为 `/admin/v1/tenants/{tenant_id}`。

| 方法与后缀 | 请求 | 成功 |
| --- | --- | --- |
| `GET /cli-auth-providers` | 无 | 200 `{items,has_more:false}`，本项目全部可见记录，按 ID 排序，无游标 |
| `POST /cli-auth-providers` | 幂等键；Provider 对象 | 201 Provider，无秘密 |
| `GET /cli-connections` | 无 | 200 `{items,has_more:false}`，本项目全部账号元数据，按 ID 排序 |
| `POST /cli-connections` | 幂等键；`{provider_id,mode,user_id?,label?,env?}` | 201 Connection；project 不接受 user_id，user 必须明确 user_id |
| `POST /cli-connections/{connection_id}/revocations` | 幂等键；无请求体 | 200 Connection，立即撤销后续使用 |
| `POST /cli-connections/{connection_id}/jobs` | 幂等键；`{action:"login"|"status"|"logout"}` | 202 ManagementJob 与 Location |
| `POST /cli-connections/{connection_id}/inputs` | `{input}` | 204；一次临时 stdin，无持久化/重放 |
| `POST /cli-auth-sessions` | `{connection_id}` | 201 新授权能力，十分钟有效，不幂等缓存 |

Provider 四类：

- `static_env`：Connection 带 1–64 个写入专用 env，每值最多 16384 字节，加密保存。禁止 HOME/PATH/CCLOW_/XDG_/LD_/DYLD_/PYTHON 等保留名称。创建后状态为 active，读取列表永远无 env。
- `cli_profile`：Provider 必须提供三组绝对可执行路径 argv：login/status/logout。每 Connection 独立持久 Profile/HOME/XDG；Docker 使用所选镜像与 Profile 挂载，不依赖修改宿主全局登录态。非 root Core 的 Profile Docker 登录与运行使用 Core 自身 UID/GID，以保持私有绑定文件可读写；root Core 使用环境配置身份。可选 profile_env 指定 CLI 专用配置目录变量。登录实时提示仅接收专用适配器指令；普通 stdout/stderr 最多缓冲 16 KiB，仅成功退出后按最终 Profile 的凭证值脱敏再记录，失败、中断、无法检查 Profile 或已经发送 stdin 时不输出。状态/退出输出抑制。TTY 或桌面专用流程明确失败，不宣称通用登录成功。
- `feishu_oauth`：Provider 指定已有 `feishu_binding_id`，复用其 AppID/应用秘密引用、scopes、可选 Token/AppID 环境变量名称。通过独立浏览器会话授权。
- `unsupported`：明示该授权方式不受支持，不能将其当作已登录账号。

需要实时浏览器/设备登录提示时，适配器在 stdout 单独输出以下协议行。前缀必须完全一致，后面是严格 JSON：

```text
CCLOW_AUTH_INSTRUCTION {"url":"https://identity.example.com/authorize","code":"ABCD"}
CCLOW_AUTH_INSTRUCTION {"prompt":"enter_code"}
```

`url` 必须是 HTTPS、无用户名密码、无 fragment，最长 2048 字节；可选 code 最长 256 字节，不能含换行或 NUL。只有经校验的指令会实时进入管理员任务日志。普通未带标记的 URL/验证码不会立即流出；如果 CLI 在完成前阻塞等待设备授权，需要用适配器把明确的授权提示转换成该指令，或采用浏览器 OAuth Provider。不要把 Token 或任意 CLI 输出伪装成指令。stdin 一次输入仍通过管理员 `/inputs` 发送，输入本身不持久化。

Connection 公开字段为 `id/tenant_id/provider_id/mode/user_id?/label?/status/created_at/updated_at/expires_at?`，状态为 pending、active、revoked、expired 或 unsupported。无通用单项 GET、PATCH、DELETE；用列表读取，用专门命令登录/检查/撤销。

CLI Binding 选择授权：

```json
{"auth":{"provider_id":"reports-token","mode":"project","connection_id":"cliconn_project"}}
```

```json
{"auth":{"provider_id":"feishu-user","mode":"user"}}
```

以上为现有 CLI Binding 的 auth 字段，其他 command/environment_id 等字段按创建或 merge-patch 规则提供。project 模式必须指定同项目同 Provider 账号；user 模式禁止指定 connection_id，在实际工具调用时按 Run 的可信 UserID 解析。个人凭证不写入 Run 快照，不会回退其他用户、管理员或项目账号。撤销立即影响后续工具调用；不能保证已经发送给外部服务的操作被撤销。

## 应用端个人授权

以下 `/v1` 接口只接受现有 app_runtime 凭证，且必须由可信身份适配器提供 UserID。内建服务 Key 本身没有最终用户身份，不能通过请求体、普通请求头或提示词补一个 user_id。

| 接口 | 请求 | 成功与归属 |
| --- | --- | --- |
| `GET /v1/cli-connections` | 无 | 200 本用户全部 user-mode 元数据，按 ID 排序，has_more=false；无 limit/cursor |
| `POST /v1/cli-connections` | 幂等键；`{provider_id,label?,env?}` | 201，服务固定 mode=user、owner=当前可信 UserID；指定 mode/user_id 会拒绝 |
| `POST /v1/cli-connections/{connection_id}/revocations` | 幂等键；无请求体 | 200，仅自己的账号；他人/项目账号按 404 处理 |
| `POST /v1/cli-auth-sessions` | `{provider_id}` | 201 新能力；仅 Feishu OAuth，创建/复用自己的 pending 账号 |

这组接口不能安装软件、创建 Provider 或获取后台权限。缺少个人授权的工具调用返回 `CLI_AUTH_REQUIRED`，私聊飞书可给出短期授权入口。群聊遇到个人绑定返回 `CLI_PRIVATE_CONTEXT_REQUIRED`，引导私聊；不会把个人凭证或个人工具结果带进群历史。`Run.credential_context` 仅为可信渠道设置的只读诊断值 `private/group`，客户端不能提交它绕过限制。

## 飞书 OAuth：公开入口与安全边界

部署配置增加顶层 `public_url`，例如 `https://assistant.example.com`。它必须是 HTTPS origin，测试可使用 loopback HTTP；不得有用户名密码、查询或任意路径，不能根据转发头推断可信 origin。独立 Web 可代理公开 `/connect/v1/`，不注入管理员 Key；回调 origin 要和飞书后台登记一致。

Provider 示例：

```json
{"id":"feishu-user","label":"飞书个人账号","kind":"feishu_oauth","feishu_binding_id":"feishu-bot","scopes":["offline_access","contact:user.base:readonly"]}
```

scope 必须按实际业务 API 权限申请并在飞书应用后台发布，示例不是通用权限承诺。个人 OAuth 必须使用渠道验证的发送人身份；服务端以 AppID/open_id 生成可信用户标识，回调登录用户必须与发起私聊者一致。

1. 管理员或可信用户 POST 授权会话，得到 `{id,connection_id,connect_url,expires_at}`。不要保存或转发 connect_url。
2. 浏览器访问 `GET /connect/v1/sessions/{session_id}?token=...`。它不需要管理员或应用 Key，消费短期 bearer capability 后返回 302 到飞书授权页。开始入口只能消费一次。
3. 飞书重定向 `GET /connect/v1/callback?state=...&code=...`。服务在 Token 交换前消费 state；state 有效十分钟、绑定项目/账号代次/发起人，并使用 PKCE。错误返回 Problem；成功返回最小“授权完成”HTML，没有 Token。
4. Token/refresh Token 加密保存，过期时并发互斥刷新；撤销使旧会话及后续工具调用失效。显式为已撤销账号新建会话会更新其为 pending，旧代次会话不会重新有效。

当前实现使用飞书 **OAuth v3** form Token/刷新端点 `https://accounts.feishu.cn/oauth/v3/token`，授权页为 `https://accounts.feishu.cn/open-apis/authen/v1/authorize`，身份校验读取 `https://open.feishu.cn/open-apis/authen/v1/user_info`。初始设计中的 Token v2 描述已更新。运行时默认注入 `LARKSUITE_CLI_BRAND=feishu`、`LARKSUITE_CLI_APP_ID` 和 `LARKSUITE_CLI_USER_ACCESS_TOKEN`，业务进程不获得应用 Secret。

## 飞书消息：长连接与 HTTP 回调

消息接收模式和个人 OAuth 是独立能力。即使消息采用 WebSocket、无需公网消息回调，浏览器 OAuth 仍需要可访问的 `public_url` 和 `/connect/v1/callback`。

| 模式 | 配置和接收方式 | 适用条件 |
| --- | --- | --- |
| `feishu.mode="websocket"` | 官方 Go SDK 长连接；AppID、app_secret_env 必填；verification_token_env/encrypt_key_env 可省略 | 后台选择长连接订阅事件，无需公开消息 callback；每 App 只允许一个接收 Binding |
| `feishu.mode="webhook"` | HTTP 事件回调；AppID、app_secret_env、verification_token_env 必填，可选 encrypt_key_env | 外部可访问 HTTPS 回调地址，完成 challenge/验签、按需解密 |
| 省略 mode 或旧空值 | 保持 webhook | 升级不静默切换既有渠道 |

长连接仍需在飞书开发者后台启用机器人能力、订阅 `im.message.receive_v1` 并配置业务所需读取/发送权限，然后发布应用版本。配置的 GroupPolicy 保留原语义：默认 mention 只在群 @ 机器人时处理，all 按已授权事件范围处理全部消息。私聊、群聊和话题上下文不混用；收到消息持久化到统一队列，再异步生成文本回复，未引入流式卡片。

WebSocket 配置/停用/秘密轮换通常在两秒配置轮询后应用；官方 SDK 处理重连，持久 App 租约避免多实例重复接收。重连后的平台重送仍走同一消息去重流程。HTTP 消息入口拒绝 websocket Binding，避免双通道接收。

`GET /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}/connection` 返回 `{tenant_id,binding_id,app_id,mode,status,updated_at?,last_event_at?,error_code?}`。status 是 connecting、connected、reconnecting、error、disconnected、disabled 或 webhook。错误只输出脱敏 code，无 SDK 原始握手 URL、凭证或内部租约。connected 仅说明传输建立；如果不收消息，继续核对订阅/发布/群 @ 策略，如果不回复，检查任务事件与 Delivery 状态，而不能把 socket 连通等同于端到端成功。

## 与现有标准协议的差异

- 安装、Skill 导入、管理任务取消、Skill 应用/恢复沿用 Idempotency-Key；相同命令重放返回原结果及 `Idempotency-Replayed:true`，换输入 409。授权 Provider/Connection 创建、撤销及账号 jobs 同样持久幂等，但当前处理器**不返回**该重放标记；不要依赖标记判断这几项是否首次执行。
- 授权会话每次生成新短期 bearer 能力，stdin 是当前主机的一次输入；两者有意不要求幂等键、不持久保存/重放响应。不能用统一“所有 POST 自动重试”中间件处理。
- 配置 CRUD 仍用 ETag/If-Match；安装更新、Skill 应用/恢复命令使用 JSON `expected_version`。安装版本不符返回 409 VERSION_CONFLICT，Skill CAS 过期返回 412，缺失现有 Skill 更新版本也会冲突；不是所有命令都使用 If-Match。
- 管理任务使用标准游标分页；Provider/Connection 当前一次返回按 ID 排序的全部可见记录，`has_more:false` 且无 limit/cursor，不应伪造 next_cursor。
- 安装/导入/账号 jobs 的 202 带 Location；Provider/Connection 创建没有单项 GET，当前不返回 Location。Skill 应用和恢复返回资源 Location/ETag。
- 授权 JSON 处理器接受单个 JSON 值、拒绝未知字段，大小最多 256 KiB；一般 JSON 命令最多 1 MiB，Skill multipart 允许 20 MiB 加有限封装开销。只有对应接口接受的 Content-Type 才应使用。
- 错误仍为 RFC 9457 `application/problem+json`。常见稳定 code 包括 INVALID_IDEMPOTENCY_KEY、IDEMPOTENCY_CONFLICT、VERSION_CONFLICT、PRECONDITION_FAILED、SKILL_IMPORT_NOT_READY、INVALID_SKILL_IMPORT、SKILL_PACKAGE_CHANGED、CLI_AUTH_REQUIRED、CLI_PRIVATE_CONTEXT_REQUIRED、CLI_INPUT_UNAVAILABLE、CLI_AUTH_SESSION_INVALID、CLI_OAUTH_IDENTITY_MISMATCH。按实际 HTTP status/code 处理，不能根据中文提示文字判定状态。

每项接口的参数、完整 schema、返回状态、请求头与鉴权可在[管理接口明细](admin.md)、[应用接口明细](runtime.md)及两份独立 OpenAPI 中查询。

官方协议资料：[飞书授权码与 PKCE](https://open.feishu.cn/document/common-capabilities/sso/api/obtain-oauth-code.md)、[Token v3 迁移说明](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/authentication-management/access-token/get-user-access-token.md)、[刷新 Token v3](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/authentication-management/access-token/refresh-user-access-token-v3)、[用户身份接口](https://open.feishu.cn/document/uAjLw4CM/ukTMukTMukTM/reference/authen-v1/user_info/get.md)、[GitHub commit SHA](https://docs.github.com/en/rest/commits/commits#get-a-commit)、[GitHub ZIP 存档](https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-zip)。

### 飞书 CLI 安装预设补充

后台“填入飞书 CLI 配置”使用受管安装脚本，先将官方 `@larksuite/cli` 安装到当前版本目录，再显式运行包内官方 `scripts/install.js`。这确保 npm 12 默认不运行生命周期脚本时，原生二进制也完成下载和校验；不修改服务器全局 npm 配置。自定义脚本仍使用同一个安装任务的超时、取消和发布规则。通用 CLI 的 `--version` 探测失败仅表示版本未知；飞书预设的安装脚本失败会直接使任务失败，保留现有绑定。
