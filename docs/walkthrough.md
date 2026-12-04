# 从三条链路读代码

准备本机 MySQL 和管理页面后，在项目根目录执行 `go run ./cmd/server --demo`。下面的 Go 测试使用 `AGENT_MYSQL_TEST_DSN` 指向独立测试库。可直接执行 `./scripts/test.sh`，也可以在已有测试 DSN 的终端按测试名称单独运行。

## 1. HTTP 提交、领取与 SSE

`httpapi.API.principal` 用应用密钥解析项目和应用，把业务后端给出的用户 ID 组合成主体。`CreateConversation` 固定会话的 Agent 和归属。`Store.Submit` 在事务内锁住会话、处理幂等并分配队列序号。此时只记录任务和排队事件；Worker 真正领取后才提交用户消息。

`Store.Claim` 给会话队首任务发放有 epoch 的租约。`Store.Step` 验证 owner、epoch、租期和任务版本，再把消息、事件和结果写在同一个事务中。Hertz 的 SSE 处理器用会话游标重读持久事件；模型的临时文字走进程内总线。断流、取消和终态是三种独立状态。

- 请求与流处理见 [server.go](../internal/adapters/httpapi/server.go)、[sse.go](../internal/adapters/httpapi/sse.go)
- 事务实现见 [runs.go](../internal/adapters/mysql/runs.go)、[work.go](../internal/adapters/mysql/work.go)
- 运行 `go test -race ./internal/adapters/mysql -run 'TestConcurrentDedup|TestHertzSessionIsolation'`。测试让同一请求并发重放，断开并重新打开 SSE，再换发应用密钥。另一个应用或用户看不到同一会话或附件。

## 2. 模型、工具与下一轮上下文

Worker 每次生成模型输入时读取当前 Agent 和模型配置，把历史、摘要、附件和可用工具装配成协议无关的 `ModelRequest`。模型返回多个工具时，运行时一起保存助手消息与调用意图，然后逐一处理。`GrantTool` 在同一事务中校验当前配置版本和会话执行权。管理员如果在校验后、启动许可前停用工具，这次授权会被重新核查。

工具结果与对应消息一起提交，再进入下一次模型调用。压缩以完整消息组为单位，只覆盖真正发送给摘要模型的历史前缀，剩余消息继续原样进入上下文。原文保留在消息历史里。

- 循环和工具逻辑见 [worker.go](../internal/runtime/worker.go)、[transitions.go](../internal/runtime/transitions.go)
- 上下文构建见 [context.go](../internal/runtime/context.go)、[Responses 适配器](../internal/adapters/model/responses.go)
- 运行 `go test -race ./internal/adapters/mysql -run 'TestWorkerResolvesCurrentModel|TestOverflowCompaction|TestWorkerRefusesToolRevoked'`。在同一 Run 中更换模型和提示词、从上下文溢出恢复，并复现工具许可前撤权。

## 3. 重启、未知结果与人工确认

新 Worker 等旧租约过期后领用新的 epoch。运行时先检查中断的尝试和曾获启动许可的工具。本地工具执行前写入独立启动记录，执行完成后用原子文件替换保存结果。恢复时如果找到结果就直接入库；找不到证据或有证据表明结果未知，则标记 `needs_attention`。

待人工确认的任务仍占着本会话的队首。管理员确认结果后，已核实结果进入工具历史，核对理由留在管理员记录中。此过程不重新发放该工具的启动许可。

- 本地执行账本见 [journal.go](../internal/adapters/localexec/journal.go)
- 接管和处置见 [transitions.go](../internal/runtime/transitions.go)、[work.go](../internal/adapters/mysql/work.go)
- 运行 `go test -race ./internal/adapters/mysql -run 'TestFIFOLeaseFencing|TestCancellationAndUnknownResolution|TestWorkerRecoversTool'`。核对旧租约不能写终态，已知结果不重复执行，未知结果只暂停自己的会话。
