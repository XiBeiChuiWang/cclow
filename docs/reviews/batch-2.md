# 第二批独立审查与实现决策

独立审查覆盖 84083c2..fc3cfbb，发现一项 Important：准备阶段取消可能留下未配对工具调用。已补单调用/多调用回归用例并修正。无 Critical 或延后 Minor。真实 MySQL、真实 Docker 下全量竞态测试通过，`go vet`、编译通过。

## 实现决策与代价

- Ruling: Continue the already authorized batch roadmap on the same isolated branch without another review/implementation menu — user explicitly asked for unattended implementation — integration review spans multiple batches.
- Ruling: Use task-owned Colima profile cclow-test for real Docker validation, not a login service or the default Docker context — host initially lacked Docker — installs reversible Docker/Colima dependencies and consumes 2 CPU/2 GiB while testing.
- Task 2: Ruling: expose Prepare then persisted AuthorizeToolStart before a first Execute; recovered authorized-but-created tasks are needs_attention rather than started again — Docker start has no compare-and-swap and a delayed old owner could restart an exited task — a crash between authorization and start may require explicit reconciliation despite no side effect having happened.
- Task 2: Ruling: mount CLI credentials only from managed data_root/cli/<tenant hash> and explicit non-platform environment references — arbitrary host credential mounts would defeat tenant boundaries — existing CLI config must be copied into the managed directory and a digest-pinned image built with its CLI.
- Final: Ruling: Skill/compaction/MCP/channels/cron/config CRUD/input files remain the following batches — reviewer correctly excluded these from the durable tools batch — full-framework acceptance remains outstanding until those batches finish.
- Final: Ruling: live vendor credential behavior remains unverified — no vendor credentials were available, real MySQL and Docker tests use controlled fixtures — actual business CLI authentication needs a separate integration environment.
