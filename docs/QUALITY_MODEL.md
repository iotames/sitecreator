# Digital Experience Quality Model

A successful build is not proof of a successful experience. Quality is evaluated against the accepted Blueprint and evidence, across the following dimensions.

## 1. Quality dimensions

| Dimension | What is evaluated | Evidence |
|---|---|---|
| Functional | Routes, interactions, forms, validation, state transitions, API behavior | Automated browser/API tests and task records |
| Visual | Layout, typography, spacing, image crop, responsive breakpoints, component consistency | Screenshot baselines, visual diffs, approved design tokens |
| Accessibility | Keyboard, focus, semantics, names/roles, contrast, captions, error identification | Automated checks plus manual assistive-technology review |
| Performance | Navigation, rendering, assets, API latency, resource budgets | Field/lab metrics and reproducible trace data |
| Discoverability | Metadata, canonical URLs, structured data, internal links, sitemap, indexability | Crawl and structured-data reports |
| Content integrity | Factual correctness, completeness, consistency, provenance, expiry | Claim register, source evidence, editorial approval |
| Data quality | Schema validity, units, required fields, duplicates, relations, confidence | Validation reports and source-to-target reconciliation |
| Security and privacy | Authentication, authorization, input validation, secrets, SSRF, CSP, consent, data minimization | Threat model, security tests, audit and privacy checks |
| Localization | Locale completeness, formatting, translated URLs, language metadata, text expansion | Locale matrix and browser checks |
| Resilience | Error states, retries, cancellation, rate limits, degradation, recovery | Fault injection and recovery reports |
| Operational | Logs, metrics, traces, release traceability, restore/rollback | Release manifest and operations evidence |

## 2. Quality profiles

Each project selects a named profile and may add stricter constraints. The baseline profile requires:

- WCAG 2.2 AA target;
- mobile and desktop viewport coverage;
- all primary journeys have executable acceptance cases;
- no broken first-party links or dead-end primary CTAs;
- all forms have validation, accessible errors, spam controls, and safe submission handling;
- all public content claims have a source and review state;
- no unresolved critical/high security findings;
- preview and production use the same runtime contract;
- release artifact records source, data snapshot, test reports, and approver.

A profile can add performance budgets and availability objectives when traffic and hosting requirements are known. Do not invent universal thresholds that may be wrong for a specific experience.

## 3. Visual verification

1. Capture a baseline at documented viewport sizes and browser versions.
2. Capture the candidate build under the same content fixture and environment.
3. Compare page-level geometry, region-level image diff, and critical component regions.
4. Ignore only explicitly reviewed dynamic regions; do not globally blur or mask failures.
5. Keep the screenshot, diff, viewport, font state, browser version, and commit as artifacts.
6. A human reviewer signs off subjective design fidelity where automated pixel comparison is insufficient.

## 4. Content and claim verification

Every factual claim that can affect trust or a purchase decision has:

- claim key and exact asserted value;
- entity and scope (company, facility, product, batch, time period);
- unit and measurement basis;
- source URL or uploaded evidence reference;
- observed/verified date and expiry/review date;
- confidence/status: observed, source-stated, verified, disputed, pending, expired;
- owner and approver;
- allowed publication scope.

A value with an unknown unit cannot be silently normalized. A source statement is not automatically a verified fact. An Agent may identify gaps and propose corrections, but cannot turn an unverified value into an approved claim.

## 5. Release gates

- Blueprint acceptance before implementation scope is frozen.
- Functional, visual, accessibility, data, security, and SEO checks before release candidate approval.
- Human approval for production publish, domain/DNS change, credential reveal, destructive data operation, and external actions with irreversible consequences.
- Rollback verification against a previously approved immutable release.
