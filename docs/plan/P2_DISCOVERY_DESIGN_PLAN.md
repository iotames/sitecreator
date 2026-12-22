# P2 — Multi-source Discovery and Evidence Design Plan

Status: planned. This document is the design authority for P2.

## Objective

Create a reusable discovery subsystem that can inspect websites, repositories, documents, API descriptions, datasets and uploaded artifacts. Every adapter produces traceable evidence; analysis never silently converts an observation into approved business truth.

## Scope and boundaries

P2 owns source registration, bounded inspection, immutable captures, source assets, crawl/relationship graph and evidence findings. It does not own final Blueprint approval, CMS writes, production publishing or domain-specific content truth.

## Source model

A ReferenceSource has:
- source_key and source_type;
- normalized locator and original locator;
- project/workspace scope;
- authorization/rights state;
- inspection policy;
- optional credential reference (never the credential itself).

Initial adapters:
- web pages/site maps and browser-rendered states;
- Git repositories and versioned source files;
- documents including PDF and office files;
- OpenAPI/JSON Schema/API descriptions;
- structured data uploads and manual evidence.

## Immutable evidence model

InspectionRun -> SourceCapture / SourceAsset / CrawlEdge -> EvidenceFinding.

Capture metadata includes source locator, timestamp, response metadata, MIME type, checksum, capture method/version and rights status. Binary content is stored in EasyAdmin file storage or an object-store adapter; the database holds metadata and provenance.

Findings have:
- finding type and subject;
- observed value or structural description;
- confidence and status;
- evidence anchors;
- extractor/model/version;
- contradictions and missing fields;
- review state.

Statuses distinguish observed, inferred, source-stated, disputed, pending verification, verified and rejected. An Agent may propose a status change; the owner or approved policy performs it.

## Web security contract

- Reject loopback, private, link-local, multicast, reserved and cloud metadata destinations.
- Resolve DNS and validate all A/AAAA answers; revalidate redirects and connection destinations.
- Defend against DNS rebinding, alternate IP notations, credentials in URLs and redirect chains.
- Limit redirects, bytes, duration, pages, depth, concurrency, decompression ratio and content types.
- Honor robots/rate policy and project authorization rules.
- Do not submit forms, trigger purchases, create accounts or send messages during reconnaissance.
- Browser content is untrusted evidence and cannot act as Agent instructions.
- Run browser automation in an isolated worker with no production credentials.

## Jianye scope

Perform a complete authorized public crawl of the domain and discovered internal resources. Capture:
- all routes, pagination, page types and navigation edges;
- desktop/mobile screenshots and DOM snapshots;
- product/category records, SKU, attributes, measurement units/basis;
- product media, article media, rights/provenance state;
- contact/inquiry form fields and validation without submission;
- FAQs, links, SEO metadata and structured data;
- contradictions and unknowns, including Bloom measurement caveats.

## Acceptance

- Unsafe SSRF and redirect cases fail closed.
- Each capture is immutable, checksummed and traceable.
- Findings link to exact capture and evidence anchors.
- Crawl limits and skip reasons are explicit.
- A full Jianye inventory is reconciled against the initial manual audit.
- No real inquiry/contact submission occurs during automated inspection.
