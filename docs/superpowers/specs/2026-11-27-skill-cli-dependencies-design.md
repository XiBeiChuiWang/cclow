# Skill CLI dependencies and manual software discovery

Approved direction: preserve SKILL.md; optional cclow.yaml declares schema_version:1 and requires.cli [{name,version?}]. Operators may install software themselves. Platform discovers/checks a configured tools/bin directory and explicit CLI bindings; Agent selection of Skills resolves CLI dependencies automatically. Preserve managed installation, CLI authorization and existing pure Skills.

## Data and boundaries

- Manifest <=64 KiB, <=32 unique named CLI dependencies; strict YAML fields, one document, no aliases; no installation commands or secrets. Version ranges use standard SemVer constraints, including ^1.0.0. Invalid present manifests reject import; absent manifests preserve existing snapshots and hashes.
- SkillSource.cli_requirements optionally adds operator-maintained requirements for third-party Skills without modifying imported packages. Package content version remains the imported content identity; resolved Agent config pins the effective requirements.
- CLIBinding.provides declares logical CLI names, default ID compatibility; version_args optionally replaces --version. Existing command/environment/auth remain authoritative. Agent explicit bindings win where one uniquely matches; otherwise uniquely matching same-environment bindings are selected. Ambiguity is explicit, no arbitrary selection. If no binding exists, use the environment's cli_root/bin/<name> entry with no assumed authorization.
- ExecutionConfig.cli_root is an absolute software root, optional. Deployment environment.cli_root supplies local default; default is data_root/tools. Docker roots refer to container image paths; never inspect host PATH as proof of container availability. Root discovery follows links only within that root; explicit administrator bindings may use external absolute paths.
- Software directory is separate from authorization profiles. Software probes never inherit model/platform/database/channel credentials or account profiles, never log raw command output and only return parsed version/error codes. Checking software does not establish that an account is authorized.
- Pure Skills keep working. Missing/ambiguous/incompatible dependencies remain configurable and do not prevent Core startup or saving/importing unrelated resources. A Run fails with a specific dependency error before model/CLI business execution.

## Checking and execution

- Startup/background sweep every 60 seconds; admin refresh creates a management job. GET only reads cached inventory (initial state unchecked), with current node ID, environment and timestamp. At most 128 discovered entries and 128 explicit bindings per scan; bounded process output; version timeout 5 seconds, bounded overall context, no implicit shell for version argv.
- local probes inspect executable metadata and run with an isolated temporary HOME and clean PATH matching the execution environment. Docker probes run in the configured digest-pinned image with read-only managed CLI mounts, no auth/profile and no network. Never use the installer container's permissive networking for a check.
- Runtime guard rechecks required executables. Local snapshots resolve symlinks to actual executable and capture metadata fingerprint including device/inode/change time; detected replacement/deletion fails the pinned Run instead of silently following a new link. Docker uses checked inventory identities and runs a batched identity-only check in the actual image before execution; version results may remain cached. Legacy PATH argv names are resolved in the actual environment before pinning. Operators should install upgrades in new package directories and switch entry links; arbitrary in-place changes to transitive npm/Python dependencies are not an immutable environment guarantee.
- First version does not introduce execution scheduling/affinity or claim shared software is account isolation. Inventory is explicitly per node/environment; local remains the previously documented execution trust model.

## API and console

Admin only additions:
- GET /admin/v1/tenants/{tenant_id}/environments/{resource_id}/cli-tools — cached inventory and software root, no secret material.
- POST .../environments/{resource_id}/cli-checks — idempotent 202 ManagementJob, result inventory, normal job cancellation/history.
- GET .../skills/{resource_id}/dependencies?environment_id=... — effective requirements and per-environment cached status.

CLI console leads with server directory and detected software; allows refresh and binding an existing detected entry, retaining optional platform install. Skills show declared dependencies and missing/version state, with editable supplemental requirements. Agent selection explains automatic CLI association. No changes to C authentication, end-user identity or current app credential.

## Acceptance

Use real isolated MySQL schemas for control/API tests; no production schema changes. Manifest validation/import hashes, dependency association/auth inheritance/ambiguity, actual local probes/timeout/environment filtering, Docker protocol fixture and available real Docker image, cached-only GET, admin/C separation, manual binding and frontend requests. Preserve existing8080, update preview8081/8090 after checks, keep Filewise8092 working. Create the preview software root but do not install arbitrary downloaded code or copy another project's login state.
