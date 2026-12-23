package downloads

import (
	"context"
	"encoding/json"
	"errors"
)

type ConfiguredEntry struct {
	SnapshotID       string `json:"snapshot_id"`
	Config           Config `json:"config"`
	ExpectedPlanHash string `json:"expected_plan_hash,omitempty"`
}
type ConfiguredInput struct {
	RequestID string            `json:"request_id"`
	Entries   []ConfiguredEntry `json:"entries"`
}
type ConfiguredPreview struct {
	SnapshotID string      `json:"snapshot_id"`
	Plan       PlanPreview `json:"plan"`
	Hash       string      `json:"hash"`
	Error      string      `json:"error"`
}

func validEntries(input ConfiguredInput) error {
	if len(input.Entries) < 1 || len(input.Entries) > 200 {
		return errors.New("每次请选择1至200条笔记")
	}
	seen := map[string]bool{}
	for _, e := range input.Entries {
		if e.SnapshotID == "" || seen[e.SnapshotID] {
			return errors.New("重复或无效的笔记快照")
		}
		seen[e.SnapshotID] = true
	}
	return nil
}
func (s *Service) PreviewConfiguredPlans(ctx context.Context, input ConfiguredInput) ([]ConfiguredPreview, error) {
	if err := validEntries(input); err != nil {
		return nil, err
	}
	out := make([]ConfiguredPreview, 0, len(input.Entries))
	size := 0
	for _, entry := range input.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := s.BuildPlan(ctx, PlanInput{SnapshotID: entry.SnapshotID, Config: entry.Config})
		if err != nil {
			p.Items = nil
		}
		v := ConfiguredPreview{SnapshotID: entry.SnapshotID, Hash: p.Hash, Plan: summarizePlan(p)}
		v.Plan.SnapshotID = entry.SnapshotID
		if err != nil {
			v.Error = err.Error()
		}
		size, err = previewSize(size, v)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Service) CreateConfiguredTasks(ctx context.Context, input ConfiguredInput) (Batch, error) {
	if err := validEntries(input); err != nil {
		return Batch{}, err
	}
	if input.RequestID == "" || len(input.RequestID) > 128 {
		return Batch{}, errors.New("请求ID无效")
	}
	raw, _ := json.Marshal(input)
	fingerprint := digest(raw)
	return s.submitBatch(ctx, input.RequestID, fingerprint, func(ctx context.Context) ([]Plan, error) {
		return s.preparePlans(ctx, input.Entries, true)
	})
}
