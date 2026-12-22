# STEP4 — Editorial workflow and localization

Status: 待实施

## Goal
Implement editorial state transitions, review/approval and explicit locale variants without mixing content publication with site deployment.

## Change surface
- lib/content/workflow/
- lib/content/localization/
- apps/cms/workflow/
- docs/DATA_MODEL.md
- docs/API.md

## Implementation
1. Define workflow state and transition manifest.
2. Support author, reviewer, approver and publisher policy roles.
3. Add scheduled publication and immutable transition history.
4. Define BCP 47 locale identifiers, locale variants, translation status and fallback policy.
5. Keep source locale, translated revision and reviewer distinct.
6. Prevent fallback from being misrepresented as translated/approved.
7. Keep content publish separate from build, release approval and deploy.

## Verification
- go test ./...
- State-machine, unauthorized-transition, locale fallback and translation completeness tests.

## Completion criteria
Content state is auditable; each locale shows whether it is translated, reviewed, approved or using explicit fallback.
