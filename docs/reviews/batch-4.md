# Batch 4 review: MCP and external retrieval

Independent read-only reviewer: batch4_review, e0c068b..2d32e7a. Three Important findings, no Critical/Minor findings.

All three were reproduced with failing regressions and fixed in one pass:

- Oversized completed MCP responses now return EXECUTION_UNKNOWN and pause the Run, avoiding an ordinary failure that could provoke a second mutation. `TestOversizedCompletedMCPResultRequiresReconciliation` RED→GREEN.
- Failed discovery/transport retires its scoped session. A later independent discovery reconnects; an uncertain persisted invocation still cannot replay. `TestRestartedRemoteMCPReconnectsOnLaterDiscovery` RED→GREEN.
- Context projections retain bounded excerpts from every retrieval hit paired with document/source IDs and URLs. `TestRetrievalProjectionKeepsEachHitEvidencePaired` RED→GREEN.

Full real MySQL/Docker race suite, go vet and host build passed after fixes. No deferred minors. Local/remote controlled MCP and retrieval services were used; no real model/company API credentials were consumed.

## Rulings made

1. Ruling: Continue unattended on the feature branch with separate batch acceptance — user approved implementation before sleeping — final integration remains reviewable rather than a direct master merge.
2. Ruling: Use the official Go MCP SDK and a trusted Docker CLI for stdio container transport — avoids a second JSON-RPC or Docker attach protocol implementation — deployments using local MCP also need the Docker CLI binary.
3. Ruling: Names use mcp_ plus a stable hash, with original server/tool metadata in persisted route — OpenAI-compatible vendors restrict function name characters and length — operator-facing names are less readable but original identity remains inspectable.
4. Task 2: Ruling: disable SDK MultiRoundTrip in addition to sampling/elicitation and HTTP reconnect retries — v1.8.0 enables an automatic input-required retry middleware by default — peers requesting interaction receive an explicit unsupported capability result instead of a second business call.
5. Task 2: Ruling: configured offline MCP discovery fails the affected Agent Run with MCP_UNAVAILABLE, while host readiness and other tenants continue — prevents silently omitting configured capabilities — an Agent that could answer without that configured server must remove/deselect it or retry later.
6. Task 3: Ruling: request MCP protocol 2025-11-25 through the official SDK's negotiation — stable request/response discovery avoids the SDK's newer stateless capability cache and optional interaction semantics — peers supporting only newer protocol versions may need a future explicitly tested adapter update.
7. Task 3: Ruling: validate pinned MCP JSON Schema locally before dispatch, with remote schema loading disabled — malformed model arguments must become a safe tool error rather than an ambiguous business call — unsupported schema dialects/references are explicitly rejected.
8. Task 3: Ruling: managed MCP containers enable AutoRemove and explicit owned-label cleanup on close/failure — sessions differ from recoverable one-shot execution tasks — a daemon outage can still require operator cleanup of labeled containers; uncertain business calls remain paused.
9. Task 4: Ruling: HTTP retrieval hits require source_id in addition to document_id — validates the configured knowledge scope on response instead of trusting a service's implicit default — older external APIs need a thin translation adapter.
10. Task 4: Ruling: retain citation references separately from long evidence data in ToolResult — bounded context projection must not remove the source URL with a truncated snippet — unusually large citation collections may still fail the explicit context budget.
11. Final: Ruling: empty retrieval snippets remain valid distinct hits, but cannot substantiate claims — no false no_hits or fabricated snippet is created — answer quality still depends on the model honoring evidence instructions.
12. Final: Ruling: daemon-outage cleanup remains the explicit operator limitation above; absent later-batch features remain required follow-on work — these do not invalidate this capability batch — final deployment/fault checks and operator procedures remain necessary.
13. Final: Ruling: reviewer did not rerun reported integrations — author reran full real MySQL/Docker race suite after fixes — independent environment confirmation is weaker until CI/live deployment.
