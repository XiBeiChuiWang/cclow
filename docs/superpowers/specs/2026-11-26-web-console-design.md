# Web 控制台设计

用户选择：中文、React + TypeScript + Vite；聊天与后台配置均实现，细节由实现者决定，直接执行。

## 目的和范围

让现有 Agent 核心能直接在浏览器使用和配置。保留 Go / Hertz / MySQL 单体，不新增业务服务和账号体系。

- 聊天：选择 Agent / API Binding、新建会话、会话列表与检索、历史消息、流式回答、工具执行记录、任务状态、停止任务。
- 配置：应用概览，模型端点 / API Key、Agent / 上下文策略、渠道、执行环境 / CLI / 进程工具、Skill、MCP、知识检索、Webhook 输出、Secret、定时任务。
- 平台：使用平台 Key 查看 / 创建 / 修改租户，签发租户配置 Key 或应用 Key；不能用平台 Key 冒充租户调用接口。
- 连接：支持多个浏览器工作空间；每个连接分开配置租户 ID、应用 Key、配置 Key、可选平台 Key。默认密钥仅放内存，主动选择后可保存到当前标签页的 sessionStorage；不写 localStorage、URL、构建产物或源码。

## 架构选择

1. 选择 React + TypeScript + Vite，代码位于 `web/`；开发时 Vite 同源代理 Go API，生产构建由 Hertz 托管。用户已选择推荐方案并委托细节。
2. 考虑过原生 HTML/JS：依赖少，但聊天与多种配置的状态管理较难维护。
3. 考虑过独立全栈前端服务：当前已有完整 Go API，没有引入另一个服务的必要。

继续在用户当前打开的 `codex/agent-core` 分支实现，避免再把实现放到用户看不到的工作目录；不合并 master，不部署到公共托管平台。

## 页面与交互

- 桌面左侧导航，顶部当前应用 / 服务连接状态；移动端折叠导航。
- 聊天页居中内容区、底部输入框；未连接显示连接入口，空会话显示引导；不展示伪造的消息、统计或连接状态。
- 配置使用表格 + 表单侧栏。模型、Agent、渠道等常用字段中文表单；数组、对象、JSON Schema 等复杂配置使用有说明的 JSON 输入。
- 模型表单允许直接填写 API Key：先保存为 purpose=model 的托管 Secret，再将 `secret:<id>` 写入模型配置。编辑时不回显密钥，留空保留原引用；Secret 保存成功但模型保存失败时明确提示。
- 读取所有分页；记录为空、鉴权失败、请求失败、加载中、保存成功、版本冲突均有清楚反馈。
- 删除和任务立即触发使用确认交互；编辑提交携带读取时的版本，冲突时保留草稿并提示重新加载，不静默覆盖。
- 常规正文 16px、表单标签至少 14px；键盘可达，输入具有关联标签；浅色克制布局，主色蓝紫。

## API 与状态

- 复用现有标准 API；新增页面路由不计入业务 API 的 131 项契约。
- 请求始终使用 Authorization Bearer；写请求生成独立 Idempotency-Key；PATCH 使用 application/merge-patch+json 和 If-Match。
- Key 的用途保持现有 platform / tenant_config / app_runtime。配置 Key 可以用于本租户聊天，应用 Key 不调用配置接口。
- SSE 使用带 Authorization 的 fetch 流；解析跨 chunk 的 UTF-8、LF/CRLF、多行 data；持久事件 ID 用于重连，瞬时 delta 不覆盖持久消息。
- 首次载入 / 重连通过快照及分页消息恢复；临时 delta 按 attempt/message/index 去重，最终消息替代临时内容。
- 切换工作空间、Key、会话时取消旧请求和订阅，清除旧页面数据；旧请求不得回写新租户。
- 配置表单根据 OpenAPI write schema 提取可写字段，不提交 version / tenant_id 等响应元数据。

## 部署与验证

- `npm --prefix web ci`、`npm --prefix web test`、`npm --prefix web run build`。
- Go 可在有 `web/dist` 时同源托管 `/` 与 `/assets/*`；未构建时 API 仍正常，不吞掉未知 `/v1/*` 的 JSON 404。
- 增加同源 Origin 识别，保留对不同 Origin 的现有白名单限制，并测试恶意 Origin。
- 对 API 鉴权 / CAS、SSE 解析与重放、租户切换、模型密钥表单做自动化验证；浏览器验证聊天 / 配置桌面和移动布局。
- 使用现有 Docker MySQL 做 Go 集成验证。模型和飞书没有真实凭证时不声称已完成真实供应商联调。
