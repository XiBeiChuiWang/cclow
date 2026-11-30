# Web 控制台实施与审查记录

范围：`c95ac1b` 之后的 React / TypeScript 控制台及 Hertz 静态托管。用户确认按推荐范围直接实现并委托细节；继续当前 `codex/agent-core` 分支。

## 实现

- 中文聊天、历史会话、流式响应、Markdown / 工具记录、任务状态与取消。
- 全部 11 类租户配置资源，应用默认配置、定时任务和触发记录，平台租户与访问 Key 管理。
- 模型 API Key 先保存为新加密 Secret，然后以版本检查切换模型引用。
- 多应用连接与三种用途 Key 分开使用，默认内存存储，可选 sessionStorage。
- Vite 开发代理；生产由 Go 托管，不新增生产服务。

## 测试与浏览器验证

- 真实 HTTP 测试服务器验证鉴权用途、写请求头、分页和 Problem 响应。
- SSE 测试覆盖 UTF-8 跨字节、CRLF、多行 data、重复 delta、终态消息替换与重连。
- 配置测试覆盖只读字段过滤、merge patch 删除、JSON 数组、版本冲突保留草稿、模型 Secret 两阶段失败。
- Go 测试覆盖首页、资产、禁止目录逃逸、未知 API JSON 404、同源请求和恶意 Origin、全部 131 项业务接口契约。
- 使用 Docker Desktop 的 MySQL 8.4.13 与固定 digest Python 容器，`scripts/acceptance.sh` 全量未缓存 race、vet、构建通过。
- 本地 8080 浏览器验证：连接和三类 Key 检查、聊天页、配置列表 / 编辑表单、应用信息写入 MySQL（v1 → v2）。
- 模型和飞书真实供应商调用仍需用户提供凭证，不以受控响应测试替代真实供应商联调。

## 一次独立整体审查

审查范围 `c95ac1b..f05824d`，独立只读 reviewer。发现 5 个 Important，0 个 Critical，0 个 Minor；Declined to judge 为空。

1. `waiting_tool` / `canceling` 未列入进行中的任务，工具执行时停止入口消失。修复：显示这两类状态，工具任务可取消、正在取消的任务保留进度并禁用重复取消。状态参数化测试 RED → GREEN。
2. 取消 A 会话任务后切换 B，迟到的响应或错误会回写 B。修复：完成时验证捕获的 workspace signal 和当前会话 ID，成功 / 失败两种响应测试 RED → GREEN。
3. 模型 CAS 保存前改写共享 Secret，失败时仍影响原模型。修复：每次输入新 Key 创建独立 Secret，仅通过模型版本检查切换引用；失败保留新引用以便修正，旧 Secret 不变。共享 Secret 测试 RED → GREEN。
4. SSE 重连清空草稿，只显示后缀。修复：保留草稿与索引去重；序号缺口标记为不完整，等待最终持久消息。断线 / 连续片段 / 缺口 / 最终替换测试 RED → GREEN。
5. Run 恢复只读前 100 项。修复：读取全部 cursor 分页，包含旧的未完成任务。分页恢复测试 RED → GREEN。

这些修复作为一次修复批次完成，以回归测试和完整前端测试 / 构建确认，不重复派发审查。没有延期的小问题。

## 2026-11-26：ngrok 浏览器接口响应修复

用户通过公网隧道访问模型列表时出现 JSON 解析错误。用浏览器 User-Agent、Bearer Key 和不带 Cookie 的请求复现：ngrok 返回 HTTP 200 的访问提示页；加入 `ngrok-skip-browser-warning` 后，同一接口返回现有模型配置。此前仅用脚本验证公网接口，未覆盖浏览器 User-Agent 与控制台 `credentials: omit` 的组合。

- 统一 API、SSE 和就绪检查的请求入口，仅向 ngrok 域名添加提示页处理请求头；保留 Key 用途隔离、禁止重定向、不发送 Cookie 和 AbortSignal。
- 就绪检查要求返回有效的 JSON 就绪状态；成功状态下的非 JSON 响应转换成明确的接口响应错误，不回显代理页面正文。
- CORS 预检允许该请求头，恶意 Origin 仍被拒绝。
- 回归测试先复现 JSON 解析错误和预检 403，再通过修复；全部 30 项前端测试、TypeScript / Vite 构建及带真实 MySQL / Docker 的完整 `scripts/acceptance.sh` 通过。
- 独立只读审查无 Critical、Important 或 Minor。审查明确未评估部署及真实浏览器表现。
- 本机服务与公网前端已更新；公网模型列表、鉴权、预检和最新构建验证通过，真实浏览器的「测试连接」通过。后续模型列表截图验证因浏览器自动化工具连续超时未完成，未将接口验证视为列表视觉验证。
