package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/iotames/sitecreator/lib/discovery"
)

// ServiceSink 将适配器草稿写入统一的不可变证据服务，项目与来源由组合根绑定。
type ServiceSink struct {
	projectID string
	sourceKey string
	service   *discovery.EvidenceService
}

func NewServiceSink(projectID, sourceKey string, service *discovery.EvidenceService) (*ServiceSink, error) {
	if projectID == "" || sourceKey == "" || service == nil {
		return nil, fmt.Errorf("adapters: project, source and evidence service are required")
	}
	return &ServiceSink{projectID: projectID, sourceKey: sourceKey, service: service}, nil
}

var _ EvidenceSink = (*ServiceSink)(nil)

func (s *ServiceSink) PutCapture(ctx context.Context, draft CaptureDraft) (discovery.SourceCapture, error) {
	metadata := make(map[string]any, len(draft.Metadata)+4)
	for key, value := range draft.Metadata {
		metadata[key] = value
	}
	if draft.Snapshot.Version != "" {
		metadata["source_version"] = draft.Snapshot.Version
	}
	if draft.Snapshot.ETag != "" {
		metadata["etag"] = draft.Snapshot.ETag
	}
	if draft.Snapshot.Commit != "" {
		metadata["commit"] = draft.Snapshot.Commit
	}
	if draft.Snapshot.Tree != "" {
		metadata["tree"] = draft.Snapshot.Tree
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return discovery.SourceCapture{}, fmt.Errorf("adapters: encode capture metadata: %w", err)
	}
	return s.service.CaptureForProject(ctx, s.projectID, discovery.CaptureInput{
		SourceKey: s.sourceKey, Location: draft.Location, FinalLocation: draft.FinalLocation,
		MIME: draft.MIME, ExtractorVersion: draft.ExtractorVersion,
		RightsState: draft.RightsState, Metadata: encoded, CapturedAt: draft.Snapshot.CapturedAt,
		Content: bytes.NewReader(draft.Content),
	})
}

func (s *ServiceSink) PutFinding(ctx context.Context, captureID string, draft FindingDraft) (discovery.EvidenceFinding, error) {
	var details json.RawMessage
	if draft.Details != nil {
		encoded, err := json.Marshal(draft.Details)
		if err != nil {
			return discovery.EvidenceFinding{}, fmt.Errorf("adapters: encode finding details: %w", err)
		}
		if len(encoded) > 1<<20 {
			return discovery.EvidenceFinding{}, fmt.Errorf("adapters: finding details exceed 1 MiB")
		}
		details = encoded
	}
	return s.service.AddFinding(ctx, s.projectID, discovery.EvidenceFinding{
		SourceKey: s.sourceKey, CaptureID: captureID, Kind: draft.Kind, Statement: draft.Statement,
		Anchor: draft.Anchor, Details: details, ExtractorVersion: draft.ExtractorVersion,
		RightsState: draft.RightsState,
	})
}
