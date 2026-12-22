# SiteCreator — Platform Implementation Plan

Status: master phase sequence. Current execution state is tracked in TODO.md.

## Strategy

Implement the platform as a modular Go monolith with one composition root. Reusable services are independent Go modules under lib and are explicitly pinned/tested by the root project. Do not create modules for hypothetical future functions.

## Phase sequence

| Phase | Deliverable | Main plan pair |
|---|---|---|
| P0 | Repository foundation, EasyAdmin, Agent base contract, generalized Experience model, CI and Jianye evidence baseline | This initial PR and P0 baseline |
| P1 | Durable Agent runtime, event/task lifecycle, tool dispatcher, policy, MCP | P1_AGENT_RUNTIME_* |
| P2 | Multi-source discovery, safe scanner, immutable evidence and findings | P2_DISCOVERY_* |
| P3 | Versioned Experience Blueprint, journeys, IA, design system and human approval | P3_BLUEPRINT_* |
| P4 | Structured content, assets, rights/provenance, editorial workflow and inquiry primitives | P4_CONTENT_* |
| P5 | No-build runtime, versioned components, native ESM editor and shared renderer | P5_RUNTIME_* |
| P6 | Integrations, quality evaluation, immutable release, deployment and rollback | P6_QUALITY_RELEASE_* |
| P7 | Solution pack registry, reusable B2B catalog/inquiry pack, second-kind proof and pack upgrades | P7_SOLUTION_PACKS_* |

## Global implementation rules

- Read the paired phase design and implementation plan before a step.
- Execute in dependency order; use TODO.md for current state.
- Keep API, JSON Schema, data dictionary, Agent tools/events, migrations and tests synchronized.
- No npm, Node.js, bundler, transpiler or required frontend build process.
- Reuse EasyAdmin Task Center, storage, audit, auth, configuration and database public contracts.
- No network/model/browser operation inside long DB transaction.
- Keep source evidence, inference, verified fact and human approval distinct.
- Publish/DNS/credential reveal/destructive changes require explicit human authorization.
- A phase is not complete because its plan exists. Completion requires actual tests, browser evidence and acceptance review.

## Verification baseline

For every changed Go module:
- go mod tidy and clean diff;
- go test ./...;
- go vet ./...;
- gofmt validation.

For the root application:
- go build ./cmd/sitecreator;
- architecture dependency test;
- module integration tests.

Later phases also require:
- SSRF/security test matrix;
- migration/restart/recovery integration tests;
- browser functional/visual/responsive/accessibility tests;
- content/data integrity validation;
- release reproducibility and rollback tests.

## Change control

Work on focused branches and PRs. Do not force-push or rewrite shared history. Keep old pack/runtime/release versions available for rollback. Destructive migrations and external production actions require explicit approvals.
