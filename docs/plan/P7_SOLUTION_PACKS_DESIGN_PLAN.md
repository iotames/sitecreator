# P7 — Solution Packs and Generalization Design Plan

Status: planned; design authority for P7.

## Objective

Prove SiteCreator is a reusable platform by extracting the Jianye B2B catalog/inquiry solution as a governed pack and validating a materially different experience kind without cloning pilot code or content.

## Scope

- Pack manifest, owner/license, kind, version, compatibility and dependency rules.
- Pack registry/resolution/activation.
- Pack services, tools, events, schemas, migrations, components, templates, permissions and acceptance fixtures.
- B2B catalog/inquiry pack extracted from the Jianye pilot.
- Second independent experience proof such as knowledge/documentation or customer portal.
- Pack upgrade, migration preview, compatibility checks, deprecation and rollback.

## Design decisions

1. Pack source is versioned in Git; customer-specific configuration and data are instance state.
2. Pack registration is explicit. No init hooks, reflection or directory scanning.
3. Required/optional/conflicting dependencies are resolved before activation.
4. A pack declares compatibility with SiteCreator API, runtime, component and schema versions.
5. Pack migrations are explicit and previewable; immutable historical pack versions remain available for releases.
6. Jianye brand, content, images, product records, claims and credentials do not enter reusable pack source.
7. The second proof must differ in domain data and user journeys. A second similar corporate website does not prove platform generality.
8. Commerce remains a separate solution pack; it is not a required feature of the B2B catalog pilot.

## Acceptance

- A fresh project can install and configure the B2B catalog/inquiry pack without copying Jianye data/code.
- A materially different experience reuses shared platform foundations without importing Jianye-specific code.
- Pack compatibility and upgrades are reviewable and testable.
- No lower-level platform package imports a concrete solution pack.
