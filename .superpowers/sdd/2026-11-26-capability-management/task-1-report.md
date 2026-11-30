# Task 1 report — management jobs and CLI installation

Status: implementation complete; owned targeted tests and race checks pass. Global integration verification remains with the coordinator.

## Implemented

- Flat `core.ManagementJob` with private request/lease fields; MySQL persistent queue, tenant scope, request-key conflict detection and replay, cancellation, 64 KiB UTF-8-safe logs, fenced completion and publication, 10 minute worker deadline. Lost running or canceling leases become `needs_attention`; commands are never replayed after lease loss. Admission uses existing check queue and active limits.
- `Manager.DataRoot`, generic CreateManagementJob, ManagementHandler, NewManagementWorker/Handle/Start/Close/Once. CLI handler registers automatically; Skill/auth handlers register explicitly before Start.
- Administrative CLI npm prefix, Python venv/pip, and explicit argv command installers; clean child environment and per-tenant/environment/version directories. Executable must resolve within its version directory and be a regular executable. Version discovery is a bounded five-second best-effort `--version`; unsupported versions produce warning/empty actual_version rather than blocking installation (coordinator direction).
- Docker installation uses fresh dedicated disposable containers and persistent version mount, selected image runtime, bridge package network when runtime network is none, bounded logs, cleanup. Agent bindings mount the installed version read-only through existing runtime mounts. No host npm/pip is required for Docker installations. Missing runtime errors explicitly. Installation publishes via existing configuration CAS only after file verification; canceled/lost jobs cannot publish. Failed and stale-CAS updates retain old binding.
- HTTP `registerManagement(h)` defines list/get/cancel management jobs and create CLI installation; coordinator owns route/host wiring. `installation_id` added to CLIBinding; auth worker commits shared resources.go to avoid staging overlap.

## API and host integration

Full early contract: `data/capability-management-2026-11-26/cli-contracts.md`.

POST `/admin/v1/tenants/{tenant_id}/cli-installations` + Idempotency-Key:
```json
{"id":"tool","environment_id":"local","kind":"command","install_command":["/bin/sh","-eu","-c","mkdir -p bin; ..."],"executable":"bin/tool","expected_version":1}
```
`kind` may be `npm`/`pip`; those require `package` and optionally `version`. New binding omits expected_version; existing binding requires matching number. `install_command` is argv; cwd is version directory. Success HTTP is 202, flattened ManagementJob, Location `/admin/v1/tenants/{tenant_id}/management-jobs/{id}`. Job status terminal success `succeeded`; result includes `installation_id,binding_id,environment_id,kind,package,version,actual_version,executable`. Private request and lease fields never serialize. List returns standard core.Page.

Host registration:
```go
admin.registerManagement(h)
worker := control.NewManagementWorker(manager)
worker.Handle("skill_import", manager.RunSkillImport) // owned by Skill module
// register auth handlers before Start
worker.Start(ctx)
// shutdown with bounded context
worker.Close(shutdownCtx)
```

## RED evidence

All logs are local ignored artifacts under `data/capability-management-2026-11-26/`:
- task-1-red.log: expected new Store management methods undefined.
- task-1-install-red.log: expected installer types/functions undefined.
- task-1-version-red.log: `TestManagementInstallAcceptsExecutableWithoutVersionFlag`: CLI_VERIFICATION_FAILED before best-effort probe change.
- task-1-cancel-red.log: expired canceling lease remained `canceling` before recovery fix.
- task-1-long-target-red.log: MySQL Error 1406 operation column overflow before hashed idempotency operation identity.
- task-1-publication-red.log: WithManagementPublication undefined before fencing implementation.
- task-1-unicode-red.log: MySQL Error 1366 from truncated UTF-8 before safe byte cap.
- task-1-docker-log-red.log: ENVIRONMENT_UNAVAILABLE on >2 MiB Docker logs before bounded streaming.
- HTTP test first returned 404 before coordinator route registration, then passed after wiring.

## GREEN evidence

`python3 data/runtime-admin-implementation-2026-11-26/with-mysql.py go test -race ./internal/store/mysql ./internal/control ./internal/environment ./internal/httpapi -run 'TestManagement|TestCLIInstallation' -count=1`

Final output (task-1-race-final.log): all four packages pass. Covers actual local executable, clean env, actual offline npm tarball and pip wheel, no global install, durable reopen/no replay, cancellation, stale completion and publication, Unicode/log bounds, target length, old binding on installer failure and concurrent CAS change, HTTP auth/isolation/cancellation and private field omission. Lease expiry tests use deterministic SQL expiry in private databases; earlier millisecond sleeps were replaced after race load exposed timing flakes.

`CCLOW_TEST_DOCKER_IMAGE=python@sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b CCLOW_TEST_DOCKER_SOCKET=/Users/zhangxiang/.docker/run/docker.sock go test ./internal/environment -run TestManagementDockerRealInstall -count=1 -v`

Pass: command, offline pip wheel, explicit missing-npm runtime; dedicated containers removed. task-1-docker-real-green.log. Docker protocol fixture additionally validates create/start/inspect/log/delete, persistent writable install mount and >2 MiB output handling. Docker npm cannot be tested successfully with the available Python-only image; its missing runtime behavior is tested.

## Broader checks / remaining integration work

Full `go test -p 1 ./... -count=1` was run using the private MySQL helper (task-1-full-go.log). Packages cmd, agent, application, artifact, auth, config, context, control, core, delivery, environment, mcpclient, model, processtool, secret, tools and webconsole pass. Full run caught:
- `TestApprovedHTTPContractMatchesRoutesAndOpenAPI`: new task routes await coordinator's approved API/OpenAPI updates.
- `TestGitHubRedirectStripsPrivateTokenAndDefaultRef`: concurrent Skill worker's SHA-only media-type change; reported to owner.
- MySQL package's generated `_testmain` referenced an old test name because this agent renamed that test while the serialized suite was still progressing. Fresh targeted race build passes; coordinator should rerun stable full suite.
An earlier overlapping affected-package run saw existing `TestLeaseRecoveryRejectsStaleOwner` timing failure and pre-wiring HTTP404; no claim is made that this earlier global run passed. No live database/config/secrets were modified; no credentials printed. No global package installs or real CLI account/business operations were run.

Task-owned code passes `git diff --check`. Coordinator owns final API generation, complete stable Go race suite, frontend tests/build, preview integration and push.
