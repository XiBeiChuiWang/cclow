# B/C 分离重构验收与决策

对应批准设计 `docs/superpowers/specs/2026-11-26-runtime-admin-boundary-design.md` 和九批执行计划 `docs/superpowers/plans/2026-11-26-runtime-admin-refactor.md`。实现位于既有 `codex/agent-core` 特性分支，不合并 master。

## 实现中的决定

1. 沿用用户已要求切换的本地特性工作区，避免移动正在使用的配置和预览路径。代价是不能依赖独立 worktree 的文件系统隔离，需要保留并检查已有文件。
2. 按用户明确“开始、大重构、允许重写”的授权直接执行已保存设计与计划，没有再加一轮计划确认。代价是有歧义的常规实现选择由执行者承担，并在这里公开。
3. 资源归属保存在现有版本化 JSON 中，外部会话索引加入所有者命名空间；SQL 在 LIMIT 前过滤，未另建可能与资源数据矛盾的所有权列。当前约三个项目、二十任务足够，规模增大时有 JSON 查询成本，应按测量增加索引。
4. 中间批次保留旧 131 项契约测试到路由全部具备后集中替换；最终使用新 167 项精确测试，临时缺口已关闭，没有交付豁免。

## 验收范围

真实 MySQL 测试采用随机隔离数据库；模型、飞书、MCP、检索用受控服务，不花用户模型额度。Go 测试包含身份矩阵、用户资源与幂等缓存隔离、分页/游标、重复旧数据迁移、Run/Delivery 身份保留、凭证轮换与固定秘密版本、Core/Web 集成、debug/生产隔离、SSE、文件 Range、取消、计划执行身份，以及真实 local 子进程。

新增 `TestRuntimeHTTPTrustedUsersCannotShareContextOrCache` 在 HTTP 层用可信身份适配器切换 user_id：同一应用 token/subject、相同 external_context_key 和幂等键仍不串用户，JSON metadata 不能伪造归属。`TestLegacyMigrationPreservesDeliveryIdentityAndPayload` 两次迁移后仍投递同一 ID/原载荷。

bootstrap 环境模型 Key 重启固定、保留主密钥等部署引用的拒绝、平台 bootstrap 模型未持久化、全局写命令误返回 304 的问题均已有失败复现与回归测试。只读盘点验证不输出明文、消息、秘密密文或所有者，也不写数据库。

race 全量并发数据库测试暴露旧夹具的 40/100ms 人工租约在准备数据阶段已经过期；将夹具租约调至 1s，保留失联接管与陈旧持有者 fencing 断言，针对性重复三次通过。未修改生产租约语义。旧连接检查夹具补上导入模型凭证所需的测试主密钥。

桌面/手机真实浏览器验收见 [UI 记录](2026-11-26-runtime-admin-ui.md)。这不等同真实供应商账户或业务 CLI 的生产联调。真实 Docker 可选验收需要额外 socket 与固定 digest 镜像，未启用时会跳过；local 验收照常执行。

## 迁移交付

提供 `cclow-inspect`、空平台示例、独立 Web 部署说明、两份独立机器契约与逐项接口文档，飞书设计文档新增实现说明，旧接口评审文档标注历史版本。用户实际数据库、秘密及正在运行的旧服务未被自动切换；升级/整体回滚步骤见 [迁移指南](../runtime-admin-migration.md)。

## 全量验证结果

最终执行 `scripts/acceptance.sh`，真实 MySQL 下 `go test -race -count=1 ./...` 全部通过，`go vet ./...` 通过，Core/Web/inspect 三份二进制构建通过；Web 7 个文件 / 35 个测试通过，TypeScript 与 Vite 正式构建通过；生成契约和表单 Schema 检查通过。另运行新增 HTTP 用户隔离、重复 Delivery 迁移、bootstrap 凭证与平台模型针对性检查；均通过。Docker 可选套件未启用，未将其记为通过。

## 独立审查与裁决

对 master 分叉点到本次实现的整个分支执行一次独立只读审查（gpt-6.1-terra/xhigh）。没有 Critical 或 Minor；三项 Important 在同一轮补齐：缺失 bootstrap 模型凭证的接收、工作台响应丢失后的幂等重试、会话结束与在途传输组合验收。

审查暂未判断的行为作如下裁决：

5. 历史任务没有秘密修订时保留原快照，要求运维核对，不编造过去的 Key。代价是这些任务可能需要明确取消后重新提交。
6. 真实供应商账户、业务 CLI 和可选 Docker 套件不在本次受控夹具证据中，明确留给部署联调。代价是实际网络、账户或 CLI 配置问题仍可能在部署时出现。
7. 不扩展管理员角色或最终用户账号产品，维持批准的统一管理员与可信身份适配器。代价是后续有角色需求时需独立设计与迁移。
8. source_request_id 保持项目与 Binding 内唯一，不按 Conversation 重新计数。代价是调用方跨会话重复使用业务请求 ID 会得到冲突，必须为新业务输入生成新 ID。

新增模型回归证明：缺失 Key 的提交没有写入排队任务，重启后设置 Key 的新提交才固定修订；已登记环境引用仍使用导入的秘密版本。工作台测试模拟服务端接收后响应丢失，分别检查初次建会话和提交 Run 的重试键/请求体一致。

传输验收覆盖 idle/absolute 过期中的 SSE、注销及 idle/absolute 过期中的未完成 Range；另以真实 Core/MySQL/阻塞模型验证注销和过期关闭 SSE，Run 不被取消并最终成功。该覆盖问题不需要改动生产会话取消逻辑；故障注入移除会话与代理取消的关联可使新增测试失败，恢复原实现后通过。

最终修复后再次执行完整验收：真实 MySQL 的 Go race 套件 22/22 个有测试包通过，vet 与三份二进制构建通过，Web 7/7 文件、37/37 测试与正式构建通过，生成契约检查通过。三项 Important 已修复，无遗留 Minor；没有安排第二次重复审查。
