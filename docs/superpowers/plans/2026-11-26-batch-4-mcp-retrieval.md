# Batch 4: MCP and Retrieval Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Connect tenant-scoped local/remote MCP and external knowledge retrieval to the existing durable Loop.

**Architecture:** Run configuration freezes selected server/source policies. An optional context-aware ToolCatalog discovers definitions before each model step; the exact declaration is persisted with every invocation. MCP sessions are owned by tenant, conversation and server configuration version. Local servers run continuously in managed Docker containers through a trusted Docker CLI transport. Retrieval uses an injected provider and a bounded HTTP adapter.

**Tech Stack:** Existing Go/Hertz/MySQL/Docker; official github.com/modelcontextprotocol/go-sdk v1.8.0 (actual installed primary source inspected; includes StreamableClientTransport, CommandTransport and negotiated protocol versions), standard HTTP.

**Spec:** `docs/superpowers/specs/2026-11-26-cclow-agent-core-design.md` §§7.4–7.5, 11 and 18.9.

## Global Constraints

- All connections, visibility, authentication and knowledge source IDs derive from trusted tenant configuration.
- Local MCP runs in managed containers, never a tenant-supplied host process. Continuous calls share the same scoped server instance.
- No sampling, elicitation, OAuth product, MCP Server product or indexing pipeline.
- Discovery cannot invoke business tools. Persist call intent and its exact tool definition before dispatch.
- Recovered ordinary MCP calls with unknown outcomes pause; never silently resend a mutation. Cancellation is a request, not rollback.
- Resource/prompt/tool data remains external content and cannot become host system instructions.

## Review Focus

- Same server ID and tool name in two tenants must not share credentials or sessions (Task 2).
- Server schema changes between declaration and execution must fail before dispatch; refresh affects later model steps (Tasks 1–2).
- Disconnect/cancel after a remote mutation must not cause replay on recovery (Task 2).
- Local MCP long-lived container cleanup and resource limits must hold on failed handshakes/shutdown (Task 3).
- Retrieval may return no hits, empty snippets, wrong source IDs, oversized bodies or failures; never fabricate evidence or broaden scope (Task 4).

## Task 1: Versioned extension configuration and dynamic declarations

**Files:** core/extensions.go, core tools/contracts/types, config/extensions.go, tools/router.go, agent/runtime.go, store/mysql/tools.go, related tests.
**Interfaces:** MCPServer {ID,Transport,Endpoint,BearerTokenEnv,Command,Execution,AllowedTools,ResourceURIs,PromptNames,TimeoutSeconds}; KnowledgeSource {ID,Endpoint,APIKeyEnv,SourceIDs,TimeoutSeconds,TopK}; Agent selects MCPServerIDs/KnowledgeSourceIDs; AgentConfig freezes selections. ToolCatalog.ResolveDefinitions(ctx,AgentConfig,conversationID) ([]ToolDefinition,error). ToolDefinition.Route *ToolRoute {Adapter,ServerID,Name,Kind,Version}; ToolInvocation.Definition stores the complete exact declaration. Router uses explicit namespaces for dynamic adapters; static executors retain their interface.
- [ ] RED: reject bad/duplicate/cross-reference config; preserve nil-all versus explicit-empty selection; runtime discovers and persists route/schema before a call. Run focused packages: expected missing types/behavior.
- [ ] Implement strict validation, secret references only, per-step discovery, duplicate checks, persisted declarations, exact request/declaration equality.
- [ ] GREEN: real MySQL/Docker full race suite; commit `feat: resolve versioned extension tools per model step`.

## Task 2: Remote MCP discovery, calls, resources and prompts

**Files:** internal/mcpclient/manager.go, remote.go, tools.go and tests; host wiring.
**Interfaces:** Manager(ctx,Options{DataRoot,DockerSocket,DockerBinary,HTTPClient}) implements ToolExecutor/ToolCatalog/ToolNamespace and Close. Bounded session cache keyed by tenant/conversation/server hash; disabled optional client capabilities. Names use OpenAI-compatible mcp_ + hashed stable identity. Discovery filters allowed tools; explicit resources/prompts have separate declarations and pinned allowlists.
- [ ] RED: official SDK httptest server discovery/call, same IDs across tenants with separate auth, prompt/resource data, schema mutation, timeout/cancel and recovered invocation no resend. Expected missing adapter.
- [ ] Implement bounded result conversion with original server/tool/source metadata, no raw error credential leakage, no automatic business-call retries. Preserve known MCP isError as tool failure; ambiguous transport outcomes return EXECUTION_UNKNOWN. Cache bound 128 connections, evict idle unused entries; close sessions on shutdown.
- [ ] GREEN: full race suite; commit `feat: connect tenant-scoped remote MCP services`.

## Task 3: Managed continuous local MCP transport

**Files:** environment/mcp.go, mcpclient/local.go, real Docker JSON-line fixture and tests, config/docs.
**Interfaces:** environment.Docker.MCPCommand(ctx,tenant,conversation,server) returns trusted *exec.Cmd and idempotent cleanup. Fixed executable Docker CLI only; no host shell. Pinned image and execution policy reuse existing validation, readonly tenant CLI mounts, scoped workspace, explicit environment references, no inherited platform secrets. Transport owns its container across calls; new service process creates a fresh connection, never replays uncommitted business calls.
- [ ] RED: real Docker Python stdio MCP fixture, two calls share server counter, other conversation isolated, secrets not argv/inherited, resource policy inspected, failed handshake and close remove container. Expected no local transport.
- [ ] Implement Docker command preparation with controlled config/environment and resource flags, cleanup by exact owned container name. Do not switch default Docker context.
- [ ] GREEN: real Docker/MySQL full race suite; commit `feat: run continuous local MCP servers in managed containers`.

## Task 4: External retrieval provider and integration acceptance

**Files:** core/retrieval.go, retrieval/http.go/tools.go, host/config/examples/README, tests.
**Interfaces:** RetrievalProvider.Search(ctx,RetrievalRequest) (RetrievalResult,error), request has trusted TenantScope, SourceIDs, query/top_k/filters/cursor. Result contains document/chunk/title/snippet/url/score/source_version. Tool adapter exposes per-configured-source retrieval declarations with bounded parameters. HTTP request injects trusted scope/credential, no redirects; source IDs validated on return. Explicit read-only contract permits retry after recovery; no provider indexing.
- [ ] RED: captured request scope, cross-source rejection, 0 hits vs empty snippet, auth/timeout/oversize, recovered pure read, actual runtime model→retrieval/MCP→answer. Expected missing adapter.
- [ ] Implement bounded HTTP results, typed error conversion, immutable selected configuration and full example. Update implemented capability docs without claiming live external credentials were tested.
- [ ] GREEN: full real MySQL/Docker `go test -race ./...`, `go vet ./...`, `go build ./cmd/cclow`; commit `feat: retrieve scoped external knowledge with source evidence`; independent batch review.
