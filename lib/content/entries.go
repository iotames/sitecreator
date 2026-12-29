package content

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Scope 是内容归属边界：Project 与 Experience。
type Scope struct {
	ProjectKey    string `json:"project_key"`
	ExperienceKey string `json:"experience_key"`
}

// Validate 校验 Scope 字段。
func (s Scope) Validate() error {
	if !contentKeyPattern.MatchString(s.ProjectKey) || !contentKeyPattern.MatchString(s.ExperienceKey) {
		return &scopeError{scope: s}
	}
	return nil
}

type scopeError struct{ scope Scope }

func (e *scopeError) Error() string {
	return fmt.Sprintf("content: invalid project/experience scope %q/%q", e.scope.ProjectKey, e.scope.ExperienceKey)
}

func (e *scopeError) Unwrap() error { return ErrScopeDenied }

func (s Scope) key() string { return s.ProjectKey + "|" + s.ExperienceKey }

var entryKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_./-]*$`)

// Provenance 记录内容来源与写入者。
type Provenance struct {
	Source         string `json:"source"`
	SourceRevision int    `json:"source_revision,omitempty"`
	Actor          string `json:"actor"`
	Note           string `json:"note,omitempty"`
}

// Entry 是带稳定公开 Key 的内容实体；与 PageComposition 保持独立。
type Entry struct {
	Scope
	Key                string    `json:"key"`
	ContentType        string    `json:"content_type"`
	ContentTypeVersion string    `json:"content_type_version"`
	Status             string    `json:"status"`
	CurrentRevision    int       `json:"current_revision"`
	PublishedRevision  int       `json:"published_revision,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	CreatedBy          string    `json:"created_by"`
	UpdatedBy          string    `json:"updated_by"`
}

// Revision 是不可变的内容版本，绑定精确的 ContentType/Schema 版本。
type Revision struct {
	Number             int             `json:"number"`
	ParentNumber       int             `json:"parent_number,omitempty"`
	ContentType        string          `json:"content_type"`
	ContentTypeVersion string          `json:"content_type_version"`
	Payload            json.RawMessage `json:"payload"`
	Provenance         Provenance      `json:"provenance"`
	CreatedAt          time.Time       `json:"created_at"`
	CreatedBy          string          `json:"created_by"`
}

// CreateEntryInput 是创建内容的输入。
type CreateEntryInput struct {
	Key                string
	ContentType        string
	ContentTypeVersion string
	Payload            json.RawMessage
	Actor              string
	Source             string
}

// RevisionInput 是写入新 Revision 的输入。
type RevisionInput struct {
	Actor  string
	Source string
	Note   string
}

// ListFilter 是内容列表过滤条件。
type ListFilter struct {
	ContentType string
	Status      string
}

// FieldChange 是 Revision 之间一个字段的变更。
type FieldChange struct {
	Path   string `json:"path"`
	Change string `json:"change"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

// RevisionDiff 是两个 Revision 的结构化差异。
type RevisionDiff struct {
	EntryKey     string        `json:"entry_key"`
	FromRevision int           `json:"from_revision"`
	ToRevision   int           `json:"to_revision"`
	Changes      []FieldChange `json:"changes"`
	Equal        bool          `json:"equal"`
}

// Repository 是内容实体的仓储端口（Service 与 Repository 两层都校验 Scope）。
type Repository interface {
	CreateEntry(ctx context.Context, scope Scope, input CreateEntryInput) (Entry, error)
	GetEntry(ctx context.Context, scope Scope, key string) (Entry, error)
	UpdateDraft(ctx context.Context, scope Scope, key string, expectedRevision int, payload json.RawMessage, input RevisionInput) (Entry, Revision, error)
	UpdateDraftVersion(ctx context.Context, scope Scope, key string, expectedRevision int, contentTypeVersion string, payload json.RawMessage, input RevisionInput) (Entry, Revision, error)
	SetStatus(ctx context.Context, scope Scope, key string, expectedRevision int, status string, actor string) (Entry, error)
	ListEntries(ctx context.Context, scope Scope, filter ListFilter) ([]Entry, error)
	ListRevisions(ctx context.Context, scope Scope, key string) ([]Revision, error)
	GetRevision(ctx context.Context, scope Scope, key string, number int) (Revision, error)
	RestoreRevision(ctx context.Context, scope Scope, key string, number int, actor string) (Entry, Revision, error)
	DiffRevisions(ctx context.Context, scope Scope, key string, from, to int) (RevisionDiff, error)
}

// MemoryRepository 是进程内内容仓储，完整实现乐观并发、Scope 校验、关系与 Taxonomy。
type MemoryRepository struct {
	mu        sync.Mutex
	registry  *Registry
	entries   map[string]map[string]Entry
	revisions map[string]map[string][]Revision
	relations map[string][]Relation
	terms     map[string]map[string]TaxonomyTerm
	bindings  map[string][]TaxonomyBinding
	now       func() time.Time
}

// NewMemoryRepository 创建内容仓储；registry 不能为空。
func NewMemoryRepository(registry *Registry) (*MemoryRepository, error) {
	if registry == nil {
		return nil, fmt.Errorf("%w: content registry is required", ErrInvalid)
	}
	return &MemoryRepository{
		registry:  registry,
		entries:   make(map[string]map[string]Entry),
		revisions: make(map[string]map[string][]Revision),
		relations: make(map[string][]Relation),
		terms:     make(map[string]map[string]TaxonomyTerm),
		bindings:  make(map[string][]TaxonomyBinding),
		now:       time.Now,
	}, nil
}

func clonePayload(payload json.RawMessage) json.RawMessage {
	return append(json.RawMessage(nil), payload...)
}

func cloneRevision(revision Revision) Revision {
	revision.Payload = clonePayload(revision.Payload)
	return revision
}

// CreateEntry 校验 Scope、ContentType 与 Payload，然后创建 Entry 与 Revision 1。
func (r *MemoryRepository) CreateEntry(ctx context.Context, scope Scope, input CreateEntryInput) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return Entry{}, err
	}
	if !entryKeyPattern.MatchString(input.Key) {
		return Entry{}, fmt.Errorf("%w: invalid entry key %q", ErrInvalid, input.Key)
	}
	if strings.TrimSpace(input.Actor) == "" {
		return Entry{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	if _, err := r.registry.Resolve(input.ContentType, input.ContentTypeVersion); err != nil {
		return Entry{}, err
	}
	if err := r.registry.ValidatePayload(input.ContentType, input.ContentTypeVersion, input.Payload); err != nil {
		return Entry{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	entries := r.entries[scopeKey]
	if entries == nil {
		entries = make(map[string]Entry)
		r.entries[scopeKey] = entries
	}
	if _, exists := entries[input.Key]; exists {
		return Entry{}, fmt.Errorf("%w: entry %q in %s", ErrDuplicateKey, input.Key, scopeKey)
	}
	now := r.now().UTC()
	entry := Entry{
		Scope: scope, Key: input.Key, ContentType: input.ContentType, ContentTypeVersion: input.ContentTypeVersion,
		Status: "draft", CurrentRevision: 1, CreatedAt: now, UpdatedAt: now, CreatedBy: input.Actor, UpdatedBy: input.Actor,
	}
	revisions := r.revisions[scopeKey]
	if revisions == nil {
		revisions = make(map[string][]Revision)
		r.revisions[scopeKey] = revisions
	}
	source := input.Source
	if source == "" {
		source = "editorial"
	}
	revisions[input.Key] = []Revision{{
		Number: 1, ContentType: input.ContentType, ContentTypeVersion: input.ContentTypeVersion,
		Payload: clonePayload(input.Payload), Provenance: Provenance{Source: source, Actor: input.Actor},
		CreatedAt: now, CreatedBy: input.Actor,
	}}
	entries[input.Key] = entry
	return entry, nil
}

// GetEntry 返回 Scope 内的 Entry。
func (r *MemoryRepository) GetEntry(ctx context.Context, scope Scope, key string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return Entry{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[scope.key()][key]
	if !ok {
		return Entry{}, fmt.Errorf("%w: entry %s/%s", ErrNotFound, scope.key(), key)
	}
	return entry, nil
}

// UpdateDraft 在乐观并发保护下追加新 Revision（保留历史）。
func (r *MemoryRepository) UpdateDraft(ctx context.Context, scope Scope, key string, expectedRevision int, payload json.RawMessage, input RevisionInput) (Entry, Revision, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, Revision{}, err
	}
	if err := scope.Validate(); err != nil {
		return Entry{}, Revision{}, err
	}
	if strings.TrimSpace(input.Actor) == "" {
		return Entry{}, Revision{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	entry, ok := r.entries[scopeKey][key]
	if !ok {
		return Entry{}, Revision{}, fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, key)
	}
	if expectedRevision != entry.CurrentRevision {
		return Entry{}, Revision{}, fmt.Errorf("%w: expected revision %d, current %d", ErrRevisionConflict, expectedRevision, entry.CurrentRevision)
	}
	if err := r.registry.ValidatePayload(entry.ContentType, entry.ContentTypeVersion, payload); err != nil {
		return Entry{}, Revision{}, err
	}
	now := r.now().UTC()
	source := input.Source
	if source == "" {
		source = "editorial"
	}
	revision := Revision{
		Number: entry.CurrentRevision + 1, ParentNumber: entry.CurrentRevision,
		ContentType: entry.ContentType, ContentTypeVersion: entry.ContentTypeVersion,
		Payload: clonePayload(payload), Provenance: Provenance{Source: source, Actor: input.Actor, Note: input.Note},
		CreatedAt: now, CreatedBy: input.Actor,
	}
	r.revisions[scopeKey][key] = append(r.revisions[scopeKey][key], revision)
	entry.CurrentRevision = revision.Number
	entry.UpdatedAt = now
	entry.UpdatedBy = input.Actor
	r.entries[scopeKey][key] = entry
	return entry, cloneRevision(revision), nil
}

// UpdateDraftVersion 以新的 ContentType 版本写入新 Revision（Schema 升级只影响新 Revision）。
func (r *MemoryRepository) UpdateDraftVersion(ctx context.Context, scope Scope, key string, expectedRevision int, contentTypeVersion string, payload json.RawMessage, input RevisionInput) (Entry, Revision, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, Revision{}, err
	}
	if err := scope.Validate(); err != nil {
		return Entry{}, Revision{}, err
	}
	if strings.TrimSpace(input.Actor) == "" {
		return Entry{}, Revision{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	entry, ok := r.entries[scopeKey][key]
	if !ok {
		return Entry{}, Revision{}, fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, key)
	}
	if expectedRevision != entry.CurrentRevision {
		return Entry{}, Revision{}, fmt.Errorf("%w: expected revision %d, current %d", ErrRevisionConflict, expectedRevision, entry.CurrentRevision)
	}
	if _, err := r.registry.Resolve(entry.ContentType, contentTypeVersion); err != nil {
		return Entry{}, Revision{}, err
	}
	if err := r.registry.ValidatePayload(entry.ContentType, contentTypeVersion, payload); err != nil {
		return Entry{}, Revision{}, err
	}
	now := r.now().UTC()
	source := input.Source
	if source == "" {
		source = "migration"
	}
	revision := Revision{
		Number: entry.CurrentRevision + 1, ParentNumber: entry.CurrentRevision,
		ContentType: entry.ContentType, ContentTypeVersion: contentTypeVersion,
		Payload: clonePayload(payload), Provenance: Provenance{Source: source, Actor: input.Actor, Note: input.Note},
		CreatedAt: now, CreatedBy: input.Actor,
	}
	r.revisions[scopeKey][key] = append(r.revisions[scopeKey][key], revision)
	entry.ContentTypeVersion = contentTypeVersion
	entry.CurrentRevision = revision.Number
	entry.UpdatedAt = now
	entry.UpdatedBy = input.Actor
	r.entries[scopeKey][key] = entry
	return entry, cloneRevision(revision), nil
}

// SetStatus 更新 Entry 状态（工作流服务调用）。
func (r *MemoryRepository) SetStatus(ctx context.Context, scope Scope, key string, expectedRevision int, status string, actor string) (Entry, error) {
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	if err := scope.Validate(); err != nil {
		return Entry{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	entry, ok := r.entries[scopeKey][key]
	if !ok {
		return Entry{}, fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, key)
	}
	if expectedRevision != 0 && expectedRevision != entry.CurrentRevision {
		return Entry{}, fmt.Errorf("%w: expected revision %d, current %d", ErrRevisionConflict, expectedRevision, entry.CurrentRevision)
	}
	entry.Status = status
	if status == "published" {
		entry.PublishedRevision = entry.CurrentRevision
	}
	entry.UpdatedAt = r.now().UTC()
	entry.UpdatedBy = actor
	r.entries[scopeKey][key] = entry
	return entry, nil
}

// ListEntries 返回 Scope 内的 Entry（按 Key 排序）。
func (r *MemoryRepository) ListEntries(ctx context.Context, scope Scope, filter ListFilter) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Entry, 0)
	for _, entry := range r.entries[scope.key()] {
		if filter.ContentType != "" && entry.ContentType != filter.ContentType {
			continue
		}
		if filter.Status != "" && entry.Status != filter.Status {
			continue
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// ListRevisions 返回某 Entry 的全部 Revision（升序）。
func (r *MemoryRepository) ListRevisions(ctx context.Context, scope Scope, key string) ([]Revision, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := r.revisions[scope.key()][key]
	if _, ok := r.entries[scope.key()][key]; !ok {
		return nil, fmt.Errorf("%w: entry %s/%s", ErrNotFound, scope.key(), key)
	}
	out := make([]Revision, 0, len(stored))
	for _, revision := range stored {
		out = append(out, cloneRevision(revision))
	}
	return out, nil
}

// GetRevision 返回指定 Revision。
func (r *MemoryRepository) GetRevision(ctx context.Context, scope Scope, key string, number int) (Revision, error) {
	revisions, err := r.ListRevisions(ctx, scope, key)
	if err != nil {
		return Revision{}, err
	}
	for _, revision := range revisions {
		if revision.Number == number {
			return revision, nil
		}
	}
	return Revision{}, fmt.Errorf("%w: revision %d of %s", ErrNotFound, number, key)
}

// RestoreRevision 把旧 Revision 内容恢复为新 Revision（不重写历史）。
func (r *MemoryRepository) RestoreRevision(ctx context.Context, scope Scope, key string, number int, actor string) (Entry, Revision, error) {
	if strings.TrimSpace(actor) == "" {
		return Entry{}, Revision{}, fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	revisions, err := r.ListRevisions(ctx, scope, key)
	if err != nil {
		return Entry{}, Revision{}, err
	}
	var source *Revision
	for i := range revisions {
		if revisions[i].Number == number {
			source = &revisions[i]
			break
		}
	}
	if source == nil {
		return Entry{}, Revision{}, fmt.Errorf("%w: revision %d of %s", ErrNotFound, number, key)
	}
	entry, err := r.GetEntry(ctx, scope, key)
	if err != nil {
		return Entry{}, Revision{}, err
	}
	return r.UpdateDraft(ctx, scope, key, entry.CurrentRevision, source.Payload, RevisionInput{
		Actor: actor, Source: "restore", Note: fmt.Sprintf("restore of revision %d", number),
	})
}

// DiffRevisions 返回两个 Revision 的字段级差异。
func (r *MemoryRepository) DiffRevisions(ctx context.Context, scope Scope, key string, from, to int) (RevisionDiff, error) {
	first, err := r.GetRevision(ctx, scope, key, from)
	if err != nil {
		return RevisionDiff{}, err
	}
	second, err := r.GetRevision(ctx, scope, key, to)
	if err != nil {
		return RevisionDiff{}, err
	}
	changes, err := DiffPayloads(first.Payload, second.Payload)
	if err != nil {
		return RevisionDiff{}, err
	}
	return RevisionDiff{EntryKey: key, FromRevision: from, ToRevision: to, Changes: changes, Equal: len(changes) == 0}, nil
}

// DiffPayloads 对两个 JSON 对象做字段级 Diff（数组按整体比较）。
func DiffPayloads(before, after json.RawMessage) ([]FieldChange, error) {
	var left, right any
	if err := json.Unmarshal(before, &left); err != nil {
		return nil, fmt.Errorf("%w: invalid before payload: %v", ErrInvalid, err)
	}
	if err := json.Unmarshal(after, &right); err != nil {
		return nil, fmt.Errorf("%w: invalid after payload: %v", ErrInvalid, err)
	}
	leftFlat := map[string]string{}
	rightFlat := map[string]string{}
	flattenJSON("", left, leftFlat)
	flattenJSON("", right, rightFlat)
	paths := map[string]bool{}
	for path := range leftFlat {
		paths[path] = true
	}
	for path := range rightFlat {
		paths[path] = true
	}
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	changes := make([]FieldChange, 0)
	for _, path := range ordered {
		leftValue, leftOK := leftFlat[path]
		rightValue, rightOK := rightFlat[path]
		switch {
		case leftOK && !rightOK:
			changes = append(changes, FieldChange{Path: path, Change: "removed", Before: decodeRawValue(leftValue)})
		case !leftOK && rightOK:
			changes = append(changes, FieldChange{Path: path, Change: "added", After: decodeRawValue(rightValue)})
		case leftValue != rightValue:
			changes = append(changes, FieldChange{Path: path, Change: "changed", Before: decodeRawValue(leftValue), After: decodeRawValue(rightValue)})
		}
	}
	return changes, nil
}

func flattenJSON(prefix string, value any, out map[string]string) {
	if object, ok := value.(map[string]any); ok {
		if len(object) == 0 {
			out[prefix] = "{}"
			return
		}
		for key, item := range object {
			child := key
			if prefix != "" {
				child = prefix + "." + key
			}
			flattenJSON(child, item, out)
		}
		return
	}
	raw, _ := json.Marshal(value)
	out[prefix] = string(raw)
}

func decodeRawValue(raw string) any {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return raw
	}
	return value
}

// Relation 是 Entry 之间的类型化关系。
type Relation struct {
	FromKey string `json:"from_key"`
	ToKey   string `json:"to_key"`
	Type    string `json:"type"`
	Field   string `json:"field,omitempty"`
}

var relationTypes = map[string]bool{
	"references": true, "variant_of": true, "belongs_to": true, "related": true, "replaces": true,
}

// AddRelation 校验两端 Entry 同属 Scope 且关系类型合法。
func (r *MemoryRepository) AddRelation(ctx context.Context, scope Scope, relation Relation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if !relationTypes[relation.Type] {
		return fmt.Errorf("%w: unsupported relation type %q", ErrInvalid, relation.Type)
	}
	if relation.FromKey == relation.ToKey {
		return fmt.Errorf("%w: self relation is not allowed", ErrInvalid)
	}
	scopeKey := scope.key()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.entries[scopeKey][relation.FromKey]; !ok {
		return fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, relation.FromKey)
	}
	if _, ok := r.entries[scopeKey][relation.ToKey]; !ok {
		return fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, relation.ToKey)
	}
	for _, existing := range r.relations[scopeKey] {
		if existing == relation {
			return fmt.Errorf("%w: relation already exists", ErrDuplicateKey)
		}
	}
	r.relations[scopeKey] = append(r.relations[scopeKey], relation)
	return nil
}

// RemoveRelation 删除一条关系。
func (r *MemoryRepository) RemoveRelation(ctx context.Context, scope Scope, fromKey, toKey, relationType string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	items := r.relations[scopeKey]
	for i, existing := range items {
		if existing.FromKey == fromKey && existing.ToKey == toKey && existing.Type == relationType {
			r.relations[scopeKey] = append(items[:i], items[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("%w: relation %s -> %s (%s)", ErrNotFound, fromKey, toKey, relationType)
}

// ListRelations 返回与 entryKey 相关的全部关系（按 From/To/Type 排序）。
func (r *MemoryRepository) ListRelations(ctx context.Context, scope Scope, entryKey string) ([]Relation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Relation, 0)
	for _, relation := range r.relations[scope.key()] {
		if relation.FromKey == entryKey || relation.ToKey == entryKey {
			out = append(out, relation)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FromKey != out[j].FromKey {
			return out[i].FromKey < out[j].FromKey
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].ToKey < out[j].ToKey
	})
	return out, nil
}

// TaxonomyTerm 是层级分类词。
type TaxonomyTerm struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	ParentKey string `json:"parent_key,omitempty"`
}

// TaxonomyBinding 是 Entry 到分类词的绑定。
type TaxonomyBinding struct {
	EntryKey string `json:"entry_key"`
	TermKey  string `json:"term_key"`
}

// CreateTerm 登记分类词并校验父级归属和循环。
func (r *MemoryRepository) CreateTerm(ctx context.Context, scope Scope, term TaxonomyTerm) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if !contentKeyPattern.MatchString(term.Key) || strings.TrimSpace(term.Label) == "" {
		return fmt.Errorf("%w: taxonomy term requires a key and label", ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	scopeKey := scope.key()
	terms := r.terms[scopeKey]
	if terms == nil {
		terms = make(map[string]TaxonomyTerm)
		r.terms[scopeKey] = terms
	}
	if _, exists := terms[term.Key]; exists {
		return fmt.Errorf("%w: taxonomy term %q", ErrDuplicateKey, term.Key)
	}
	if term.ParentKey != "" {
		if term.ParentKey == term.Key {
			return fmt.Errorf("%w: taxonomy term %q cannot be its own parent", ErrInvalid, term.Key)
		}
		if _, ok := terms[term.ParentKey]; !ok {
			return fmt.Errorf("%w: parent term %q", ErrNotFound, term.ParentKey)
		}
		parent := term.ParentKey
		seen := map[string]bool{term.Key: true}
		for parent != "" {
			if seen[parent] {
				return fmt.Errorf("%w: taxonomy cycle at %q", ErrInvalid, term.Key)
			}
			seen[parent] = true
			parent = terms[parent].ParentKey
		}
	}
	terms[term.Key] = term
	return nil
}

// ListTerms 返回 Scope 内全部分类词（按 Key 排序）。
func (r *MemoryRepository) ListTerms(ctx context.Context, scope Scope) ([]TaxonomyTerm, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]TaxonomyTerm, 0, len(r.terms[scope.key()]))
	for _, term := range r.terms[scope.key()] {
		out = append(out, term)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// BindTerm 把 Entry 绑定到同 Scope 的分类词。
func (r *MemoryRepository) BindTerm(ctx context.Context, scope Scope, entryKey, termKey string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	scopeKey := scope.key()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.entries[scopeKey][entryKey]; !ok {
		return fmt.Errorf("%w: entry %s/%s", ErrNotFound, scopeKey, entryKey)
	}
	if _, ok := r.terms[scopeKey][termKey]; !ok {
		return fmt.Errorf("%w: term %s/%s", ErrNotFound, scopeKey, termKey)
	}
	binding := TaxonomyBinding{EntryKey: entryKey, TermKey: termKey}
	for _, existing := range r.bindings[scopeKey] {
		if existing == binding {
			return fmt.Errorf("%w: taxonomy binding already exists", ErrDuplicateKey)
		}
	}
	r.bindings[scopeKey] = append(r.bindings[scopeKey], binding)
	return nil
}

// EntryTerms 返回 Entry 绑定的分类词（按 Key 排序）。
func (r *MemoryRepository) EntryTerms(ctx context.Context, scope Scope, entryKey string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0)
	for _, binding := range r.bindings[scope.key()] {
		if binding.EntryKey == entryKey {
			out = append(out, binding.TermKey)
		}
	}
	sort.Strings(out)
	return out, nil
}
