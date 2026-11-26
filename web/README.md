# cclow Web 控制台

中文聊天工作空间与配置中心，直接使用现有 Go API。需要 Node.js 22.12+（推荐 24 LTS）、Go 和 MySQL。

## 构建后由 Go 托管

在仓库根目录运行：

```sh
npm --prefix web ci
npm --prefix web test
npm --prefix web run build
set -a
source .env
set +a
go run ./cmd/cclow -config config.local.json
```

打开 `http://127.0.0.1:8080/`；配置中心为 `http://127.0.0.1:8080/#/settings/overview`。`.env` 和 `config.local.json` 是本地文件，不应提交。初次后端配置与密钥生成见根目录 README；保留原 master key，不能每次重启重新生成。

Go 默认读取工作目录下的 `web/dist`。分发二进制时同时分发该目录；也可用 `CCLOW_WEB_DIR=/absolute/path/to/dist` 指定。生产环境无需额外 Node 进程。前端未构建时根页面返回 `WEB_NOT_BUILT`，API 仍可使用；未知 API 保持 JSON 404，不返回首页。

## 前端开发

先把 Go 服务启动在 127.0.0.1:8080，再运行 `npm --prefix web run dev`，打开 `http://127.0.0.1:5173`。服务地址留空时通过 Vite 同源代理访问 Go。Go 改端口时同步修改 `vite.config.ts`。

如果页面直接访问不同 Origin 的 API，须把页面 Origin 加入 Go 的 `cors_origins` 白名单。反向代理终止 HTTPS 时同样配置外部页面 Origin。

通过 ngrok 访问时，免费端点的访问提示页也可能拦截浏览器的 API 请求。控制台会对 ngrok 域名下的接口、SSE 和就绪检查添加 `ngrok-skip-browser-warning`；继续使用 Bearer 鉴权，不依赖 Cookie。Go 的预检响应允许此请求头，页面 Origin 仍须符合原来的同源或精确白名单规则。新版本发布后刷新页面以加载最新构建。其他代理返回非 JSON 内容时，页面提示检查服务地址或访问代理，不再直接展示 JSON 解析异常。

## 首次连接

点击「连接设置」，填写应用 ID 和相应用途的 Key：

- 租户配置 Key：管理当前应用，也可聊天。
- 应用 Key：聊天与任务查询；留空时聊天使用配置 Key。
- 平台 Key：展开「平台管理」填写，用于租户及访问 Key 管理，不能代替租户 Key。

「测试连接」验证服务和填写的 Key，并核对配置 Key 与应用 ID。Key 默认只在内存，刷新后需重填；主动勾选后才存入当前标签页的 sessionStorage。页面不将 Key 写入 localStorage、URL 或构建输出。多个连接可在左侧切换，切换时旧请求和订阅会被取消。

模型表单直接填写 API Key 会先创建新的 purpose=model 加密 Secret，再保存 `secret:ID` 引用；不会直接改写旧 Secret，避免影响共享它的其他模型。编辑留空保留已有密钥，也可填现有 Secret 或启动配置允许的环境变量引用。Secret 保存成功但模型失败时，页面明确显示已保存的引用并保留草稿，已有模型继续使用原密钥。Secret 明文不回显，确认无引用后可在密钥管理中清理旧条目。

## 页面能力

### 使用 OpenAI 官方 GPT-6.1 Sol

模型服务添加或编辑：资源 ID `openai`、接口协议 `openai_responses`、服务端点 `https://api.openai.com/v1`、模型名称 `gpt-6.1-sol`。建议起步的应用预算：上下文 `128000`、最大输出 `16384`、超时 `120` 秒，模型参数 `{"reasoning":{"effort":"medium"}}`。这是应用预算，不是模型能力上限。API Key 在密码框输入；编辑已有模型时留空可保留现有密钥引用。

再进入 Agent 配置，编辑所用 Agent（如 `assistant`），把「模型配置 ID」设为 `openai` 并保存，然后提交新任务。创建模型本身不会自动替换 Agent 绑定。若出现 `model credential reference is unset`，先检查 Agent 实际绑定的模型及其密钥引用；原始环境变量引用要求该变量确实已设置，托管 Secret 则要求存在且用途为 model。

GPT-6.1 Sol 工具调用使用 Responses 协议；DeepSeek 等 Chat Completions 服务继续选 `openai_chat`。Responses 的私有续接状态随会话保存在服务端，不展示给浏览器，也不传给摘要模型。

- 聊天：会话与历史、Agent / Binding 选择、Markdown、代码块、工具记录、流式回答与重连、停止任务。刷新后可重新选择会话继续，需要先配置可用模型和 API 渠道。
- 配置：模型、Agent、接入渠道、环境、CLI、Skill、MCP、知识检索、进程工具、Webhook 输出、Secret、租户默认值。复杂数组和对象使用 JSON；Skill 目录位于服务端。
- 定时任务：Cron / interval、时区、会话策略、任务输入、启停、立即触发和触发记录。启用任务保存后会开始调度。
- 平台：租户创建 / 编辑，Key 签发 / 轮换 / 撤销，新 Key 可以用于当前浏览器连接。

保存使用 Idempotency-Key 和 If-Match；版本冲突保留草稿，不静默覆盖。关闭页面不取消已提交任务，须点击「停止任务」。不确定工具结果的人工处置继续使用现有服务 API，本次页面展示需要处理的状态。

工具执行中仍显示任务状态和停止操作，正在取消时显示进度。重连保留已接收的回答片段；如果发现 delta 序号缺口，等待持久化的完整回答，避免展示拼接不完整的内容。任务列表会读取全部分页，历史较长的会话也能找到尚未完成的工作。

## 验证与维护

`npm --prefix web test` 验证 HTTP 请求、Key 用途、分页、跨字节 SSE、消息去重、旧租户响应隔离、只读字段过滤、JSON、密钥保存和版本冲突。`npm --prefix web run build` 进行 TypeScript 检查并构建。Go 页面路由、目录逃逸、Origin 和业务 API 契约也有测试。

`src/config-schema.json` 来源于 `docs/api/openapi.json` 的 write schema；API 字段变化时同步快照与 `resources.ts` 中文 labels。Vitest worker 禁用 Node 自带 Web Storage，避免 Node 26 的全局 localStorage 与 jsdom 冲突。
