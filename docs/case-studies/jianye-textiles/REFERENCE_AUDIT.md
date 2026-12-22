# Jianye Textiles — Public Reference Audit

Audit date: 2026-12-22  
Reference: https://jianyetextiles.com/  
Status: initial public-page audit; not a complete crawl and not an ownership/license assessment.

## 1. Audit method and limits

The audit followed public internal links from the current home page and directly opened the discovered pages. No authenticated area, private API, origin server, admin panel, or unpublished data was accessed. The page inventory below is the set observed during this audit, not a claim that every URL on the domain has been enumerated.

The public website is a living source. A later scan must preserve timestamped snapshots, redirects, response metadata, screenshots, DOM evidence, and checksums so a future agent can distinguish site changes from analysis drift.

Only the structure and business meaning are summarized here. Public display does not establish permission to reuse photographs, brand marks, article copy, certificates, or other protected assets. The pilot must use authorized assets or replacement material unless the rights holder confirms reuse.

## 2. Experience classification

Primary experience kind: product_catalog.

Composed capabilities:
- brand_experience: brand positioning, factory and supply-chain story;
- content_site: product guides, sourcing education, event/news articles;
- product_catalog: collections, fabric products, specifications, SKU and category navigation;
- workflow_experience: contact, fabric inquiry, swatch request and quote preparation.

Observed public pages do not establish a cart, checkout, payment, inventory reservation, or order-management flow. Do not classify the current site as a transactional commerce storefront without additional evidence.

Primary observed channel: web. Mobile responsiveness is a required test target but was not fully validated by this text-only audit.

## 3. Observed page inventory

| Page / route | Experience role | Main content and behavior | Evidence URL |
|---|---|---|---|
| Home / | Brand + catalog entry | Hero, 3 product collections, garment-use entry points, swatch steps, company value proposition, metrics, contact, news, certification entry | https://jianyetextiles.com/ |
| Rib & Stripe collection | Catalog collection | 12 listed results, collection filters, specification summaries, buying guide, FAQs, shortlist CTA | https://jianyetextiles.com/product-category/rib-stripe-knit-fabrics/ |
| Textured & Essential collection | Catalog collection | 14 listed results, featured options, buying advice, FAQs, product cards | https://jianyetextiles.com/product-category/textured-essential-knit-fabrics/ |
| Jacquard & Tweed-Look collection | Catalog collection | 8 listed results, decorative directions, buying guide, FAQs, related collections | https://jianyetextiles.com/product-category/jacquard-tweed-look-knit-fabrics/ |
| Breeze Rib Knit | Product detail | SKU, composition, weight, overall/usable width, swatch terms, FAQ | https://jianyetextiles.com/product/breeze-rib-knit/ |
| Bloom Rib Knit | Product detail | SKU, composition, 2x2 rib construction, incomplete weight-unit/width-basis qualification, swatch process | https://jianyetextiles.com/product/bloom-rib-knit/ |
| Leaf Jacquard Knit | Product detail | SKU, composition, GSM, usable/total width, pattern review guidance, swatch CTA | https://jianyetextiles.com/product/leaf-jacquard-knit/ |
| Tweed-Look Check | Product detail | Composition, GSM, width, related products, FAQ | https://jianyetextiles.com/product/tweed-look-check/ |
| Women's Tops guide | Application experience | 3 garment directions, linked products, SKU, composition, incomplete measurement notes, sample validation guidance | https://jianyetextiles.com/womens-tops-knit-fabrics/ |
| Women's Dresses guide | Application experience | 3 dress directions, products/SKUs, pattern/fit/drape/coverage guidance, sample CTA | https://jianyetextiles.com/womens-dresses-knit-fabrics/ |
| About us | Company profile | Service indicators, R&D and brand claims, product and sustainability positioning | https://jianyetextiles.com/about-us-3/ |
| Supply Chain | Capability story | Manufacturing/logistics claims, supplier collaboration, distribution center | https://jianyetextiles.com/supply-chain/ |
| Contact us | Lead capture | Contact person, phone, WhatsApp, email, address, inquiry form and captcha | https://jianyetextiles.com/contact-us/ |
| Blog archive | Editorial listing | Article cards, dates, summaries, archive navigation | https://jianyetextiles.com/blog/ |
| Sample & quotation guide | Editorial / conversion support | Product identifiers, sample types, shipping, MOQ, units, and quote details | https://jianyetextiles.com/knit-fabric-sample-quotation-request/ |
| Choose fabric for tops | Editorial / application support | Comparison and sourcing guidance | https://jianyetextiles.com/how-to-choose-knit-fabric-womens-tops/ |
| Exhibition story | Editorial / company news | Exhibition narrative, sustainability statements, comments form | https://jianyetextiles.com/inside-our-elite-paris-booth-sustainability-meets-sculpture/ |

Category result counts are those rendered by the observed pages on the audit date. Product category membership can overlap; do not sum them as unique SKU count.

## 4. Primary user journeys

### Journey A — Buyer finds a fabric and requests a swatch

1. Arrive from search, referral, or direct URL.
2. Understand Jianye's product proposition and supply capability.
3. Enter through a product collection or garment application guide.
4. Compare fabric type, composition, weight, width, hand feel, and related products.
5. Record product name and SKU.
6. Submit a swatch or matching inquiry with color, garment, quantity, destination, and required date.
7. Receive human sales follow-up and confirmation.

### Journey B — Buyer has a garment brief

1. Choose the application guide for tops or dresses.
2. Select an intended garment silhouette and surface direction.
3. Compare suggested products and their known/unknown specifications.
4. Understand which properties need physical sampling or testing.
5. Request matching and supply the design brief.

### Journey C — Buyer validates supplier credibility

1. Review company, manufacturing, supply-chain, and sustainability content.
2. Inspect evidence behind certifications and production claims.
3. Ask a question or initiate a sourcing conversation.

### Journey D — Buyer learns before contacting sales

1. Discover a technical or sourcing article.
2. Read guidance about fabric selection, samples, quantities, and shipping.
3. Follow links to the relevant collection or product.
4. Start an inquiry with a more complete brief.

These journeys are inferred from the observed information architecture and calls to action. Conversion baselines, drop-off rates, and business targets have not been supplied.

## 5. Domain data indicated by the reference

### Fabric product

- identity: product key, SKU, product name, alias/reference name;
- classification: one or more collections and product tags;
- composition: ordered fiber components and percentages;
- construction: knit structure, surface, pattern, finish;
- measurement: numeric value, unit, measurement basis, scope, status;
- widths: overall width and usable/cutting width as separate attributes;
- commercial state: in-stock/custom, MOQ rule, stock/quantity confirmation;
- sampling policy: swatch cost, courier responsibility, dispatch rule, scope;
- media: product photos, texture views, color references, source and rights;
- relations: garment applications, guides, related products;
- claims: performance, sustainability, certifications, provenance, evidence.

Do not model all product details as an untyped description string. Do not merge distinct measurement concepts into a generic width or delivery field.

### Other content types

- ProductCollection
- GarmentApplication
- BuyingGuide / Article
- CompanyProfile
- Facility / SupplyChainCapability
- CertificationRecord
- ContactPerson
- Inquiry / SwatchRequest
- FAQ
- News / ExhibitionStory
- ClaimEvidence

The catalog domain is separate from orders and commerce transactions.

## 6. Content integrity findings requiring review

| Finding | Observed evidence | Required system behavior |
|---|---|---|
| Bloom weight unit is not confirmed | Product detail records weight 220 and explicitly says g/m² unit is to be confirmed | Keep value and unit status separate; block normalized GSM comparisons until confirmed |
| Bloom width basis is not confirmed | Overall 150 cm / usable 145 cm are shown with a basis qualification | Preserve each measurement and the unresolved basis; do not label it as a cutting commitment |
| Sampling policies have scope | Product pages distinguish free swatches, customer-paid courier, next-day dispatch; articles distinguish swatches from sample yardage and bulk orders | Model policy scope, trigger, dispatch versus delivery, exclusions, validity, and source |
| Company metrics have different meanings | Home page shows 34+ years, 10,000+ designs, 15-day sampling; About page shows 1,000 items, 10,000+ SKC, 99% satisfaction and other service indicators | Do not collapse counts and durations into generic KPIs; retain claim definition, page, date, owner, and evidence |
| Certification language needs evidence mapping | Company/about and article content mention various certifications; the audit did not inspect underlying certificates | Keep company-level and product-level certification claims distinct; require current evidence and scope before structured publication |
| Application statements are qualified | Product guides repeatedly say suggested applications require sampling and testing | Preserve qualifiers; do not turn recommendations into tested performance assertions |

The system should preserve source wording as evidence while presenting normalized, validated data separately. A model must not silently “fix” the website by inventing a unit, test result, certificate, inventory state, or delivery promise.

## 7. Visual and interaction evidence still required

The current audit does not establish final design tokens, exact responsive breakpoints, full header/menu behavior, all product variants, every form validation state, all pagination states, image crop behavior, keyboard accessibility, or performance. These must be captured with browser automation in the scan phase at agreed viewport sizes.

Required captures:
- home page desktop/mobile and its major content regions;
- each collection page with filter/pagination states;
- product detail pages with gallery and inquiry action;
- application guide pages;
- contact form empty, invalid, and successful states where safely testable;
- blog archive/article and navigation;
- footer, menu, and keyboard focus order.

Do not submit real contact forms or send messages to the site owner during automated reconnaissance.

## 8. First-pass acceptance scope for the pilot

- Reconstruct the observed information architecture and all explicitly selected page types.
- Model collections, product specifications, garment applications, articles, company claims, sampling policies, contact, and inquiry records separately.
- Keep unresolved specifications visible and prevent them from being represented as verified facts.
- Implement the buyer journeys above through an editable CMS and shared runtime.
- Match the approved visual reference at documented viewports.
- Verify page metadata, structured data, keyboard and screen-reader usability, form behavior, link integrity, responsive layout, and performance profile.
- Use licensed or newly created media. Reuse of original photos, logos, article copy, or certificates requires confirmed rights.

Business KPI targets, access to owner-only data, full unique-SKU count, certificate files, source media rights, and production publishing authorization remain open inputs.
