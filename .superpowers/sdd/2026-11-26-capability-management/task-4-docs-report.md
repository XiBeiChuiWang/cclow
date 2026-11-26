# Task 4 documentation/contracts subtask

Completed domain-owned OpenAPI source declarations and generated JSON/Markdown for all 22 new operations: persistent management jobs and installs, Skill import/apply/restore, administrator Provider/Connection/jobs/input/session APIs, current-user runtime authorization, public one-time connect/callback, and Feishu connection diagnostics. The generator itself required no change.

## Inventory and ownership

- Admin: 148 total operations, including protected metrics (147 `/admin/v1/*`).
- Runtime: 41 total operations: 34 `/v1/*`, two Feishu/Webhook ingresses, two public connect operations, three public health/contract endpoints.
- Core total: 189. Existing 131 numbered legacy mappings remain intact; appended approved-design A.4 lists new operations separately.
- Strict inventory test now parses approved admin/runtime/connect additions and verifies exact counts, live Hertz routes, operation IDs, domain separation, security and schema resolution.
- Added capability-specific contract test for hidden management inputs/lease fields, current-user ownership input restrictions, public connect security exceptions, readonly Run credential_context, multipart/JSON import alternatives and required capability schemas.

## Contract detail

New schemas cover flattened management jobs and result variants, installer requests/results, Skill candidates/provenance/apply/restore, authorization binding/provider/connection/session/job/input, independent runtime create shape and Feishu status. Existing CLI Binding gains auth/installation_id; Skill source gains provenance; Run views gain readonly credential_context; Feishu channel schema gains mode and webhook-only Verification Token requirement. Root was notified of the regenerated frontend schema before final commit.

Each new path declares request/response schemas, path/query/header parameters, independent authentication, error Problems, applicable status codes and Location/ETag/replay headers. 429 queue admission/Retry-After is explicit. Public serialized management result is bounded at 8 MiB; oversized results terminally fail MANAGEMENT_RESULT_TOO_LARGE without truncated candidates.

Authorization metadata creates/revokes/jobs persist idempotency but currently omit the replay response marker; Provider/Connection creates have no single-resource GET/Location. Session creation always returns a fresh ten-minute bearer capability and stdin is ephemeral; neither caches/replays responses or requires a key. Lists return all visible rows with has_more=false, no cursor (auth worker removed the old silent LIMIT 100 after a regression test).

## Human guide

`docs/api/capability-management.md` provides Chinese setup and every new endpoint, installation/GitHub/apply examples, credentials/ownership, CAS version distinctions, exact archive limits, lifecycle polling/cancellation, public_url/proxy setup, current Feishu OAuth v3/form/PKCE/identity/refresh behavior, private/group constraints, Profile output buffering/redaction and explicit CCLOW_AUTH_INSTRUCTION adapter markers, WebSocket versus webhook setup, and diagnostics. It explicitly explains standard-protocol differences.

`docs/api/README.md`, root README and approved capability design reflect the new counts, setup, public OAuth callbacks independent of message reception, current v3 Token exchange and user-approved WebSocket mode. Public source links are included. Generated per-operation admin/runtime Markdown remains sourced from the independent JSON declarations.

## Verification

- `python3 scripts/generate-api.py`: PASS.
- `python3 scripts/generate-api.py --check`: PASS; independent JSON, compatibility OpenAPI, generated Markdown and frontend schema are current.
- `go test ./internal/httpapi -run 'TestApprovedHTTPContractMatchesRoutesAndOpenAPI|TestCapabilityContractOwnershipAndEphemeralBoundaries' -count=1`: PASS, `data/capability-management-2026-11-26/task-4-contract-green.log`.
- New capability ownership test was observed RED before schemas existed (`task-4-contract-red.log`).
- All six fenced JSON examples in the Chinese capability guide parse successfully.
- `git diff --check` over owned documentation/generated/test files: clean.
- Root retains final full-repository/race/frontend/Host acceptance, main wiring, all UI and webconsole ownership.

No real OAuth account, private GitHub credentials, production database, live business command or outgoing user message was used.
