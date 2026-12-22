# Standards and Interoperability Baseline

This document selects standards for contracts and quality. It does not require implementing every feature of every standard.

| Concern | Baseline | Adoption rule |
|---|---|---|
| HTML semantics | WHATWG HTML Living Standard | Semantic document structure, native forms, predictable browser behavior |
| CSS | Current W3C CSS specifications appropriate to target browser support | Native CSS; use design tokens and progressive enhancement |
| Accessibility | WCAG 2.2 AA | Default product acceptance target; stricter contractual profile overrides |
| API description | OpenAPI 3.2.1 | Source-controlled descriptions for public and internal HTTP contracts |
| Structured schema | JSON Schema 2020-12 | Blueprint, content, tool input, component props, and integration payload validation |
| Structured web data | Schema.org vocabulary with JSON-LD where useful | Search and entity semantics; do not emit unsupported claims |
| Agent integration | MCP specification 2026-07-28 | Optional interoperable protocol adapter; internal services do not depend on MCP wire types |
| Event envelope | CloudEvents 1.0.2-compatible attributes | Use for cross-service/webhook events where interoperability matters; internal event store may carry additional typed fields |
| Observability | OpenTelemetry semantic conventions | Stable trace, span, metric, and log correlation across control plane and workers |
| Security engineering | OWASP ASVS and OWASP Top 10 guidance | Threat models and verifiable controls; exact version is pinned in each security profile |
| Localization | BCP 47 language tags and Unicode | Explicit locale, timezone, currency, and text direction; do not infer from IP |
| Data interchange | CSV, JSON, JSONL, ZIP with manifests | Explicit schema, encoding, provenance, and validation reports |

## Contract rules

1. OpenAPI, JSON Schema, tool manifests, event schemas, and data dictionaries are versioned source artifacts.
2. A schema change is classified as compatible, conditionally compatible, or breaking. Breaking changes require a migration or a new major contract version.
3. HTTP API evolution is additive by default. Do not rely on undocumented response fields or runtime introspection.
4. MCP is an adapter at the boundary. Domain services and policy checks must work without an MCP client.
5. CloudEvents standardizes event metadata/interchange; it is not a replacement for the platform's durable event store, sequencing, idempotency, or task state machine.
6. OpenTelemetry is for operational telemetry, not an audit ledger. Business audit records remain durable and queryable.
7. Standards are adopted selectively. Do not add a broker, schema registry, identity provider, or third-party runtime solely because a standard exists.

## Version review

The versions above were checked against their primary specifications on 2026-12-22. Review before each major release because standards and drafts evolve.

Primary references:

- WHATWG HTML: https://html.spec.whatwg.org/
- W3C WCAG 2.2: https://www.w3.org/TR/WCAG22/
- W3C CSS Snapshot 2026: https://www.w3.org/TR/css/
- OpenAPI 3.2.1: https://spec.openapis.org/oas/latest.html
- JSON Schema 2020-12: https://json-schema.org/specification
- Schema.org: https://schema.org/
- MCP 2026-07-28: https://modelcontextprotocol.io/specification/2026-07-28
- CloudEvents releases: https://github.com/cloudevents/spec
- OpenTelemetry semantic conventions: https://opentelemetry.io/docs/specs/otel/semantic-conventions/
- OWASP: https://owasp.org/
