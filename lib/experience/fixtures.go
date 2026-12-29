package experience

// Fixtures 返回四个覆盖不同 Experience 类型的完整 Blueprint Fixture：
// 目录、知识/文档、门户和工作流。
func Fixtures() []Blueprint {
	return []Blueprint{catalogFixture(), knowledgeFixture(), portalFixture(), workflowFixture()}
}

func fixtureTokens() TokenSet {
	return TokenSet{
		Color: map[string]string{
			"primary": "#1f4e5f",
			"surface": "#ffffff",
			"text":    "#1a1a1a",
		},
		Typography: map[string]string{
			"body": "400 16px/1.5 system-ui",
			"h1":   "600 40px/1.2 system-ui",
		},
		Spacing: map[string]string{
			"2": "8px",
			"4": "16px",
			"8": "32px",
		},
		Size: map[string]string{
			"content-max": "1200px",
		},
		Border: map[string]string{
			"subtle": "1px solid #d9d9d9",
		},
		ZIndex: map[string]string{
			"header": "100",
		},
		Motion: map[string]string{
			"fast": "150ms ease-out",
		},
		Breakpoint: map[string]string{
			"md": "768px",
			"lg": "1200px",
		},
	}
}

func fixtureDesignSystem(componentKeys ...string) *DesignSystem {
	all := []ComponentContract{
		{
			Key: "page-header", Version: "1.0.0",
			States:    []string{"default", "scrolled", "menu_open"},
			TokenRefs: []string{"color.primary", "spacing.4", "z_index.header"},
			Responsive: []ResponsiveRule{
				{Breakpoint: "md", Behavior: "collapse navigation into menu"},
			},
			Defaults:      map[string]string{"sticky": "true"},
			Accessibility: AccessibilityContract{Name: "Site header", Role: "banner", Keyboard: []string{"Tab reaches skip link", "Enter activates menu"}, Focus: "visible"},
		},
		{
			Key: "content-card", Version: "1.0.0",
			States:        []string{"default", "hover", "focus"},
			TokenRefs:     []string{"color.surface", "spacing.4", "border.subtle"},
			Accessibility: AccessibilityContract{Name: "Content card", Role: "article", Focus: "visible"},
		},
		{
			Key: "cta-link", Version: "1.0.0",
			States:        []string{"default", "hover", "focus", "disabled"},
			TokenRefs:     []string{"color.primary"},
			Accessibility: AccessibilityContract{Name: "Call to action", Role: "link", Focus: "visible"},
		},
		{
			Key: "inquiry-form", Version: "1.0.0",
			States:        []string{"default", "submitting", "success", "error"},
			TokenRefs:     []string{"color.primary", "spacing.4", "border.subtle"},
			Properties:    []ComponentProperty{{Name: "purpose", Type: "string", Required: true}},
			Accessibility: AccessibilityContract{Name: "Inquiry form", Role: "form", Keyboard: []string{"Tab moves between fields", "Enter submits"}, Focus: "moves to first invalid field"},
		},
		{
			Key: "search-box", Version: "1.0.0",
			States:        []string{"default", "focus", "loading", "empty"},
			TokenRefs:     []string{"color.surface", "spacing.2"},
			Accessibility: AccessibilityContract{Name: "Search", Role: "search", Keyboard: []string{"Enter submits"}},
		},
	}
	selected := make([]ComponentContract, 0, len(componentKeys))
	index := make(map[string]ComponentContract, len(all))
	for _, component := range all {
		index[component.Key] = component
	}
	for _, key := range componentKeys {
		if component, ok := index[key]; ok {
			selected = append(selected, component)
		}
	}
	return &DesignSystem{
		Version:    "1.0",
		Tokens:     fixtureTokens(),
		Components: selected,
		Evidence:   []Evidence{{Source: "brand-guide", Reference: "brand:sitecreator-example", Confidence: ConfidenceHigh, Status: EvidenceVerified}},
	}
}

func fixtureQuality() *QualityProfile {
	return BaseQualityProfile()
}

func fixtureAcceptance(journeyKey, goalKey, caseKey, title string) AcceptanceCase {
	return AcceptanceCase{
		Key:           caseKey,
		Title:         title,
		JourneyKeys:   []string{journeyKey},
		GoalKeys:      []string{goalKey},
		Steps:         []string{"打开入口页面", "完成主要旅程步骤", "提交并确认结果"},
		Expected:      []string{"主要旅程可完成", "结果可见且可追溯"},
		EvidenceTypes: []string{"dom", "network", "content"},
		Mode:          AcceptanceAutomated,
	}
}

func fixtureEvidence(source, reference, confidence, status string) Evidence {
	return Evidence{Source: source, Reference: reference, Confidence: confidence, Status: status}
}

func catalogFixture() Blueprint {
	return Blueprint{
		SchemaVersion: CurrentSchemaVersion,
		ProjectKey:    "jianye",
		ExperienceKey: "buyer-catalog",
		Name:          "Jianye B2B Fabric Catalog",
		Kind:          KindProductCatalog,
		Channels:      []Channel{ChannelWeb, ChannelMobileWeb},
		Locales:       []string{"zh-CN", "en"},
		Environments:  []string{"preview", "production"},
		Goals: []Goal{
			{Key: "qualified-inquiries", Description: "Increase qualified sourcing inquiries", Measure: "Qualified inquiry submissions per month"},
			{Key: "fabric-discovery", Description: "Help buyers find suitable fabrics quickly", Measure: "Share of searches ending in a product view"},
		},
		Audiences: []Audience{{
			Key: "apparel-buyers", Name: "Apparel sourcing buyers",
			Needs: []string{"Compare fabric specifications", "Request swatches"}, Constraints: []string{"Needs Chinese and English specifications"},
			AccessClass: AccessPublic, Locales: []string{"zh-CN", "en"},
			Evidence: []Evidence{fixtureEvidence("interview", "discovery:buyer-2026", ConfidenceMedium, EvidenceAssumed)},
		}},
		Journeys: []Journey{{
			Key: "discover-request-swatch", Name: "Discover fabric and request swatch",
			Actor: "Apparel buyer", Trigger: "Buyer has a garment brief",
			Steps:          []string{"Browse catalog", "Filter and compare fabrics", "Open fabric detail", "Submit swatch inquiry"},
			SuccessOutcome: "A complete and actionable swatch inquiry is received",
			AudienceKeys:   []string{"apparel-buyers"},
			Channels:       []Channel{ChannelWeb},
			StepBindings: []JourneyStepBinding{
				{Step: 0, RouteKeys: []string{"catalog-index"}},
				{Step: 1, RouteKeys: []string{"catalog-index"}, ResourceKeys: []string{"product"}},
				{Step: 2, RouteKeys: []string{"product-detail"}, ResourceKeys: []string{"product"}},
				{Step: 3, RouteKeys: []string{"inquiry"}, CapabilityKeys: []string{"b2b-inquiry"}},
			},
			DecisionPoints: []DecisionPoint{{Step: 1, Question: "Is the fabric suitable for the garment brief?", Branches: []string{"shortlist", "continue browsing"}}},
			FailurePaths:   []FailurePath{{Trigger: "Inquiry delivery fails", Recovery: "Queue for manual sales follow-up", Outcome: "Buyer is informed and lead is retained"}},
			Outcomes:       []MeasuredOutcome{{Name: "qualified-inquiries", Measure: "Submitted inquiries with complete contact details", Target: "30 per month"}},
			Evidence:       []Evidence{fixtureEvidence("analytics", "analytics:search-to-inquiry", ConfidenceMedium, EvidenceProposed)},
		}},
		Capabilities: []Capability{{Key: "b2b-catalog", Version: "1"}, {Key: "b2b-inquiry", Version: "1"}},
		Components:   []ComponentRequirement{{Key: "page-header", Version: "1"}, {Key: "content-card", Version: "1"}, {Key: "inquiry-form", Version: "1"}, {Key: "search-box", Version: "1"}},
		InformationArchitecture: &InformationArchitecture{
			Routes: []Route{
				{Key: "catalog-index", Path: "/products/", Title: "Products", ResourceKey: "product-listing", Channel: ChannelWeb, Locales: []string{"zh-CN", "en"}, JourneyKeys: []string{"discover-request-swatch"}},
				{Key: "product-detail", Path: "/products/{slug}/", Title: "Fabric detail", ParentKey: "catalog-index", ResourceKey: "product", Channel: ChannelWeb, Locales: []string{"zh-CN", "en"}, JourneyKeys: []string{"discover-request-swatch"}},
				{Key: "inquiry", Path: "/inquiry/", Title: "Request swatch", ParentKey: "catalog-index", Channel: ChannelWeb, Locales: []string{"zh-CN", "en"}, JourneyKeys: []string{"discover-request-swatch"}},
			},
			Resources: []Resource{
				{Key: "product", Kind: "collection", ContentTypeRef: "b2b.product@1", LocaleScoped: true},
				{Key: "product-listing", Kind: "page-list", ContentTypeRef: "b2b.product@1", LocaleScoped: true},
			},
			Navigation:      []NavigationGroup{{Key: "primary", Label: "Primary", RouteKeys: []string{"catalog-index", "inquiry"}, Order: 1}},
			SearchSurfaces:  []SearchSurface{{Key: "catalog-search", RouteKeys: []string{"catalog-index"}, ResourceKeys: []string{"product"}, Fields: []string{"name", "category", "application"}}},
			ExternalTargets: []ExternalTarget{{Key: "standards", URL: "https://example.org/fabric-standards", Description: "Fabric standards reference"}},
		},
		DesignSystem: fixtureDesignSystem("page-header", "content-card", "inquiry-form", "search-box"),
		Integrations: []IntegrationRequirement{{
			Key: "inquiry-delivery", Direction: IntegrationOutbound, ExternalSystem: "sales-mailbox",
			Operations: []string{"deliver-inquiry"}, DataCategories: []string{"contact", "product-interest"},
			AuthScopes: []string{"mail:send"}, TrustLevel: TrustInternal, RateLimit: "10/minute",
			FailureMode: "queue_for_manual_followup", CapabilityKey: "b2b-inquiry",
		}},
		Quality:    fixtureQuality(),
		Acceptance: []AcceptanceCase{fixtureAcceptance("discover-request-swatch", "qualified-inquiries", "buyer-inquiry-e2e", "Buyer completes a swatch inquiry end to end")},
		Evidence:   []Evidence{fixtureEvidence("brief", "docs/brief/jianye-2026", ConfidenceHigh, EvidenceVerified)},
	}
}

func knowledgeFixture() Blueprint {
	return Blueprint{
		SchemaVersion: CurrentSchemaVersion,
		ProjectKey:    "sitecreator",
		ExperienceKey: "product-knowledge",
		Name:          "SiteCreator Product Knowledge Base",
		Kind:          KindKnowledgeBase,
		Channels:      []Channel{ChannelWeb},
		Locales:       []string{"en"},
		Environments:  []string{"preview", "production"},
		Goals: []Goal{
			{Key: "self-service-answers", Description: "Resolve common questions without support contact", Measure: "Share of searches leading to an accepted answer"},
		},
		Audiences: []Audience{{
			Key: "site-operators", Name: "Site operators",
			Needs: []string{"Find operating instructions", "Understand error recovery"}, AccessClass: AccessAuthenticated, Locales: []string{"en"},
			Evidence: []Evidence{fixtureEvidence("support-tickets", "support:tickets-2026-Q4", ConfidenceHigh, EvidenceVerified)},
		}},
		Journeys: []Journey{{
			Key: "find-and-follow-answer", Name: "Find an answer and follow the steps",
			Actor: "Site operator", Trigger: "Operator hits a question during daily work",
			Steps:          []string{"Search the knowledge base", "Open an article", "Follow the steps"},
			SuccessOutcome: "Operator resolves the question without contacting support",
			AudienceKeys:   []string{"site-operators"},
			Channels:       []Channel{ChannelWeb},
			StepBindings: []JourneyStepBinding{
				{Step: 0, RouteKeys: []string{"kb-search"}, ResourceKeys: []string{"article"}},
				{Step: 1, RouteKeys: []string{"kb-article"}, ResourceKeys: []string{"article"}},
				{Step: 2, RouteKeys: []string{"kb-article"}},
			},
			Alternatives: []AlternativePath{{Trigger: "Search returns no results", Steps: []string{"Browse categories", "Open support contact page"}, Outcome: "Operator still has a path to help"}},
			Outcomes:     []MeasuredOutcome{{Name: "self-service-answers", Measure: "Articles marked helpful after viewing", Target: "70 percent helpful"}},
			Evidence:     []Evidence{fixtureEvidence("support-tickets", "support:tickets-2026-Q4", ConfidenceHigh, EvidenceVerified)},
		}},
		Capabilities: []Capability{{Key: "knowledge-base", Version: "1"}},
		Components:   []ComponentRequirement{{Key: "page-header", Version: "1"}, {Key: "content-card", Version: "1"}, {Key: "search-box", Version: "1"}},
		InformationArchitecture: &InformationArchitecture{
			Routes: []Route{
				{Key: "kb-home", Path: "/kb/", Title: "Knowledge base", ResourceKey: "category", Channel: ChannelWeb, Locales: []string{"en"}, JourneyKeys: []string{"find-and-follow-answer"}},
				{Key: "kb-search", Path: "/kb/search/", Title: "Search", ParentKey: "kb-home", ResourceKey: "article", Channel: ChannelWeb, Locales: []string{"en"}, JourneyKeys: []string{"find-and-follow-answer"}},
				{Key: "kb-article", Path: "/kb/{slug}/", Title: "Article", ParentKey: "kb-home", ResourceKey: "article", Channel: ChannelWeb, Locales: []string{"en"}, JourneyKeys: []string{"find-and-follow-answer"}},
			},
			Resources: []Resource{
				{Key: "article", Kind: "collection", ContentTypeRef: "kb.article@1", LocaleScoped: true},
				{Key: "category", Kind: "taxonomy", ContentTypeRef: "kb.category@1", LocaleScoped: true},
			},
			Navigation:     []NavigationGroup{{Key: "kb-nav", Label: "Knowledge base", RouteKeys: []string{"kb-home", "kb-search"}, Order: 1}},
			SearchSurfaces: []SearchSurface{{Key: "kb-search-surface", RouteKeys: []string{"kb-search"}, ResourceKeys: []string{"article"}, Fields: []string{"title", "body", "tags"}}},
		},
		DesignSystem: fixtureDesignSystem("page-header", "content-card", "search-box"),
		Quality:      fixtureQuality(),
		Acceptance:   []AcceptanceCase{fixtureAcceptance("find-and-follow-answer", "self-service-answers", "self-service-e2e", "Operator finds an article and follows steps")},
		Evidence:     []Evidence{fixtureEvidence("brief", "docs/brief/knowledge-base", ConfidenceHigh, EvidenceVerified)},
	}
}

func portalFixture() Blueprint {
	return Blueprint{
		SchemaVersion: CurrentSchemaVersion,
		ProjectKey:    "acme",
		ExperienceKey: "customer-portal",
		Name:          "Acme Customer Self-Service Portal",
		Kind:          KindCustomerPortal,
		Channels:      []Channel{ChannelWeb, ChannelMobileWeb},
		Locales:       []string{"en", "zh-CN"},
		Environments:  []string{"preview", "production"},
		Goals: []Goal{
			{Key: "self-service-invoices", Description: "Let customers view and download invoices without contacting support", Measure: "Invoice downloads per active account"},
		},
		Audiences: []Audience{{
			Key: "account-admins", Name: "Customer account administrators",
			Needs: []string{"View invoices", "Download statements"}, AccessClass: AccessAuthenticated, Locales: []string{"en", "zh-CN"},
			Evidence: []Evidence{fixtureEvidence("interview", "discovery:portal-admin-2026", ConfidenceMedium, EvidenceProposed)},
		}},
		Journeys: []Journey{{
			Key: "sign-in-and-download-invoice", Name: "Sign in and download an invoice",
			Actor: "Account administrator", Trigger: "Administrator needs an invoice for accounting",
			Steps:          []string{"Sign in", "Open dashboard", "Select invoice", "Download invoice"},
			SuccessOutcome: "Administrator downloads the requested invoice",
			AudienceKeys:   []string{"account-admins"},
			Channels:       []Channel{ChannelWeb},
			StepBindings: []JourneyStepBinding{
				{Step: 0, RouteKeys: []string{"portal-login"}},
				{Step: 1, RouteKeys: []string{"portal-dashboard"}, ResourceKeys: []string{"account"}},
				{Step: 2, RouteKeys: []string{"portal-invoice"}, ResourceKeys: []string{"invoice"}},
				{Step: 3, RouteKeys: []string{"portal-invoice"}, ResourceKeys: []string{"invoice"}},
			},
			DecisionPoints: []DecisionPoint{{Step: 2, Question: "Is the invoice available for download?", Branches: []string{"download", "request by email"}}},
			FailurePaths:   []FailurePath{{Trigger: "Sign-in fails three times", Recovery: "Show password reset and support link", Outcome: "User can recover access"}},
			Outcomes:       []MeasuredOutcome{{Name: "self-service-invoices", Measure: "Successful invoice downloads", Target: "500 per month"}},
			Evidence:       []Evidence{fixtureEvidence("analytics", "analytics:portal-support-contact", ConfidenceMedium, EvidenceAssumed)},
		}},
		Capabilities: []Capability{{Key: "customer-portal", Version: "1"}},
		Components:   []ComponentRequirement{{Key: "page-header", Version: "1"}, {Key: "content-card", Version: "1"}, {Key: "cta-link", Version: "1"}},
		InformationArchitecture: &InformationArchitecture{
			Routes: []Route{
				{Key: "portal-login", Path: "/portal/login/", Title: "Sign in", Channel: ChannelWeb, Locales: []string{"en", "zh-CN"}, JourneyKeys: []string{"sign-in-and-download-invoice"}},
				{Key: "portal-dashboard", Path: "/portal/", Title: "Dashboard", ParentKey: "portal-login", ResourceKey: "account", Channel: ChannelWeb, Locales: []string{"en", "zh-CN"}, JourneyKeys: []string{"sign-in-and-download-invoice"}},
				{Key: "portal-invoice", Path: "/portal/invoices/", Title: "Invoices", ParentKey: "portal-dashboard", ResourceKey: "invoice", Channel: ChannelWeb, Locales: []string{"en", "zh-CN"}, JourneyKeys: []string{"sign-in-and-download-invoice"}},
			},
			Resources: []Resource{
				{Key: "account", Kind: "entity", ContentTypeRef: "portal.account@1", LocaleScoped: false},
				{Key: "invoice", Kind: "collection", ContentTypeRef: "portal.invoice@1", LocaleScoped: true},
			},
			Navigation: []NavigationGroup{{Key: "portal-nav", Label: "Portal", RouteKeys: []string{"portal-dashboard", "portal-invoice"}, Order: 1}},
		},
		DesignSystem: fixtureDesignSystem("page-header", "content-card", "cta-link"),
		Integrations: []IntegrationRequirement{{
			Key: "billing-read", Direction: IntegrationInbound, ExternalSystem: "billing-system",
			Operations: []string{"list-invoices", "download-invoice"}, DataCategories: []string{"account", "invoice"},
			AuthScopes: []string{"billing:read"}, TrustLevel: TrustInternal, RateLimit: "60/minute",
			FailureMode: "read_only_cache_and_retry", CapabilityKey: "customer-portal",
		}},
		Quality:    fixtureQuality(),
		Acceptance: []AcceptanceCase{fixtureAcceptance("sign-in-and-download-invoice", "self-service-invoices", "portal-invoice-e2e", "Customer signs in and downloads an invoice")},
		Evidence:   []Evidence{fixtureEvidence("brief", "docs/brief/customer-portal", ConfidenceHigh, EvidenceVerified)},
	}
}

func workflowFixture() Blueprint {
	return Blueprint{
		SchemaVersion: CurrentSchemaVersion,
		ProjectKey:    "acme",
		ExperienceKey: "case-intake",
		Name:          "Acme Case Intake Workflow",
		Kind:          KindWorkflowExperience,
		Channels:      []Channel{ChannelWeb},
		Locales:       []string{"en"},
		Environments:  []string{"preview", "production"},
		Goals: []Goal{
			{Key: "complete-case-intake", Description: "Collect complete case submissions for review", Measure: "Cases reaching review without missing fields"},
		},
		Audiences: []Audience{{
			Key: "external-reporter", Name: "External case reporters",
			Needs: []string{"Submit a case", "Check status"}, AccessClass: AccessPublic, Locales: []string{"en"},
			Evidence: []Evidence{fixtureEvidence("process-map", "ops:case-intake-process", ConfidenceHigh, EvidenceVerified)},
		}},
		Journeys: []Journey{{
			Key: "submit-and-track-case", Name: "Submit and track a case",
			Actor: "Reporter", Trigger: "Reporter needs to raise a case",
			Steps:          []string{"Open intake form", "Fill required fields", "Submit case", "View case status"},
			SuccessOutcome: "A complete case with a reference number is created",
			AudienceKeys:   []string{"external-reporter"},
			Channels:       []Channel{ChannelWeb},
			StepBindings: []JourneyStepBinding{
				{Step: 0, RouteKeys: []string{"intake-form"}, ResourceKeys: []string{"case"}},
				{Step: 1, RouteKeys: []string{"intake-form"}, ResourceKeys: []string{"case"}},
				{Step: 2, RouteKeys: []string{"intake-form"}, CapabilityKeys: []string{"case-intake"}},
				{Step: 3, RouteKeys: []string{"intake-status"}, ResourceKeys: []string{"case"}},
			},
			FailurePaths: []FailurePath{{Trigger: "Case system unavailable", Recovery: "Queue submission and show reference placeholder", Outcome: "Reporter does not lose the submission"}},
			Outcomes:     []MeasuredOutcome{{Name: "complete-case-intake", Measure: "Cases accepted by review", Target: "95 percent complete"}},
			Evidence:     []Evidence{fixtureEvidence("process-map", "ops:case-intake-process", ConfidenceHigh, EvidenceVerified)},
		}},
		Capabilities: []Capability{{Key: "case-intake", Version: "1"}},
		Components:   []ComponentRequirement{{Key: "page-header", Version: "1"}, {Key: "inquiry-form", Version: "1"}},
		InformationArchitecture: &InformationArchitecture{
			Routes: []Route{
				{Key: "intake-form", Path: "/cases/new/", Title: "New case", Channel: ChannelWeb, Locales: []string{"en"}, JourneyKeys: []string{"submit-and-track-case"}},
				{Key: "intake-status", Path: "/cases/{reference}/", Title: "Case status", ParentKey: "intake-form", ResourceKey: "case", Channel: ChannelWeb, Locales: []string{"en"}, JourneyKeys: []string{"submit-and-track-case"}},
			},
			Resources:  []Resource{{Key: "case", Kind: "entity", ContentTypeRef: "workflow.case@1", LocaleScoped: false}},
			Navigation: []NavigationGroup{{Key: "workflow-nav", Label: "Cases", RouteKeys: []string{"intake-form"}, Order: 1}},
		},
		DesignSystem: fixtureDesignSystem("page-header", "inquiry-form"),
		Integrations: []IntegrationRequirement{{
			Key: "case-system", Direction: IntegrationOutbound, ExternalSystem: "case-management",
			Operations: []string{"create-case", "read-case-status"}, DataCategories: []string{"case", "reporter-contact"},
			AuthScopes: []string{"cases:write", "cases:read"}, TrustLevel: TrustInternal, RateLimit: "20/minute",
			FailureMode: "queue_and_retry", CapabilityKey: "case-intake",
		}},
		Quality:    fixtureQuality(),
		Acceptance: []AcceptanceCase{fixtureAcceptance("submit-and-track-case", "complete-case-intake", "case-intake-e2e", "Reporter submits and tracks a case")},
		Evidence:   []Evidence{fixtureEvidence("brief", "docs/brief/case-intake", ConfidenceHigh, EvidenceVerified)},
	}
}
