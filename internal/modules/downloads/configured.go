package downloads

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"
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
	out := []ConfiguredPreview{}
	size := 0
	for _, entry := range input.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := s.BuildPlan(ctx, PlanInput{SnapshotID: entry.SnapshotID, Config: entry.Config})
		v := ConfiguredPreview{SnapshotID: entry.SnapshotID, Hash: p.Hash, Plan: PlanPreview{SnapshotID: entry.SnapshotID, NoteID: p.NoteID, Title: p.Title, Directory: p.RelativeDirectory, Warnings: p.Warnings, Files: []PreviewFile{}}}
		if err != nil {
			v.Error = err.Error()
		} else {
			for _, f := range p.Items {
				v.Plan.Files = append(v.Plan.Files, PreviewFile{f.Sequence, f.Kind, f.Representation, f.ExpectedBytes, f.RelativePath})
				if f.ExpectedBytes != nil {
					v.Plan.KnownBytes += *f.ExpectedBytes
				} else {
					v.Plan.UnknownSizes++
				}
			}
		}
		raw, _ := json.Marshal(v)
		size += len(raw)
		if size > 8*1024*1024 {
			return nil, errors.New("预览过大，请分批选择")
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
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return Batch{}, ErrClosing
	}
	old, hash, err := s.repository.FindDownloadBatch(ctx, input.RequestID)
	if err == nil {
		if hash != fingerprint {
			return Batch{}, ErrConflict
		}
		return old, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Batch{}, err
	}
	b := Batch{ID: rand.Text(), TaskIDs: []string{}, CreatedAtMS: time.Now().UnixMilli()}
	plans := []Plan{}
	seen := map[string]bool{}
	size := 0
	for _, e := range input.Entries {
		p, err := s.BuildPlan(ctx, PlanInput{SnapshotID: e.SnapshotID, Config: e.Config})
		if err != nil {
			return Batch{}, fmt.Errorf("笔记%s：%w", e.SnapshotID, err)
		}
		if e.ExpectedPlanHash == "" || e.ExpectedPlanHash != p.Hash {
			return Batch{}, errors.New("下载计划已变化，请重新确认")
		}
		if seen[p.NoteID] {
			return Batch{}, errors.New("同一笔记不能在一个批次中重复提交")
		}
		seen[p.NoteID] = true
		body, _ := json.Marshal(p)
		size += len(body)
		for _, f := range p.Items {
			size += len(f.Inline)
		}
		if size > 64*1024*1024 {
			return Batch{}, errors.New("下载计划过大，请分批创建")
		}
		plans = append(plans, p)
		b.TaskIDs = append(b.TaskIDs, rand.Text())
	}
	if err = s.repository.CreateDownloadBatch(ctx, b, input.RequestID, fingerprint, plans); err != nil {
		return Batch{}, err
	}
	for _, id := range b.TaskIDs {
		s.publishCurrent(ctx, id)
	}
	s.signal()
	return b, nil
}
