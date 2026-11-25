# Batch 3 review: Skills and context

Independent reviewer: batch3_review, fresh context, reviewed 57fc50e..e6b8c12.

Two Important findings were reproduced with failing regression tests and fixed:

- Skill source changes now refresh during configuration resolution into local immutable snapshots. Shared configuration is not mutated, and prior Runs retain their version. `TestSkillSelectionIsPinnedDuringConfigurationResolve`: RED→GREEN without a second startup preparation.
- Manual compaction can recover histories exceeding 10,000 effective messages. Context reads return a bounded complete-group prefix with the independently queried full last sequence. A partial projection is forced through compaction and cannot become an ordinary model request. Admission retains its explicit history-limit error. `TestHistoryLimitRejectsInsteadOfOmittingCurrentInput`: RED→GREEN, including successful maintenance commit.

Verification after fixes: full race suite with real MySQL and Docker, go vet, and host build passed. No deferred minors.

## Rulings made

1. Continue approved unattended implementation in the existing feature worktree; integration remains a multi-batch feature branch.
2. Count UTF-8 bytes conservatively until a vendor TokenCounter is supplied. Custom endpoints do not share a tokenizer; cost if wrong is earlier compression and extra summary calls.
3. One manual operation commits one summary checkpoint and completion atomically. Automatic preparation may commit further bounded checkpoints. This prevents crash replay; a very large imported history may need multiple manual checkpoints, whose actual boundaries are reported.
4. Later-batch MCP, retrieval, channel, schedule, configuration and file-lifecycle behavior remains outside this batch's review, not outside project scope. Cost if wrong: missing later integration; follow-on plans remain required.
5. Reviewer inspected recovery paths but did not rerun the integration suite; author reran the real MySQL/Docker race suite after fixes. Cost if wrong: author-run environment coverage may miss deployment-specific faults; final capacity/fault verification remains required.
