package downloads

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
)

type previewRepository struct {
	Repository
	detail notes.Detail
}

func (r previewRepository) GetSnapshot(context.Context, string) (notes.Detail, error) {
	return r.detail, nil
}
func (r previewRepository) GetRawSnapshot(context.Context, string) (string, error) {
	return `{"secret":"private-raw"}`, nil
}

func TestPlanEncodingBudgetAndIdentity(t *testing.T) {
	d := syntheticMedia()
	d.Note.Title = "测试 <&> \"quoted\""
	c := Defaults(t.TempDir())
	c.Media.Raw = true
	p, err := BuildPlan(d, c, []byte(`{"raw":true}`))
	if err != nil {
		t.Fatal(err)
	}
	full, err := json.Marshal(p)
	if err != nil || p.encodedBytes != len(full) {
		t.Fatal("plan byte count changed", p.encodedBytes, len(full), err)
	}
	unsigned := p
	unsigned.Hash = ""
	raw, err := json.Marshal(unsigned)
	if err != nil || digest(raw) != p.Hash {
		t.Fatal("canonical hash changed", err)
	}
	for _, value := range []any{summarizePlan(p), ConfiguredPreview{Plan: summarizePlan(p), Hash: p.Hash}} {
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		atLimit := maxPreviewBytes - len(body)
		if n, err := previewSize(atLimit, value); err != nil || n != maxPreviewBytes {
			t.Fatal(n, err)
		}
		if _, err := previewSize(atLimit+1, value); err == nil {
			t.Fatal("oversized preview accepted")
		}
	}
}

func BenchmarkPreviewBudget(b *testing.B) {
	p, err := BuildPlan(syntheticMedia(), Defaults(b.TempDir()), nil)
	if err != nil {
		b.Fatal(err)
	}
	v := summarizePlan(p)
	b.Run("marshal", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := json.Marshal(v); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("counter", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := previewSize(0, v); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestPreviewOmitsSignedURLsAndInlineBodies(t *testing.T) {
	d := syntheticMedia()
	d.Note.Description = "private-body"
	d.Note.Video.Streams[0].URL += "?signature=private-signature"
	s := &Service{repository: previewRepository{detail: d}}
	c := Defaults(t.TempDir())
	c.Media.Raw = true
	c.Media.Text = true
	plans, err := s.PreviewPlans(context.Background(), BatchPlanInput{SnapshotIDs: []string{d.Snapshot.ID}, Config: c})
	if err != nil || len(plans) != 1 {
		t.Fatalf("preview: %+v, %v", plans, err)
	}
	encoded, err := json.Marshal(plans)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-body", "private-raw", "private-signature", "\"urls\"", "\"inline\""} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("preview leaked %s", secret)
		}
	}
	if plans[0].KnownBytes <= 0 || plans[0].UnknownSizes <= 0 || len(plans[0].Files) == 0 {
		t.Fatal("preview dropped size or file summary")
	}
}

func TestBatchRejectsSnapshotSpecificMotionSelection(t *testing.T) {
	d := syntheticMedia()
	catalog := Catalog(d)
	c := Defaults(t.TempDir())
	c.Selection.Motion = &VideoSelection{Mode: VideoCustom, CandidateIDs: []string{catalog.Candidates[len(catalog.Candidates)-1].ID}}
	s := &Service{repository: previewRepository{detail: d}}
	if _, err := s.PreviewPlans(context.Background(), BatchPlanInput{SnapshotIDs: []string{"one", "two"}, Config: c}); err == nil {
		t.Fatal("batch accepted snapshot-bound motion IDs")
	}
}
