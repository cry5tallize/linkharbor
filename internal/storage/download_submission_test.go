package storage

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
)

type submissionStore struct {
	*Store
	blockedID                          string
	started, canceled, release         chan struct{}
	startOnce, cancelOnce, releaseOnce sync.Once
	armed                              atomic.Bool
	writes                             atomic.Int32
	blockRaw, holdAfterCancel          bool
	finishDespiteCancel                bool
}

func (r *submissionStore) unblock() { r.releaseOnce.Do(func() { close(r.release) }) }
func (r *submissionStore) wait(ctx context.Context, id string, raw bool) error {
	if !r.armed.Load() || id != r.blockedID || raw != r.blockRaw {
		return nil
	}
	r.startOnce.Do(func() { close(r.started) })
	select {
	case <-r.release:
		return nil
	case <-ctx.Done():
		r.cancelOnce.Do(func() { close(r.canceled) })
		if r.holdAfterCancel {
			<-r.release
		}
		return ctx.Err()
	}
}
func (r *submissionStore) GetSnapshot(ctx context.Context, id string) (notes.Detail, error) {
	if r.finishDespiteCancel {
		// Model an already-read snapshot whose decoding finishes after cancel.
		detail, err := r.Store.GetSnapshot(ctx, id)
		if err != nil {
			return detail, err
		}
		_ = r.wait(ctx, id, false)
		return detail, nil
	}
	if err := r.wait(ctx, id, false); err != nil {
		return notes.Detail{}, err
	}
	return r.Store.GetSnapshot(ctx, id)
}
func (r *submissionStore) GetRawSnapshot(ctx context.Context, id string) (string, error) {
	if err := r.wait(ctx, id, true); err != nil {
		return "", err
	}
	return r.Store.GetRawSnapshot(ctx, id)
}
func (r *submissionStore) CreateDownloadTask(ctx context.Context, id, request string, plan downloads.Plan) error {
	err := r.Store.CreateDownloadTask(ctx, id, request, plan)
	if err == nil {
		r.writes.Add(1)
	}
	return err
}
func (r *submissionStore) CreateDownloadBatch(ctx context.Context, batch downloads.Batch, request, hash string, plans []downloads.Plan) error {
	err := r.Store.CreateDownloadBatch(ctx, batch, request, hash, plans)
	if err == nil {
		r.writes.Add(1)
	}
	return err
}

// Tasks stay in Prepare until paused or closed; these tests use real SQLite
// submissions and task commands without touching a remote CDN or local files.
type submissionExecutor struct {
	downloads.Executor
	started chan struct{}
	once    sync.Once
}

func (e *submissionExecutor) Prepare(ctx context.Context, _ downloads.Config, _ downloads.Item, _ func(downloads.Progress), _ func(downloads.Attempt)) (downloads.Prepared, error) {
	e.once.Do(func() { close(e.started) })
	<-ctx.Done()
	return downloads.Prepared{}, ctx.Err()
}
func (*submissionExecutor) Close() error { return nil }

func submissionSetup(t *testing.T) (*downloads.Service, *submissionStore, *submissionExecutor, []notes.Detail, downloads.Config) {
	t.Helper()
	store := openTestStore(t)
	details := []notes.Detail{}
	for _, p := range notePayloads(t)[:2] {
		details = append(details, saveDownloadNote(t, store, p))
	}
	r := &submissionStore{Store: store, blockedID: details[1].Snapshot.ID, started: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	e := &submissionExecutor{started: make(chan struct{})}
	s, err := downloads.NewService(context.Background(), r, e, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		r.unblock()
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, r, e, details, downloads.Defaults(t.TempDir())
}

// All three public creation entries must share admission and commit rules.
func submissionCall(t *testing.T, s *downloads.Service, kind, snapshot string, config downloads.Config) func() (string, error) {
	t.Helper()
	ctx := context.Background()
	input := downloads.ConfiguredInput{RequestID: "submission", Entries: []downloads.ConfiguredEntry{{SnapshotID: snapshot, Config: config}}}
	if kind == "configured" {
		preview, err := s.PreviewConfiguredPlans(ctx, input)
		if err != nil || preview[0].Error != "" {
			t.Fatal("configured preview failed", err)
		}
		input.Entries[0].ExpectedPlanHash = preview[0].Hash
	}
	return func() (string, error) {
		switch kind {
		case "single":
			task, err := s.CreateTask(ctx, downloads.CreateTask{RequestID: "submission", SnapshotID: snapshot, Config: config})
			return task.ID, err
		case "batch":
			batch, err := s.CreateTasks(ctx, downloads.CreateBatch{RequestID: "submission", SnapshotIDs: []string{snapshot}, Config: config})
			return batch.ID, err
		default:
			batch, err := s.CreateConfiguredTasks(ctx, input)
			return batch.ID, err
		}
	}
}

func TestDownloadPlanningKeepsPauseResponsiveAndSubmissionIdempotent(t *testing.T) {
	for _, kind := range []string{"single", "batch", "configured"} {
		t.Run(kind, func(t *testing.T) {
			s, r, e, details, config := submissionSetup(t)
			ctx := context.Background()
			active, err := s.CreateTask(ctx, downloads.CreateTask{RequestID: "active", SnapshotID: details[0].Snapshot.ID, Config: config})
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-e.started:
			case <-time.After(2 * time.Second):
				t.Fatal("active task never reached Prepare")
			}
			submit := submissionCall(t, s, kind, details[1].Snapshot.ID, config)
			r.armed.Store(true)
			type result struct {
				id  string
				err error
			}
			results := make(chan result, 2)
			go func() { id, err := submit(); results <- result{id, err} }()
			select {
			case <-r.started:
			case <-time.After(2 * time.Second):
				t.Fatal("submission never began planning")
			}
			go func() { id, err := submit(); results <- result{id, err} }()
			stopped := make(chan error, 1)
			go func() {
				task, err := s.Stop(ctx, active.ID, downloads.Paused)
				if err == nil && task.State != downloads.Paused {
					err = errors.New("task was not paused")
				}
				stopped <- err
			}()
			select {
			case err := <-stopped:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("slow planning blocked pause behind the scheduler lock")
			}
			r.unblock()
			var first string
			for i := 0; i < 2; i++ {
				select {
				case out := <-results:
					if out.err != nil || out.id == "" {
						t.Fatal(out)
					}
					if first != "" && first != out.id {
						t.Fatal("concurrent retries created different submissions")
					}
					first = out.id
				case <-time.After(2 * time.Second):
					t.Fatal("submission did not finish")
				}
			}
			if r.writes.Load() != 2 {
				t.Fatalf("expected the active task and one submission, got %d writes", r.writes.Load())
			}
		})
	}
}

func TestDownloadCloseCancelsAndDrainsRawPlanPreparation(t *testing.T) {
	s, r, _, details, config := submissionSetup(t)
	r.blockRaw, r.holdAfterCancel = true, true
	r.armed.Store(true)
	config.Media.Raw = true
	created := make(chan error, 1)
	go func() {
		_, err := s.CreateTasks(context.Background(), downloads.CreateBatch{RequestID: "closing", SnapshotIDs: []string{details[1].Snapshot.ID}, Config: config})
		created <- err
	}()
	select {
	case <-r.started:
	case <-time.After(2 * time.Second):
		t.Fatal("raw preparation did not start")
	}
	closed := make(chan error, 1)
	go func() { closed <- s.Close() }()
	select {
	case <-r.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not cancel preparation")
	}
	select {
	case <-closed:
		t.Fatal("Close returned while creation still owned a repository read")
	case <-time.After(25 * time.Millisecond):
	}
	r.unblock()
	select {
	case err := <-created:
		if !errors.Is(err, context.Canceled) && !errors.Is(err, downloads.ErrClosing) {
			t.Fatalf("unexpected creation outcome: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("creation did not drain")
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not finish")
	}
	if r.writes.Load() != 0 {
		t.Fatal("a task was created after shutdown began")
	}
	if _, err := s.CreateTasks(context.Background(), downloads.CreateBatch{RequestID: "after-close", SnapshotIDs: []string{details[0].Snapshot.ID}, Config: config}); !errors.Is(err, downloads.ErrClosing) {
		t.Fatalf("closed service accepted a submission: %v", err)
	}
}

func TestDownloadCloseRejectsPlansThatFinishAfterCancellation(t *testing.T) {
	for _, kind := range []string{"single", "batch", "configured"} {
		t.Run(kind, func(t *testing.T) {
			s, r, _, details, config := submissionSetup(t)
			submit := submissionCall(t, s, kind, details[1].Snapshot.ID, config)
			r.finishDespiteCancel, r.holdAfterCancel = true, true
			r.armed.Store(true)
			created := make(chan error, 1)
			go func() { _, err := submit(); created <- err }()
			select {
			case <-r.started:
			case <-time.After(2 * time.Second):
				t.Fatal("preparation did not start")
			}
			closed := make(chan error, 1)
			go func() { closed <- s.Close() }()
			select {
			case <-r.canceled:
			case <-time.After(2 * time.Second):
				t.Fatal("preparation was not canceled")
			}
			r.unblock()
			select {
			case err := <-created:
				if !errors.Is(err, downloads.ErrClosing) {
					t.Fatalf("completed plan escaped the final shutdown guard: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("submission did not finish")
			}
			select {
			case err := <-closed:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Close did not finish")
			}
			if r.writes.Load() != 0 {
				t.Fatal("finished plan was committed after shutdown")
			}
		})
	}
}

func TestDownloadRetryRetainsResolvedDefaultDirectory(t *testing.T) {
	for _, kind := range []string{"single", "batch", "configured"} {
		t.Run(kind, func(t *testing.T) {
			s, r, _, details, config := submissionSetup(t)
			original := config.Output.Directory
			directory := original
			s.SetOutputDirectoryResolver(func(context.Context) (string, error) { return directory, nil })
			config.Output.Directory = ""
			submit := submissionCall(t, s, kind, details[0].Snapshot.ID, config)
			first, err := submit()
			if err != nil {
				t.Fatal(err)
			}
			directory = t.TempDir()
			again, err := submit()
			if err != nil || first != again || r.writes.Load() != 1 {
				t.Fatal("default directory changes broke request idempotency", err)
			}
			var actual string
			if err := r.reader.QueryRowContext(context.Background(), "SELECT json_extract(config_json,'$.output.directory') FROM download_tasks").Scan(&actual); err != nil || actual != original {
				t.Fatal("retry moved the persisted output directory", actual, err)
			}
		})
	}
}

func TestDownloadBatchEntriesKeepDistinctDuplicatePolicies(t *testing.T) {
	s, r, _, details, config := submissionSetup(t)
	p := notePayloads(t)[0]
	p.Note.Title = "updated"
	updated := saveDownloadNote(t, r.Store, p)
	ctx := context.Background()
	configured := downloads.ConfiguredInput{RequestID: "configured-duplicates", Entries: []downloads.ConfiguredEntry{{SnapshotID: details[0].Snapshot.ID, Config: config}, {SnapshotID: updated.Snapshot.ID, Config: config}}}
	previews, err := s.PreviewConfiguredPlans(ctx, configured)
	if err != nil {
		t.Fatal(err)
	}
	for i := range configured.Entries {
		configured.Entries[i].ExpectedPlanHash = previews[i].Hash
	}
	if _, err := s.CreateConfiguredTasks(ctx, configured); err == nil || !strings.Contains(err.Error(), "同一笔记") || r.writes.Load() != 0 {
		t.Fatal("configured batch did not reject duplicate notes before commit", err)
	}
	batch, err := s.CreateTasks(ctx, downloads.CreateBatch{RequestID: "deduplicated", SnapshotIDs: []string{details[0].Snapshot.ID, updated.Snapshot.ID}, Config: config})
	if err != nil || len(batch.TaskIDs) != 1 || r.writes.Load() != 1 {
		t.Fatal("ordinary batch did not keep first-note-wins deduplication", batch, err)
	}
}
