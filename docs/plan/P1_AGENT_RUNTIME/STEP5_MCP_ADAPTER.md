# STEP5 — MCP adapter and unified capability access

Status: 待实施

## Goal
Expose curated capabilities over MCP while preserving the same dispatcher, policy, idempotency, task and audit path used by HTTP and human UI.

## Change surface
- apps/factory/mcp/
- apps/factory/tools/
- docs/AGENT_ENGINEERING.md
- docs/STANDARDS.md
- docs/API.md

## Implementation
1. Pin the MCP protocol revision supported by the adapter and document compatibility.
2. Publish registered tool catalogue from validated ToolSpec metadata.
3. Map MCP invocation to the same internal dispatcher.
4. Bound request/response size, timeout and output sensitivity.
5. Redact secrets and internal filesystem locations.
6. Add protocol negotiation and unsupported-version behavior.
7. Add parity tests proving HTTP/MCP authorization equivalence.

## Verification
- go test ./...
- MCP protocol adapter tests and policy parity tests.

## Completion criteria
- MCP and HTTP invocations produce identical business, audit and task behavior.
- Unsupported protocol/schema versions fail explicitly.
- MCP does not expose hidden or unrestricted capabilities.
