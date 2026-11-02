package downloads

import (
	"context"
	"strings"
	"testing"
)

func TestBatchPlanningLimitsAreShared(t *testing.T) {
	ctx := context.Background()
	r := &configuredRepository{detail: syntheticMedia()}
	r.detail.Note.Description = strings.Repeat("x", 33*1024*1024)
	s := &Service{repository: r, ctx: ctx, wake: make(chan struct{}, 1)}
	c := Defaults(t.TempDir())
	c.Media = MediaConfig{Text: true}
	input := ConfiguredInput{RequestID: "configured-limit", Entries: []ConfiguredEntry{{SnapshotID: "one", Config: c}, {SnapshotID: "two", Config: c}}}
	previews, err := s.PreviewConfiguredPlans(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	for i := range input.Entries {
		if previews[i].Error != "" {
			t.Fatal(previews[i].Error)
		}
		input.Entries[i].ExpectedPlanHash = previews[i].Hash
	}
	if _, err := s.BuildPlans(ctx, BatchPlanInput{SnapshotIDs: []string{"one", "two"}, Config: c}); err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Fatalf("plan preparation accepted oversized inline bodies: %v", err)
	}
	if _, err := s.CreateTasks(ctx, CreateBatch{RequestID: "batch-limit", SnapshotIDs: []string{"one", "two"}, Config: c}); err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Fatalf("ordinary batch accepted oversized inline bodies: %v", err)
	}
	if _, err := s.CreateConfiguredTasks(ctx, input); err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Fatalf("configured batch accepted oversized inline bodies: %v", err)
	}
	if r.writes != 0 {
		t.Fatal("oversized batch was partially committed")
	}
}

func TestPreviewPathsEnforceAggregateSizeLimit(t *testing.T) {
	r := &configuredRepository{detail: syntheticMedia()}
	r.detail.Note.Title = strings.Repeat("t", 5*1024*1024)
	s := &Service{repository: r}
	c := Defaults(t.TempDir())
	c.Media = MediaConfig{Manifest: true}
	ctx := context.Background()
	if _, err := s.PreviewPlans(ctx, BatchPlanInput{SnapshotIDs: []string{"one", "two"}, Config: c}); err == nil || !strings.Contains(err.Error(), "8 MiB") {
		t.Fatalf("ordinary preview accepted an oversized aggregate: %v", err)
	}
	if _, err := s.PreviewConfiguredPlans(ctx, ConfiguredInput{Entries: []ConfiguredEntry{{SnapshotID: "one", Config: c}, {SnapshotID: "two", Config: c}}}); err == nil || !strings.Contains(err.Error(), "8 MiB") {
		t.Fatalf("configured preview accepted an oversized aggregate: %v", err)
	}
}
