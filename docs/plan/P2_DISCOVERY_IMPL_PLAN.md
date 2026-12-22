# P2 — Multi-source Discovery and Evidence Implementation Plan

Status: planned. Steps are executed in dependency order.

## Ordered slices

| Step | Deliverable | Depends on | Verification |
|---|---|---|---|
| 1 | Source registry, URL normalization and SSRF policy | P1 | SSRF/DNS/redirect property tests |
| 2 | Bounded website crawler and browser inspection | Step 1 | controlled fixture crawl |
| 3 | Immutable capture/evidence store and relationship graph | Steps 1-2 | checksum, size, retention and restore tests |
| 4 | Document/repository/API/data adapters | Step 3 | source adapter contract fixtures |
| 5 | Evidence findings, provenance and full Jianye scan | Steps 2-4 | crawl report reconciliation and reviewer audit |

## Risks and rollback

- A scanner may reach private infrastructure: use strict egress policy and DNS/redirect revalidation.
- Malicious content may inject instructions: source content is never trusted as prompt policy.
- Very large files may exhaust storage: enforce size/ratio/time and budget controls.
- Source content may be copyrighted: preserve provenance and rights state; do not publish copied assets without permission.
- Partial scan must not be labeled complete: persist frontier, completion reason and coverage statistics.

## Completion evidence

A full crawl report, route inventory, asset inventory, browser captures, content findings and explicit gaps must be stored in the Jianye project workspace. The audit owner reviews coverage before P2 is marked complete.
