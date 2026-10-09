package downloads

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"testing"
)

type configuredRepository struct {
	Repository
	detail               notes.Detail
	writes               int
	batch                Batch
	fingerprint, request string
}

func (r *configuredRepository) GetSnapshot(_ context.Context, id string) (notes.Detail, error) {
	d := r.detail
	d.Note.ID = id
	d.Snapshot.ID = id
	d.Snapshot.NoteID = id
	return d, nil
}
func (r *configuredRepository) FindDownloadBatch(_ context.Context, id string) (Batch, string, error) {
	if id == r.request {
		return r.batch, r.fingerprint, nil
	}
	return Batch{}, "", ErrNotFound
}
func (r *configuredRepository) CreateDownloadBatch(_ context.Context, b Batch, id, hash string, plans []Plan) error {
	r.writes++
	r.batch = b
	r.request = id
	r.fingerprint = hash
	return nil
}
func (r *configuredRepository) GetDownloadTask(context.Context, string) (Task, error) {
	return Task{}, ErrNotFound
}
func TestConfiguredSubmissionChecksEveryPlanBeforeOneCommit(t *testing.T) {
	ctx := context.Background()
	r := &configuredRepository{detail: syntheticMedia()}
	s := &Service{repository: r, ctx: ctx, wake: make(chan struct{}, 1)}
	c := Defaults(t.TempDir())
	input := ConfiguredInput{RequestID: "request", Entries: []ConfiguredEntry{{SnapshotID: "one", Config: c}, {SnapshotID: "two", Config: c}}}
	previews, err := s.PreviewConfiguredPlans(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	for n := range input.Entries {
		input.Entries[n].ExpectedPlanHash = previews[n].Hash
	}
	input.Entries[1].ExpectedPlanHash = "stale"
	if _, err = s.CreateConfiguredTasks(ctx, input); err == nil || r.writes != 0 {
		t.Fatal("partially committed stale plan", err, r.writes)
	}
	input.Entries[1].ExpectedPlanHash = previews[1].Hash
	b, err := s.CreateConfiguredTasks(ctx, input)
	if err != nil || r.writes != 1 || len(b.TaskIDs) != 2 {
		t.Fatal(b, err, r.writes)
	}
	again, err := s.CreateConfiguredTasks(ctx, input)
	if err != nil || again.ID != b.ID || r.writes != 1 {
		t.Fatal("idempotency failed", again, err)
	}
	input.Entries[0].Config.Media.Text = true
	if _, err = s.CreateConfiguredTasks(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatal("changed request reused", err)
	}
}

func TestConfiguredPreviewRespectsEachImageSelection(t *testing.T) {
	d := syntheticMedia()
	s := &Service{repository: previewRepository{detail: d}}
	all := Defaults(t.TempDir())
	all.Media.VideoCover = true
	omit := all
	omit.Selection.Images.ExcludedIndices = []int{1}
	result, err := s.PreviewConfiguredPlans(context.Background(), ConfiguredInput{Entries: []ConfiguredEntry{{SnapshotID: "first", Config: all}, {SnapshotID: "second", Config: omit}}})
	if err != nil || len(result) != 2 || result[0].Error != "" || result[1].Error != "" {
		t.Fatal(result, err)
	}
	if len(result[1].Plan.Files) >= len(result[0].Plan.Files) {
		t.Fatal("per-note exclusions ignored")
	}
	for _, f := range result[1].Plan.Files {
		if f.Representation.ImageIndex != nil && *f.Representation.ImageIndex == 1 {
			t.Fatal("excluded static or motion retained")
		}
	}
	if result[0].Hash == result[1].Hash {
		t.Fatal("configuration not included in plan fingerprint")
	}
}
