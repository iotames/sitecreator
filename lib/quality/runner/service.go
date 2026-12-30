package runner

import (
	"context"
	"errors"
	"time"

	"github.com/iotames/sitecreator/lib/quality/profile"
)

// Store 是质量报告、发现项与人工审查事实的持久化端口。
type Store interface {
	SaveReport(ctx context.Context, report profile.Report) (profile.Report, error)
	GetReport(ctx context.Context, digest string) (profile.Report, error)
	ListReports(ctx context.Context, projectKey, sourceCommit string, limit int) ([]profile.Report, error)
	ListFindings(ctx context.Context, reportDigest string) ([]profile.Finding, error)
	SaveReview(ctx context.Context, report profile.Report, review profile.HumanReview) (profile.Report, error)
}

// Service 执行 Quality Profile、持久化可复现报告并记录独立人工审查。
type Service struct {
	Store      Store
	Evaluators *Registry
	Now        func() time.Time
}

// NewService 创建质量服务；Store 为必填，Evaluators 为空时使用内置 Evaluator。
func NewService(store Store, evaluators *Registry) (*Service, error) {
	if store == nil {
		return nil, errors.New("quality: service requires a report store")
	}
	return &Service{Store: store, Evaluators: evaluators, Now: time.Now}, nil
}

// Evaluate 运行 Quality Profile、计算 Fail-closed Gate 并持久化报告。
func (s *Service) Evaluate(ctx context.Context, qualityProfile profile.Profile, in Input) (profile.Report, error) {
	runner, err := NewRunner(qualityProfile, s.Evaluators)
	if err != nil {
		return profile.Report{}, err
	}
	if s.Now != nil {
		runner.Now = s.Now
	}
	report, err := runner.Run(ctx, in)
	if err != nil {
		return profile.Report{}, err
	}
	return s.Store.SaveReport(ctx, report)
}

// Get 读取指定摘要的报告。
func (s *Service) Get(ctx context.Context, digest string) (profile.Report, error) {
	return s.Store.GetReport(ctx, digest)
}

// List 按项目与可选的来源提交列出质量报告。
func (s *Service) List(ctx context.Context, projectKey, sourceCommit string, limit int) ([]profile.Report, error) {
	return s.Store.ListReports(ctx, projectKey, sourceCommit, limit)
}

// Findings 列出指定报告的发现项。
func (s *Service) Findings(ctx context.Context, digest string) ([]profile.Finding, error) {
	return s.Store.ListFindings(ctx, digest)
}

// Review 记录独立人类审查并重新计算 Gate；Agent 或摘要不匹配的审查被拒绝。
func (s *Service) Review(ctx context.Context, digest string, review profile.HumanReview) (profile.Report, error) {
	report, err := s.Store.GetReport(ctx, digest)
	if err != nil {
		return profile.Report{}, err
	}
	if review.ReportDigest == "" {
		review.ReportDigest = digest
	}
	updated, err := ApplyHumanReview(report, review)
	if err != nil {
		return profile.Report{}, err
	}
	return s.Store.SaveReview(ctx, updated, *updated.HumanReview)
}
