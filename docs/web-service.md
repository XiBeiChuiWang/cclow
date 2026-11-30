# 独立管理 Web 服务

`cclow` 是 Go/Hertz 核心和执行器，`cclow-web` 是独立的标准库 HTTP Web 进程。Web 不连接 MySQL、不运行 Agent Loop，只提供静态资产、管理员会话和固定管理代理。核心不需要构建前端即可部署。

```sh
cd web
npm ci
npm run build
cd ..
go build -o data/bin/cclow ./cmd/cclow
go build -o data/bin/cclow-web ./cmd/cclow-web
```

核心配置 `admin_key_env` 引用部署环境中的管理员 Key，Web 的 `-admin-key-env` 引用同一个变量。不要把 Key 写入 Vite 环境变量或打进前端。Web 登录页输入这个口令，成功后只使用 HttpOnly Cookie 和 CSRF Token。

本机运行（核心已启动在 8080）：

```sh
data/bin/cclow-web -listen 127.0.0.1:8090 -core http://127.0.0.1:8080 \
  -origin http://127.0.0.1:8090 -allow-http -assets web/dist
```

管理 Web 访问 `http://127.0.0.1:8090`。公网部署把 `-origin` 设为实际 HTTPS 来源，在反向代理终止 TLS，Web 可以继续只监听本地；Core 管理口不需要向浏览器开放。Web 的 Core 上游地址在启动时固定，不接收浏览器提交的服务地址。

开发时 `npm run dev` 的 Vite 5173 只代理 `/console`、`/admin` 到 Web 8090。此时 Web 的 `-origin` 使用 `http://127.0.0.1:5173`，显式启用 `-allow-http`。前端不再代理 C 端 `/v1`。

会话默认绝对有效期 8 小时、空闲有效期 30 分钟，Web 重启后重新登录。登录检查 Origin，失败登录限速；代理写入和注销检查 Origin + `X-CSRF-Token`。Cookie 为 HttpOnly、SameSite=Strict；HTTPS 使用 Secure 和 `__Host-` 名称。本地 HTTP 必须显式启用。

代理白名单来自独立管理 OpenAPI。浏览器传来的 Authorization、Cookie、Host 和身份覆盖头不会进入 Core；Web 注入服务端管理凭证。SSE 即时转发，Range/If-Range/ETag/Last-Event-ID 保留。注销、超时会中断订阅与下载，不调用 Run 取消接口，核心持久任务照常执行。

Web 自有接口：POST `/console/session` 登录（`{admin_key}`）；GET 查询有效期和 CSRF Token；DELETE 注销。管理接口完整定义见 [管理契约](api/admin.json) 与 [详细说明](api/admin.md)。
