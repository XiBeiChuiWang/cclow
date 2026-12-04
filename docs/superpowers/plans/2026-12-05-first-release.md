# Agent Core First Release Implementation Plan

> **For agentic workers:** Use the documented slice contracts, test behavior first, and integrate each slice continuously.

**Goal:** A new independent multi-tenant backend with recoverable runs, Feishu, HTTP/SSE, model and capability adapters, and a management console.
**Architecture:** Domain values are shared; application/runtime own their ports. Hertz, MySQL, model, local execution, and Feishu are adapters. Keep slow calls outside database transactions.
**Tech Stack:** Go, Hertz, MySQL 8.4 (Docker in development), React/TypeScript.
**Spec:** [Reviewed design](../../design.md), updated with the conversation's Agent policy configuration.
**Defaults:** 12 main calls (retry attempts count), 24 tools, 300 seconds of execution, 32,768 context cap bounded by the model, 4,096 output tokens, 75% of usable input budget triggers compaction, up to 2 summaries per run. Configure these on the Agent's model/strategy form.

## Review focus

- Two concurrent submissions with the same idempotency key and distinct callers.
- A committed external effect whose result was lost across a process restart.
- Cancellation racing with terminal commit and late output.
- Model/authorization change between a tool declaration and startup.
- Scope checks on SSE, attachment bytes and resource configuration; closure of an idle stream must not cancel its run.
- Long or multi-modal context and repeated compaction after interrupted summaries.

## Slices

1. MySQL store with migrations, stable principals, run FIFO and leases, atomic transitions, durable events; exercise against the Compose database.
2. HTTP application and runtime with deterministic provider integration tests before live credentials, replay/cancel, tools and separate checkpoints.
3. Model Responses adapter, file storage, local managed commands, stdio and HTTP MCP; test subprocess and protocol fixtures.
4. React console and Feishu adapter, existing route contracts, auth boundary and golden smoke flows.
5. Verify normal/exception scenarios together, document demo and known external-credential limits, review the independent project.

