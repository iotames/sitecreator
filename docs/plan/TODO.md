# SiteCreator Execution TODO

Project state: In progress — DXP platform foundation verified; P1 Agent runtime started.

This file is the durable execution index. It is updated only from verified repository/CI/test/browser evidence.

## Current baseline

- Repository: iotames/sitecreator
- Working branch: architecture/bootstrap
- Pull request: https://github.com/iotames/sitecreator/pull/1
- Main is not changed by this work.
- Current scope: DXP platform architecture, generalized Experience model, Jianye initial reference audit/Blueprint candidate, P1 Agent executor contract and registry.

## Phase status

| Phase | Focus | Status |
|---|---|---|
| P0 | Platform foundation, DXP experience model, Jianye initial evidence baseline | Implemented; CI passed on commit 4392be19 |
| P1 | Durable Agent runtime and governance | In progress — STEP1 contract/registry implemented; lifecycle/cancellation remains |
| P2 | Multi-source discovery and evidence | Planned |
| P3 | Experience Blueprint and design system | Planned |
| P4 | Structured content, assets and workflow | Planned |
| P5 | Dynamic runtime and visual authoring | Planned |
| P6 | Integration, quality, release and operations | Planned |
| P7 | Solution packs and second-experience proof | Planned |

Design/implementation pair index: docs/plan/README.md.

## Jianye pilot status

- [x] Initial public-page audit recorded; not a complete crawl.
- [x] Candidate Experience Blueprint recorded; not business-owner approved.
- [x] Sampled sitemap and open questions recorded.
- [ ] Full source/route/pagination discovery.
- [ ] Desktop/mobile screenshots and interaction inventory.
- [ ] Complete product/content/media inventory with source provenance.
- [ ] Confirm product units, measurement bases, MOQ/sampling policies, certification scope and company claims with the owner.
- [ ] Confirm rights to use original images, logos, text and certificates.
- [ ] Approve Blueprint and design system.
- [ ] Implement CMS/catalog/inquiry workflows.
- [ ] Implement no-build runtime and visual editor.
- [ ] Complete browser, accessibility, data, security, SEO and performance acceptance.
- [ ] Produce immutable release candidate and verified rollback.
- [ ] Extract reusable B2B catalog/inquiry solution pack.
- [ ] Validate a materially different second experience kind.

## Execution rules

1. Read the current phase pair and STEP before implementation.
2. Verify branch/dependency state; never infer progress from chat.
3. Work in dependency order; do not mark unrun commands as passed.
4. Update STEP and TODO.md after each verified slice.
5. Preserve blockers, unresolved facts and human approvals as durable records.
6. Production publish, DNS, credential reveal and destructive operations require explicit authorization.
