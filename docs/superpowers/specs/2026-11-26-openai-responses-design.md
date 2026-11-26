# OpenAI Responses 与 GPT-6.1 Sol

用户已选定官方 `gpt-6.1-sol`，并授权按现有项目直接实现细节。目标是从控制台配置模型后，现有 Agent 能流式回答、执行本地工具、继续回答，并在服务重启后恢复上下文。

## 方案

保留 `openai_chat` 给 DeepSeek 和兼容服务，增加 `openai_responses`，使用同一 `ModelProvider.Generate` 接口。仅替换模型名无法满足官方 GPT-6.1 Sol 的工具调用要求；改用完整上层 Agent SDK 会替换现有执行与状态体系，因此不采用。

Responses 请求使用 `/responses`、`max_output_tokens`、`store:false` 和函数工具。应用保管完整历史，不使用远端 conversation 或 previous_response_id。普通参数支持 `reasoning:{effort:"medium"}`，禁止覆盖输入、工具和状态控制参数。函数 schema 保留现有可选字段语义，发送 `strict:false`。

完成事件中的有序 output（含加密 reasoning、消息与函数调用）作为不透明 ModelState 保存在消息的内部持久化 JSON 中。公共消息、事件、诊断和摘要不暴露该状态。只有模型配置 ID、模型名、端点相同时才重放；换配置时回退到可见消息与函数调用。保留工具 call_id，工具结果使用 function_call_output。上下文预算保守计入状态字节，摘要仅含可见历史。无数据库结构迁移。

只有完整 `response.completed` 才可提交；截断、失败、缺少完成事件、无效/未知/重复工具调用均失败且不执行工具。文本增量照常输出，私有 reasoning 不发给浏览器。保留现有超时、取消、凭证解析、租户边界及错误脱敏。连接检查给 reasoning 留出适当输出预算。

## 控制台与验收

模型协议选择增加 Responses，展示官方 GPT-6.1 Sol 填写说明。端点 `https://api.openai.com/v1`，建议初始应用预算 128000、输出 16384、超时 120 秒、reasoning medium；这些是本应用起步设置，不是模型能力上限。用户自行在密码框填写 Key。

本次不添加厂商托管工具、远端状态管理、多 Agent、图片输入或用户认证。用真实本地 HTTP 服务验证协议、工具往返、错误与取消，用 MySQL 验证恢复与隐私，运行现有完整验收。没有用户模型凭证时不宣称已验证官方账号实际调用。

官方依据：
- https://developers.openai.com/api/docs/models/gpt-6.1-sol
- https://developers.openai.com/api/docs/guides/reasoning
- https://developers.openai.com/api/docs/guides/function-calling
