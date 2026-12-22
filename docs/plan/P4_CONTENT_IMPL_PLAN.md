# P4 — Structured Content, Assets and Workflow Implementation Plan

Status: planned.

| Step | Deliverable | Depends on | Verification |
|---|---|---|---|
| 1 | Content type registry and versioned JSON Schema validation | P3 | valid/invalid payload and schema compatibility tests |
| 2 | Entry/revision/typed relation/taxonomy repositories | Step 1 | transactions, optimistic concurrency and relation integrity |
| 3 | Asset storage metadata, rights/provenance and renditions | Step 1 | checksum, MIME, rights, retention and authorization tests |
| 4 | Editorial transitions, localization and form/workflow primitives | Steps 1-3 | state-machine, locale and submission tests |
| 5 | Jianye B2B catalog/inquiry solution domain | Steps 1-4 | product-to-swatch-inquiry end-to-end acceptance |

Implementation red lines:
- Do not flatten product properties into a free-form text field.
- Do not treat all content as generic Page records.
- Do not create checkout/orders/payments without a separate approved commerce scope.
- Do not expose storage paths or unknown-rights assets publicly.
- Keep content publish separate from release/deploy.

Completion evidence: verified schema, migration and CRUD tests; Jianye products and collections linked across journeys; unresolved product claims retained; safe inquiry workflow and asset provenance verified.
