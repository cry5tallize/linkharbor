package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/thumbnailmetrics"
)

func TestMetricsPersistenceAtomicRetryAndRetention(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "指标 # space", "metrics.sqlite")
	s, err := OpenMetrics(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	batch := []thumbnailmetrics.Attempt{
		{ID: "expired", AtMS: time.Now().AddDate(0, 0, -31).UnixMilli(), NativeAttempted: true, Status: "failed"},
		{ID: "recent", AtMS: now, NativeAttempted: true, NativeSucceeded: true, NativeDurationMS: 0.375, Status: "native_success"},
	}
	if err := s.Append(ctx, batch); err != nil {
		t.Fatal(err)
	}
	// Retention already removed the old row; a commit retry must still be idempotent.
	if err := s.Append(ctx, batch); err != nil {
		t.Fatal(err)
	}
	invalid := []thumbnailmetrics.Attempt{{ID: "rollback", AtMS: now, NativeAttempted: true}, {ID: ""}}
	if err := s.Append(ctx, invalid); err == nil {
		t.Fatal("expected invalid batch error")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenMetrics(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	totals, recent, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if totals.Attempts != 2 || totals.Failures != 1 || totals.NativeDurationMS != 0.375 || len(recent) != 1 || recent[0].ID != "recent" {
		t.Fatalf("persisted: %+v / %+v", totals, recent)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM thumbnail_attempts WHERE id='rollback'").Scan(&n); err != nil || n != 0 {
		t.Fatal("batch was not atomic", n, err)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name='accounts'").Scan(&n); err != nil || n != 0 {
		t.Fatal("business migrations leaked into metrics", n, err)
	}
}

func TestMetricsBoundsDetailsWithoutReducingTotals(t *testing.T) {
	ctx := context.Background()
	s, err := OpenMetrics(ctx, filepath.Join(t.TempDir(), "metrics.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UnixMilli()
	batch := make([]thumbnailmetrics.Attempt, 10020)
	for i := range batch {
		batch[i] = thumbnailmetrics.Attempt{ID: fmt.Sprintf("%05d", i), AtMS: now + int64(i), NativeAttempted: true, Status: "canceled"}
	}
	if err := s.Append(ctx, batch); err != nil {
		t.Fatal(err)
	}
	totals, recent, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM thumbnail_attempts").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 10000 || totals.Attempts != 10020 || totals.Cancellations != 10020 || len(recent) != 32 || recent[31].ID != "10019" {
		t.Fatalf("retention n=%d totals=%+v recent=%d", n, totals, len(recent))
	}
}

func TestMetricsCodecCountersPersistAndPreserveLegacyTotals(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "metrics.sqlite")
	s, err := OpenMetrics(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// Historical aggregates predate codec counters; never invent counts for
	// expired events. The new breakdown has its own explicit start timestamp.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO thumbnail_totals(id,payload,last_batch_id) VALUES(1,'{"attempts":10,"native_attempts":10}', 'legacy')`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	batch := []thumbnailmetrics.Attempt{
		{ID: "h264", AtMS: now, Codec: "h264", NativeAttempted: true, Status: "native_success", NativeSucceeded: true},
		{ID: "h265", AtMS: now + 1, Codec: "hevc", NativeAttempted: true, FFmpegAttempted: true, Status: "ffmpeg_fallback_success", FFmpegSucceeded: true},
		{ID: "unknown", AtMS: now + 2, Codec: "", NativeAttempted: true, Status: "failed"},
	}
	if err := s.Append(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = OpenMetrics(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, _, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v.Attempts != 13 || v.H264Attempts != 1 || v.H265Attempts != 1 || v.CodecStatsSinceMS != now {
		t.Fatalf("codec totals after restart/retry: %+v", v)
	}
}
