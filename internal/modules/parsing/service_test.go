package parsing

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
)

// The parse workspace used to show one fixed sentence for every unexpected
// error, so a database fault, a timeout and a pagination fault were
// indistinguishable and nothing recorded why the job failed.
func TestUnexpectedFailureKeepsItsCause(t *testing.T) {
	f := asFailure(fmt.Errorf("save page: %w", errors.New("sqlite: database is locked")))
	if !strings.HasPrefix(f.Message, "解析或分页失败：") || !strings.Contains(f.Message, "sqlite: database is locked") {
		t.Fatalf("the cause is missing: %q", f.Message)
	}
	if f.Kind != notes.ErrorResponse || !f.Retryable {
		t.Fatalf("unexpected classification: %+v", f)
	}
}

func TestTimeoutIsReportedAsATimeout(t *testing.T) {
	f := asFailure(fmt.Errorf("fetch user page: %w", context.DeadlineExceeded))
	if f.Kind != notes.ErrorNetwork || !strings.Contains(f.Message, "deadline exceeded") {
		t.Fatalf("timeout misreported: %+v", f)
	}
}

func TestTypedFailureIsReportedVerbatim(t *testing.T) {
	original := &notes.Failure{Kind: notes.ErrorRateLimited, Message: "请求过于频繁，作业已暂停", Retryable: true}
	if got := asFailure(fmt.Errorf("fetch: %w", original)); got != original {
		t.Fatalf("typed failure was rewritten: %+v", got)
	}
}

func TestFailureReasonIsOneShortLine(t *testing.T) {
	got := causeText(errors.New("first line\nsecond line\twith detail"))
	if got != "first line" {
		t.Fatalf("reason must stay one line: %q", got)
	}
	if got := causeText(errors.New(strings.Repeat("错", 300))); len([]rune(got)) != 241 {
		t.Fatalf("reason must be bounded: %d", len([]rune(got)))
	}
}
