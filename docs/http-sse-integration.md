# 上游应用接入：HTTP API + SSE

本服务的标准运行时接入方式是 **HTTP 命令/查询 + SSE 事件订阅**。文字问答、长任务、巡检工作台都使用这套接口。飞书和 Webhook 是独立渠道适配器，也会创建持久 Run；不要求网页端使用相同的供应商协议。

目前未开放应用 WebSocket 接口。未来如需实时语音或频繁双向交互，可复用 `core.Event` / `core.Delta` 和 Runtime 增加传输适配，不改变任务、会话和权限模型。

## 最小接入流程

1. 用应用运行时 Key 调用 `/v1/info` 和 `/v1/catalog/agents`，确认能力与允许使用的 Agent/Binding。
2. 创建会话，固定项目、Binding 和 Agent。业务方保存 `conversation_id`，后续消息复用它。
3. 获取会话快照，渲染消息和待执行任务，记住 `last_event_id`。
4. 从该边界打开 SSE，并通过 HTTP 提交 Run。订阅与提交可在各自连接上并行。
5. 将 delta 显示为临时文本；用 `message.committed` 的完整消息替换临时文本，按 `run_id` 更新任务状态。
6. 断线后恢复快照/事件。需要取消任务时明确调用取消接口。

项目是租户隔离边界，一个项目有多个 Agent。Key 决定项目、稳定服务主体和允许的 Agent；Binding 是固定 Agent 的接入路由。可信身份适配器还可注入 user_id，形成独立用户资源范围。请求体不能改变身份。应用凭证只访问 C 端，管理员凭证只访问 B 端；内核不提供最终用户登录/RBAC。

## 常用接口

以下是运行时最小集合；C 端共有 30 项运行操作，完整定义见 [运行时说明](api/runtime.md) 和 [运行时 OpenAPI](api/runtime.json)。管理接口使用独立的 `/admin/v1/*` 契约，不在 C 端调用。

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/v1/info` | API/事件版本、能力和限额 |
| GET | `/v1/catalog/agents` | 当前凭证允许的 Agent 与 Binding |
| POST | `/v1/conversations` | 创建会话 |
| GET | `/v1/conversations/{id}/snapshot` | 一致性快照及事件边界 |
| GET | `/v1/conversations/{id}/messages` | 分页历史消息 |
| POST | `/v1/conversations/{id}/runs` | 持久接收任务，返回 202 与 Run |
| GET | `/v1/runs/{id}` | 查询任务状态 |
| POST | `/v1/runs/{id}/cancellations` | 显式请求取消 |
| GET | `/v1/conversations/{id}/events` | 分页补取持久事件 |
| GET | `/v1/conversations/{id}/events/stream` | 历史重放与实时 SSE |

所有业务请求携带 `Authorization: Bearer <key>`。POST 需要 `Idempotency-Key`；重试必须复用同一键和相同请求体，避免网络超时后重复提交。幂等键不代表所有外部业务操作都恰好执行一次。管理配置使用 B 端管理员凭证和 `If-Match`，详见 [部署指南](operations.md)。

## 可运行的 curl 示例

需要 Bash、curl 和 jq。先通过现有方式设置 `CCLOW_APP_KEY`；示例不打印 Key，也不把 Key 放入 curl 进程参数或 URL。项目必须已有可用模型、Agent 和 API Binding。

```bash
: "${CCLOW_APP_KEY:?请先设置应用运行时 Key}"
base="${CCLOW_URL:-http://127.0.0.1:8080}"
binding="${CCLOW_BINDING_ID:-web}"
request_id="sse-demo-$(date +%s)-$RANDOM"

api() {
  local method="$1" path="$2" key="${3:-}" payload="${4:-}"
  local args=(-sS --fail-with-body -X "$method" -H @-)
  if [[ -n "$key" ]]; then args+=(-H "Idempotency-Key: $key"); fi
  if [[ -n "$payload" ]]; then
    args+=(-H 'Content-Type: application/json' --data-binary "$payload")
  fi
  printf 'Authorization: Bearer %s\n' "$CCLOW_APP_KEY" |
    curl "${args[@]}" "$base$path"
}

api GET /v1/info | jq .
api GET /v1/catalog/agents | jq .

conversation_id="$(api POST /v1/conversations "$request_id-conv" \
  "$(jq -nc --arg b "$binding" '{binding_id:$b}')" | jq -er .id)"
cursor="$(api GET "/v1/conversations/$conversation_id/snapshot" | jq -er .last_event_id)"
payload="$(jq -nc --arg id "$request_id" \
  '{source_request_id:$id,input:{content:[{type:"text",text:"请回复：服务已连接"}]}}')"
run_id="$(api POST "/v1/conversations/$conversation_id/runs" "$request_id-run" "$payload" | jq -er .id)"
printf 'conversation=%s run=%s\n' "$conversation_id" "$run_id"

# 持续订阅。任务完成后连接仍保持，可用 Ctrl+C 结束观察。
printf 'Authorization: Bearer %s\n' "$CCLOW_APP_KEY" |
  curl -sS --fail-with-body -N -H @- \
    -H 'Accept: text/event-stream' -H "Last-Event-ID: $cursor" \
    "$base/v1/conversations/$conversation_id/events/stream"
```

这里的 curl 只演示读取，不自动记录新游标。重新执行时，须把 `cursor` 更新为最后成功处理的持久事件 ID，或重新取快照后渲染快照并订阅其边界。`-N` 关闭 curl 输出缓冲。使用 ngrok 免费访问提示页时，可为上述 curl 请求额外加 `-H 'ngrok-skip-browser-warning: true'`；它不能代替 Bearer 鉴权。

查询和取消在结束观察后执行，或使用持有相同变量的另一个终端：

```bash
api GET "/v1/runs/$run_id" | jq .
api POST "/v1/runs/$run_id/cancellations" "$request_id-cancel" '{}' | jq .
```

取消是请求，可能经历 `canceling`；工具结果不明确时可能保留 `needs_attention`。取消不保证撤回已经发生的业务操作。

## SSE 帧和事件载荷

响应为 `Content-Type: text/event-stream`、UTF-8、空行分帧。持久事件的 SSE `event` 等于 JSON `type`，SSE `id` 等于 JSON `id`：

```text
id: conv_example:8
event: message.committed
data: {"schema_version":1,"id":"conv_example:8","type":"message.committed","tenant_id":"docs","conversation_id":"conv_example","run_id":"run_example","seq":"8","occurred_at":"2026-11-26T06:00:00Z","data":{"id":"msg_example","conversation_id":"conv_example","run_id":"run_example","role":"assistant","seq":"8","content":[{"type":"text","text":"完整回答"}],"created_at":"2026-11-26T06:00:00Z"}}

```

上例中的 `data` 内层直接是 Message，不要再多解一层事件对象。`seq` 是十进制字符串，比较时使用整数安全类型，例如 JavaScript BigInt；不要转换成 Number。

| 事件 | 持久 ID | JSON data 含义 |
|---|---|---|
| `stream.ready` | 无 | `conversation_id`、起始 `after_event_id`，不推进游标 |
| `assistant.delta` | 无 | `message_id`、`run_id`、`attempt_id`、`delta_index`、`text` 等直接字段 |
| `message.committed` | 有 | Event 信封，内层 `data` 是完整 Message，包括用户、助手和工具消息 |
| `run.queued` / `run.started` / `run.status_changed` | 有 | Event 信封；内层为状态变更信息 |
| `run.completed` / `run.failed` / `run.canceled` / `run.needs_attention` | 有 | Event 信封；内层包含 status、最终消息 ID、error 等 |
| `input.admitted` | 有 | 输入正式进入模型历史 |
| `tool.invocation_started` / `tool.invocation_finished` | 有 | 工具调用标识、工具名；完成事件包含结果 |
| `context.compacted` | 有 | 压缩检查点及覆盖范围 |
| `conversation.updated` / `run.resolved` / `delivery.status_changed` | 有 | 会话修改、异常处置、结果投递状态 |
| `stream.error` | 无 | `{"code":"RECONNECT_REQUIRED"}`，需重连，不代表任务失败 |

新增事件类型可以向后兼容加入，消费者应忽略不认识的类型。详见 OpenAPI SSE 操作的 `x-sse` 扩展和 `Event`、`AssistantDelta`、`StreamReady`、`StreamError` Schema。

## 断线恢复与去重

**恢复界面**：取快照并应用消息/待执行任务，再从快照的 `last_event_id` 打开订阅。历史消息超出快照数量时，用 `/messages` 补齐。快照边界之后的事实会被重放，不因快照与订阅之间存在时间间隔而遗漏。

**消费完整事件**：从自己的最后成功处理位置续订，按事件 ID 去重；仅在业务处理成功后更新持久游标。不要把新快照边界当成“所有中间事件都已处理”，否则会跳过未消费事件。是否持久化游标由上游应用决定。

两种游标写法等价，位置为排他边界：

- 请求头 `Last-Event-ID: conv_example:8`。
- 查询参数 `after_event_id=conv_example:8`；两者同时提供必须完全一致。

游标属于其他会话、格式错误或超出已有历史时返回 400 `INVALID_EVENT_CURSOR`。事件请求仍需要鉴权；知道会话 ID 和游标不能跨租户读取。

delta 没有持久 ID，不能将上一帧的 ID 套给它。浏览器原生 EventSource 的 `lastEventId` 可能沿用先前值，不能单凭这个属性把 delta 认成持久事件；应结合事件类型及信封判断。运行时客户端可通过 fetch + 原始帧解析器处理显式 ID，并携带 Authorization；管理控制台通过自己的 B 端 Cookie 会话订阅。

delta 按 `(message_id, attempt_id, delta_index)` 去重；attempt 改变时替换旧临时内容。发现缺口后等待完整提交消息或快照，不把残缺拼接当成最终回答。重连不保证补发断线期间的字符片段，但可以恢复已提交的完整结果。模型重试也可能改变最终文本。

## 重连、释放和部署

- 网络断开、HTTP 408/429/5xx、`stream.error`：退避重试；上游可遵守 429 的 `Retry-After`。控制台采用 1/2/4/8/10 秒封顶退避，连接稳定至少 10 秒才重置。
- HTTP 其他 4xx：停止自动重试，检查凭证、作用域、会话和游标。控制台在修改连接或手动重新载入后恢复。
- 解析/消费回调失败时取消底层 reader；页面切换时 AbortController 终止旧请求。只 releaseLock 不会关闭网络订阅。
- 持久事件按会话排序；瞬态 delta 与事实事件之间不承诺全局排序。`message.committed` 覆盖该消息的临时文本。
- SSE 是会话级连接，一个 Run 完成后不会自动关闭；需要结束观察时主动取消读取。取消读取不会取消持久 Run。
- 服务每 10 秒重新校验凭证和资源访问，过期发 `AUTHENTICATION_EXPIRED` 后关闭；重新认证再重连，不要重提业务输入。
- 服务约每 10 秒发送注释心跳，客户端忽略注释。代理读取超时应留出心跳余量，禁用响应缓冲和缓存，确认不会因压缩聚合而延迟推送。长任务允许客户端断线后回来继续查看。

Nginx 示例，按部署补充 TLS、上游和访问控制：

```nginx
location ~ ^/v1/conversations/[^/]+/events/stream$ {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_cache off;
    gzip off;
    proxy_read_timeout 60s;
}
```

浏览器跨 Origin 接入仍需配置 `cors_origins` 白名单，并允许 Authorization、Last-Event-ID 等头。优先使用同源网关；HTTP/2 可避免 HTTP/1.1 下浏览器较小的每域连接数限制。

协议解析参考 [HTML Server-sent events 标准](https://html.spec.whatwg.org/multipage/server-sent-events.html)，客户端使用的是原始帧解析器，不是完整 EventSource 实现。
