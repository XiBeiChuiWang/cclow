# cclow

Go + Hertz + MySQL 的轻量多租户 Agent 核心。项目是租户，一个项目可以创建多个 Agent；Agent 选择公共或项目模型，并接入 CLI、Skill、MCP 和外部知识检索。支持持久长任务、飞书/Webhook、定时任务、上下文压缩、文件和产物。

应用端与管理端使用独立路由、凭证和契约。Core 运行 Agent Loop 与持久队列；管理 Web 是独立进程，通过管理接口操作 Core。

```text
应用/BFF ── HTTP + SSE ── /v1/*             ┐
管理浏览器 ── Cookie ── cclow-web ── /admin/v1/* ├─ cclow ── MySQL
飞书/Webhook ── 验签渠道入口                 ┘    └─ local / Docker 执行环境
```

## 本地启动

需要 Go 1.26+（工具链 1.26.11）、MySQL 8.4；构建管理页面需要 Node.js 22.12+。可以使用已有 MySQL，或通过仓库 Docker Compose 启动数据库。

```sh
export CCLOW_DB_PASSWORD='replace-with-local-db-password'
export CCLOW_DB_ROOT_PASSWORD='replace-with-local-root-password'
docker compose up -d mysql
export CCLOW_MYSQL_DSN="cclow:${CCLOW_DB_PASSWORD}@tcp(127.0.0.1:3306)/cclow?parseTime=true&loc=UTC"
export CCLOW_ADMIN_KEY='replace-with-a-long-random-administrator-key'
# 仅首次生成，后续启动必须复用并备份同一主密钥。
export CCLOW_MASTER_KEY="$(openssl rand -base64 32)"
cp config.admin.example.json config.local.json
go run ./cmd/cclow -config config.local.json
```

数据库密码按 MySQL DSN 格式转义。Core 默认监听 `127.0.0.1:8080`，首次启动建表，不托管页面。上述配置为空平台，后续从后台创建项目、模型、Agent 和渠道。

另一个终端使用同一个管理员 Key 启动 Web：

```sh
npm --prefix web ci
npm --prefix web run build
go run ./cmd/cclow-web -core http://127.0.0.1:8080 \
  -origin http://127.0.0.1:8090 -allow-http -assets web/dist
```

访问 `http://127.0.0.1:8090`，使用部署管理员 Key 登录。口令只在登录时提交，后续使用 HttpOnly Cookie 和 CSRF Token，不在浏览器存储 Key。公网部署使用 HTTPS 并设置实际 `-origin`；细节见[独立 Web 部署](docs/web-service.md)。

需要文件初始化一个文档助手时使用 `config.example.json`，同时设置 `CCLOW_APP_KEY` 和 `DEEPSEEK_API_KEY`。模型的端点、协议和型号由部署者填写；支持 `openai_chat` 与 `openai_responses`。启动配置的受信任模型环境凭证会导入加密版本库，排队任务固定凭证版本。主密钥缺失时不能导入。

## 管理操作流程

1. 在项目列表创建项目；可先添加平台公共模型，或进入项目添加自有模型。
2. 建立项目执行环境；在 CLI 页安装版本，再创建授权方式/账号并登录检查，在 Skill 页上传 ZIP/SKILL.md 或从 GitHub 导入、预览候选并逐项应用。
3. 创建 Agent，明确选择模型来源与 ID，再选择执行环境、CLI Binding、Skill、MCP、检索能力。
4. 在项目调试工作台执行已保存的 Agent，观察真实模型、工具、事件与产物。调试上下文独立，不投递飞书；CLI 的业务效果是真实的。
5. 为上游应用创建 API Binding 和应用凭证，或配置飞书机器人/Webhook 渠道。一个项目可以创建多个机器人，每个 Binding 固定一个 Agent。
6. 在运行记录观察线上任务；需要时取消、处理未知执行结果或重投 Delivery。定时任务在项目中管理。

管理员能管理全部项目。应用凭证属于一个项目和稳定服务主体，可限制 Agent；没有 Binding 授权字段。最终用户由可信身份适配器提供 `user_id`，不得接受普通请求体伪造身份。内核不实现用户登录或细粒度后台 RBAC。

## CLI、Skill 与飞书接入

CLI 的软件版本和授权账号独立：安装任务在选定 local/Docker 环境中生成新版本目录，成功后发布 CLI Binding；账号可为项目授权或按可信最终用户解析的个人授权。静态变量加密保存，Profile 登录使用独立目录，飞书个人授权使用浏览器 OAuth v3；Token/输入不会进入 Run 快照，群聊不会加载个人凭证。Skill 支持上传 ZIP/单个 SKILL.md、公开或私有 GitHub 的 branch/tag/commit/子目录，候选预览后应用，以当前版本 CAS 更新或恢复历史包，已接收任务保留原内容快照。

飞书机器人可选择官方 SDK WebSocket 长连接：填写 AppID/应用秘密，在飞书后台选择长连接并订阅消息事件，无需暴露公网消息 callback；旧配置及 webhook 模式继续使用 HTTPS 回调。两种模式均保留私聊/群聊/话题、群 @ 策略与文本回复。即使消息走长连接，**个人 OAuth 仍需要浏览器可访问的公开回调**：在 Core 顶层配置 `"public_url":"https://assistant.example.com"`，公开代理 `/connect/v1/`，并在飞书应用登记 `https://assistant.example.com/connect/v1/callback`。不要从请求转发头推断该地址。

按步骤配置、接口示例、权限归属、标准协议例外及诊断见[能力接入指南](docs/api/capability-management.md)。管理 Web 的 CLI/Skill/渠道页提供对应操作；部署仍需稳定主密钥和相应执行环境基础运行时。

## 标准接口

- 应用运行时：34 项 `/v1/*` 操作，应用身份鉴权；业务提交、查询、取消及当前用户的个人授权，SSE 订阅。
- 后台管理：147 项 `/admin/v1/*` 操作，独立管理员鉴权；配置、安装与授权、Skill 导入/回退、飞书连接诊断、观察处置和隔离调试。
- 另有 2 项公开 OAuth 能力入口、2 项渠道入口及 4 项基础/契约/指标操作，共 189 项 method/path。已迁走的旧管理入口返回 410。

详细协议、幂等/CAS、游标、Range、SSE 语义见[接口指南](docs/api/README.md)、[应用接口](docs/api/runtime.md)、[管理接口](docs/api/admin.md)；机器契约分别是 [runtime.json](docs/api/runtime.json) 与 [admin.json](docs/api/admin.json)。`/openapi.json` 兼容指向运行时契约；管理契约需要管理员读取。

上游示例见[HTTP/SSE 接入指南](docs/http-sse-integration.md)与 [Node 运行时客户端](examples/runtime-client.mjs)。浏览器产品通过自己的 BFF/身份接入，不能把管理员 Key 放入 C 端。断开 SSE 不取消任务，持久事件可续传，delta 是瞬态；显式取消通过 HTTP 完成。

## 执行与扩展

部署启用 local/Docker 中允许的驱动，项目创建环境，Agent 绑定环境。默认只启用 Docker，不自动回退。local 在本机按项目/会话管理工作目录，无需 Docker，也不提供操作系统级租户隔离；只用于信任代码。CLI 自己负责业务权限与审批。Agent 可动态生成脚本，无需租户提前上传。

Skill 按需读取并固定内容版本；支持自动/手动上下文压缩。MCP 支持 stdio 和 Streamable HTTP；知识库由外部系统维护，内核提供只读检索接入。飞书支持私聊、群聊、话题上下文与可靠分段投递。Cron/interval 使用共享持久执行队列。无法核对的外部命令进入 `needs_attention`，不会因重启自动重跑。

配置和操作详见[部署与使用](docs/operations.md)、[本地执行](docs/local-execution.md)、[迁移指南](docs/runtime-admin-migration.md)和[实现状态](docs/implementation-status.md)。

## 开发验证

```sh
make test
make vet
make build
# 提供可创建/删除随机测试库的专用 MySQL 账号后，执行完整验收。
export CCLOW_TEST_MYSQL_DSN='root:password@tcp(127.0.0.1:3306)/mysql?parseTime=true&loc=UTC'
./scripts/acceptance.sh
```

没有 MySQL 环境变量时普通 Go 测试会跳过数据库集成测试；验收脚本要求真实 MySQL，运行 race、vet、三份二进制构建、Web 测试/构建与生成契约检查。真实 Docker 验收另按脚本说明显式启用；local 验收无需 Docker。

[批准的分端设计](docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md) · [飞书设计](https://insi-way.feishu.cn/docx/HAgZdAc5soaflqxQ33xc16prnmh) · [界面验收](docs/reviews/2026-11-26-runtime-admin-ui.md)。早期 131 项混合接口评审是历史资料，以两份现行契约为准。默认分支为 `master`。
