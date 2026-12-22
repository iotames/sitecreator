# P4 — Structured Content, Assets and Workflow Design Plan

Status: planned; design authority for P4.

## Objective

Provide reusable structured content, media/asset, localization and editorial workflow infrastructure, while keeping business transactions and industry-specific entities in solution packs.

## Scope

- Versioned content type schemas and compatibility.
- Entries, revisions, typed relations, taxonomy and query contract.
- Assets, metadata, renditions, rights, provenance, checksum and retention.
- Editorial draft/review/approval/publish workflow.
- Locale variants and fallback policy.
- Schema-driven forms and inquiry workflow primitives.

P4 does not create a universal CMS table for all business data. Stable and queryable domain entities remain relationally modeled by the owning solution pack. Commerce order/payment/inventory are separate bounded contexts.

## Design decisions

1. ContentType carries a versioned JSON Schema. Entry revisions bind to the schema version used to validate them.
2. Content entries are reusable entities; page composition references them instead of copying facts into multiple pages.
3. Revisions are immutable. Draft updates use optimistic concurrency.
4. Content publication is distinct from build, release approval and deployment.
5. Asset metadata always preserves provenance and rights state. Unknown rights are not approved rights.
6. The data model distinguishes source-stated, inferred, verified, disputed and pending values.
7. Product specifications require typed value, unit, measurement basis, scope, status and evidence.
8. Forms and inquiry submissions are workflow records with consent, validation, spam protection and audit.
9. Locale and translation state are explicit; fallback does not imply translation approval.

## Data model

ContentType, ContentEntry, ContentRevision, ContentRelation, Taxonomy, TaxonomyTerm, Asset, AssetRendition, LocaleVariant, EditorialTransition, FormDefinition, FormSubmission and WorkflowInstance. Exact DDL and migration behavior are introduced during implementation.

## Jianye solution requirements

FabricProduct, FabricCollection, FiberComposition, FabricMeasurement, FabricConstruction, SamplingPolicy, GarmentApplication, CompanyClaim, CertificationEvidence, ContactPerson, Inquiry and SwatchRequest. A fabric's commercial metadata is distinct from an order/transaction.

## Acceptance

- Content schema validation and revision integrity survive restart.
- Product data is reusable across collection/detail/application pages.
- Unknown units and unresolved measurement basis remain visible and block unsupported normalization.
- Assets with unknown rights cannot enter approved production release without an explicit rights decision.
- Swatch/inquiry captures enough data for human sales follow-up, without assuming online checkout.
