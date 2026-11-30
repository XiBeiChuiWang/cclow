# Batch 6 审查与验证记录

审查范围 `01015c3..f960a55`；独立模型 gpt-6.1-terra，以新上下文只读审查一次。结果为四项 Important，无 Critical/Minor。实现者接受全部发现，在一次修复批次中完成回归验证，没有追加第二次审查。

修复结果：

- 上传先提交 uploading 配额预留，再发布文件；被 429 拒绝的请求不写永久文件，失败重试不被旧字节占用。`TestRejectedUploadDoesNotPublishOrPoisonRetry` RED→GREEN，预留故障/重开恢复与 UTF-8 文件名均有覆盖。
- 128 文件限制包含排队和已接纳历史；确定性旧数据超限会整理工具配对再结束，避免租约无限恢复。`TestQueuedFilesReserveCumulativeConversationLimit`、`TestDeterministicInputLimitFailureUnblocksQueue` RED→GREEN。
- 配置重放先验证已认证的原请求指纹，再读取/合并/检查当前资源。`TestSkillPatchReplaySurvivesLaterPathChanges` RED→GREEN。
- 补充 `TestThreeTenantTwentyRunFailureRestartAcceptance`：真实 MySQL，三租户二十 Run，进程仓库关闭/重开，两个实际运行实例，过期模型尝试接管、故障注入、旧所有者拒绝提交、共享限额、FIFO 和全部结果验证。此项是验证覆盖缺口，生产行为无需人为制造失败。

最终完整验收使用真实 MySQL 8.4.10、真实 Docker Engine、Hertz TCP 和受控模型/MCP/检索/飞书服务。`scripts/acceptance.sh` 执行未缓存 `go test -race -count=1 ./...`，19 个有测试包全部通过，并通过 vet 和 host 构建。没有调用真实业务供应商凭证。

飞书原生文档已验证到 revision 66：新增第 21 章部署使用指南，原 36 张表和一张架构画板保留；原文只校正入站签名绑定目标的段落，新增章节与仓库内容逐段一致。

以下保留独立审查原结论和全部自主裁定，便于后续维护者复核。Deferred minors：无。

# Fresh reviewer report — 01015c3..f960a55

Model: gpt-6.1-terra, high, fresh context, read-only; no subagents or repeated review.

Strengths: Schedule firing/Run creation/advancement share one transaction and unique firing identity; explicit resolution keeps tool-call identity but creates a fresh execution attempt; files are scoped/locked and secret values separate from public revisions.

Critical: none. Minor: none.

Important:
1. Rejected uploads permanently consume storage. HTTP publishes before RegisterInputFile capacity/commit; at ready limit, distinct rejected 20 MiB uploads leave untracked blobs and a failed key conflicts with changed bytes. Admit first or coordinate bounded staging/cleanup.
2. Queued files can strand Runs. Submission counts admitted plus current, so earlier queued references can later push runtime InputFilesForRun over 128; runtime returns without finishing or honoring cancellation. Enforce cumulative FIFO boundary and settle deterministic errors without breaking tool pairs.
3. Configuration replay depends on later state. PATCH merges current resource; Manager validates changed Skill path before SQL replay. Successful B, then C and remove B makes original B replay fail. Check authenticated request fingerprint first; retain transactional CAS for fresh commands.
4. Combined capacity/recovery acceptance missing. Existing 3-tenant/20-Run test only claimed two and finished one. Need full production MySQL workload with failure, restart/reopen, fencing, FIFO/capacity and all outcomes.

Declined to judge:
- Native Feishu chapter and external branch/PR publication; parent completes after candidate.
- Live model/MCP/retrieval/Feishu providers; controlled dependencies, no live credentials.
- Ordinary credential rotation in prepared Docker tasks; accepted Task 2 ruling, revocation separately checked before start.
- Retained successfully admitted/deleted blobs; accepted Task 3 ruling, rejected leak is separate.
- Opaque process names, bounded output, default tool selection; Task 4 rulings.
- Earliest coalescing, DST library, overlap and schedule ownership after key revocation; Task 5 rulings.
- Resolution Operation timing, bounded summaries, paused active budget; Task 6 rulings.
- Read-only environment checks and stale discovery caches; Task 7 rulings.
- MySQL 8.4 patch tracking; Task 8 ruling.

Assessment: Ready with fixes. Reviewer did not rerun tests; supplied candidate log reported race suite, vet and build passing. Author's fix verification and all rulings are recorded separately below.

## 全部自主裁定（按作出顺序）

- Ruling: Persist credentials and secret data using dedicated private SQL columns, separate from public immutable revision JSON — avoids accidental secret exposure through generic resource views — backup/DB access remains sensitive and master-key loss prevents decryption.

- Ruling: Existing file access keys default to tenant_config; API-created app_runtime keys are explicit — preserves existing deployment behavior while enforcing the approved purpose split — operators should issue runtime keys to application clients rather than reuse bootstrap file credentials.

- Task 2: Ruling: First startup seeds file-defined resources into immutable management records; persisted revisions take precedence thereafter — configuration must survive API updates/restarts consistently — editing a previously seeded file definition alone does not override its database revision; use API or a fresh database intentionally.

- Task 2: Ruling: Read live configuration from MySQL for each new submission/discovery view, without an asynchronous cache — initial three-tenant scale favors immediate multi-process visibility — configuration reads add bounded DB and validation work; DB failure rejects new work rather than using stale authorization.

- Task 2: Ruling: Serialize control mutations through one SQL control lock and per-tenant lock — dependency validation and cross-tenant public ingress uniqueness need a coherent write order at this small scale — configuration writes serialize globally, while Agent execution remains independent.

- Task 2: Ruling: File-registered environment references remain usable only for the original tenant and purpose; new API secrets use secret:<id> — permits migration without allowing arbitrary host environment access — intentionally shared bootstrap env values remain shared under operator control.

- Task 2: Ruling: Master key is optional until managed Secret/credential issuance is used; it is a base64 32-byte deployment secret — existing env-only deployments stay runnable — loss or change of the master key without migration makes stored private values unavailable.

- Task 2: Ruling: Runtime checks live tenant/binding stops before steps and first effect starts; recovered external invocations still reconcile rather than restart — disabling a binding must not prevent checking an already-started effect — a stop racing a granted first-start authority may require explicit uncertainty resolution.

- Task 2: Ruling: Prepared one-shot Docker tasks retain the credentials resolved at preparation; ordinary rotation affects newly prepared calls, while later calls/steps resolve current Secret versions — a durable container cannot have its environment rewritten in place safely — a task already prepared before rotation can finish with the earlier credential; strong revocation rejects subsequent credential resolution and new starts through the guard.

- Task 2: Ruling: Secret version audit records credential resolution in Run/attempt/invocation/Delivery scopes, not secret values; unverified ingress attempts are excluded — preserve operational attribution without a database write for every invalid signature — this is a credential-use record, not proof that the remote business operation ran.

- Task 2: Ruling: Max 1024 managed resources per tenant and 256 KiB per resource, existing per-extension limits remain — keep live snapshot composition bounded — larger installations need explicit platform tuning and a cached validated registry.

- Task 3: Ruling: Input bytes use the immutable local blob store, with separate SQL input-file metadata and reference records — reuse checksummed storage without making uploads downloadable output Artifacts — deleted unreferenced input bytes are retained pending explicit storage cleanup, as are other unreferenced immutable blobs.

- Task 3: Ruling: Unbound inputs are visible to the uploading stable subject and unrestricted tenant_config credentials; optional binding_id/agent_id explicitly shares within that permitted runtime scope — there are no user accounts yet, while constrained application keys still need a file boundary — clients must choose an explicit binding for shared application uploads.

- Task 3: Ruling: Stage admitted historical files plus the current Run's inputs in a readonly /inputs mount; read_file uses inputs/<file_id> — queued/canceled unadmitted inputs must not enter another active context — at most 128 admitted files per conversation, with historical references retained rather than implicitly deleted.

- Task 3: Ruling: Input reference sets are context state, refreshed under the execution lease before tool settlement, while model/tool configuration remains pinned — a queued Run can follow a newly admitted predecessor without exposing future queued inputs — file references are not part of the Agent configuration definition fingerprint.

- Task 3: Ruling: Workspace metadata is registered when a Docker tool batch is committed, with bounded logical-byte statistics from the managed directory — avoid discovering arbitrary host directories or returning host paths — an old directory without a registered execution remains absent until a subsequent Docker tool batch records it; stats may be partial during writes or budget exhaustion.

- Task 3: Ruling: Execution views expose names, states, confirmation, codes, counts, context boundaries, usage and artifact references; structured tool logs project persisted events — raw arguments/stdout and private reasoning can contain business data or credentials — detailed CLI stdout remains in the existing authorized result/artifact history rather than diagnostic summaries.

- Task 3: Ruling: JSON remains bounded at 1 MiB while multipart transport allows 20 MiB plus 64 KiB framing; file size is independently checked at 20 MiB — file uploads need a larger transport ceiling without increasing JSON limits — a reverse proxy should use a compatible body limit.

- Task 4: Ruling: Process tools use a stable hashed model-visible name with original display name/ID/version in the pinned route — avoid namespace collisions with built-in, MCP and retrieval tools — model-visible names are opaque; clients should use catalog/config metadata for display.

- Task 4: Ruling: JSON stdin/stdout programs run as a subprocess of the existing container helper, never as a host process; the same invocation ID/container reconciliation is reused — preserve one durable effect boundary — programs must be installed in the selected image and stdout must contain one JSON value.

- Task 4: Ruling: Process JSON output is capped at 64 KiB; ordinary stdout/stderr previews stay 16 KiB with retained full logs as artifacts — keep committed results bounded — oversized or schema-invalid output is a confirmed tool error after execution, not an automatic replay; business CLIs still own business idempotency.

- Task 4: Ruling: Agent process_tool_ids defaults to all tenant process tools, explicit [] disables them, matching existing MCP/retrieval selection — consistent small-core configuration — adding a tenant process tool makes it available to future Runs of default-selecting Agents; old Runs remain pinned.

- Task 4: Ruling: CLI bindings expose configured command entrypoints as a trusted system manifest, merge only non-conflicting scoped env/mount references and inherit their selected environment — a registered CLI must be discoverable without a bespoke tool per subcommand — CLI arguments remain the Agent's task choice within the container, with business authorization implemented by the CLI.

- Task 5: Ruling: Cron parser is robfig/cron/v3 v3.0.1 (official parser/spec source inspected), exactly five fields, no descriptors or inline TZ; embed IANA tzdata, default Asia/Shanghai — stable single-binary calendar behavior — nonexistent DST wall times are skipped and DST transitions follow library Next semantics.

- Task 5: Ruling: Coalesce records the earliest unprocessed scheduled_for, runs once, then advances directly beyond now; skip records a misfire without a Run — prevent unbounded downtime catch-up while preserving a unique pending point — coalesced task metadata uses that earliest pending point rather than inventing a latest missed slot/count.

- Task 5: Ruling: Default overlap skip treats queued/running/needs_attention Runs as active; manual trigger returns conflict rather than bypassing it — schedules must not multiply long or uncertain effects — a blocked task suppresses future scheduled Runs until resolved/terminated.

- Task 5: Ruling: Schedule ETag includes definition version and dynamic firing generation — next_run_at and last firing are observable mutable state — a concurrent timer can make an editing client's ETag stale; authenticated idempotent replays still succeed.

- Task 5: Ruling: Config and schedule-definition writes share a dedicated SQL serialization row; definition target validation rechecks current retirement/Agent visibility inside that boundary — prevent a stale snapshot registering a deleted target — control-plane writes serialize at the initial small scale; execution and regular firing remain independently concurrent.

- Task 5: Ruling: Permanent automatic input/config failures are recorded as failed/skipped firings and consume that occurrence; DB failures roll back firing/Run/next point together — expose why no task ran without looping forever on a bad definition — automatic capacity rejection is a visible skipped firing rather than a retry backlog.

- Task 5: Ruling: Schedule definitions hold explicit input-file references until changed/retired, and executions retain ordinary Run references — deletion must not invalidate future registered work — disabled schedules still hold their file and target dependencies until retired or edited.

- Task 5: Ruling: Scheduled Runs execute under the stable subject that owns the current schedule definition, independently of key rotation/revocation; manual firings separately record their initiating principal — stored service automation is a durable delegation, not a bearer-key timer — revoking a credential alone does not delete its registered schedules; disabling the tenant/binding stops execution.

- Task 6: Ruling: Explicit retry retains the model invocation/tool_call_id and creates a separate durable execution attempt ID, rather than adding a second invocation row at the same unique assistant batch position — preserves exactly one tool-result pair while guaranteeing a fresh execution task/output/artifact identity — extension executors must honor ExecutionID() rather than deduplicating only on the logical invocation ID.

- Task 6: Ruling: confirm_result/authorize_retry unblocks and requeues the same Run; terminate settles remaining calls with explicit canceled/unknown-outcome records then finishes canceled — no lost assistant/tool pairs and no fictional external rollback — an abandoned external operation may still complete elsewhere; CLI/business reconciliation remains necessary.

- Task 6: Ruling: Disposition returns an already-succeeded Operation because the administrative fact committed atomically, while the Run may continue — avoid a redundant worker for the SQL-only action — clients must observe the referenced Run for subsequent execution progress.

- Task 6: Ruling: Paused attention wall time is excluded using persisted milliseconds, but active run time/model/step budgets remain — human reconciliation can take hours without silently renewing execution budgets — exhausted active time rejects retry; confirm/terminate remain available before explicitly creating new work.

- Task 6: Ruling: Public invocation views include the latest 100 execution-attempt summaries and mark the limit; full private snapshots remain in SQL and disposition history is paged — bounded APIs retain useful retry attribution without raw args/stdout/reasoning — very old attempt details require internal audit access.

- Task 6: Ruling: Canceling a fresh retry before start retains a warning that an earlier execution remains unconfirmed — stopping the new attempt cannot prove the older external effect did not occur — clients should inspect disposition/attempt history rather than infer rollback from canceled.

- Task 7: Ruling: SQL admission serializes capacity decisions across processes while max_active remains a per-process pool size — deployment size cannot silently multiply the global ceiling — admission is a small serialized critical section; lowering limits does not terminate previously accepted work solely for count limits.

- Task 7: Ruling: Check jobs are separate durable leased read-only operations with three crash recovery claims, no ordinary business retries — no synthetic conversation/Run or hidden business tool invocation — interrupted model checks may be billed again, and discovered MCP data can become stale until refreshed.

- Task 7: Ruling: Configuration disable/retirement and affected Run cancellation intent commit atomically through the existing cancellation/outbox path — avoid a crash gap after a successful stop mutation — a large backlog makes the administrative transaction larger; unknown side effects remain needs_attention and are never described as undone.

- Task 7: Ruling: Feishu app IDs may be shared across bindings in one AI tenant, but cannot span AI tenants — vendor callback signatures do not bind the destination URL — deployments must use distinct Feishu apps for distinct AI tenants.

- Task 7: Ruling: Environment checks remove CLI credentials/mounts and use a fixed Python non-root/read-only probe; they validate CLI policy but do not claim actual business CLI execution — probing must not mutate business state — executable presence still needs deployment verification inside the chosen image.

- Task 7: Ruling: Skill GET/list reads immutable local content metadata without host paths; explicit refresh records a durable package manifest/cache — content versions reflect actual local files while Runs keep pinned snapshots — metadata reads can report invalid packages after out-of-band file edits.

- Task 7: Ruling: min_interval_seconds is an interval-trigger floor; cron remains standard minute-resolution calendar scheduling — retain understandable calendar semantics — operators should limit schedule count for cron frequency control.

- Task 8: Ruling: Keep MySQL 8.4 maintenance image track in CI and Compose, while execution Python image is content-pinned — database patch updates are acceptable within the tested LTS contract, execution provenance must be fixed — CI reruns may receive a newer MySQL patch; deployments should pin their validated DB release.

- Task 8: Ruling: Whole-plan review runs after the implementation/documentation candidate commit, before final publication/Task 8 completion — Task 8 itself includes that review and cannot truthfully finish before it — final external checks and review records are added after the reviewed candidate.

- Final: Ruling: The combined-workload review finding is a missing verification scenario, not a newly failing implementation behavior — added TestThreeTenantTwentyRunFailureRestartAcceptance without fabricating RED; real MySQL repository close/reopen, two actual runtimes, expired admitted model attempts, injected transient model failure, stale-owner commit rejection, shared cap, FIFO and all 20 outcomes pass — controlled model provider does not establish live provider availability or exactly-once billing.

- Final: Ruling: Interrupted uploads retain visible uploading reservations counted with ready files; retry identical original content/key or explicitly delete — there is no cross-filesystem/SQL atomic commit, so durable intent owns any bytes after an uncertain finalize — abandoned admitted reservations consume capacity until retried/deleted; admitted blob retention still requires manual GC.

- Final: Ruling: Native Feishu chapter and branch/PR publication were outside the reviewer's candidate snapshot — author verifies remote content and published HEAD separately before final completion — external publication is not independently peer-reviewed.

- Final: Ruling: Live model, MCP, retrieval and Feishu behavior was declined — controlled protocol fixtures plus real local dependencies establish core behavior, actual app credentials remain deployment integration work — vendor-specific configuration or protocol behavior may still require an adapter adjustment.

- Final: Ruling: Ordinary rotation already embedded in a prepared Docker task stands as Task 2 specified; strong revocation is checked before new starts — preserve the prepared task's explicit environment rather than silently changing it during a normal rotation — already-started business effects cannot be revoked or rolled back by replacing a key.

- Final: Ruling: Retention of admitted/deleted input blobs stands as Task 3 specified, distinct from rejected-upload leakage — durable file/Run/audit references remain recoverable and manual cleanup stays explicit — disk usage grows until operator-controlled GC.

- Final: Ruling: Opaque process names, bounded output and default tool selection stand as Task 4 specified — schemas and frozen routes identify the actual executable; result limits protect the core — extensions should inspect manifests/diagnostics and large outputs through artifacts.

- Final: Ruling: Earliest-point coalescing, DST library semantics, overlap suppression and durable schedule ownership stand as Task 5 specified — no unbounded backlog and key rotation does not delete delegated automation — operators must disable or retire stored schedules to stop that automation; some missed calendar points are intentionally coalesced/skipped.

- Final: Ruling: Resolution Operation completion before resumed Run, bounded attempt summaries and excluded paused time stand as Task 6 specified — the SQL administrative fact is complete independently from subsequent computation — callers must observe the Run and audit pages for execution completion/history.

- Final: Ruling: Read-only environment checks and stale discovery cache stand as Task 7 specified — checks must not exercise arbitrary business effects and GET must not unexpectedly call MCP — deployments must separately verify installed CLI behavior and explicitly refresh discovery.

- Final: Ruling: MySQL 8.4 patch tracking stands as Task 8 specified — use the LTS maintenance track in examples/CI and pin execution provenance — deployments should pin and validate their exact DB patch before upgrades.

## 延后小项

- Final: minor (deferred): none.

## 发布记录

实现分支 `codex/agent-core` 已发布，草稿 [PR #1](https://github.com/XiBeiChuiWang/cclow/pull/1) 以 `master` 为目标。GitHub 首次运行在 MySQL 服务启动时失败，尚未执行测试；Actions runner 不按 shell 规则处理单引号，已改为双引号。PR 的实时检查状态为远程验收依据。


- Final: Ruling: CI runs on PR changes and master pushes, with runner-compatible double-quoted MySQL health command — verify actual remote execution and avoid duplicate private-runner work — feature branches without a PR have no automatic run until opened as a PR.


Linux 的一次完整验收 `45713234839` 通过，只有文档变化的后继运行 `45713469550` 在脚本测试的固定错误码断言失败，未记录实际工具结果；因此不能断言那次失败的具体错误码。保留诊断后的运行 `45714276655` 通过，本地原断言连续二十次也通过。最终断言按实际核心契约解析对应 execute 调用的 JSON 并要求非零退出码；零、错误调用 ID 和非 JSON 仍失败。没有通过改生产逻辑隐藏错误。最新本地未缓存全量 race、vet、构建再次通过，PR 检查用于确认最终远程版本。


- Final: Ruling: The Docker correction fixture now decodes the intended execute tool's JSON and requires a nonzero exit rather than substring-matching exactly 1 — the Agent contract exposes arbitrary CLI exit codes, including OS signals, and must preserve the correct call identity — this fixture permits an environmental nonzero failure before subsequent correction; zero, wrong-call or malformed feedback still fails. No production behavior changed; diagnostics retained for any future failure.
