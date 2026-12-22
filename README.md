# SiteCreator

**Agent-driven Digital Experience Engineering Platform** — a general platform for engineering, operating, and evolving digital experiences through governed Agent collaboration.

SiteCreator is not a website-only generator. Its intended scope includes content and brand experiences, product catalogs, customer and partner portals, knowledge systems, campaign experiences, workflow applications, data experiences, embedded experiences, and API experiences. Website reconstruction is the first delivery scenario, not the platform boundary.

## Repository status

The default branch is the handover and integration baseline. The first platform implementation is being reviewed in [PR #1](https://github.com/iotames/sitecreator/pull/1) from `architecture/bootstrap`. Until that PR is merged, do not assume the Agent runtime or application source described in the feature branch is present in `main`.

**Current integration rule:** use `docs/STATUS.md` for the verified state, `docs/BRANCHES.md` for branch ownership and cleanup, and `docs/plan/TODO.md` for the next executable actions. Do not infer completion from chat history or from an earlier CI run.

## Product and technology direction

- Go owns the static control plane: application services, authorization, data access, Agent lifecycle, task orchestration, security, release control, and server rendering.
- Dynamic presentation uses HTML, CSS, native JavaScript ES modules, structured data, and runtime Go templates.
- The normal authoring and preview path must not require npm, Node.js, frontend bundlers, transpilation, or a Go binary rebuild.
- EasyAdmin is the management foundation and is pinned as a Git submodule; submodule revisions must remain immutable and be validated through the parent repository.
- Reference websites and their content are untrusted input. Source provenance, reuse rights, claims, approval, and publishing authority remain explicit.

## First practical case

[Jianye Textiles](https://jianyetextiles.com/) is the first full-stack pilot: a B2B fabric discovery and inquiry experience composed from company/brand content, product collections, structured product data, garment application guides, editorial material, and swatch/inquiry workflows. The public reference audit is not a full crawl or proof of rights to reuse original assets. Checkout, payments, orders, and inventory reservation are not assumed.

## Start here

1. Read [current status](docs/STATUS.md).
2. Read the [branch and PR ledger](docs/BRANCHES.md).
3. Read the [work log](docs/WORK_LOG.md).
4. Read the [plan constitution](docs/plan/README.md), then [execution TODO](docs/plan/TODO.md).
5. For CI behavior, read [CI/CD engineering](docs/CI_CD.md).

The default branch is currently a handover baseline, not yet the completed SiteCreator product. Do not run application startup commands from `main` until the implementation PR has been merged.
