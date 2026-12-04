# HTTP 和 SSE 接入

业务浏览器连接自己的业务后端。业务后端先验证用户身份，再向 Agent Core 发送应用凭证和已验证的 `X-User-ID`。服务到服务的自主请求可省略用户标识。同一个人的历史还受项目和稳定应用 ID 约束。密钥轮换时按同一个应用 ID 签发新密钥。

## 最小请求

本地启动 `--demo` 后，演示 Key 可从 `.local/demo-api-key` 读取。业务环境由平台管理员创建应用凭证。以下示例复用 `$agent_url`、`$app_key` 和同一个 `$user_id`，凭证保存在业务后端。

```sh
agent_url=http://127.0.0.1:18080
app_key="$(cat .local/demo-api-key)"
user_id=example-user

curl -sS "$agent_url/v1/conversations" \
  -H "Authorization: Bearer $app_key" -H "X-User-ID: $user_id" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: demo-conversation-1' \
  -d '{"agent_id":"assistant","external_context_key":"my-chat"}'
```

将响应中的 `conversation_id` 和 `event_cursor` 写入业务会话记录。每次提交新任务使用新的幂等键；调用超时或连接中断后重试原任务时复用原键和请求体。

```sh
curl -sS "$agent_url/v1/conversations/$conversation_id/runs" \
  -H "Authorization: Bearer $app_key" -H "X-User-ID: $user_id" \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: demo-task-1' \
  -d '{"input":{"text":"你好"}}'

curl -NsS "$agent_url/v1/conversations/$conversation_id/events" \
  -H "Authorization: Bearer $app_key" -H "X-User-ID: $user_id" \
  -H "Last-Event-ID: $event_cursor"
```

业务后端按 SSE 帧读取上游，将业务所需的数据流式转发给浏览器。收到带 `id` 的持久事件后，保存游标；断线时用最后成功消费的 `id` 订阅。首次进入已有聊天时，先读取会话快照并按 `last_message_seq` 查询历史，再从快照的 `event_cursor` 订阅。

| 事件 | 客户端处理 |
| --- | --- |
| `stream.ready` / `stream.heartbeat` | 观察上游连接，使用最近已消费的持久游标重连。 |
| `assistant.text_delta` | 按任务 ID 和尝试 ID 展示临时文字。事件无 SSE ID。尝试 ID 变化时重建草稿。 |
| `message.committed` | 按消息序号更新正式历史，使用消息接口或 Run 结果获取正文。 |
| `run.status_changed` | 根据状态更新队列、等待人工确认或终态。终态以持久结果替换草稿。 |
| `tool.status_changed` / `tool.resolved` / `context.compacted` | 展示工具和压缩进度。 |

取消用 `POST /v1/runs/{id}/cancel`。SSE 客户端断开后任务继续执行。使用 `POST /v1/conversations/{id}/compactions` 排入手动压缩任务，通过返回的 `operation_id` 查询结果。

## 文件

以 multipart 字段 `file` 上传至 `POST /v1/conversations/{id}/files`，提交任务时引用返回的 `file_id`。附件模式可指定 `model`、`workspace` 或 `both`。空模式的图像和 PDF 会进入可用的模型输入及工作区，其他文件进入工作区。通过 `GET /v1/files/{id}/content` 获取会话附件或产物；让业务后端在校验用户权限后转发下载内容。
