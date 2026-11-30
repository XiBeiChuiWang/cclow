# cclow 应用运行与后台管理分离设计

日期：2026-11-26。状态：设计评审稿，尚未修改运行代码。源码基线：`4b5b969`。本次修订纳入用户确认的 B/C 接口完全隔离，以及 B 端可查看、排查和取消线上任务的边界。

## 1. 先看本次变化

本次把 cclow 的使用方式收敛为两类：上游应用调用 Agent；管理员配置、调试和管理所有项目。应用接口和管理接口分别拥有路由、鉴权入口、OpenAPI 和使用文档，内部复用同一套领域服务与执行引擎。独立 Web 服务提供管理后台，Go 核心仍为一个进程。

本文是新的目标设计。它替代标准接口评审稿第 20.2 节中“保留 A/T/P 三类凭证”和凭证携带 `allowed_binding_ids` 的旧结论；历史文档中的 131 项接口仍描述旧代码实际行为，不代表本设计已经上线。

| 项目 | 本次设计 |
| --- | --- |
| 应用接口 | `/v1/*`，仅接受应用身份；保留现有 30 项运行操作 |
| 管理接口 | `/admin/v1/*`，仅接受统一管理员身份；管理员可管理所有项目 |
| 协议接入 | `/ingress/v1/*`，飞书/Webhook 按各自协议验证，转换为可信内部调用 |
| 管理权限 | 合并原 T/P，不实现项目成员、角色、菜单或资源粒度权限 |
| 应用权限 | 项目、调用主体、可选最终用户、允许的 Agent、目标资源归属 |
| Binding | 保留渠道配置、路由、会话归属；移除凭证中的 Binding 授权列表 |
| 服务部署 | `cclow` 核心进程 + 独立 `cclow-web` 管理 Web 进程，共用核心 API |
| 调试 | 使用 B 端专属创建/提交/上传接口；B 端观测接口查看结果，内部复用执行引擎 |
| 模型归属 | 平台公共模型 + 项目自建模型；只有管理员配置和选择模型 |
| 原有运行语义 | 保留任务持久化、同会话串行、配置快照、取消、SSE 恢复、CLI 扩展 |

用户已确认 B/C 使用独立接口和身份，后台可查看线上会话、任务并进行运维处置。配置由 B 端维护，供执行引擎解析；管理诊断可读取线上运行事实，因此运行数据仍由同一核心保存，不另建两套数据库。上游应用、管理 Web 均只依赖自己的 HTTP 契约。

用户已确认上述权限与部署方向。本文进一步给出的会话默认访问规则、管理员会话实现、迁移方式与新增接口细节，是作者为减少实现歧义提出的具体方案，随本稿一并评审。

## 2. 目标、边界与取舍

**目标。** 上游只阅读应用协议即可接入；管理员登录一次即可操作所有项目；后台不再切换平台 Key 与项目 Key。删除 Binding 授权维度后，会话、文件、列表与事件仍有清楚的数据访问边界。已有接口能明确迁到新边界，运行中任务和外部 CLI 操作不因迁移重跑。

**本轮不建设的能力。** 多管理员角色体系、项目成员和邀请、租户自助管理后台、完整用户注册/密码/SSO 产品、任意工具执行 HTTP 接口、审批系统、知识索引服务、多 Agent 协作编排、WebSocket、分布式微服务拆分。最终用户身份通过扩展接入，业务 API 权限继续由 CLI 实现。

| 方案 | 收益与代价 | 结论 |
| --- | --- | --- |
| 继续 A/T/P 与混合运行/配置路由 | 对现有代码改动较少，但后台仍要理解两种管理身份和项目 Key 切换 | 被用户选定的新方向替代 |
| 应用/管理两套边界，共享核心进程与服务 | 统一管理员，应用契约独立；需一次路由、授权和文档迁移 | 已选方案 |
| 运行后端与管理后端分别独立服务 | 部署和故障域可以进一步独立，但增加服务通信、认证传播与运维工作 | 首版不采用 |

减少复杂度的重点是少一层管理身份、少一个凭证授权维度、少一套独立调试执行逻辑。取消全量镜像 C 端运行接口的方案：C 端负责业务运行；B 端围绕配置、运行观测、运维处置与自身调试独立定义接口。全部接口各自归入一个契约域。

## 3. 部署与代码职责

```text
文档站/其他应用后端 ── 应用 Bearer Token ── /v1/* ┐
飞书/Webhook ───────── 已验证的协议事件 ── /ingress/* ├─ cclow 核心进程
管理浏览器 ── Cookie ── cclow-web ── 管理 Key ── /admin/v1/* ┘
                                                       │
                                  身份/访问策略 → 共享业务服务
                                                       │
                              Agent Loop / 调度 / 执行环境 / 投递
                                                       │
                                             MySQL + 文件存储
```

`cclow-web` 负责静态页面、简单管理员登录、浏览器会话与固定目标的管理 API 代理，不直接连接 MySQL，不启动 Agent Worker。核心不再依赖 `web/dist` 或承担 SPA fallback。开发使用 Vite；生产 Web 入口也必须有会话与代理层，不能把管理 Key 编译进前端包。

核心按 runtime、admin、ingress、infra 四个路由模块注册，每条路由显式声明认证类别。移除当前通过路径前后缀推断权限的 `purposeAllows` 规则。共享服务接收可信的访问上下文，不通过某个空范围字段猜测调用方是不是管理员。

建议内部上下文分为 `ApplicationIdentity`、`AdminIdentity`、`VerifiedIngress`，再生成包含项目、调用者、用户、来源和访问模式的 `AccessContext`。管理员身份本身不绑定项目；进入项目管理服务前，从 URL 解析项目并校验对象确实属于该项目。领域服务、Store 与 Worker 继续共享。runtime/admin 的路由注册、认证中间件、请求/响应 Schema 和 HTTP handler 独立；B 端 handler 调用内部管理服务，C 端 handler 调用内部运行服务，两者在下层复用查询、命令和执行引擎。禁止把同一个 HTTP handler 通过传入 admin 标志直接注册到两套接口，也不以内部 HTTP 调用串接 B/C。通用错误、分页、事件信封和领域值类型可复用。

旧聊天页属于应用演示，管理后台的调试页属于管理界面。两者不共享浏览器凭证存储；本设计只规定管理 Web 的部署与调用方式，文档站的注册、登录和业务页面仍属于上游应用。旧入口在切换前给出新的管理 Web 地址，并保留独立的应用接入示例。

## 4. 两种身份与协议入口

### 4.1 应用身份

| 字段 | 要求与含义 |
| --- | --- |
| `tenant_id` | 必须，稳定项目 ID，从可信凭证解析，客户端请求体不能改项目 |
| `subject_type` | 当前为 `application`，表示调用主体类型 |
| `subject_id` | 必须，稳定调用应用 ID；凭证轮换不改变它 |
| `user_id` | 可选，经过可信身份解析的最终用户 ID；系统调用可为空 |
| `purpose` | 固定 `app_runtime`；应用解析器不能据客户端自报值产生管理员身份 |
| `allowed_agent_ids` | 缺省/null 表示项目内不限，`[]` 表示无 Agent 权限，列表表示限定 Agent |
| `allowed_binding_ids` | 从新凭证、Token 业务声明、配置写入、公开 Schema 和授权计算中移除 |

项目中被禁用或不存在的 Agent 始终不可调用。`allowed_agent_ids` 是管理员或可信签发方授予的范围，不是客户端提出的工具/模型配置。Token 续签或委托不能扩大调用方与最终用户可用的授权范围。

不透明应用 Key 由核心查找对应身份，内建 Key 保持服务应用调用方式。带用户的 JWT 或其他 Token 通过 `IdentityResolver` 的可信适配器解析；本轮不新增用户注册、登录、Token exchange 或任意自签 Token 接口。身份适配器应返回稳定、带发行方命名空间的 `user_id`，上游可接统一身份系统，也可提供受信任的发行方适配实现。

JWT 适配器只有在验证签名、固定允许算法、可信发行方、受众及有效期后才能建立身份；发行方和项目/调用应用的映射由部署配置或适配器控制，不信任未约束的 `tenant_id`。客户端传入的 `user_id` 请求头、metadata 或未验证载荷不授予身份。相关原则参见 [RFC 8725](https://www.rfc-editor.org/rfc/rfc8725.html)。JWT 是可接入的凭证载体，内建服务 Key 不必为了统一格式被改成 JWT。

### 4.2 管理员身份

管理员只有一种权限：可执行管理 API 的全部业务操作，包括全部项目配置、运行诊断、任务处置和调试。不提供管理员角色、项目范围、Agent 范围或 Binding 范围字段，不为项目再签发 T Key。

核心首版使用部署配置 `admin_key_env` 引用的管理 Key，管理脚本通过 `Authorization: Bearer <admin-key>` 调用。现有 `platform_key_env` 作为一次迁移期的配置别名，两个字段同时配置且引用不一致时拒绝启动，不隐式选一个。管理 Key 和应用 Key 必须不同。

启用管理 API 时必须配置管理 Key，不能因缺配置而开放访问。核心允许仅配置管理 Key、尚无应用 Key 的初始状态，管理员随后创建项目和签发应用凭证。显式关闭管理 API 的运行部署可仅启用应用身份与协议入口。

管理员访问应用 `/v1/*` 不享有隐式通行权，应用 Token 也不能访问 `/admin/v1/*`。管理员的运行观测、运维处置与调试从对应项目管理路由完成。身份类别不匹配返回 403，无效或缺失凭证返回 401。管理 Key 不被写入 Run、计划定义、工具输入或审计对象；记录稳定的 `admin` 调用者标识即可。

### 4.3 飞书与 Webhook

协议入口不要求发送方提供应用或管理 Token。飞书验证应用、Token 和配置要求的签名/加密后，Binding 决定项目与默认 Agent，发送人标识经映射形成用户身份；默认映射可采用 `feishu:<app_id>:<open_id>`，无需创建核心用户账号。Webhook 验证签名后采用该 Binding 的服务主体；需要代表用户时，由可信适配器验证并解析用户身份，不直接信任信封 metadata。

`VerifiedIngress` 中的 Binding、chat/thread、消息 ID、协议事件 ID 来自验证后的协议内容，不能通过普通 `/v1/*` JSON 请求构造。飞书群消息是否触发仍遵守 @机器人或 all 策略。协议入口默认只使用绑定的 Agent，不增加消息意图路由到任意 Agent 的能力。

## 5. 删除 Binding 授权后，资源怎样可见

`binding_id` 继续存在于渠道配置、创建会话请求、Conversation/Run、日志、调度目标、投递目标和列表过滤中。`Binding.allowed_agent_ids` 也保留，表示入口可路由到哪些 Agent。删除的是凭证中的 `allowed_binding_ids`，不是这些资源关系。

HTTP 创建会话时检查项目、Binding 归属与启用状态、`kind=api`、非系统调试入口、目标 Agent 有效且属于入口允许集合，并检查调用方的 Agent 范围。指定 `binding_id` 不授予资源读取权。

首版采用以下内建默认访问策略，不实现通用 ACL 表或群成员管理 API：

| 来源/模式 | 私有或共享归属 | 默认允许访问 |
| --- | --- | --- |
| HTTP + 有 `user_id` | 项目内最终用户，调用应用单独记入审计 | 同项目同用户、可用 Agent，且为普通 API 会话 |
| HTTP + 无 `user_id` | 稳定应用主体 | 同项目同应用主体、可用 Agent，且为普通 API 会话 |
| 飞书私聊 | 稳定渠道用户 + 对应私聊来源 | 验证后的同 Binding/私聊来源，使用固定上下文 |
| 飞书群聊/话题 | Binding + chat_id + 可选 thread_id 的共享来源 | 验证后的同群/话题事件参与；每次任务分别记录发起人 |
| Webhook | 已验证的 Binding 服务主体及其外部会话键 | 对应已验证协议来源 |
| 管理员/调试 | 指定项目的管理访问；调试会话标记为管理专用 | 管理端可访问该项目全部归属模式 |

带用户的 HTTP 身份不自动继承同应用主体的全部服务会话；无用户服务 Key 也不自动读取该应用代表其他用户创建的个人会话。可信文档站后端负责自己的业务登录，用户模式通过身份适配传递。后台查看用户会话使用管理接口。

普通 HTTP 应用接口默认不读取或推进飞书/Webhook 来源会话，不读取管理调试会话。将来需要跨入口展示历史或以 HTTP 访问群聊时，接入方必须通过授权扩展明确给出共享访问决定；本轮不新增跨渠道会话推进能力。

飞书新用户在已有群中提问，验证后的事件证明本次来源，复用群上下文而不是按 user_id 再建一份。这个默认策略只处理进入该渠道上下文的资格，不宣称已经取得该用户在所有业务系统中的授权。知识和 CLI 输出仍须符合群可见范围；业务鉴权由相应适配器/CLI 处理。

内部 `ResourceAccess` 至少保存访问模式（user/application/channel/admin）、稳定归属 ID 和可信来源引用。公共创建请求不允许设置该对象；只由服务端建立。Run、消息、事件、压缩、Operation、工作区和产物从会话继承访问上下文。详情读取与列表查询必须使用相同策略，不能先全量分页再过滤。

输入文件在绑定会话前归上传用户或应用所有，填写 `binding_id/agent_id` 只建立使用关联，不把文件共享给该 Agent 的全部调用者。提交 Run 绑定文件时同时校验上传归属和目标会话访问，不开放普通 HTTP 文件共享管理。产物元数据、下载、Range 和 ETag/304 都在通过资源访问检查后处理。

身份解析、会话访问与可见性约束须一同落实；不能先移除 Binding 范围，再把所有资源按项目和 Agent 直接放开。`Authorizer` 保留为业务共享策略的扩展点，内建上述最小策略即可。

## 6. 幂等、游标与 SSE 的身份边界

稳定调用主体继续用于换 Key 后的幂等恢复。无用户应用保留现有主体键的兼容计算；有用户调用的请求缓存键额外包含规范化 user_id，并使用无歧义的结构化编码。管理员、协议来源与系统任务具有各自的主体命名空间。文件确定性 ID、上传请求去重也使用同一主体计算。

资源授权必须发生在返回幂等缓存之前，不能用同一个 Idempotency-Key 获得另一个用户的缓存结果。迁移时保留合法无用户应用的既有缓存映射，不把旧 T 管理缓存变成新的管理员授权依据。

`source_request_id` 继续按项目+Binding 做业务输入去重；上游应提交在该入口内唯一且重试稳定的消息 ID，例如 UUID。重复标识关联其他会话或载荷时返回冲突，不返回无权访问的既有 Run。飞书 message_id/event_id 去重行为保留。

列表游标的作用域包含项目、接口域、主体/用户、归属过滤和查询条件，不能跨用户或从管理列表复用到应用列表。游标只决定分页位置，不替代 SQL 中的可见性约束。

SSE 建立时先完成会话鉴权，再读取快照/事件与游标。重连执行相同鉴权。凭证到期时关闭订阅；可撤销凭证和 Web 会话在心跳检查点重新检查，失效最迟在一个检查周期内关闭。关闭后由客户端重新认证或得到 401/403，不能把它当作 Run 取消。

继续使用持久 Event 信封与 `schema_version=1`；事实事件有 ID、可重放，delta/控制帧无持久 ID，完整消息覆盖临时文本。管理 SSE 复用此协议，认证与可见性由管理路由适配。凭证、用户 Token 和模型 Key 不进入事件载荷。

## 7. 统一管理接口

项目在 UI 中称“项目”，路径继续使用已有 `tenants`，避免同时重命名项目标识和权限模型。管理路径显式含项目，管理员无需换项目 Key。

| 管理资源 | 规范路径 |
| --- | --- |
| 项目列表/创建 | `/admin/v1/tenants` |
| 项目详情/修改 | `/admin/v1/tenants/{tenant_id}` |
| 应用 Key | `/admin/v1/tenants/{tenant_id}/access-keys` 及现有详情/轮换/撤销子资源 |
| 项目配置集合 | `/admin/v1/tenants/{tenant_id}/{collection}` |
| 配置修订/校验 | `/admin/v1/tenants/{tenant_id}/revisions`、`/validations` |
| 定时计划/触发记录 | `/admin/v1/tenants/{tenant_id}/schedules` 及子资源 |
| 会话/任务/文件/事件 | `/admin/v1/tenants/{tenant_id}/conversations`、`/runs`、`/files` 等 |
| 诊断/工作区/投递/Operation | 同一项目管理前缀下的对应集合 |
| 平台公共模型/秘密 | `/admin/v1/model-profiles`、`/admin/v1/secrets` |
| 核心与管理能力信息 | `/admin/v1/info` |

`collection` 沿用现有 model-profiles、secrets、environments、cli-bindings、skills、mcp-servers、knowledge-sources、process-tools、agents、channel-bindings、webhook-endpoints。配置详情、PATCH、DELETE、checks、refreshes、MCP tools 子路径按附录迁移。

B 端按配置管理、运行观测、运维处置、项目调试四种用途定义接口。管理员能查询全部线上会话与任务、订阅事件、查看产物和诊断记录，能够取消任务、处理已有异常及重投结果。每次管理处置记录管理员主体、目标与动作，保留正常状态机、幂等与依赖约束。

B 端不提供普通业务会话创建、业务输入提交、普通会话标题/状态编辑、手动业务上下文压缩或业务输入文件写入的镜像入口。需要发起测试时使用第 10 节的专属 debug 命令；不在用户线上会话中追加管理员测试消息。定时计划手动触发、任务异常处置与 Delivery 重投属于已定义的运维能力，继续使用自己的管理接口。

B 端有独立的 AdminConversationView、AdminRunView 等观测 Schema，包含项目、来源、归属、debug 标识与必要诊断摘要；C 端返回其运行契约定义的视图。管理视图不回显秘密、Token 或宿主路径。共同领域数据通过内部服务映射，两个 OpenAPI 不通过引用另一端的 HTTP DTO 建立依赖。

例如 `GET /v1/runs` 是 C 端“查询自己的业务任务”；`GET /admin/v1/tenants/{tenant_id}/runs` 是 B 端“观测项目任务”。每个接口只属于一端，分别定义认证、过滤、Schema、operationId 与验收；后台发出后者请求即可查看线上事实。管理员不能更改一个既有会话固定的项目、Binding 或 Agent；需要换角色时创建独立调试会话。

管理端不复制 Agent Loop、不通过发一个临时 A Key 绕回应用接口，也不提供接收任意 URL/方法的“万能管理代理”业务 API。

## 8. 应用契约与管理契约分别发布

应用 `/v1/*` 保持原运行路径和主要业务 DTO，公开 30 项操作。目录只列可调用的、存在有效普通 API Binding 的 Agent，`binding_ids` 是可选择的 API 入口信息，不是凭证授权字段；不再列飞书/Webhook 或系统调试入口。

应用 `/v1/info` 仅发布运行能力、协议版本与生效限额，不把管理、调试或秘密管理接口暴露为应用可调用能力。工具摘要接口可保留当前有界视图，检查其关联 Run 的访问范围；模型尝试、日志、工作区管理只归管理端。

应用端保留 Operation 单读/取消，但只用于可见会话的 compaction；配置检查、Skill 刷新、重投和处置的 Operation 在管理端查询。管理端提供完整 Operation 列表，避免再做 Operation 类型的管理员子权限。

`GET /openapi.json` 提供应用运行、协议入口和公开健康/契约入口；`GET /admin/v1/openapi.json` 仅提供管理与受保护运维契约，要求管理员身份。runtime/admin 各自维护显式路由与 Schema 声明并各自生成契约；只共享基础类型，构建时检查接口域与 operationId 唯一性。每个 HTTP 操作只属于自己的端，两端不互相引用对方 OpenAPI。前端不手工维护另一端的权限清单。本文附录明确列出旧接口到新入口的映射；目标路由计数与旧 131 项统计不能混用。

HTTP 错误格式、ETag、If-Match、Merge Patch、Idempotency-Key、SSE 信封继续统一。管理协议允许随后迭代，但同一版本的前端、OpenAPI 与后端必须匹配。应用接口正式发布后保持版本兼容。

## 9. 管理 Web 的简单登录与代理

首版只有一个管理员身份。Web 进程通过部署环境引用核心管理 Key，管理员在登录页输入管理口令；首版管理口令就是同一部署管理 Key，不增加用户名、账号表或第二套权限数据库。

| Web 自有接口 | 行为 |
| --- | --- |
| `POST /console/session` | JSON `{admin_key}`，验证后创建随机会话；返回会话元数据及 CSRF Token，不返回管理 Key |
| `GET /console/session` | 查询当前管理员会话、到期时间及 CSRF Token |
| `DELETE /console/session` | 注销当前会话并使 Cookie 失效 |

会话采用 256 bit 随机 ID，Web 内存保存摘要及到期信息；绝对时长默认 8 小时，空闲时长默认 30 分钟，Web 重启后重新登录。Cookie 使用 HttpOnly、SameSite=Strict，HTTPS 部署使用 Secure、Host 范围；本机 HTTP 开发模式须显式启用。写请求校验配置的 Console Origin 与 CSRF Token，登录请求同样检查 Origin 和 JSON 类型；失败登录做简单速率限制。依据 [OWASP 会话管理建议](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)采用服务端会话，不在 localStorage 保存管理 Key。

浏览器请求同源 `/admin/v1/*`，Web 代理只转发到部署时固定的 Core 地址和管理路由白名单，注入服务端管理 Key。丢弃浏览器提供的 Authorization、Cookie、Host 和身份覆盖头；普通查询参数和已定义请求体按契约转发。代理不支持客户端指定任意上游，不代理 `/v1/*` 或 ingress，不把用户提供的凭证用于提升权限。

SSE 逐帧转发、不缓冲，保留事件 ID 和恢复头；文件下载流式转发 ETag、Range、Content-Range、Content-Disposition 等声明头。会话过期/注销导致代理订阅关闭，Core Run 不受影响；重新登录后通过快照恢复。生产 Core 只处理 Bearer，不接受管理浏览器 Cookie。Web 自有三个会话接口拥有单独的小型契约，不混进 Core 的应用 OpenAPI。

## 10. 项目调试工作台

管理员选择项目、已保存的 Agent 和配置，检查依赖后开启调试。首版不执行未保存草稿，不允许从调试请求直接传任意模型、系统提示词、工具列表或宿主路径。

新增 `POST /admin/v1/tenants/{tenant_id}/debug/conversations`，请求为 `{agent_id, title?, metadata?}`；必须给出有效 Agent，不接受 `binding_id`、用户身份或资源归属覆盖。成功返回 201、AdminConversationView 及 B 端可读取的 Location，使用正常幂等协议。

服务端为调试解析稳定内部 API Binding `_debug`，只从管理服务可达，不作为可编辑渠道配置或应用目录项。它以所选 Agent 生成完整配置快照，不受普通入口是否已配置的限制。公开渠道配置禁止占用系统保留 ID。调试会话记录管理专用访问模式和只读 `purpose=debug`，普通应用 API 拒绝读取/操作。

调试写入仅有以下 B 端命令，沿用统一 Idempotency-Key 和错误信封，各自定义管理 Schema：

| 调试命令 | 请求与约束 |
| --- | --- |
| `POST /admin/v1/tenants/{tenant_id}/debug/conversations` | `{agent_id, title?, metadata?}`；201 返回管理会话视图 |
| `POST /admin/v1/tenants/{tenant_id}/debug/conversations/{conversation_id}/runs` | 提交调试输入与可选附件引用；202 返回管理 Run 视图；只接受本项目管理调试会话 |
| `POST /admin/v1/tenants/{tenant_id}/debug/files` | multipart：一个 `file` 和必填 `conversation_id`；仅向本项目调试会话上传，201 返回管理文件视图 |
| `DELETE /admin/v1/tenants/{tenant_id}/debug/files/{file_id}` | 仅删除管理调试输入文件，遵守已有引用/使用状态约束；不接受线上业务文件 |

`trigger_type=debug` 和文件用途由服务端设置。调试上传归管理调试上下文，提交调试 Run 时校验文件所属会话；线上输入文件不能直接作为调试附件，调试文件也不能被 C 端使用。调试命令给出线上会话/文件 ID 时按资源不可见拒绝，不能转成管理身份向线上会话发消息。管理端观测文件不产生写入授权。

查询历史、Run 状态、SSE、文件与产物下载以及取消任务，使用 B 端运行观测/处置接口；这些管理接口同时服务线上排查和管理调试，按 `purpose` 过滤或明确目标 ID。管理员查看模型尝试、工具执行摘要、受控日志、产物和结果投递始终走 B 端。不新增调试专用执行状态机，内部复用正常 Run 和工具执行引擎。

新调试默认不配置外部 Delivery，只在工作台显示结果；实际 CLI 的业务副作用和网络策略仍按所选 Agent/环境执行，不假装 dry-run。飞书/出站 Webhook 的真实发送沿用已有渠道检查和投递能力，由明确配置的管理操作触发。调试上下文不自动写入正式业务会话，正常会话与 debug 会话可在管理列表中按只读 purpose 过滤。

## 11. 公共模型与项目模型

公共模型和项目模型都由管理员维护，项目不再对应另一类管理人员。所有启用公共模型对所有启用项目可选，首版不增加公共模型的项目授权名单。

| 资源 | 数据归属与契约 |
| --- | --- |
| 平台模型 | 由 `/admin/v1/model-profiles` 管理，平台范围的版本化资源 |
| 平台模型秘密 | 由 `/admin/v1/secrets` 管理，首版只接受 `purpose=model`，写入后不回显明文 |
| 项目模型/秘密 | 迁移后的项目管理路径，继续项目范围存储 |
| 可选模型目录 | `GET /admin/v1/tenants/{tenant_id}/available-models`，返回启用的公共/项目模型及 scope |
| 检查某个模型引用 | `POST /admin/v1/tenants/{tenant_id}/available-models/{scope}/{model_id}/checks`，返回项目范围的异步 Operation |

公共模型 CRUD 为列表、创建、详情、PATCH、DELETE 五项，平台秘密同样五项，沿用现有配置协议。公共模型检查在显式项目上下文执行，复用该项目的检查队列和 Operation；不为平台检查另建一套全局 Operation 生命周期。

Agent 的目标字段为 `model_ref: {scope: platform|project, id}`，摘要模型为可选 `summary_model_ref`。scope 必填，不能按同名 ID 自动回退。旧持久化 `model_profile_id`、`summary_model_profile_id` 显式迁移为 project scope；新写入 Schema 只使用新字段，不同时接受相互冲突的两套引用。

平台资源使用独立 `platform_resources` 存储，复用版本、幂等和秘密加密逻辑；不创建一个假项目存公共资源，也不让空 tenant_id 同时表示平台和“任意项目”。秘密引用保存明确 scope、ID 和版本，加密关联数据包含 scope。项目模型只能引用本项目模型秘密；公共模型只引用平台模型秘密，不能跨项目借用 Key。

运行配置解析时固定模型来源、资源版本和秘密版本引用，排队/运行任务不因配置编辑切换供应商或凭证。历史秘密版本在相关任务/恢复仍需要时保留。公共模型退役前检查所有项目中的有效 Agent 引用；仍有引用返回 409。项目停用、取消和外部结果未知处理继续遵守既有状态机，不因模型迁移重跑任务。

## 12. 计划与 Worker 的身份

计划的创建、修改、启停、手动触发与记录查询全部归管理接口。应用端首版不提供终端用户自建计划。计划仍显式指向项目、Binding、Agent 和固定投递配置，独立/已有会话策略继续保留。

Worker 使用由服务端生成的项目执行上下文，不携带管理员管理 Key，不依靠用户 Token 长期有效。发起管理员/原始调用者用于审计；每次触发重新检查项目、入口、Agent、配置和容量。固定计划目标就是执行范围，原 `ScheduleScope.allowed_binding_ids` 从新记录中移除。

已有计划迁移前核对旧 Agent/Binding 范围与实际目标；一致时保留固定目标并转换为新计划记录，不一致或无法确认时暂停并标记需迁移。已有 Run、未知结果工具和未完成 Delivery 保留 ID 与结果，不因新管理员权限自动重新执行、重投或解除 needs_attention。

## 13. 迁移与兼容

此次处于正式 SDK 冻结前，采用一次有记录的管理边界切换，不长期维持三套权限体系。迁移程序先做只读盘点，输出 Key ID、项目和资源分类，不输出 Key/模型秘密。

| 旧对象 | 处理规则 |
| --- | --- |
| 部署平台管理 Key | 通过配置别名过渡为统一管理 Key，直接访问新管理路由 |
| T/tenant_config Key | 新版本不再接受或签发，保留记录供审计；管理员使用管理登录/API |
| A Key，无 Binding 限制 | 保留摘要、稳定主体、Agent 范围和轮换链；按新资源策略访问 |
| A Key，存在非 null Binding 范围，包括 `[]` | 标记需迁移并拒绝认证，管理员确认后按新模型重签；不能直接删字段变成不限 |
| 新请求/配置仍带 `allowed_binding_ids` | 拒绝并给出字段已移除的说明，不静默忽略 |
| 旧普通 API 会话 | 可证明来源时按 CreatedBy 的稳定应用主体迁移为 application 归属，不猜测最终用户 |
| 旧渠道会话 | 根据受信任的历史 Binding/配置快照与渠道记录迁移；不只凭任意 metadata 推断共享身份 |
| 无法确定归属的历史资源 | 管理专用访问，等待显式归属修复，不分配给第一个来访问的用户 |
| 旧 Agent 模型引用 | 显式转换为 project scope，ID 不变 |
| 旧游标 | 作用域不匹配时拒绝，客户端重新从第一页/快照获取 |

`external_context_key` 不充当权限凭据。新的有用户 HTTP 会话在唯一解析命名空间中包含规范化 owner，与项目、Binding 一起确定外部键；两个用户使用相同业务字符串不会解析到同一会话。无用户应用使用稳定应用 owner。渠道仍按受验证的 chat/thread 等上下文解析。可使用新增 owner_hash 与 schema_version 迁移索引，保留原外部键内容作为业务标识，不依赖字符串拼接用户前缀实施授权。

新索引建立前检查唯一键冲突并记录映射；旧会话只有明确 owner 后才填新索引。个人 HTTP 上下文不包含 Agent 作为可变键，解析到既有会话后 Agent 不一致仍返回冲突。迁移不得合并历史会话，不能因索引变化新建一份并重提旧输入。

原 `/v1/config/*`、管理类 `/v1/schedules/*`、投递/诊断等路径迁到附录列出的管理入口。已知退役路径返回 410 与迁移说明，不重定向带鉴权的写请求；未知路径仍 404。应用运行 30 项路径保留，但权限语义收紧为新身份/归属规则；文档明确这是正式发布前的授权迁移。

切换顺序为：备份与盘点 → 建立兼容列/索引和资源归属 → 发布新路由/身份规则与两份契约 → 部署管理 Web → 核对 Key 与计划 → 开放接入。先停接收新输入并等待或持久暂停现有任务、投递与检查后再切换 Worker/服务；不能同时让旧鉴权服务和新服务处理同一公开入口。回退须同时回退服务、配置及访问策略并隔离公开流量，不能仅把旧二进制重新暴露而放宽新资源权限。

## 14. 数据与模块改动范围

| 当前模块/对象 | 设计变化 |
| --- | --- |
| `internal/auth`、`core.Principal` | 应用/管理员独立解析，保留用户与 Agent 范围，移除 Binding 凭证范围 |
| `internal/httpapi` | B/C 独立路由、认证、handler、视图 Schema 与 OpenAPI；B 按管理用途提供接口 |
| `internal/core` / 共享业务服务 | 接收 AccessContext，内部调用不冒充另一种外部 Key |
| Conversation 与派生资源 | 归属/来源与 debug 标识；访问规则服务端生成；外部键索引含 owner |
| 请求缓存、输入文件、列表游标 | 用户身份参与请求身份计算，过滤覆盖列表和下载；历史无用户语义兼容 |
| Schedule 与执行上下文 | 移除旧凭证 Binding scope，固定目标执行，保留发起人审计 |
| Model/Secret 解析 | 平台/项目来源明确，秘密版本引用与快照固定 |
| `cmd/cclow-web`、`web/` | 独立管理 Web，简单会话代理，真实调试与项目选择 |
| `cmd/cclow` 与 `registerWeb` | 核心不再托管管理静态页面；允许零应用 Key 的首次管理启动 |

Authorizer、身份 Token 适配器和渠道用户映射保留接口；业务策略不塞进 Loop。文件、事件、检查、投递继续使用现有存储与队列；不加入 Redis、消息中间件或额外数据库。

## 15. 先统一已有契约差异

沿用第四项已确认方向：定时手动触发固定为 `/triggers`；创建/轮换请求拆分条件必填；Key 列表真实分页；当前配置校验仅检查已保存快照，不强制幂等头；Key 撤销完整幂等重放。补齐 ETag/304、事件恢复头、文件过滤、Range/CORS、Operation 目标含义和 local 环境事实。

MCP `allowed_tools` 明确沿用运行语义：省略/null 为全部，`[]` 为禁用，列表为指定工具；Schema 相应调整，后台创建时明确展示并保存选择。Agent 级的工具来源列表也按各字段既有语义声明，不能把所有数组省略都套成同一种含义。管理端操作 JSON Merge Patch 时，null 为移除字段并回到该字段定义的默认语义，仍须通过完整配置校验。

本节是已确认修正项的具体设计，不声明代码已修复。新增模型引用、访问模式和 debug 标识的 Schema 与实际路由必须在同一实施批次对齐。

## 16. 验收与实施分段

| 分段 | 可验收结果 |
| --- | --- |
| 1. 契约与迁移准备 | 131 项原操作全量映射；两份目标契约；Key/会话/计划盘点与资源归属迁移；既有契约差异修正 |
| 2. 两套接口与身份 | B/C 只调用自己的接口，凭证不互通；B 可观测和处置线上任务；用户/服务/渠道资源仍隔离 |
| 3. 公共模型与调试 | 公共/项目模型引用无歧义；独立调试会话，真实 Run 与 SSE，普通应用不可见 |
| 4. 独立管理 Web | 登录、项目选择、配置、检查、调试与诊断完整接通；核心独立启动不需要前端构建 |

必须覆盖以下行为验收：管理员跨项目管理但路径对象必须匹配；管理员/应用凭证互用被拒绝；同项目同 Agent 两个用户的详情、列表、幂等缓存、事件、上传/产物下载隔离；无用户服务身份不会获得用户个人资源；伪造请求 metadata 不提升身份；普通 API 无法操作渠道/debug 会话；Binding 来源和 Agent 路由仍校验；受限旧 Key 不静默放宽；旧任务、计划和未知工具结果不因迁移重跑；公共模型秘密不跨 scope 解析；SSE 与原 HTTP/SSE 语义一致。

还须验收管理 Web 的请求只命中 B 端接口；B/C handler 和 OpenAPI 无跨端依赖；线上会话不能作为 debug 写入目标；线上文件与调试附件不能互用；管理员可查看线上状态并通过管理命令取消/处置任务。

Web 还须验证管理 Key 不在包、浏览器存储、响应和日志中；会话过期、注销与 CSRF；代理目标固定且仅开放管理白名单；SSE 不缓冲；Range 与错误响应不被 SPA HTML 吞掉。使用真实 MySQL 做资源过滤、幂等与恢复验收，执行器沿用已启用 local/Docker 的既有测试范围。

## 17. 评审阅读与来源

先看第 1、4、5、9、10、13 节，确认减法后的使用方式和默认访问规则；附录用于逐项核对接口迁移。当前稿为设计交付，实施需另列计划，不能以本文替换当前服务器的实际 OpenAPI。

事实来源：`internal/httpapi/{server,control,handlers,input_files,files,compactions,validation}.go`、`internal/auth/auth.go`、`internal/core/{types,control,schedules,contracts}.go`、`internal/store/mysql/{commands,queries,input_files}.go`、`internal/channel/{service,feishu}.go`、`cmd/cclow/main.go`、`docs/api/openapi.json`。当前 Key/用户/路由行为以这些代码为准。

相关文档：[标准接口评审稿](../../api-reference-review.md)、[HTTP/SSE 接入指南](../../http-sse-integration.md)、[原管理 Web 设计](2026-11-26-web-console-design.md)。

## 附录 A. 分端接口清单与旧接口迁移

每个接口只归属一个契约域。A.1 把旧代码的 131 项操作各自迁到一个目标域；A.2 单独列出 B 端所需的运行观测/处置接口；A.3 列出公共模型、管理调试等新增接口。按用途定义 B 端契约，不按 C 端接口批量生成管理镜像。

<!-- ROUTE-MAP:START -->

目标 Core 共 167 项操作：C 端运行 30 项、B 端管理 131 项、协议入口 2 项、运维/根契约 4 项。B 端 131 项包括旧管理操作迁移去重后的 93 项、独立运行观测/处置 21 项，以及公共模型/管理信息/调试 17 项。Web 会话另有 3 项。C 端 OpenAPI 包含运行 30 项、协议入口 2 项、公开健康与根契约 3 项；B 端 OpenAPI 包含管理 131 项及受保护 metrics 1 项。运维 `/metrics` 继续要求管理员 Bearer，健康入口保持最小公开响应。

### A.1 现有 131 项操作的主归属与迁移

#### A.1.1 第 1—40 项

| 编号 | 原接口 | 唯一目标域 | 目标接口 |
| --- | --- | --- | --- |
| 1 | `GET /healthz` | 运维/契约 | `GET /healthz` |
| 2 | `GET /readyz` | 运维/契约 | `GET /readyz` |
| 3 | `GET /openapi.json` | 运维/契约 | `GET /openapi.json` |
| 4 | `GET /v1/info` | C 端运行 | `GET /v1/info` |
| 5 | `GET /v1/catalog/agents` | C 端运行 | `GET /v1/catalog/agents` |
| 6 | `GET /v1/catalog/agents/{agent_id}` | C 端运行 | `GET /v1/catalog/agents/{agent_id}` |
| 7 | `POST /v1/conversations` | C 端运行 | `POST /v1/conversations` |
| 8 | `GET /v1/conversations` | C 端运行 | `GET /v1/conversations` |
| 9 | `GET /v1/conversations/{conversation_id}` | C 端运行 | `GET /v1/conversations/{conversation_id}` |
| 10 | `PATCH /v1/conversations/{conversation_id}` | C 端运行 | `PATCH /v1/conversations/{conversation_id}` |
| 11 | `GET /v1/conversations/{conversation_id}/messages` | C 端运行 | `GET /v1/conversations/{conversation_id}/messages` |
| 12 | `GET /v1/conversations/{conversation_id}/snapshot` | C 端运行 | `GET /v1/conversations/{conversation_id}/snapshot` |
| 13 | `POST /v1/conversations/{conversation_id}/runs` | C 端运行 | `POST /v1/conversations/{conversation_id}/runs` |
| 14 | `GET /v1/runs` | C 端运行 | `GET /v1/runs` |
| 15 | `GET /v1/runs/{run_id}` | C 端运行 | `GET /v1/runs/{run_id}` |
| 16 | `POST /v1/runs/{run_id}/cancellations` | C 端运行 | `POST /v1/runs/{run_id}/cancellations` |
| 17 | `GET /v1/conversations/{conversation_id}/events` | C 端运行 | `GET /v1/conversations/{conversation_id}/events` |
| 18 | `GET /v1/conversations/{conversation_id}/events/stream` | C 端运行 | `GET /v1/conversations/{conversation_id}/events/stream` |
| 19 | `GET /v1/artifacts` | C 端运行 | `GET /v1/artifacts` |
| 20 | `GET /v1/artifacts/{artifact_id}` | C 端运行 | `GET /v1/artifacts/{artifact_id}` |
| 21 | `GET /v1/artifacts/{artifact_id}/content` | C 端运行 | `GET /v1/artifacts/{artifact_id}/content` |
| 22 | `POST /v1/conversations/{conversation_id}/compactions` | C 端运行 | `POST /v1/conversations/{conversation_id}/compactions` |
| 23 | `GET /v1/conversations/{conversation_id}/compactions` | C 端运行 | `GET /v1/conversations/{conversation_id}/compactions` |
| 24 | `GET /v1/conversations/{conversation_id}/compactions/{compaction_id}` | C 端运行 | `GET /v1/conversations/{conversation_id}/compactions/{compaction_id}` |
| 25 | `GET /v1/operations` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/operations` |
| 26 | `GET /v1/operations/{operation_id}` | C 端运行 | `GET /v1/operations/{operation_id}` |
| 27 | `POST /v1/operations/{operation_id}/cancellations` | C 端运行 | `POST /v1/operations/{operation_id}/cancellations` |
| 28 | `GET /v1/deliveries` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/deliveries` |
| 29 | `GET /v1/deliveries/{delivery_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}` |
| 30 | `GET /v1/deliveries/{delivery_id}/attempts` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}/attempts` |
| 31 | `POST /v1/deliveries/{delivery_id}/redeliveries` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/deliveries/{delivery_id}/redeliveries` |
| 32 | `POST /ingress/v1/webhooks/{binding_id}/events` | 协议入口 | `POST /ingress/v1/webhooks/{binding_id}/events` |
| 33 | `POST /ingress/v1/feishu/{binding_id}/events` | 协议入口 | `POST /ingress/v1/feishu/{binding_id}/events` |
| 34 | `POST /v1/config/model-profiles` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/model-profiles` |
| 35 | `GET /v1/config/model-profiles` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/model-profiles` |
| 36 | `GET /v1/config/model-profiles/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}` |
| 37 | `PATCH /v1/config/model-profiles/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}` |
| 38 | `DELETE /v1/config/model-profiles/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}` |
| 39 | `POST /v1/config/secrets` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/secrets` |
| 40 | `GET /v1/config/secrets` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/secrets` |

#### A.1.2 第 41—80 项

| 编号 | 原接口 | 唯一目标域 | 目标接口 |
| --- | --- | --- | --- |
| 41 | `GET /v1/config/secrets/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/secrets/{resource_id}` |
| 42 | `PATCH /v1/config/secrets/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/secrets/{resource_id}` |
| 43 | `DELETE /v1/config/secrets/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/secrets/{resource_id}` |
| 44 | `POST /v1/config/environments` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/environments` |
| 45 | `GET /v1/config/environments` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/environments` |
| 46 | `GET /v1/config/environments/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/environments/{resource_id}` |
| 47 | `PATCH /v1/config/environments/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/environments/{resource_id}` |
| 48 | `DELETE /v1/config/environments/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/environments/{resource_id}` |
| 49 | `POST /v1/config/cli-bindings` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-bindings` |
| 50 | `GET /v1/config/cli-bindings` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/cli-bindings` |
| 51 | `GET /v1/config/cli-bindings/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}` |
| 52 | `PATCH /v1/config/cli-bindings/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}` |
| 53 | `DELETE /v1/config/cli-bindings/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/cli-bindings/{resource_id}` |
| 54 | `POST /v1/config/skills` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/skills` |
| 55 | `GET /v1/config/skills` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/skills` |
| 56 | `GET /v1/config/skills/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/skills/{resource_id}` |
| 57 | `PATCH /v1/config/skills/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/skills/{resource_id}` |
| 58 | `DELETE /v1/config/skills/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/skills/{resource_id}` |
| 59 | `POST /v1/config/mcp-servers` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/mcp-servers` |
| 60 | `GET /v1/config/mcp-servers` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/mcp-servers` |
| 61 | `GET /v1/config/mcp-servers/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}` |
| 62 | `PATCH /v1/config/mcp-servers/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}` |
| 63 | `DELETE /v1/config/mcp-servers/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}` |
| 64 | `POST /v1/config/knowledge-sources` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/knowledge-sources` |
| 65 | `GET /v1/config/knowledge-sources` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/knowledge-sources` |
| 66 | `GET /v1/config/knowledge-sources/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}` |
| 67 | `PATCH /v1/config/knowledge-sources/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}` |
| 68 | `DELETE /v1/config/knowledge-sources/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}` |
| 69 | `POST /v1/config/process-tools` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/process-tools` |
| 70 | `GET /v1/config/process-tools` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/process-tools` |
| 71 | `GET /v1/config/process-tools/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}` |
| 72 | `PATCH /v1/config/process-tools/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}` |
| 73 | `DELETE /v1/config/process-tools/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/process-tools/{resource_id}` |
| 74 | `POST /v1/config/agents` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/agents` |
| 75 | `GET /v1/config/agents` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/agents` |
| 76 | `GET /v1/config/agents/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/agents/{resource_id}` |
| 77 | `PATCH /v1/config/agents/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/agents/{resource_id}` |
| 78 | `DELETE /v1/config/agents/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/agents/{resource_id}` |
| 79 | `POST /v1/config/channel-bindings` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/channel-bindings` |
| 80 | `GET /v1/config/channel-bindings` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/channel-bindings` |

#### A.1.3 第 81—120 项

| 编号 | 原接口 | 唯一目标域 | 目标接口 |
| --- | --- | --- | --- |
| 81 | `GET /v1/config/channel-bindings/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}` |
| 82 | `PATCH /v1/config/channel-bindings/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}` |
| 83 | `DELETE /v1/config/channel-bindings/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}` |
| 84 | `POST /v1/config/webhook-endpoints` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/webhook-endpoints` |
| 85 | `GET /v1/config/webhook-endpoints` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/webhook-endpoints` |
| 86 | `GET /v1/config/webhook-endpoints/{resource_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}` |
| 87 | `PATCH /v1/config/webhook-endpoints/{resource_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}` |
| 88 | `DELETE /v1/config/webhook-endpoints/{resource_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/webhook-endpoints/{resource_id}` |
| 89 | `GET /v1/config/tenant` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}` |
| 90 | `PATCH /v1/config/tenant` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}` |
| 91 | `POST /v1/config/validations` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/validations` |
| 92 | `GET /v1/config/revisions` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/revisions` |
| 93 | `GET /v1/config/revisions/{revision_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/revisions/{revision_id}` |
| 94 | `POST /admin/v1/tenants` | B 端管理 | `POST /admin/v1/tenants` |
| 95 | `GET /admin/v1/tenants` | B 端管理 | `GET /admin/v1/tenants` |
| 96 | `GET /admin/v1/tenants/{tenant_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}` |
| 97 | `PATCH /admin/v1/tenants/{tenant_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}` |
| 98 | `POST /admin/v1/tenants/{tenant_id}/access-keys` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/access-keys` |
| 99 | `GET /admin/v1/tenants/{tenant_id}/access-keys` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/access-keys` |
| 100 | `GET /admin/v1/tenants/{tenant_id}/access-keys/{key_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/access-keys/{key_id}` |
| 101 | `POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations` |
| 102 | `POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/revocations` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/access-keys/{key_id}/revocations` |
| 103 | `GET /admin/v1/openapi.json` | B 端管理 | `GET /admin/v1/openapi.json` |
| 104 | `POST /v1/files` | C 端运行 | `POST /v1/files` |
| 105 | `GET /v1/files` | C 端运行 | `GET /v1/files` |
| 106 | `GET /v1/files/{file_id}` | C 端运行 | `GET /v1/files/{file_id}` |
| 107 | `DELETE /v1/files/{file_id}` | C 端运行 | `DELETE /v1/files/{file_id}` |
| 108 | `GET /v1/files/{file_id}/content` | C 端运行 | `GET /v1/files/{file_id}/content` |
| 109 | `GET /v1/runs/{run_id}/model-attempts` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/model-attempts` |
| 110 | `GET /v1/runs/{run_id}/tool-invocations` | C 端运行 | `GET /v1/runs/{run_id}/tool-invocations` |
| 111 | `GET /v1/tool-invocations/{invocation_id}` | C 端运行 | `GET /v1/tool-invocations/{invocation_id}` |
| 112 | `GET /v1/tool-invocations/{invocation_id}/logs` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/tool-invocations/{invocation_id}/logs` |
| 113 | `GET /v1/workspaces` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/workspaces` |
| 114 | `GET /v1/workspaces/{workspace_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/workspaces/{workspace_id}` |
| 115 | `POST /v1/schedules` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/schedules` |
| 116 | `GET /v1/schedules` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/schedules` |
| 117 | `GET /v1/schedules/{schedule_id}` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}` |
| 118 | `PATCH /v1/schedules/{schedule_id}` | B 端管理 | `PATCH /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}` |
| 119 | `DELETE /v1/schedules/{schedule_id}` | B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}` |
| 120 | `POST /v1/schedules/{schedule_id}/triggers` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}/triggers` |

#### A.1.4 第 121—131 项

| 编号 | 原接口 | 唯一目标域 | 目标接口 |
| --- | --- | --- | --- |
| 121 | `GET /v1/schedules/{schedule_id}/firings` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/schedules/{schedule_id}/firings` |
| 122 | `POST /v1/runs/{run_id}/resolutions` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/runs/{run_id}/resolutions` |
| 123 | `GET /v1/runs/{run_id}/resolutions` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/resolutions` |
| 124 | `POST /v1/config/model-profiles/{resource_id}/checks` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/model-profiles/{resource_id}/checks` |
| 125 | `POST /v1/config/environments/{resource_id}/checks` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/environments/{resource_id}/checks` |
| 126 | `POST /v1/config/mcp-servers/{resource_id}/checks` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}/checks` |
| 127 | `POST /v1/config/knowledge-sources/{resource_id}/checks` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/knowledge-sources/{resource_id}/checks` |
| 128 | `POST /v1/config/channel-bindings/{resource_id}/checks` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}/checks` |
| 129 | `POST /v1/config/skills/{resource_id}/refreshes` | B 端管理 | `POST /admin/v1/tenants/{tenant_id}/skills/{resource_id}/refreshes` |
| 130 | `GET /v1/config/mcp-servers/{resource_id}/tools` | B 端管理 | `GET /admin/v1/tenants/{tenant_id}/mcp-servers/{resource_id}/tools` |
| 131 | `GET /metrics` | 运维/契约 | `GET /metrics` |

### A.2 B 端运行观测与处置接口

以下 21 项均为 B 端独立接口，只接受管理员身份；第 7 节定义它们的用途、管理视图和服务边界。C 端没有调用这些接口的资格。

| 方法与路径 | B 端用途 |
| --- | --- |
| `GET /admin/v1/tenants/{tenant_id}/conversations` | 项目会话列表，覆盖线上与管理调试，支持 purpose 过滤 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}` | 查看项目会话、来源与归属摘要 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/messages` | 排查已提交完整消息 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/snapshot` | 获取管理观测快照 |
| `GET /admin/v1/tenants/{tenant_id}/runs` | 项目任务列表，支持 purpose 过滤 |
| `GET /admin/v1/tenants/{tenant_id}/runs/{run_id}` | 任务状态、发起来源和诊断摘要 |
| `POST /admin/v1/tenants/{tenant_id}/runs/{run_id}/cancellations` | 登记管理取消意图并审计发起管理员 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/events` | 补取管理观测的持久事件 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/events/stream` | 订阅项目会话事件，独立管理鉴权 |
| `GET /admin/v1/tenants/{tenant_id}/artifacts` | 项目产物列表 |
| `GET /admin/v1/tenants/{tenant_id}/artifacts/{artifact_id}` | 产物元数据与关联任务 |
| `GET /admin/v1/tenants/{tenant_id}/artifacts/{artifact_id}/content` | 鉴权下载产物，支持 Range/ETag |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/compactions` | 查看压缩检查点列表 |
| `GET /admin/v1/tenants/{tenant_id}/conversations/{conversation_id}/compactions/{compaction_id}` | 查看压缩摘要与覆盖范围 |
| `GET /admin/v1/tenants/{tenant_id}/operations/{operation_id}` | 查看所有管理可见 Operation 类型 |
| `POST /admin/v1/tenants/{tenant_id}/operations/{operation_id}/cancellations` | 取消可取消操作，校验 kind 与状态 |
| `GET /admin/v1/tenants/{tenant_id}/files` | 观测项目输入文件，支持 purpose 过滤 |
| `GET /admin/v1/tenants/{tenant_id}/files/{file_id}` | 查看文件元数据与归属 |
| `GET /admin/v1/tenants/{tenant_id}/files/{file_id}/content` | 管理鉴权下载输入文件；不改变归属 |
| `GET /admin/v1/tenants/{tenant_id}/runs/{run_id}/tool-invocations` | 任务工具执行摘要列表 |
| `GET /admin/v1/tenants/{tenant_id}/tool-invocations/{invocation_id}` | 工具执行摘要与目标关系 |

### A.3 公共模型、管理调试与 Web 新接口

| 域 | 方法与路径 | 作用 |
| --- | --- | --- |
| B 端管理 | `GET /admin/v1/info` | 核心版本、已启用执行模式与管理能力 |
| B 端管理 | `GET /admin/v1/model-profiles` | 公共模型列表，沿用配置版本与适用幂等协议 |
| B 端管理 | `POST /admin/v1/model-profiles` | 公共模型创建，沿用配置版本与适用幂等协议 |
| B 端管理 | `GET /admin/v1/model-profiles/{resource_id}` | 公共模型详情，沿用配置版本与适用幂等协议 |
| B 端管理 | `PATCH /admin/v1/model-profiles/{resource_id}` | 公共模型修改，沿用配置版本与适用幂等协议 |
| B 端管理 | `DELETE /admin/v1/model-profiles/{resource_id}` | 公共模型退役，沿用配置版本与适用幂等协议 |
| B 端管理 | `GET /admin/v1/secrets` | 平台模型秘密列表，沿用配置版本与适用幂等协议 |
| B 端管理 | `POST /admin/v1/secrets` | 平台模型秘密创建，沿用配置版本与适用幂等协议 |
| B 端管理 | `GET /admin/v1/secrets/{resource_id}` | 平台模型秘密详情，沿用配置版本与适用幂等协议 |
| B 端管理 | `PATCH /admin/v1/secrets/{resource_id}` | 平台模型秘密修改，沿用配置版本与适用幂等协议 |
| B 端管理 | `DELETE /admin/v1/secrets/{resource_id}` | 平台模型秘密退役，沿用配置版本与适用幂等协议 |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/available-models` | 项目可选公共/自建模型目录，带 scope |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/available-models/{scope}/{model_id}/checks` | 在项目上下文检查模型引用，返回项目 Operation |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/debug/conversations` | 创建管理专用调试会话 |
| Web 自有 | `POST /console/session` | 管理员登录，设置会话 Cookie |
| Web 自有 | `GET /console/session` | 会话/到期时间/CSRF Token |
| Web 自有 | `DELETE /console/session` | 注销会话 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/debug/conversations/{conversation_id}/runs` | 向管理调试会话提交输入，禁止线上会话目标 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/debug/files` | 向指定管理调试会话上传输入文件 |
| B 端管理 | `DELETE /admin/v1/tenants/{tenant_id}/debug/files/{file_id}` | 按引用约束删除管理调试输入文件 |


### A.4 能力管理、个人授权与连接诊断新增接口

以下为批准的后续增量；不改变 A.1 的 131 项旧接口映射。公开 connect 只消费短期能力，不继承应用或管理员凭证。

| 域 | 方法与路径 | 作用 |
| --- | --- | --- |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/management-jobs` | 列出项目持久管理任务 |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/management-jobs/{job_id}` | 读取管理任务状态、结果和日志 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/management-jobs/{job_id}/cancellations` | 请求取消管理任务 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-installations` | 安装或更新项目 CLI 并发布绑定 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/skill-imports` | 上传 Skill 或从 GitHub 创建候选导入任务 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/skill-imports/{job_id}/skills` | 发布一个已验证的 Skill 候选 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/skills/{resource_id}/restorations` | 以当前 CAS 恢复历史 Skill 包 |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/cli-auth-providers` | 列出项目 CLI 授权方式 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-auth-providers` | 创建项目 CLI 授权方式 |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/cli-connections` | 列出项目全部 CLI 授权账号 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-connections` | 创建项目或指定用户的授权账号 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/revocations` | 撤销项目内授权账号 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/jobs` | 执行账号登录、状态检查或退出 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-connections/{connection_id}/inputs` | 向正在登录的 CLI 发送一次临时输入 |
| B 端管理 | `POST /admin/v1/tenants/{tenant_id}/cli-auth-sessions` | 为账号生成新的飞书浏览器授权入口 |
| B 端管理 | `GET /admin/v1/tenants/{tenant_id}/channel-bindings/{resource_id}/connection` | 查看飞书长连接/回调接收状态 |
| C 端个人授权 | `GET /v1/cli-connections` | 列出当前用户自己的 CLI 授权账号 |
| C 端个人授权 | `POST /v1/cli-connections` | 创建当前用户自己的静态或 Profile 授权账号 |
| C 端个人授权 | `POST /v1/cli-connections/{connection_id}/revocations` | 撤销当前用户自己的授权账号 |
| C 端个人授权 | `POST /v1/cli-auth-sessions` | 为当前用户生成新的飞书 OAuth 授权入口 |
| 公开授权能力 | `GET /connect/v1/sessions/{session_id}` | 消费一次性 capability 并跳转飞书授权页 |
| 公开授权能力 | `GET /connect/v1/callback` | 消费 OAuth state 并完成授权 |

<!-- ROUTE-MAP:END -->

### Skill CLI 依赖扩展（2026-11-27 已确认）

| 操作 | 用途 |
| --- | --- |
| `GET /admin/v1/tenants/{tenant_id}/environments/{resource_id}/cli-tools` | 当前节点缓存的软件清单 |
| `POST /admin/v1/tenants/{tenant_id}/environments/{resource_id}/cli-checks` | 幂等管理检查任务 |
| `GET /admin/v1/tenants/{tenant_id}/skills/{resource_id}/dependencies` | Skill 依赖与环境缓存对照 |

### 公共 Skills 和本地软件（2026-11-28）

| 操作 | 用途 |
| --- | --- |
| `GET /admin/v1/skills` | 列出公共 Skills |
| `POST /admin/v1/skills` | 从项目已有 Skill 发布公共版本 |
| `GET /admin/v1/skills/{resource_id}` | 查看最新公共版本 |
| `PATCH /admin/v1/skills/{resource_id}` | 使用版本条件发布新公共版本 |
| `DELETE /admin/v1/skills/{resource_id}` | 将 Skill 从公共库退役，保留已引用的历史修订 |
| `GET /admin/v1/skill-groups` | 列出公共 Skill 组 |
| `POST /admin/v1/skill-groups` | 将公共 Skill 修订保存为一组 |
| `GET /admin/v1/skill-groups/{resource_id}` | 读取组及其固定的 Skill 修订 |
| `PATCH /admin/v1/skill-groups/{resource_id}` | 使用版本条件更新组名或成员 |
| `DELETE /admin/v1/skill-groups/{resource_id}` | 退役组，保留项目已引用的 Skill 修订 |
| `POST /admin/v1/skill-imports` | 从 ZIP 或公共 GitHub 仓库准备公共 Skill 候选 |
| `GET /admin/v1/management-jobs/{job_id}` | 读取平台导入任务与候选 |
| `POST /admin/v1/management-jobs/{job_id}/cancellations` | 取消平台导入任务 |
| `POST /admin/v1/skill-imports/{job_id}/skills` | 直接发布候选为公共 Skill 或创建新修订 |
| `GET /admin/v1/cli-tools` | 查看平台软件目录与当前节点缓存 |
| `POST /admin/v1/cli-tools/checks` | 检查平台软件目录 |
| `POST /admin/v1/cli-installations` | 提交公共 CLI 安装任务 |
| `GET /admin/v1/management-jobs` | 列出平台级安装和导入历史 |

### 后台配置助手（2026-11-28）

| 操作 | 用途 |
| --- | --- |
| `POST /admin/v1/assistant/turns` | 指定公共模型并提交一轮对话，使用 SSE 返回文本和管理活动 |
