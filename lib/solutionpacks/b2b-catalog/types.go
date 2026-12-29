// Package b2bcatalog 是 B2B 面料目录与寄样/询盘领域方案。
// 它复用 lib/content 的通用内容/素材/工作流契约，但不实现 Order、库存预留、Payment 或 ERP。
package b2bcatalog

import (
	"fmt"
	"net/mail"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 测量依据与核验状态。
const (
	BasisMeasured         = "measured"
	BasisSupplierDeclared = "supplier_declared"
	BasisEstimated        = "estimated"
	BasisUnknown          = "unknown"

	VerificationVerified   = "verified"
	VerificationUnverified = "unverified"
	VerificationDisputed   = "disputed"
)

// 宽度测量使用独立记录键：总宽度与可用宽度分别建模。
const (
	WidthTotalKey  = "fabric.width.total"
	WidthUsableKey = "fabric.width.usable"
)

var (
	tokenPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)
	decimalPattern = regexp.MustCompile(`^\d{1,4}(\.\d{1,3})?$`)
)

// Evidence 是领域声明来源证据。
type Evidence struct {
	Source     string `json:"source"`
	Reference  string `json:"reference"`
	Confidence string `json:"confidence"`
	Status     string `json:"status"`
}

// Validate 校验证据。
func (e Evidence) Validate() error {
	if strings.TrimSpace(e.Source) == "" || strings.TrimSpace(e.Reference) == "" {
		return fmt.Errorf("b2bcatalog: evidence requires source and reference")
	}
	switch e.Confidence {
	case "low", "medium", "high":
	default:
		return fmt.Errorf("b2bcatalog: evidence confidence %q is not supported", e.Confidence)
	}
	switch e.Status {
	case "assumed", "proposed", "verified", "rejected":
	default:
		return fmt.Errorf("b2bcatalog: evidence status %q is not supported", e.Status)
	}
	return nil
}

// FiberComposition 是有序纤维成分记录。
type FiberComposition struct {
	Fiber   string `json:"fiber"`
	Percent string `json:"percent"`
	Order   int    `json:"order"`
}

// FabricConstruction 是结构化织造/针织属性。
type FabricConstruction struct {
	Weave      string `json:"weave,omitempty"`
	Knit       string `json:"knit,omitempty"`
	Weight     string `json:"weight,omitempty"`
	WeightUnit string `json:"weight_unit,omitempty"`
	YarnCount  string `json:"yarn_count,omitempty"`
	Density    string `json:"density,omitempty"`
	Finish     string `json:"finish,omitempty"`
}

// FabricMeasurement 包含 Decimal Value、Unit、Measurement Basis、Scope、Verification Status 和 Source Evidence。
type FabricMeasurement struct {
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Value        string     `json:"value"`
	Unit         string     `json:"unit"`
	Basis        string     `json:"basis"`
	Scope        string     `json:"scope"`
	Verification string     `json:"verification"`
	Evidence     []Evidence `json:"evidence,omitempty"`
}

// SamplingPolicy 描述样品类型、费用、快递责任、发货窗口、预计送达、MOQ 范围、有效期和证据。
type SamplingPolicy struct {
	SampleTypes           []string   `json:"sample_types,omitempty"`
	Fee                   string     `json:"fee,omitempty"`
	CourierResponsibility string     `json:"courier_responsibility,omitempty"`
	DispatchWindow        string     `json:"dispatch_window,omitempty"`
	EstimatedDelivery     string     `json:"estimated_delivery,omitempty"`
	MOQMinimum            string     `json:"moq_minimum,omitempty"`
	MOQMaximum            string     `json:"moq_maximum,omitempty"`
	ValidUntil            string     `json:"valid_until,omitempty"`
	Evidence              []Evidence `json:"evidence,omitempty"`
}

// GarmentApplication 描述面料适用的服装应用。
type GarmentApplication struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// BuyingGuide 是采购指南文章。
type BuyingGuide struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Locale string `json:"locale,omitempty"`
}

// CompanyClaim 是公司声明；已核验声明必须有证据。
type CompanyClaim struct {
	Key          string     `json:"key"`
	Statement    string     `json:"statement"`
	Verification string     `json:"verification"`
	Evidence     []Evidence `json:"evidence,omitempty"`
}

// CertificationEvidence 是认证证据；不确定或过期认证不得标为已核验。
type CertificationEvidence struct {
	Key               string     `json:"key"`
	Standard          string     `json:"standard"`
	CertificateNumber string     `json:"certificate_number,omitempty"`
	Issuer            string     `json:"issuer,omitempty"`
	ValidUntil        string     `json:"valid_until,omitempty"`
	Verification      string     `json:"verification"`
	Evidence          []Evidence `json:"evidence,omitempty"`
}

// ContactPerson 是销售联系人。
type ContactPerson struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// FabricCollection 是面料系列。
type FabricCollection struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Season      string `json:"season,omitempty"`
}

// FabricProduct 是面料产品聚合；SKU 在目录中唯一，Key 稳定。
type FabricProduct struct {
	Key            string                  `json:"key"`
	SKU            string                  `json:"sku"`
	Name           string                  `json:"name"`
	CollectionKey  string                  `json:"collection_key,omitempty"`
	Status         string                  `json:"status"`
	Composition    []FiberComposition      `json:"composition,omitempty"`
	Construction   FabricConstruction      `json:"construction,omitempty"`
	Measurements   []FabricMeasurement     `json:"measurements,omitempty"`
	Applications   []GarmentApplication    `json:"applications,omitempty"`
	BuyingGuides   []BuyingGuide           `json:"buying_guides,omitempty"`
	Claims         []CompanyClaim          `json:"claims,omitempty"`
	Certifications []CertificationEvidence `json:"certifications,omitempty"`
	Contacts       []ContactPerson         `json:"contacts,omitempty"`
	Sampling       SamplingPolicy          `json:"sampling,omitempty"`
}

// ValidateAt 校验产品字段、成分、测量、采样与声明证据。
func (p FabricProduct) ValidateAt(now time.Time) error {
	if !tokenPattern.MatchString(p.Key) {
		return fmt.Errorf("b2bcatalog: invalid product key %q", p.Key)
	}
	if strings.TrimSpace(p.SKU) == "" {
		return fmt.Errorf("b2bcatalog: product %q requires a SKU", p.Key)
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("b2bcatalog: product %q requires a name", p.Key)
	}
	if p.CollectionKey != "" && !tokenPattern.MatchString(p.CollectionKey) {
		return fmt.Errorf("b2bcatalog: product %q has invalid collection key %q", p.Key, p.CollectionKey)
	}
	switch p.Status {
	case "draft", "active", "archived":
	default:
		return fmt.Errorf("b2bcatalog: product %q has unsupported status %q", p.Key, p.Status)
	}
	if err := validateComposition(p.Key, p.Composition); err != nil {
		return err
	}
	if err := validateMeasurements(p.Key, p.Measurements); err != nil {
		return err
	}
	if err := validateSampling(p.Key, p.Status, p.Sampling); err != nil {
		return err
	}
	for _, application := range p.Applications {
		if !tokenPattern.MatchString(application.Key) || strings.TrimSpace(application.Name) == "" {
			return fmt.Errorf("b2bcatalog: product %q has incomplete garment application", p.Key)
		}
	}
	if err := validateGuides(p.Key, p.BuyingGuides); err != nil {
		return err
	}
	for _, claim := range p.Claims {
		if !tokenPattern.MatchString(claim.Key) || strings.TrimSpace(claim.Statement) == "" {
			return fmt.Errorf("b2bcatalog: product %q has incomplete claim", p.Key)
		}
		if claim.Verification != VerificationVerified && claim.Verification != VerificationUnverified {
			return fmt.Errorf("b2bcatalog: claim %q has unsupported verification %q", claim.Key, claim.Verification)
		}
		if claim.Verification == VerificationVerified && len(claim.Evidence) == 0 {
			return fmt.Errorf("b2bcatalog: verified claim %q requires evidence", claim.Key)
		}
		if err := validateEvidenceList(claim.Evidence); err != nil {
			return err
		}
	}
	for _, certification := range p.Certifications {
		if !tokenPattern.MatchString(certification.Key) || strings.TrimSpace(certification.Standard) == "" {
			return fmt.Errorf("b2bcatalog: product %q has incomplete certification", p.Key)
		}
		switch certification.Verification {
		case VerificationVerified, VerificationUnverified, VerificationDisputed:
		default:
			return fmt.Errorf("b2bcatalog: certification %q has unsupported verification %q", certification.Key, certification.Verification)
		}
		if certification.Verification == VerificationVerified {
			if strings.TrimSpace(certification.CertificateNumber) == "" || strings.TrimSpace(certification.Issuer) == "" || len(certification.Evidence) == 0 {
				return fmt.Errorf("b2bcatalog: verified certification %q requires certificate number, issuer and evidence", certification.Key)
			}
			if certification.ValidUntil != "" {
				validUntil, err := time.Parse("2006-01-02", certification.ValidUntil)
				if err != nil {
					return fmt.Errorf("b2bcatalog: certification %q valid_until must be YYYY-MM-DD", certification.Key)
				}
				if validUntil.Before(now) {
					return fmt.Errorf("b2bcatalog: expired certification %q must not be verified", certification.Key)
				}
			}
		}
		if err := validateEvidenceList(certification.Evidence); err != nil {
			return err
		}
	}
	for _, contact := range p.Contacts {
		if !tokenPattern.MatchString(contact.Key) || strings.TrimSpace(contact.Name) == "" {
			return fmt.Errorf("b2bcatalog: product %q has incomplete contact", p.Key)
		}
		if contact.Email != "" {
			if _, err := mail.ParseAddress(contact.Email); err != nil {
				return fmt.Errorf("b2bcatalog: contact %q email is invalid", contact.Key)
			}
		}
	}
	return nil
}

// Validate 使用当前时间校验产品。
func (p FabricProduct) Validate() error { return p.ValidateAt(time.Now()) }

func validateComposition(productKey string, items []FiberComposition) error {
	if len(items) == 0 {
		return nil
	}
	seenFiber := map[string]bool{}
	seenOrder := map[int]bool{}
	total := 0.0
	for _, item := range items {
		if strings.TrimSpace(item.Fiber) == "" {
			return fmt.Errorf("b2bcatalog: product %q composition requires a fiber", productKey)
		}
		if seenFiber[strings.ToLower(item.Fiber)] {
			return fmt.Errorf("b2bcatalog: product %q has duplicate fiber %q", productKey, item.Fiber)
		}
		seenFiber[strings.ToLower(item.Fiber)] = true
		if seenOrder[item.Order] {
			return fmt.Errorf("b2bcatalog: product %q has duplicate composition order %d", productKey, item.Order)
		}
		seenOrder[item.Order] = true
		value, err := parseDecimal(item.Percent)
		if err != nil || value < 0 || value > 100 {
			return fmt.Errorf("b2bcatalog: product %q fiber %q has invalid percent %q", productKey, item.Fiber, item.Percent)
		}
		total += value
	}
	if total > 100.0001 {
		return fmt.Errorf("b2bcatalog: product %q composition totals %.3f%% (>100)", productKey, total)
	}
	return nil
}

func validateMeasurements(productKey string, items []FabricMeasurement) error {
	seen := map[string]bool{}
	for _, item := range items {
		if !tokenPattern.MatchString(item.Key) || seen[item.Key] {
			return fmt.Errorf("b2bcatalog: product %q has invalid or duplicate measurement key %q", productKey, item.Key)
		}
		seen[item.Key] = true
		if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Scope) == "" {
			return fmt.Errorf("b2bcatalog: measurement %q requires name and scope", item.Key)
		}
		switch item.Basis {
		case BasisMeasured, BasisSupplierDeclared, BasisEstimated, BasisUnknown:
		default:
			return fmt.Errorf("b2bcatalog: measurement %q has unsupported basis %q", item.Key, item.Basis)
		}
		switch item.Verification {
		case VerificationVerified, VerificationUnverified, VerificationDisputed:
		default:
			return fmt.Errorf("b2bcatalog: measurement %q has unsupported verification %q", item.Key, item.Verification)
		}
		if item.Value != "" {
			value, err := parseDecimal(item.Value)
			if err != nil || value < 0 {
				return fmt.Errorf("b2bcatalog: measurement %q has invalid value %q", item.Key, item.Value)
			}
		}
		if item.Value == "" || item.Unit == "" || item.Basis == BasisUnknown {
			if item.Verification != VerificationUnverified {
				return fmt.Errorf("b2bcatalog: measurement %q with unknown value/unit/basis must remain unverified", item.Key)
			}
		}
		if item.Verification == VerificationVerified && len(item.Evidence) == 0 {
			return fmt.Errorf("b2bcatalog: verified measurement %q requires evidence", item.Key)
		}
		if err := validateEvidenceList(item.Evidence); err != nil {
			return err
		}
	}
	return nil
}

func validateSampling(productKey, status string, policy SamplingPolicy) error {
	hasContent := len(policy.SampleTypes) > 0 || policy.Fee != "" || policy.CourierResponsibility != "" ||
		policy.DispatchWindow != "" || policy.EstimatedDelivery != "" || policy.MOQMinimum != "" ||
		policy.MOQMaximum != "" || policy.ValidUntil != "" || len(policy.Evidence) > 0
	if !hasContent {
		if status == "active" {
			return fmt.Errorf("b2bcatalog: active product %q requires a sampling policy", productKey)
		}
		return nil
	}
	if len(policy.SampleTypes) == 0 || strings.TrimSpace(policy.Fee) == "" || strings.TrimSpace(policy.CourierResponsibility) == "" ||
		strings.TrimSpace(policy.DispatchWindow) == "" || strings.TrimSpace(policy.EstimatedDelivery) == "" ||
		strings.TrimSpace(policy.MOQMinimum) == "" || strings.TrimSpace(policy.MOQMaximum) == "" ||
		strings.TrimSpace(policy.ValidUntil) == "" || len(policy.Evidence) == 0 {
		return fmt.Errorf("b2bcatalog: sampling policy for %q must state sample types, fee, courier responsibility, dispatch window, estimated delivery, MOQ range, validity and evidence", productKey)
	}
	if _, err := time.Parse("2006-01-02", policy.ValidUntil); err != nil {
		return fmt.Errorf("b2bcatalog: sampling policy for %q valid_until must be YYYY-MM-DD", productKey)
	}
	return validateEvidenceList(policy.Evidence)
}

func validateGuides(productKey string, guides []BuyingGuide) error {
	seen := map[string]bool{}
	for _, guide := range guides {
		if !tokenPattern.MatchString(guide.Key) || strings.TrimSpace(guide.Title) == "" || strings.TrimSpace(guide.Body) == "" {
			return fmt.Errorf("b2bcatalog: product %q has incomplete buying guide", productKey)
		}
		if seen[guide.Key] {
			return fmt.Errorf("b2bcatalog: product %q has duplicate buying guide %q", productKey, guide.Key)
		}
		seen[guide.Key] = true
	}
	return nil
}

func validateEvidenceList(items []Evidence) error {
	for _, item := range items {
		if err := item.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func parseDecimal(raw string) (float64, error) {
	if !decimalPattern.MatchString(raw) {
		return 0, fmt.Errorf("invalid decimal %q", raw)
	}
	return strconv.ParseFloat(raw, 64)
}

// Catalog 是面料目录索引：Key 唯一、SKU 唯一、Collection 引用有效。
type Catalog struct {
	products    map[string]FabricProduct
	collections map[string]FabricCollection
	bySKU       map[string]string
}

// NewCatalog 校验并构建目录。
func NewCatalog(collections []FabricCollection, products []FabricProduct) (*Catalog, error) {
	catalog := &Catalog{
		products:    make(map[string]FabricProduct, len(products)),
		collections: make(map[string]FabricCollection, len(collections)),
		bySKU:       make(map[string]string, len(products)),
	}
	for _, collection := range collections {
		if !tokenPattern.MatchString(collection.Key) || strings.TrimSpace(collection.Name) == "" {
			return nil, fmt.Errorf("b2bcatalog: invalid collection %q", collection.Key)
		}
		if _, exists := catalog.collections[collection.Key]; exists {
			return nil, fmt.Errorf("b2bcatalog: duplicate collection key %q", collection.Key)
		}
		catalog.collections[collection.Key] = collection
	}
	now := time.Now()
	for _, product := range products {
		if err := product.ValidateAt(now); err != nil {
			return nil, err
		}
		if _, exists := catalog.products[product.Key]; exists {
			return nil, fmt.Errorf("b2bcatalog: duplicate product key %q", product.Key)
		}
		if existing, exists := catalog.bySKU[product.SKU]; exists {
			return nil, fmt.Errorf("b2bcatalog: duplicate SKU %q (products %q and %q)", product.SKU, existing, product.Key)
		}
		if product.CollectionKey != "" {
			if _, ok := catalog.collections[product.CollectionKey]; !ok {
				return nil, fmt.Errorf("b2bcatalog: product %q references unknown collection %q", product.Key, product.CollectionKey)
			}
		}
		catalog.products[product.Key] = product
		catalog.bySKU[product.SKU] = product.Key
	}
	return catalog, nil
}

// Product 按稳定 Key 查找产品。
func (c *Catalog) Product(key string) (FabricProduct, bool) {
	product, ok := c.products[key]
	return product, ok
}

// BySKU 按 SKU 查找产品。
func (c *Catalog) BySKU(sku string) (FabricProduct, bool) {
	key, ok := c.bySKU[sku]
	if !ok {
		return FabricProduct{}, false
	}
	return c.products[key], true
}

// Products 返回按 Key 排序的全部产品。
func (c *Catalog) Products() []FabricProduct {
	out := make([]FabricProduct, 0, len(c.products))
	for _, product := range c.products {
		out = append(out, product)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Compare 按给定 Key 顺序返回产品以便规格对比。
func (c *Catalog) Compare(keys ...string) ([]FabricProduct, error) {
	out := make([]FabricProduct, 0, len(keys))
	for _, key := range keys {
		product, ok := c.products[key]
		if !ok {
			return nil, fmt.Errorf("b2bcatalog: product %q not found", key)
		}
		out = append(out, product)
	}
	return out, nil
}

// Search 按服装应用与系列筛选产品（空条件不过滤）。
func (c *Catalog) Search(applicationKey, collectionKey string) []FabricProduct {
	out := make([]FabricProduct, 0)
	for _, product := range c.Products() {
		if collectionKey != "" && product.CollectionKey != collectionKey {
			continue
		}
		if applicationKey != "" {
			matched := false
			for _, application := range product.Applications {
				if application.Key == applicationKey {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, product)
	}
	return out
}

// InquiryContact 是询盘联系人。
type InquiryContact struct {
	Name    string `json:"name"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Company string `json:"company,omitempty"`
}

// Inquiry 是寄样/询盘请求；不包含订单、支付或库存预留字段。
type Inquiry struct {
	Key                string         `json:"key"`
	ProjectKey         string         `json:"project_key"`
	ProductKeys        []string       `json:"product_keys"`
	CollectionKey      string         `json:"collection_key,omitempty"`
	Color              string         `json:"color,omitempty"`
	GarmentRequirement string         `json:"garment_requirement,omitempty"`
	SampleType         string         `json:"sample_type,omitempty"`
	Quantity           string         `json:"quantity"`
	Destination        string         `json:"destination"`
	RequiredDate       string         `json:"required_date,omitempty"`
	Consent            bool           `json:"consent"`
	Contact            InquiryContact `json:"contact"`
	Notes              string         `json:"notes,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
}

// Validate 校验询盘与目录引用、数量、联系信息、Consent 与样品类型。
func (i Inquiry) Validate(catalog *Catalog) error {
	if !tokenPattern.MatchString(i.Key) {
		return fmt.Errorf("b2bcatalog: invalid inquiry key %q", i.Key)
	}
	if len(i.ProductKeys) == 0 {
		return fmt.Errorf("b2bcatalog: inquiry requires at least one product reference")
	}
	for _, key := range i.ProductKeys {
		product, ok := catalog.Product(key)
		if !ok {
			return fmt.Errorf("b2bcatalog: inquiry references unknown product %q", key)
		}
		if i.SampleType != "" && !containsString(product.Sampling.SampleTypes, i.SampleType) {
			return fmt.Errorf("b2bcatalog: product %q does not offer sample type %q", key, i.SampleType)
		}
	}
	if strings.TrimSpace(i.Color) == "" && strings.TrimSpace(i.GarmentRequirement) == "" {
		return fmt.Errorf("b2bcatalog: inquiry requires a color or garment requirement")
	}
	quantity, err := parseDecimal(i.Quantity)
	if err != nil || quantity <= 0 {
		return fmt.Errorf("b2bcatalog: inquiry quantity %q must be a positive decimal", i.Quantity)
	}
	if strings.TrimSpace(i.Destination) == "" {
		return fmt.Errorf("b2bcatalog: inquiry requires a destination")
	}
	if i.RequiredDate != "" {
		if _, err := time.Parse("2006-01-02", i.RequiredDate); err != nil {
			return fmt.Errorf("b2bcatalog: inquiry required_date must be YYYY-MM-DD")
		}
	}
	if !i.Consent {
		return fmt.Errorf("b2bcatalog: inquiry requires explicit consent")
	}
	if strings.TrimSpace(i.Contact.Name) == "" || (strings.TrimSpace(i.Contact.Email) == "" && strings.TrimSpace(i.Contact.Phone) == "") {
		return fmt.Errorf("b2bcatalog: inquiry requires a contact name and email or phone")
	}
	if i.Contact.Email != "" {
		if _, err := mail.ParseAddress(i.Contact.Email); err != nil {
			return fmt.Errorf("b2bcatalog: inquiry contact email is invalid")
		}
	}
	return nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// FollowUpTask 是人工销售跟进任务；本切片不创建在线订单或支付。
type FollowUpTask struct {
	ID          string    `json:"id"`
	InquiryKey  string    `json:"inquiry_key"`
	Queue       string    `json:"queue"`
	Reason      string    `json:"reason"`
	Status      string    `json:"status"`
	ProductKeys []string  `json:"product_keys"`
	CreatedAt   time.Time `json:"created_at"`
}

// InquiryService 校验询盘并创建人工销售跟进任务。
type InquiryService struct {
	catalog  *Catalog
	mu       sync.Mutex
	sequence int
	tasks    []FollowUpTask
	now      func() time.Time
}

// NewInquiryService 创建询盘服务。
func NewInquiryService(catalog *Catalog) *InquiryService {
	return &InquiryService{catalog: catalog, now: time.Now}
}

// SubmitSwatchRequest 接收完整询盘并生成人工跟进任务。
func (s *InquiryService) SubmitSwatchRequest(inquiry Inquiry) (FollowUpTask, error) {
	if err := inquiry.Validate(s.catalog); err != nil {
		return FollowUpTask{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	task := FollowUpTask{
		ID: fmt.Sprintf("followup-%04d", s.sequence), InquiryKey: inquiry.Key,
		Queue: "sales-manual-followup", Reason: "swatch inquiry requires human review and quotation",
		Status: "open", ProductKeys: append([]string(nil), inquiry.ProductKeys...), CreatedAt: s.now().UTC(),
	}
	s.tasks = append(s.tasks, task)
	return task, nil
}

// FollowUpTasks 返回已创建的人工跟进任务（副本）。
func (s *InquiryService) FollowUpTasks() []FollowUpTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]FollowUpTask(nil), s.tasks...)
}
