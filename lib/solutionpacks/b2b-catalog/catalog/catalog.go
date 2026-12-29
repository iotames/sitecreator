// Package catalog 是通用 B2B 产品目录与询盘核心：不含纺织专属字段，不含任何客户/品牌数据。
// 它不实现 Order、库存预留、Payment 或 ERP；采样/MOQ 策略与交易流程分离。
package catalog

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"sort"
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

// FollowUpTaskKind 是询盘生成的人工销售跟进任务类型。
const FollowUpTaskKind = "sales-manual-followup"

var (
	keyPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)
	emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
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
		return errors.New("catalog: evidence requires source and reference")
	}
	switch e.Confidence {
	case "low", "medium", "high":
	default:
		return fmt.Errorf("catalog: evidence confidence %q is not supported", e.Confidence)
	}
	switch e.Status {
	case "assumed", "proposed", "verified", "rejected":
	default:
		return fmt.Errorf("catalog: evidence status %q is not supported", e.Status)
	}
	return nil
}

// Measurement 保存测量值、单位、依据、范围、核验状态与证据；未知单位的值不得静默标准化。
type Measurement struct {
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Value        string     `json:"value"`
	Unit         string     `json:"unit"`
	Basis        string     `json:"basis"`
	Scope        string     `json:"scope,omitempty"`
	Range        string     `json:"range,omitempty"`
	Verification string     `json:"verification"`
	Evidence     []Evidence `json:"evidence,omitempty"`
}

// Validate 校验测量记录；verified 必须有证据，unknown 依据不得标为 verified。
func (m Measurement) Validate() error {
	if !keyPattern.MatchString(m.Key) || strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Value) == "" {
		return fmt.Errorf("catalog: measurement %q requires key, name and value", m.Key)
	}
	if strings.TrimSpace(m.Unit) == "" {
		return fmt.Errorf("catalog: measurement %q requires unit", m.Key)
	}
	switch m.Basis {
	case BasisMeasured, BasisSupplierDeclared, BasisEstimated, BasisUnknown:
	default:
		return fmt.Errorf("catalog: measurement %q has invalid basis %q", m.Key, m.Basis)
	}
	switch m.Verification {
	case VerificationVerified, VerificationUnverified, VerificationDisputed:
	default:
		return fmt.Errorf("catalog: measurement %q has invalid verification %q", m.Key, m.Verification)
	}
	if m.Verification == VerificationVerified {
		if m.Basis == BasisUnknown {
			return fmt.Errorf("catalog: measurement %q with unknown basis cannot be verified", m.Key)
		}
		if len(m.Evidence) == 0 {
			return fmt.Errorf("catalog: verified measurement %q requires evidence", m.Key)
		}
	}
	for _, evidence := range m.Evidence {
		if err := evidence.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Product 是通用目录产品。
type Product struct {
	Key             string            `json:"key"`
	SKU             string            `json:"sku"`
	Title           string            `json:"title"`
	CategoryKeys    []string          `json:"category_keys,omitempty"`
	Attributes      map[string]string `json:"attributes,omitempty"`
	Measurements    []Measurement     `json:"measurements,omitempty"`
	SampleAvailable bool              `json:"sample_available,omitempty"`
	MOQ             string            `json:"moq,omitempty"`
}

// Validate 校验产品。
func (p Product) Validate() error {
	if !keyPattern.MatchString(p.Key) {
		return fmt.Errorf("catalog: product key %q is invalid", p.Key)
	}
	if strings.TrimSpace(p.SKU) == "" || strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("catalog: product %q requires sku and title", p.Key)
	}
	seen := map[string]bool{}
	for _, measurement := range p.Measurements {
		if seen[measurement.Key] {
			return fmt.Errorf("catalog: product %q has duplicate measurement %q", p.Key, measurement.Key)
		}
		seen[measurement.Key] = true
		if err := measurement.Validate(); err != nil {
			return err
		}
	}
	for _, category := range p.CategoryKeys {
		if !keyPattern.MatchString(category) {
			return fmt.Errorf("catalog: product %q has invalid category %q", p.Key, category)
		}
	}
	return nil
}

// Filter 是目录检索条件。
type Filter struct {
	CategoryKey    string
	AttributeKey   string
	AttributeValue string
	Query          string
	SampleOnly     bool
}

// Catalog 是不可变产品目录索引。
type Catalog struct {
	products map[string]Product
	bySKU    map[string]string
	order    []string
}

// NewCatalog 校验并构建目录；Key 与 SKU 必须唯一。
func NewCatalog(products []Product) (*Catalog, error) {
	catalog := &Catalog{products: map[string]Product{}, bySKU: map[string]string{}}
	for _, product := range products {
		if err := product.Validate(); err != nil {
			return nil, err
		}
		if _, exists := catalog.products[product.Key]; exists {
			return nil, fmt.Errorf("catalog: duplicate product key %q", product.Key)
		}
		if existing, exists := catalog.bySKU[product.SKU]; exists {
			return nil, fmt.Errorf("catalog: duplicate sku %q (%s and %s)", product.SKU, existing, product.Key)
		}
		catalog.products[product.Key] = product
		catalog.bySKU[product.SKU] = product.Key
		catalog.order = append(catalog.order, product.Key)
	}
	sort.Strings(catalog.order)
	return catalog, nil
}

// Product 按 Key 读取产品。
func (c *Catalog) Product(key string) (Product, bool) {
	product, ok := c.products[key]
	return product, ok
}

// BySKU 按 SKU 读取产品。
func (c *Catalog) BySKU(sku string) (Product, bool) {
	key, ok := c.bySKU[sku]
	if !ok {
		return Product{}, false
	}
	return c.products[key], true
}

// Products 返回按 Key 排序的产品副本。
func (c *Catalog) Products() []Product {
	out := make([]Product, 0, len(c.order))
	for _, key := range c.order {
		out = append(out, c.products[key])
	}
	return out
}

// Search 按过滤条件检索产品；结果按 Key 排序。
func (c *Catalog) Search(filter Filter) []Product {
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	var out []Product
	for _, key := range c.order {
		product := c.products[key]
		if filter.CategoryKey != "" && !contains(product.CategoryKeys, filter.CategoryKey) {
			continue
		}
		if filter.AttributeKey != "" && product.Attributes[filter.AttributeKey] != filter.AttributeValue {
			continue
		}
		if filter.SampleOnly && !product.SampleAvailable {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(product.Title+" "+product.SKU+" "+product.Key), query) {
			continue
		}
		out = append(out, product)
	}
	return out
}

// Contact 是询盘联系人。
type Contact struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Company string `json:"company,omitempty"`
	Country string `json:"country,omitempty"`
	Locale  string `json:"locale,omitempty"`
}

// Validate 校验联系人。
func (c Contact) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("catalog: contact name is required")
	}
	if !emailPattern.MatchString(strings.TrimSpace(c.Email)) {
		return errors.New("catalog: contact email is invalid")
	}
	if _, err := mail.ParseAddress(strings.TrimSpace(c.Email)); err != nil {
		return errors.New("catalog: contact email is invalid")
	}
	return nil
}

// Inquiry 是产品询盘（不含付款/下单语义）。
type Inquiry struct {
	ID         string    `json:"id"`
	ProductKey string    `json:"product_key"`
	Contact    Contact   `json:"contact"`
	Message    string    `json:"message"`
	Quantity   string    `json:"quantity,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// Validate 校验询盘引用的产品存在且联系信息合法。
func (i Inquiry) Validate(catalog *Catalog) error {
	if strings.TrimSpace(i.ID) == "" {
		return errors.New("catalog: inquiry id is required")
	}
	if catalog == nil {
		return errors.New("catalog: inquiry requires catalog")
	}
	if _, ok := catalog.Product(i.ProductKey); !ok {
		return fmt.Errorf("catalog: inquiry references unknown product %q", i.ProductKey)
	}
	if err := i.Contact.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(i.Message) == "" {
		return errors.New("catalog: inquiry message is required")
	}
	return nil
}

// FollowUpTask 是询盘生成的人工销售跟进任务；系统不自动报价或下单。
type FollowUpTask struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	InquiryID    string    `json:"inquiry_id"`
	ProductKey   string    `json:"product_key"`
	AssigneeRole string    `json:"assignee_role"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

// InquiryService 接受询盘并生成人工跟进任务。
type InquiryService struct {
	catalog *Catalog
	now     func() time.Time
	mu      sync.Mutex
	tasks   []FollowUpTask
}

// NewInquiryService 创建询盘服务。
func NewInquiryService(catalog *Catalog) *InquiryService {
	return &InquiryService{catalog: catalog, now: time.Now}
}

// Submit 校验询盘并生成 sales-manual-followup 人工任务。
func (s *InquiryService) Submit(inquiry Inquiry) (FollowUpTask, error) {
	if err := inquiry.Validate(s.catalog); err != nil {
		return FollowUpTask{}, err
	}
	now := s.now().UTC()
	task := FollowUpTask{
		ID: "task-" + inquiry.ID, Kind: FollowUpTaskKind, InquiryID: inquiry.ID,
		ProductKey: inquiry.ProductKey, AssigneeRole: "sales", Status: "open", CreatedAt: now,
	}
	s.mu.Lock()
	s.tasks = append(s.tasks, task)
	s.mu.Unlock()
	return task, nil
}

// FollowUpTasks 返回已创建任务的副本。
func (s *InquiryService) FollowUpTasks() []FollowUpTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]FollowUpTask(nil), s.tasks...)
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
