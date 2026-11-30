# 第一批独立审查与实现决策

独立审查覆盖 6a7e616..de82d02，发现四项 Important，均以先失败后通过的回归测试修复于 c16c9e0。无 Critical 或延后 Minor。真实 MySQL 下 `go test -race ./...` 全部通过，`go vet`、编译和 HTTP 端到端验收通过。

## 实现决策与代价

- Ruling: Execute in the managed isolated worktree and a feature branch without another confirmation — user explicitly authorized unattended implementation — costs a separate branch/worktree to review if preference differs.
- Ruling: Use supported Go 1.26.11 and MySQL 8.4.10, with Hertz v0.10.6 and MySQL driver v1.10.2 — verified official releases / module metadata, MCP SDK later requires Go >=1.25 — requires downloading a supported toolchain on the current Go 1.24 machine.
- Ruling: Baseline has no Go packages, so go test reports no packages rather than a regression — establish executable tests with Task 1 — no prior implementation behavior to preserve.
- Ruling: A task-owned MySQL datadir and Unix socket support real integration tests; no system service — machine initially lacked MySQL / Docker — host has an installed MySQL dependency, Docker execution will require its own runtime validation.
- Final: Ruling: tools, compaction, channels and configuration CRUD remain later-batch requirements — reviewer correctly scoped batch 1 to the approved conversation runtime plan — branch is not a completed full framework until remaining batches land.
- Final: Ruling: live vendor interoperability remains unverified — no vendor credentials were supplied; local protocol fixtures and real MySQL/TCP acceptance passed — production vendor differences may require adapter corrections.

分支保留在 `codex/agent-core`，继续用户授权的下一批；此时不合并 master。所有未实现能力仍保留在范围内。
