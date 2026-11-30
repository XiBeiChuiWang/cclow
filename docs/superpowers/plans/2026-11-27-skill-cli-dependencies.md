# Skill CLI dependencies implementation plan

> **For agentic workers:** Execute inline using superpowers:executing-plans; the user approved implementation. One fresh whole-branch review after complete checks.

**Goal:** Make CLI-backed Skills discoverable and usable with administrator-installed software.
**Architecture:** Strict optional manifest extends existing Skill snapshots. Configuration resolves dependencies into existing CLI commands and authorization. A node-local monitor probes software in the actual execution environment and provides admin inventory plus runtime guards. Reuse management jobs and existing console.
**Tech Stack:** Go/Hertz/MySQL, React/TypeScript/Vite; existing YAML decoder and a pinned SemVer library.
**Spec:** docs/superpowers/specs/2026-11-27-skill-cli-dependencies-design.md

## Global constraints

Optional/backward-compatible fields; no auto execution of imported scripts; admin-only inspection endpoints; clean credential-free probes; local/Docker actual environment; no DB teardown of user schemas; preserve pre-existing docs changes and existing8080. No new final-user identity work.

## Review focus

- Malicious manifest fields, duplicate requirements, oversized/alias YAML and tampered content identity.
- Ambiguous/wrong-environment CLI selection and conflicts with existing credential/profile references.
- Escaping/broken links, directory swaps, missing interpreters, noisy/hanging version commands and leaked host secrets.
- Cached inventories across nodes/config changes; GET must not execute software; guard must precede model/business execution.
- Console/schema/contract consistency and pure-Skill backward compatibility.

### Task 1 — Manifest and configuration assembly
Files: core/skills/process/tools types; skills/manifest.go and registry/imports; config/skill_cli.go/resources.go/config.go; corresponding tests.
Interfaces: CLIRequirement{Name,Version}; SkillRequirements{CLI}; ParseManifest([]byte)(*core.SkillRequirements,error); automatic selection augments Agent CLI IDs and produces CLICommand dependency metadata. Config.Resolve finalizer can attach node-specific identity without changing pure config validation.
- [x] Add failing parser/import/auto-resolution tests for valid/missing/unknown/duplicate/alias/range manifests, third-party additions, shared CLI/auth reuse, root fallback, wrong environment and ambiguity.
- [x] Implement strict parsing and SemVer helpers; preserve no-manifest hashes; assemble dependencies before execution references and config hash.
- [x] Run skills/config/core tests and commit.

### Task 2 — Probes, monitor and runtime guard
Files: environment/cli_inventory*.go and tests; control/cli_inventory.go/guard.go/manager.go; cmd/cclow/main.go.
Interfaces: CLIProbeTarget/CLIToolStatus/CLIInventory; ProbeCLIs(ctx, execution, targets, options); monitor cached Inventory/Refresh/Validate and config pin finalizer. Software results exclude raw stdout and account material.
- [x] Failing actual local tests: root discovery/internal link/escape/non-exec/missing/timeout/no-host-secrets; range matching and modified pinned executable. Docker fixture asserts image/no credentials/read-only/network none and supports actual container result.
- [x] Implement bounded probes and node cache, startup/periodic refresh, runtime guard before model calls; include root/bin in execution PATH.
- [x] Run environment/control tests (isolated MySQL), race checks and commit.

### Task 3 — Admin endpoints and contracts
Files: control management job/Skill dependency services; httpapi/cli_inventory.go; admin paths/components/approved ledger; generated schemas/docs.
Interfaces: cached GET inventories; idempotent POST check jobs; GET per-Skill requirements with optional environment. Results use existing ManagementJob contract.
- [x] Add failing API tests for C/admin separation, environment/project isolation, no-exec GET, repeated check job key, missing dependencies and declared import preview.
- [x] Implement handlers/services and update independently owned admin contract and route approval ledger; regenerate.
- [x] Run API/control tests and generator --check; commit.

### Task 4 — Console and handoff
Files: CLI inventory view/CLIManagement/SkillManagement/ResourceForm/config schema; tests; docs/api/skill-cli-dependencies.md and examples; preview deployment config/root.
- [x] Write failing UI tests for inventory refresh/existing-entry binding and Skill dependencies/supplemental requirements.
- [x] Implement directory-first flow and dependency display; retain optional installer and authorization screens.
- [x] Run full Go race suite/vet, frontend tests/build, contract generator/check and py_compile as applicable. Read-only live probe + manual registration against preview; preserve existing services/data, inspect browser and save screenshot.
- [x] Fresh reviewer, one important-fix pass with regression tests; commit source/docs and deliver actual software path/config instructions/limitations.

## Completion evidence

- Full isolated-MySQL `go test -race -p 1 ./...` passed after review fixes; latest environment race suite passed after the additional real-image test.
- Frontend 57/57 tests, TypeScript/Vite build, `go vet ./...`, Linux environment cross-build, generator `--check`, and whitespace checks passed.
- Actual pinned Python Docker image verified PATH resolution, stable identity across containers, and rejection of a timestamp-preserving replacement in a read-only managed software mount.
- Independent whole-branch review found four Important issues, all fixed in one pass with RED→GREEN regressions: runtime Docker identity checks, framed inventories larger than64KiB, existing PATH-based bindings, and timestamp-preserving replacement.
- Preview8081/8090 serves the implementation; existing Filewise8092 and original8080 remain healthy. Existing Filewise feishu-cli1.0.100 is detected as available. Software root and bin/packages directories created; no account profiles copied.
- Retained boundaries: transitive dependency trees are not immutable snapshots (upgrade into new directories); local execution retains the trusted-host model and does not offer OS tenant isolation (use Docker where required).
