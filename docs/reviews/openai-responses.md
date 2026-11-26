# OpenAI Responses / GPT-6.1 Sol 验证记录

日期：2026-11-26。审查范围：`ed68aaf..f9fb38f`。独立只读审查：`responses_review`，Critical / Important / Minor 均为 0，独立运行 model/config/context 测试通过，无搁置判断项。

实现 `openai_responses` 协议，保留 DeepSeek `openai_chat`。Responses 使用 `store:false` 和 `max_output_tokens`，完整完成事件才授权工具调用；输出项顺序及 call_id 作为私有消息状态持久化，配置切换时不转发旧状态。没有数据库结构迁移或新增依赖。

## 自动验证

- HTTP 端点/参数与配置协议测试首先失败，确认错误来自旧 `/chat/completions`、`max_tokens` 和协议校验，再实现 Responses。
- 私有上下文投影、MySQL 重开连接后工具状态恢复、reasoning 检查预算均观察到预期失败后修复。MySQL JSON 会规范化空格，持久化测试按解码值判断。
- 控制台 Responses 选择测试先失败，再增加选项；全部 31 个前端测试、TypeScript 与 Vite 生产构建通过。
- `scripts/acceptance.sh` 在真实 MySQL 8.4 / Docker 下通过：未缓存 race 全包测试、vet、Go 构建。
- 覆盖工具往返、有序 reasoning、配置切换、未知/重复/无效调用、截断与失败、错误脱敏、取消、公开消息/事件不包含私有状态。

## 本机与官方接口验证

已部署本机预览服务，`readyz` 200；公网预览也返回 200 并提供包含 Responses 的新构建。现有 `openai` 模型保留原托管 Secret，改为官方 `https://api.openai.com/v1` 的 `gpt-6.1-sol`；`assistant` 已由用户切换到 `openai`，保留该绑定。

通过服务自带异步检查调用官方模型：普通检查成功；`probe:tool_call` 成功，`tool_call_observed:true`，未执行业务工具。再经真实任务 API 创建「GPT-6.1 Sol 连接验证」会话，提交「请只回复 OK。」，任务 succeeded，持久化回答为 OK。浏览器加载新版控制台，已核对协议、模型名、预算、绑定和实际回答。截图保存在本机忽略目录 `data/tunnel-preview/sol-config.png`、`sol-chat.png`。

边界：官方工具声明检查不代表已验证任意业务 CLI/MCP；其执行与恢复仍由本项目的集成验收覆盖。现有失败任务保留原记录，新任务使用新模型配置。主密钥与模型 Key 均未修改或输出。
