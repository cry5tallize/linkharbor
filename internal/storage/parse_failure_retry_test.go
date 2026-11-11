package storage

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/platform/secrets"
	"github.com/cry5tallize/xhs_spider_desktop/internal/testkit/parsefixture"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

// failingFetch injects the two failures the parse workspace turns into the same
// sentence: one unexpected (plain) error on the first note, and one fatal
// network failure on the second note that stops the job.
type failingFetch struct {
	*parsefixture.Fixture
	plainID, fatalID string
	plain, fatal     atomic.Int32
}

func (f *failingFetch) FetchNote(ctx context.Context, account string, platform site.Platform, ref xhsapi.NoteRef) (notes.Payload, error) {
	if ref.ID == f.plainID && f.plain.Add(1) == 1 {
		return notes.Payload{}, errors.New("sqlite: database is locked")
	}
	if ref.ID == f.fatalID && f.fatal.Add(1) == 1 {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorRateLimited, Message: "请求过于频繁，作业已暂停", Retryable: true}
	}
	return f.Fixture.FetchNote(ctx, account, platform, ref)
}

func waitSettled(t *testing.T, s *parsing.Service, id string) parsing.Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := s.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if j.State != parsing.Queued && j.State != parsing.Running {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not settle")
	return parsing.Job{}
}

// TestUnexpectedParseFailureKeepsItsCauseAndRetriesOnResume pins the reported
// symptom: a failed parse showed only "解析或分页失败，请查看来源和结果后重试",
// and 继续 on that paused job never fetched the failed note again.
func TestUnexpectedParseFailureKeepsItsCauseAndRetriesOnResume(t *testing.T) {
	store := openTestStore(t)
	createNoteAccount(t, store)
	payloads := notePayloads(t)
	fetch := &failingFetch{Fixture: parsefixture.New(payloads), plainID: payloads[0].Note.ID, fatalID: payloads[1].Note.ID}
	service, err := parsing.NewService(context.Background(), store, groupAccounts{store}, secrets.New(), fetch, fetch)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	ctx := context.Background()
	config := parsing.Defaults()
	config.CacheMode = parsing.ForceRefresh
	config.Concurrency = 1
	job, err := service.Start(ctx, parsing.Start{RequestID: "failure-cause", Mode: parsing.ModeNotes, AccountID: "test", Text: payloads[0].Note.ID + "\n" + payloads[1].Note.ID, Config: config})
	if err != nil {
		t.Fatal(err)
	}
	paused := waitSettled(t, service, job.ID)
	if paused.State != parsing.Paused {
		t.Fatalf("fatal note failure must pause the job: %+v", paused)
	}
	page, err := service.Items(ctx, parsing.ItemQuery{JobID: job.ID, Limit: 10})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("items: %+v, %v", page, err)
	}
	var failed *notes.Failure
	for _, item := range page.Items {
		if item.State == parsing.ItemFailed {
			failed = item.Failure
		}
	}
	if failed == nil {
		t.Fatal("the note that failed unexpectedly was not recorded")
	}
	if !strings.Contains(failed.Message, "database is locked") {
		t.Fatalf("the cause is missing from the reported failure: %q", failed.Message)
	}

	// 继续 on a job that stopped because of a failure has to retry what failed.
	if _, err = service.Resume(ctx, job.ID, false); err != nil {
		t.Fatal(err)
	}
	done := waitSettled(t, service, job.ID)
	if done.State != parsing.Succeeded {
		t.Fatalf("resume reused the previous failure: %+v", done)
	}
	if got := fetch.plain.Load(); got != 2 {
		t.Fatalf("failed note was fetched %d time(s), want 2", got)
	}
}
