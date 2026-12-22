// Package experience defines technology-neutral digital experience concepts.
package experience

import (
	"fmt"
	"sort"
	"strings"
)

// Kind identifies the primary experience pattern. It is not a product feature
// checklist: a single Experience may combine several patterns through capability packs.
type Kind string

const (
	KindContentSite        Kind = "content_site"
	KindBrandExperience    Kind = "brand_experience"
	KindProductCatalog     Kind = "product_catalog"
	KindCommerceStorefront Kind = "commerce_storefront"
	KindCustomerPortal     Kind = "customer_portal"
	KindPartnerPortal      Kind = "partner_portal"
	KindKnowledgeBase      Kind = "knowledge_base"
	KindDocumentation      Kind = "documentation"
	KindCampaign           Kind = "campaign"
	KindEventExperience    Kind = "event_experience"
	KindCommunity          Kind = "community"
	KindDataExperience     Kind = "data_experience"
	KindWorkflowExperience Kind = "workflow_experience"
	KindEmbeddedExperience Kind = "embedded_experience"
	KindAPIExperience      Kind = "api_experience"
)

// Channel is a delivery surface. Channels are independent of the underlying
// experience kind; one experience may serve several channels.
type Channel string

const (
	ChannelWeb          Channel = "web"
	ChannelMobileWeb    Channel = "mobile_web"
	ChannelNativeMobile Channel = "native_mobile"
	ChannelEmail        Channel = "email"
	ChannelMessaging    Channel = "messaging"
	ChannelKiosk        Channel = "kiosk"
	ChannelEmbedded     Channel = "embedded"
	ChannelAPI          Channel = "api"
)

// KindDefinition is a stable, human-readable entry in the built-in experience catalog.
type KindDefinition struct {
	Kind        Kind   `json:"kind"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// Catalog is an explicit registry. Solution packs may construct an extended catalog;
// nothing is discovered by init hooks, reflection, or filesystem scanning.
type Catalog struct {
	byKind map[Kind]KindDefinition
}

// NewCatalog builds an isolated catalog and rejects ambiguous definitions.
func NewCatalog(definitions []KindDefinition) (*Catalog, error) {
	catalog := &Catalog{byKind: make(map[Kind]KindDefinition, len(definitions))}
	for _, definition := range definitions {
		if !validToken(string(definition.Kind)) {
			return nil, fmt.Errorf("experience: invalid kind %q", definition.Kind)
		}
		if strings.TrimSpace(definition.Label) == "" || strings.TrimSpace(definition.Description) == "" {
			return nil, fmt.Errorf("experience: kind %q requires a label and description", definition.Kind)
		}
		if _, exists := catalog.byKind[definition.Kind]; exists {
			return nil, fmt.Errorf("experience: duplicate kind %q", definition.Kind)
		}
		catalog.byKind[definition.Kind] = definition
	}
	return catalog, nil
}

// BuiltinCatalog returns the platform's technology-neutral experience patterns.
func BuiltinCatalog() *Catalog {
	definitions := []KindDefinition{
		{KindContentSite, "Content site", "Editorial, publishing, and information experiences."},
		{KindBrandExperience, "Brand experience", "Brand storytelling, campaigns, and audience engagement."},
		{KindProductCatalog, "Product catalog", "Structured product discovery, comparison, and inquiry without assuming checkout."},
		{KindCommerceStorefront, "Commerce storefront", "Transactional product discovery, cart, checkout, payment, and order journeys."},
		{KindCustomerPortal, "Customer portal", "Authenticated customer self-service and account experiences."},
		{KindPartnerPortal, "Partner portal", "Partner, distributor, supplier, and channel collaboration experiences."},
		{KindKnowledgeBase, "Knowledge base", "Searchable support, help, and operational knowledge."},
		{KindDocumentation, "Documentation", "Product, developer, and technical documentation."},
		{KindCampaign, "Campaign experience", "Time-bound campaigns, landing pages, and lead acquisition."},
		{KindEventExperience, "Event experience", "Event discovery, registration, schedules, and follow-up."},
		{KindCommunity, "Community", "Member identity, discussion, contributions, and shared resources."},
		{KindDataExperience, "Data experience", "Dashboards, analytics, and decision-support interfaces."},
		{KindWorkflowExperience, "Workflow experience", "Forms, case intake, approvals, and user-facing business processes."},
		{KindEmbeddedExperience, "Embedded experience", "Experience components embedded in another host product or website."},
		{KindAPIExperience, "API experience", "Developer-facing APIs, portals, and machine-consumable service interfaces."},
	}
	catalog, _ := NewCatalog(definitions) // Built-in definitions are source-controlled and test-validated.
	return catalog
}

// Lookup returns one definition.
func (c *Catalog) Lookup(kind Kind) (KindDefinition, bool) {
	if c == nil {
		return KindDefinition{}, false
	}
	definition, ok := c.byKind[kind]
	return definition, ok
}

// List returns a deterministic snapshot.
func (c *Catalog) List() []KindDefinition {
	if c == nil {
		return nil
	}
	out := make([]KindDefinition, 0, len(c.byKind))
	for _, definition := range c.byKind {
		out = append(out, definition)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// ValidChannels returns the canonical delivery-surface vocabulary.
func ValidChannels() []Channel {
	return []Channel{
		ChannelAPI,
		ChannelEmail,
		ChannelEmbedded,
		ChannelKiosk,
		ChannelMessaging,
		ChannelMobileWeb,
		ChannelNativeMobile,
		ChannelWeb,
	}
}

func validChannel(channel Channel) bool {
	switch channel {
	case ChannelWeb, ChannelMobileWeb, ChannelNativeMobile, ChannelEmail,
		ChannelMessaging, ChannelKiosk, ChannelEmbedded, ChannelAPI:
		return true
	default:
		return false
	}
}

func validToken(value string) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
