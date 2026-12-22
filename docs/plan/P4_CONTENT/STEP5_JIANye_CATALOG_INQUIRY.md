# STEP5 — Jianye B2B fabric catalog and inquiry solution domain

Status: 待实施

## Goal
Implement the Jianye-specific textile product catalog and swatch/inquiry model using shared content, assets and workflow infrastructure.

## Change surface
- lib/solutionpacks/b2b-catalog/
- apps/cms/
- docs/case-studies/jianye-textiles/
- testdata/solutionpacks/jianye/

## Implementation
1. Define FabricProduct and FabricCollection with stable keys and SKU uniqueness.
2. Define ordered FiberComposition rows and structured FabricConstruction attributes.
3. Define FabricMeasurement with decimal value, unit, measurement basis, scope, verification status and source evidence.
4. Keep total width and usable width separate; unknown basis/unit must remain unresolved.
5. Define SamplingPolicy with sample type, cost, courier responsibility, dispatch window, delivery estimate, MOQ scope, validity and evidence.
6. Define GarmentApplication, BuyingGuide, CompanyClaim, CertificationEvidence and ContactPerson.
7. Define Inquiry/SwatchRequest with product references, color, garment brief, quantity, destination, needed-by date, consent and contact data.
8. Keep order, inventory reservation, payment and ERP outside this slice.

## Verification
- go test ./...
- JSON Schema/relational integrity tests.
- End-to-end test: buyer discovers product, compares specification, submits a complete inquiry and creates a human sales task.

## Completion criteria
Jianye product information is normalized and reusable; uncertain claims are visibly unresolved; inquiry data is actionable without implying checkout.
