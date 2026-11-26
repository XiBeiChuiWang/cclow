# cclow 部署与使用指南

## 交付范围

这是可复用的 Go/Hertz 模块化单体，MySQL 保存状态，执行环境支持 Docker 和显式启用的 local。对外协议、Agent 计算和外部操作适配器分开。已有 React 聊天与配置页面；网页聊天、飞书问答和后续应用接同一套服务，一个 AI 应用对应一个租户。当前没有最终用户登录系统、审批流、知识索引服务或浏览器操作。业务操作统一经租户自己的 CLI、声明式进程工具或明确配置的 MCP 工具执行。标准传输与接入示例见 [HTTP/SSE 接入指南](http-sse-integration.md)，local 使用和隔离限制见 [本地执行说明](local-execution.md)。

已实现设计清单中的 131 个 method/path 组合。`/openapi.json` 是随二进制发布的契约，`/v1/info` 返回实际能力及生效限额。路径参数名称可因资源类型不同而不同，契约测试按路径结构核对真实 Hertz 路由、设计清单和 OpenAPI，并检查 Schema 引用和鉴权声明。

## 先启动最小应用

按 README 准备 Go、MySQL、配置文件和环境变量。构建 `go build -o bin/cclow ./cmd/cclow`，运行 `./bin/cclow -config config.local.json`。只做模型问答时不必配置执行环境；Docker 工具需要可用 Engine 和已拉取的摘要固定镜像。首次启动会建表，生产账户至少需要本项目建表和正常读写权限；测试使用能创建和删除临时库的独立管理账户。

模型协议可选 `openai_chat`（默认，DeepSeek/Chat Completions SSE）或 `openai_responses`（OpenAI Responses SSE）。端点可填写基础 URL（如 `https://api.openai.com/v1`）或对应的完整 `/chat/completions`、`/responses` 路径。官方 `gpt-6.1-sol` 的工具调用使用 `openai_responses`。模型名、窗口大小、输出上限按实际供应商设置。没有自动使用平台上所有环境变量的能力；文件明确登记的秘密引用只在相应租户、用途内可解析。其他供应商通过 `core.ModelProvider` 适配，不宣称任意协议已兼容。

Responses 使用 `store:false`，本项目持久化私有 output 状态（含加密 reasoning）并按原顺序续接工具调用，不依赖远端 conversation。状态限定在同一模型配置 ID、端点和模型名内，切换配置时仅转入可见历史。公共消息和事件不输出此状态，摘要也不包含它；本地上下文预算保守计入状态字节，可能比模型实际 token 用量更早压缩。现有 MySQL JSON 列即可存储，无需修改数据库结构。模型检查给 Responses 最多 4096 输出 token，实际聊天使用配置的 `max_output_tokens`；该预算也包含 reasoning token。

主密钥是 Base64 编码的 32 字节随机数，必须持久保存并与数据库一起备份。它加密 API 管理的秘密和密钥签发重放结果。换主密钥不会自动重加密旧数据，不能每次重启重新生成。平台 Key、模型 Key 和主密钥不交给模型或通用脚本容器。环境中只有显式登记的 CLI 秘密可以进入 CLI 执行环境。

首次文件配置会登记成数据库资源版本；后续 API 版本优先。修改已登记资源的文件配置不会覆盖数据库。静态应用 Key 也是首次登记，重启不会复活已撤销或已过期的凭证；后续轮换应走凭证 API。部署参数、数据库和 bootstrap 引用仍由部署文件管理。

## 身份和三种用途凭证

P 是平台管理用途，管理租户和访问凭证；T 是租户配置用途，管理该租户模型、秘密、Agent、工具、计划与运维；A 是应用运行用途，用于 BFF/机器人服务提交和观察任务。它们是密钥用途，不是三套用户角色。

Principal 包含 tenant_id、稳定的 subject_type/subject_id 和预留 user_id；目前内置凭证映射为 application 主体，user_id 为空，不放凭证 ID。Agent / Binding 范围可以限制运行访问，nil 表示不限制，空数组表示没有该范围。配置管理需要不受范围限制的 T；A 无法靠猜 Operation ID 读取配置检查结果。

文件 AccessKey 未写 purpose 时保持 tenant_config 的兼容默认值。部署给网页 BFF 的密钥应显式使用 app_runtime，或由平台 API 签发。不要把 T 或 P Key 下发浏览器。

以下示例使用一个 shell 函数避免把 Key 放进 curl 参数列表；示例资源 ID 请替换成实际租户配置。命令会创建持久资源。

```bash
api() {
  local credential="$1" method="$2" path="$3" idem="$4" payload="${5:-}"
  local args=(-fsS -X "$method" "${CCLOW_URL:-http://127.0.0.1:8080}$path"
    -H @- -H 'Content-Type: application/json')
  [[ -z "$idem" ]] || args+=(-H "Idempotency-Key: $idem")
  [[ -z "$payload" ]] || args+=(--data-binary "$payload")
  printf 'Authorization: Bearer %s\n' "$credential" | curl "${args[@]}"
}

# 用 P 为已有 docs 租户签发 T。返回的 key 仅签发/幂等重放时提供，妥善保存。
api "$CCLOW_PLATFORM_KEY" POST /admin/v1/tenants/docs/access-keys issue-manager \
  '{"subject_id":"docs-manager","purpose":"tenant_config"}'
# 把签发值设到 CCLOW_TENANT_KEY 后，再签发受限 A。
api "$CCLOW_PLATFORM_KEY" POST /admin/v1/tenants/docs/access-keys issue-web \
  '{"subject_id":"docs-web","purpose":"app_runtime","allowed_agent_ids":["assistant"],"allowed_binding_ids":["web"]}'
```

凭证轮换使用 `/admin/v1/tenants/{tenant_id}/access-keys/{key_id}/rotations`，设置 grace_seconds；撤销使用 `/revocations`。轮换保持 subject_id 和范围。已登记的定时计划是稳定主体授权的持久自动化，撤销某个 Bearer Key 不会自动删除计划；停用租户或 Binding 会停止新工作。

## 模型、秘密和配置更新

```bash
api "$CCLOW_TENANT_KEY" POST /v1/config/secrets model-key-v1 \
  '{"id":"custom-model-key","purpose":"model","value":"replace-with-provider-key"}'
api "$CCLOW_TENANT_KEY" POST /v1/config/model-profiles custom-model-v1 \
  '{"id":"custom-model","protocol":"openai_chat","endpoint":"https://model.example.com/v1","api_key_env":"secret:custom-model-key","model_id":"your-model","context_window":64000,"max_output_tokens":4096}'
api "$CCLOW_TENANT_KEY" POST /v1/config/model-profiles/custom-model/checks check-model-v1 '{}'
```

秘密元数据只返回掩码、用途和版本；明文不会出现在 GET、版本历史、普通日志或模型诊断里。用途有 model、cli、mcp、retrieval、channel、webhook，引用不能跨租户或跨用途。禁用/删除秘密后新的调用失败；已启动的外部操作不能靠禁用秘密撤回。

PATCH 使用 application/merge-patch+json、当前 ETag 的 If-Match 和 Idempotency-Key。缺少 If-Match 返回 428，旧版本返回 412。null 删除可选字段，数组整体替换。相同主体、路径、幂等键和载荷重试返回已提交结果；复用键却改变载荷返回冲突。DELETE 受活跃依赖约束，避免删掉还被 Agent / 计划引用的资源。平台修改租户限额也使用同一套 CAS 约定。

模型、工具、Skill、执行环境等定义在 Run 接收时固定；后续修改影响新 Run。秘密值在实际调用时解析并记录版本 ID；会话历史和原始消息不因摘要或配置更新被删除。租户/Binding 停用是实时停止边界，配置提交与已有 Run 的取消意图在同一个事务提交。

## 应用运行、事件和输入文件

先 `POST /v1/conversations` 指定 binding_id 和可选 agent_id，再 `POST /v1/conversations/{id}/runs`，携带 source_request_id 和结构化 input。返回 202 表示已可靠接收，执行在后台进行。同会话严格串行；后续任务在真正获准运行前不会把输入混入前一个模型上下文。

用 `/v1/runs/{id}` 查询任务，或用会话 `/snapshot` 恢复页面。SSE 在 `/events/stream`，只有持久事实事件带 ID；模型 delta 是瞬态，不承诺重放。重连携带最后一个持久 Last-Event-ID；快照和最终消息是最终依据。反向代理要关闭 SSE 缓冲，配置足够长的空闲连接超时。断开网页连接不会取消任务，取消必须显式 POST `/cancellations`。

输入文件使用 `POST /v1/files` multipart 的 file 字段，最多 20 MiB。可以附 binding_id / agent_id 共享到对应作用域；否则只对上传主体和租户管理者可见。Run 输入中加入 `{"type":"file_ref","file_id":"file_..."}`。模型看到逻辑引用，不会自动把整个文件塞进上下文；工具在只读 `/inputs/{file_id}` 挂载读取，或使用 read_file 的 inputs/{file_id}。任务中动态生成的脚本直接写工作区，不需要提前上传。

上传先持久预留额度，再发布字节并标记 ready；被 429 拒绝的上传不会发布文件。若存储写入或确认中断，uploading 预留仍占额度，并出现在文件列表中；可携带相同幂等键、文件名和字节重传，也可明确删除预留。uploading 文件不能用于 Run 或下载，读取内容返回 409。每个会话累计计算已接纳历史和排队输入，最多 128 个不同文件；取消尚未接纳的排队任务会释放这部分会话额度。

文件在已被 Run 或未退休的计划引用时不能删除。产物是独立的不可变副本，通过 `/v1/artifacts/{id}/content` 鉴权下载，支持单段 Range。文件、输出日志、工作区和执行容器暂不自动清理；删除未引用的文件只是删除公开元数据，底层 blob 需要受控清理。

## CLI、Skill、MCP 和知识检索

执行环境用摘要固定镜像，非 root、只读根文件系统、资源上限、显式网络。自有 CLI 应预装在镜像里；登录态/配置仅从该租户受管理目录挂载，秘密环境变量逐项登记。默认 network=none，需要访问业务网络时显式选择隔离网络或 bridge，不支持 host。平台提供的环境限制不等同于业务授权；CLI 自己负责业务身份、权限、审批和幂等。

Agent 可调用 shell、read_file、write_file、edit_file、publish_artifact，处理复杂任务时自动生成脚本。进程工具使用已登记 argv 和 JSON Schema：JSON 从 stdin 输入，stdout 是单个 JSON 值；不经过额外 shell 拼接，校验输入和输出。大整数保留原始 JSON 精度。

Skill 为受管理的 SKILL.md 包，按内容哈希固定版本，先给模型名称/说明，再按需读取文件。API 新登记的 Skill 路径必须位于 data_root/tenant-resources/SHA256(tenant_id) 下，是存在且没有软链接的相对路径。GET/list 返回内容版本和文件清单，不返回宿主路径。显式 refresh 记录新快照，但不执行包里的脚本。

MCP 支持 Streamable HTTP 和本地持续容器 stdio，使用官方 Go SDK 协商协议。配置明确允许的工具、资源和提示词，每个模型步骤发现后固定声明；自动工具恢复不重放未知业务调用。MCP checks 只握手和发现，`/tools` 只读取最近成功缓存，版本改变时标记 stale。停用租户/Binding 后退休相关租户空闲连接；进行中的调用仍需核对结果。

知识库只接检索接口，不做上传、索引和文档站后台。HTTP 适配器 POST 注入 tenant_scope、source_ids、query、top_k、filters/cursor；返回 hits 数组，每项包含 source_id、document_id、title、snippet 和可选 URL。宿主校验来源范围并保留引用证据。其他检索后端实现 core.RetrievalProvider 即可。

## 长任务、恢复与 needs_attention

服务退出只停止本次计算，不等同于用户取消。租约失效后，其他工作进程接管同一持久 Run。模型流中断可能用新 attempt 重新生成；不会把未提交的残缺文本冒充最终回答，也不承诺模型请求和计费恰好一次。

工具先落意图，再准备任务，再提交启动授权。恢复时可以检查同一个 Docker 任务的 running/exited 状态并收集结果；如果某次调用已经授权启动却无法确认是否执行，不会自动创建一个新业务执行。Run 进入 needs_attention，保留会话顺序和未确认调用。

T 可以 `POST /v1/runs/{id}/resolutions`，带当前 Run ETag、幂等键、invocation_id、reason 和 action。confirm_result 提供已实际观察的结果，补齐一次 assistant/tool 配对；terminate 明确放弃未确认结果并终止剩余调用；authorize_retry 明确允许新的执行尝试，可能重复外部业务效果。后者保留逻辑 tool_call_id，使用全新的执行任务和产物身份。原工具结果未知的事实不会被抹掉。

处置返回的 Operation 表示管理决定已提交，Run 随后可能继续。暂停等待处置的时间不计入活跃执行预算，但模型步骤、重试和活跃时长不会因处置重置；已耗尽预算不能借重试续命。取消 needs_attention 只登记取消意图，不谎称外部操作已撤销。

## 定时计划

计划是持久配置，SQL 扫描到期时间，不依赖进程内存中的 timer 状态。支持五字段 Cron 与 interval，默认 Asia/Shanghai，使用 IANA 时区。Cron 不支持秒字段、描述符或在表达式内覆盖时区；DST 跳过不存在的当地时间。

```bash
api "$CCLOW_TENANT_KEY" POST /v1/schedules daily-v1 \
  '{"id":"daily","name":"每日文档摘要","enabled":true,"binding_id":"web","agent_id":"assistant","trigger":{"type":"cron","expression":"0 9 * * *"},"timezone":"Asia/Shanghai","conversation_policy":{"type":"independent"},"input_template":{"content":[{"type":"text","text":"检索昨日资料，生成摘要和引用。"}]},"misfire_policy":"coalesce","overlap_policy":"skip"}'
api "$CCLOW_TENANT_KEY" POST /v1/schedules/daily/firings manual-daily-v1 '{}'
```

independent 每次独立上下文，existing 指向既有会话并进入其队列。停机错过多个时间点时，coalesce 合并成一次，skip 留下跳过记录；不会无限补跑。queued、running 或 needs_attention 的上次任务都算重叠，按 skip 处理。自动容量不足会留下 skipped firing，不无限积压；手动触发返回冲突/429，且不消耗下一自动时间点。

计划定义与 firing、Run 接收使用事务和唯一键；多个调度进程不能为同一个自动时间点创建两个 Run。计划 ETag 同时包含定义版本和动态代数，定时推进可能让编辑页面的旧 ETag 失效。

## 飞书、Webhook 和可靠投递

飞书按私聊、群聊各一套上下文，明确 thread_id 单独上下文；普通 root_id 回复不自动分裂会话。当前接收文本事件，过滤机器人消息，群聊策略可设置只响应 @。支持明文/加密 challenge、签名和 app_id 绑定。同一个 Feishu app_id 只能属于一个 AI 租户；供应商签名不能绑定回调 URL，不能把同一应用身份跨租户复用。

标准 Webhook 入站使用 X-Cclow-Event-Id、X-Cclow-Timestamp、X-Cclow-Key-Id、X-Cclow-Signature。签名字节为 `cclow-ingress-v1\n + timestamp + \n + binding_id + \n + event_id + \n + raw_body`，HMAC-SHA256 后加 v1= 前缀。这里的 \n 是真实换行字节，原始请求体必须原样参与计算。默认时间窗口 300 秒；语义消息 ID 与协议 event ID 都做事务去重。

结果投递与 Agent Run 分开。任务结束/暂停事实与 outbox 同事务提交，再由独立发送者投递。出站 Webhook 的签名字节为 timestamp + '.' + event_id + '.' + raw_body，与入站格式不同。接收端必须用稳定 event ID 幂等处理：网络中断可能已经送达但本地未获确认，投递只保证可重试，不能保证接收端业务只执行一次。

飞书长回复按 UTF-8 安全分段，每段有稳定 UUID，已确认进度落库；失败后从未确认段继续。飞书远端去重窗口有限，长时间后人工重投仍可能重复。`/v1/deliveries`、`/{id}/attempts` 和 `/{id}/redeliveries` 可观察和重投已有结果，不会重跑 Agent。主动重投一个已完成事件会从第一段开始。

## 检查、容量和部署

资源 checks / Skill refresh 使用独立持久 Operation，不创建聊天 Run。检查可取消，租约过期最多恢复三次；模型连通检查可能重复计费。环境检查去掉 CLI 挂载/秘密并执行固定最小探测；它不证明真实 CLI 已安装且业务授权可用。知识检查只读检索一条，飞书只拿 token，Webhook 只校验配置，不向聊天发送测试消息。

全局容量由 MySQL 事务协调：默认 20 个活跃 Run、1000 个 queued Run、1024 个 ready/uploading 输入文件、100 个未退休计划、100 个未结束检查和 2 个活跃检查。租户继承平台限制，P 可收紧。`max_active` 只控制本进程工作池，不能突破数据库中的共享上限。429 带 Retry-After；已成功接收的幂等重试不因队列后来满了而失败。环境默认天花板为 4096 MiB、8000 mCPU、512 PID、86400 秒，可收紧。`min_interval_seconds` 只限制 interval；Cron 维持日历语义。

可按 `deploy/cclow.service` 部署 Linux 二进制。建立专用服务用户、数据目录和 Docker socket 访问权限，数据目录必须在 Docker Engine 同一主机且路径一致；远端 Docker daemon 不能直接使用本机目录挂载。镜像需要 Python3 和自己的 CLI，部署时提前拉取摘要固定镜像。多进程使用相同 MySQL、主密钥、配置引用及可访问的执行数据根目录；这仍是一个小规模共享执行环境方案，不是跨机器容器调度器。

生产部署在网关终止 TLS，保护平台入口和运维指标；配置精确 cors_origins，只允许需要的 Origin、方法和头，不支持通配符 Cookie。推荐浏览器连接自己的 BFF，BFF 持 A Key。公开 healthz、readyz 只给最小状态，metrics 必须使用 P Key。指标只聚合状态数量，不放租户 ID、提示词、秘密或业务载荷。

数据库、主密钥和 data_root 需要一致备份；只备数据库无法还原文件/工作区，只备主密钥也无法还原状态。自动迁移目前是创建缺失表，后续修改既有列需要显式迁移策略；先在备份副本验收升级。磁盘保留和清理是运维动作，清理前核对活跃、needs_attention、计划和产物引用。

## 验证记录和扩展接口

`scripts/acceptance.sh` 强制提供真实 MySQL DSN、Docker socket 和摘要固定镜像，运行未缓存 race 全量测试、vet 和 host 构建。测试按随机库隔离并只删除自身创建的库；不会触碰现有项目数据库。GitHub Actions 使用 MySQL 8.4 与 Docker 运行相同脚本。未提供这些变量时普通 go test 会跳过相应集成测试，因此不能用一次无依赖的 go test 冒充完整验收。

已用真实 MySQL、真实 Hertz TCP、真实 Docker 验证持久化、跨租户隔离、同会话 FIFO、三租户二十任务共享容量、取消、重启/租约接管、Docker 工具恢复、未知执行处置、计划竞争、输入文件引用竞态和 outbox。模型、远程/本地 MCP、知识源和飞书使用受控协议服务验证；没有调用真实 DeepSeek、公司知识库、公司 MCP 或真实飞书聊天。上线前需要使用各应用自己的凭证完成实际供应商联调和部署网络验证。

可替换 core.ModelProvider、core.RetrievalProvider、core.IdentityResolver / PurposeIdentityResolver、core.SecretResolver 和 ToolExecutor/ToolCatalog；渠道适配只负责验证、上下文映射与交付，不复制 Agent Loop。核心无外部 Agent Loop 框架，Hertz 只承担 HTTP，调度器只负责时间点，MySQL 是状态和恢复依据。
