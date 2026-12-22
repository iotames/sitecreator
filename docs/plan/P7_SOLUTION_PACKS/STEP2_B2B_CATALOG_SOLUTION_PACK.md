# STEP2 — Extract B2B catalog and inquiry solution pack

Status: 待实施

## Goal
Extract reusable B2B product-catalog and inquiry capabilities while retaining Jianye brand/content/data as project-specific instance state.

## Change surface
- lib/solutionpacks/b2b-catalog/
- docs/case-studies/jianye-textiles/
- tests/solutionpacks/b2b-catalog/

## Implementation
1. Extract generic catalog entities, filters, product attribute/specification schemas and inquiry workflow.
2. Provide FabricProduct-related textile extensions only in a textile-specific sub-pack, not in the generic catalog core.
3. Keep measurement value/unit/basis/scope/status and evidence separate.
4. Keep MOQ/sample/quote policy distinct from cart/order/checkout.
5. Add reusable components, Agent tools, APIs, events, permissions and sample fixtures.
6. Move Jianye products, content, media, claims and branding into project fixtures/data, never pack source.
7. Verify fresh-project installation and buyer journey.

## Verification
- go test ./...
- Fresh-project pack install and end-to-end catalog-to-inquiry tests.

## Completion criteria
A clean project can use the pack without importing Jianye-specific data, branding or business assertions.
