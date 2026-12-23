package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

const maxPlanBytes = 64 * 1024 * 1024
const maxPreviewBytes = 8 * 1024 * 1024

type BatchPlanInput struct {
	SnapshotIDs []string `json:"snapshot_ids"`
	Config      Config   `json:"config"`
}

// PreviewFile contains no signed URLs or inline file bodies.
type PreviewFile struct {
	Sequence       int            `json:"sequence"`
	Kind           MediaKind      `json:"kind"`
	Representation Representation `json:"representation"`
	Bytes          *int64         `json:"bytes"`
	RelativePath   string         `json:"relative_path"`
}
type PlanPreview struct {
	SnapshotID   string        `json:"snapshot_id"`
	NoteID       string        `json:"note_id"`
	Title        string        `json:"title"`
	Directory    string        `json:"directory"`
	Files        []PreviewFile `json:"files"`
	KnownBytes   int64         `json:"known_bytes"`
	UnknownSizes int           `json:"unknown_sizes"`
	Warnings     []string      `json:"warnings"`
}

func hasCustomSelection(c Config) bool {
	return len(c.Selection.Images.ExcludedIndices) > 0 || c.Selection.Video.Mode == VideoCustom || c.Selection.Images.Mode == ImageCustom || (c.Selection.Motion != nil && c.Selection.Motion.Mode == VideoCustom)
}
func (s *Service) PreviewPlans(ctx context.Context, input BatchPlanInput) ([]PlanPreview, error) {
	if len(input.SnapshotIDs) == 0 || len(input.SnapshotIDs) > 200 {
		return nil, errors.New("每次最多预览 200 条笔记")
	}
	if len(input.SnapshotIDs) > 1 && hasCustomSelection(input.Config) {
		return nil, errors.New("自定义候选仅用于单条笔记")
	}
	out := make([]PlanPreview, 0, len(input.SnapshotIDs))
	seen := map[string]bool{}
	previewBytes := 0
	for _, id := range input.SnapshotIDs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Ordinary previews never expose or verify a hash. Configured previews do.
		plan, err := s.buildPlan(ctx, PlanInput{SnapshotID: id, Config: input.Config}, false)
		if err != nil && !errors.Is(err, ErrNoContent) {
			return nil, err
		}
		if seen[plan.NoteID] {
			continue
		}
		seen[plan.NoteID] = true
		p := summarizePlan(plan)
		p.SnapshotID = id
		previewBytes, err = previewSize(previewBytes, p)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) BuildPlans(ctx context.Context, input BatchPlanInput) ([]Plan, error) {
	if len(input.SnapshotIDs) == 0 || len(input.SnapshotIDs) > 200 {
		return nil, errors.New("每次最多预览 200 条笔记")
	}
	if hasCustomSelection(input.Config) {
		return nil, errors.New("自定义候选仅用于单条笔记")
	}
	return s.preparePlans(ctx, planEntries(input.SnapshotIDs, input.Config), false)
}

func planEntries(ids []string, config Config) []ConfiguredEntry {
	entries := make([]ConfiguredEntry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, ConfiguredEntry{SnapshotID: id, Config: config})
	}
	return entries
}

// Confirmed plans reject duplicates and require the hash the user reviewed.
// Ordinary batches keep their existing first-note-wins deduplication policy.
func (s *Service) preparePlans(ctx context.Context, entries []ConfiguredEntry, confirmed bool) ([]Plan, error) {
	plans := make([]Plan, 0, len(entries))
	seen := map[string]bool{}
	bytes := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, err := s.BuildPlan(ctx, PlanInput{SnapshotID: entry.SnapshotID, Config: entry.Config})
		if err != nil {
			if confirmed {
				return nil, fmt.Errorf("笔记%s：%w", entry.SnapshotID, err)
			}
			return nil, err
		}
		if confirmed && (entry.ExpectedPlanHash == "" || entry.ExpectedPlanHash != p.Hash) {
			return nil, errors.New("下载计划已变化，请重新确认")
		}
		if seen[p.NoteID] {
			if confirmed {
				return nil, errors.New("同一笔记不能在一个批次中重复提交")
			}
			continue
		}
		seen[p.NoteID] = true
		bytes += p.encodedBytes
		for _, item := range p.Items {
			bytes += len(item.Inline)
		}
		if bytes > maxPlanBytes {
			return nil, errors.New("批量计划超过 64 MiB，请分批提交")
		}
		plans = append(plans, p)
	}
	return plans, nil
}

func summarizePlan(plan Plan) PlanPreview {
	out := PlanPreview{SnapshotID: plan.SnapshotID, NoteID: plan.NoteID, Title: plan.Title, Directory: plan.RelativeDirectory, Files: make([]PreviewFile, 0, len(plan.Items)), Warnings: append([]string{}, plan.Warnings...)}
	for _, item := range plan.Items {
		out.Files = append(out.Files, PreviewFile{item.Sequence, item.Kind, item.Representation, item.ExpectedBytes, item.RelativePath})
		if item.ExpectedBytes != nil {
			out.KnownBytes += *item.ExpectedBytes
		} else {
			out.UnknownSizes++
		}
	}
	return out
}

type byteCounter int

func (n *byteCounter) Write(b []byte) (int, error) {
	*n += byteCounter(len(b))
	return len(b), nil
}

func previewSize(current int, value any) (int, error) {
	var size byteCounter
	if err := json.NewEncoder(&size).Encode(value); err != nil {
		return 0, fmt.Errorf("无法生成预览：%w", err)
	}
	// Encoder appends a newline; keep the existing compact JSON budget.
	current += int(size) - 1
	if current > maxPreviewBytes {
		return 0, errors.New("预览明细超过 8 MiB，请减少导出规格或分批选择")
	}
	return current, nil
}
