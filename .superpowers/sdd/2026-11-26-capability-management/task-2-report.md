# Task 2: Skill imports, publication and restoration

Status: implemented and verified; root retains main routes, worker startup, API documentation and UI ownership.

Implementation commit: `775a0a0`.

## Delivered

- `internal/skills/imports.go`: ZIP and standalone SKILL.md parsing, deterministic multi-package discovery, repository subdirectory selection, existing frontmatter/content hashing validation, and exact package/archive limits.
- GitHub HTTPS-only owner/repository parsing; branch/tag/commit refs resolve to immutable commit before ZIP download. Requests and all redirects are restricted to official GitHub hosts. Private credentials go only to the API host and are stripped on archive-host redirects. Bounded SHA-only metadata and archive bodies; no repository code or hooks execute.
- `internal/control/skill_imports.go`: project-hashed upload and candidate staging, content-bound idempotency, private job inputs, immutable publication by content version, success-only CAS resource mutation, preservation of resource aliases/override, and exact-resource historical restoration via a new CAS revision.
- `core.SkillSource.Provenance` contains source kind, canonical GitHub repository, requested ref, resolved commit, selected package path, content version and import job ID. It never contains a credential or server staging path.
- `internal/skills/registry.go`: imported content drift is rejected before preparing future Run snapshots; aliasing remains independent of original content identity. Previously admitted Run packages retain their original content-addressed snapshots.
- `internal/httpapi/skill_imports.go`: separately registered administrator-only import/create/apply/restoration routes with Problem JSON, Idempotency-Key, management-job Location, resource Location and ETag. Root has wired the route registration.
- Nineteen new top-level tests cover protocol, safety and lifecycle behavior. Contract: `data/capability-management-2026-11-26/skill-contracts.md`.

## RED evidence

- `task-2-skills-red.log`: assertion failures for missing discovery, path/symlink/device/duplicate/size protections and GitHub protocol.
- `task-2-control-red.log`: assertion failures for absent upload staging/publication and runtime/raw-token rejection (real isolated MySQL).
- `task-2-http-red.log`: expected route 404 before the import routes were implemented/wired.
- `task-2-limits-red.log`: Unix ZIP hardlink target metadata was accepted; regression now rejects it.
- `task-2-alias-red.log`: updating an imported resource discarded alias/override; regression now preserves both.
- `task-2-github-sha-red.log`: SHA-only media fixture rejected JSON commit handling; implementation now uses GitHub SHA media type so large commit diffs cannot block ref resolution.
- `task-2-drift-red.log`: imported source modification was silently snapshotted; registry now rejects provenance hash drift.

## Verification (all logs under data/capability-management-2026-11-26)

1. `go test ./internal/skills -count=1`: PASS, including exact 1 MiB file, 8 MiB package, 256 files, 20 MiB upload ZIP, 64 MiB GitHub ZIP and 128 MiB decompression boundaries and +1 rejection. `task-2-skills-green.log`.
2. `python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test ./internal/control ./internal/httpapi -run TestSkillImport -count=1`: PASS. `task-2-api-green.log`.
3. Final-code `python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test -race ./internal/skills ./internal/control ./internal/httpapi -run 'TestSkillImport|TestImport|TestGitHub|TestImportedSkill' -count=1`: PASS all three packages, no race reports (27.492s / 6.743s / 4.077s). `task-2-targeted-race.log`.
4. Full-project `python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test ./...`: all packages pass except `internal/httpapi/TestApprovedHTTPContractMatchesRoutesAndOpenAPI`, which reports the newly added management/auth/import routes missing from the root-owned route inventory/OpenAPI. `task-2-full-go.log`. Root notified; API documentation integration remains root work.
5. Earlier broad package race run (`go test -race ./internal/skills ./internal/control ./internal/httpapi`) encountered that same contract failure and the auth worker's then-intentional `TestCLIAuthMissingPrivateConnectionReturnsLinkAndRevokedSessionCannotReturn` RED. Auth worker confirmed fixed; subsequent full-project control suite passed. No data race warning. `task-2-race.log`.
6. Owned-file gofmt and `git diff --check`: clean.

All database integration tests use `testutil.MySQLDSN` task-owned schemas and temporary filesystem roots. GitHub protocol tests use a real local HTTP server behind a transport that retains official request URL validation. No private provider account, live data or real token was used.

## Remaining integration notes / limits

- Root must register management worker handler `Handle("skill_import", m.RunSkillImport)` at process startup, and finish OpenAPI/generated schemas/UI integration and the final full race run.
- GitHub Enterprise and arbitrary download hosts are intentionally unsupported by the approved github.com-only design. Private GitHub credentials use project vault references with purpose `cli`; no raw tokens or environment references are accepted by import creation.
- Upload and immutable package retention currently has no automatic garbage collection. No live data cleanup was attempted.
- Primary protocol references: https://docs.github.com/en/rest/commits/commits#get-a-commit (SHA media type, branch/tag/SHA refs); https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-zip (redirecting archive download and private temporary links).

## Host integration correction

Root's actual Host acceptance exposed a trusted deployment root alias issue: macOS `/var` resolves to `/private/var`, so the existing managed-path comparison rejected legitimate imports. RED: `TestSkillImportTrustedDataRootSymlinkSupportsApplyUpdateRestore` with an explicit configured root symlink (`task-2-dataroot-red.log`). Fixed only trusted data-root canonicalization in `Manager.ManagedPath` and import storage helpers; managed child symlinks remain rejected. All Skill control integration tests pass in `task-2-dataroot-green.log`; actual `TestHostRunsManagementJobs` PASS (6.789s) in `task-2-host-green.log`; explicit trusted-root/child-symlink regression passes with race (2.052s) in `task-2-dataroot-race-green.log`. Skill HTTP tests pass (1.424s) in `task-2-path-http-green.log`. This also keeps restoration's stored package path canonical and consistent with publication.

## Combined preview result regression

Reviewer found the previous 256 KiB management-result cap could strand valid combined imports. Added a real MySQL completion test with 128 candidates × 32 tiny files; RED is `task-2-combined-preview.log` (MANAGEMENT_RESULT_TOO_LARGE, old 256 KiB cap). Root fixed generic management results to permit serialized UTF-8 JSON up to 8 MiB and terminally fail oversized results without truncation. The combined candidate test now PASS (3.829s), `task-2-combined-preview-green.log`. The human/machine API documents state the bound and failure code. Existing Skill patch replay/path compatibility checks also pass in `task-2-path-compat-green.log`.
