# 飞书机器人即时反馈

新版本对长连接和 HTTP 回调自动启用即时反馈，无需修改 Agent 提示词、安装 Skill 或配置 CLI。

1. 用户发来一条有效消息后，服务持久化任务，随后在原消息添加飞书 `Typing`（正在输入）表情。默认约 100ms 轮询后开始发送，实际显示时间还取决于网络和飞书限流。
2. 表情权限不足时，机器人用原消息回复“收到，正在处理…”，话题仍在原话题内回复。文字回执保留在聊天中。
3. 任务完成、失败、取消或需要人工处理时，撤销已添加的表情，正式结果走原有可靠投递通道。表情清理与答案发送相互独立，可能先后到达。

这只是处理状态，不额外调用模型，也不写入模型的会话历史。群聊默认仍需 @ 机器人；被忽略的消息不会触发反馈。定时任务主动推送、普通 Web/API 请求没有用户原消息，不发这类回执。

## 飞书开放平台设置

在机器人应用的「权限管理」中开通“发送、删除消息表情回复” `im:message.reactions:write_only`，发布新版本使权限生效。已有覆盖消息读写权限的应用可能不需要单独补充该项。正常结果回复仍需要发消息权限。

建议同时开通“获取消息表情回复” `im:message.reactions:read`：服务在飞书已创建表情、但本地还未存下 reaction_id 时崩溃，需要查询并找回本应用的表情才能撤销。查询只匹配当前应用和 Typing 表情，不操作其他机器人或用户的表情。未开该项不影响正常创建/撤销；异常恢复遇到权限不足会保留失败记录供排查。

官方协议：[添加表情](https://open.feishu.cn/document/server-docs/im-v1/message-reaction/create)、[删除表情](https://open.feishu.cn/document/server-docs/im-v1/message-reaction/delete)、[查询表情](https://open.feishu.cn/document/server-docs/im-v1/message-reaction/list)。

## 后台排查与可靠性

运行记录中的 deliveries 使用 `event_type` 区分：

| event_type | 作用 |
| --- | --- |
| `channel.feishu.received` | 接收回执，remote_ids 为表情 ID 或降级文字消息 ID |
| `channel.feishu.feedback_finished` | 清理处理中表情 |
| `run.completed` / `run.failed` / `run.canceled` / `run.needs_attention` | 正式结果或状态投递 |

飞书接入页的“回复已送达”只统计正式结果，不能用回执成功来证明答案成功。回执与任务在同一 MySQL 事务入库，消息重推只产生一次回执；工作进程使用租约，重启后恢复。平台不会把回执手动重投放大为重复的处理中提示。

回执单次最多 4 秒，最多两次尝试；超过 30 秒不再补发新回执，避免恢复服务后刷出旧的处理中提示。清理最多六次尝试。限流、网络不确定和令牌过期会按策略重试；回执失败不会使 Agent 任务失败。正式结果只等待本任务的回执尝试结束，不等待其他消息的回执或清理重试。若表情权限被撤销、消息被删除或飞书长时间不可用，清理可能无法完成，后台保留对应错误。
