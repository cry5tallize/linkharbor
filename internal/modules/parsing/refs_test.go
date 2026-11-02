package parsing

import (
	"context"
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

func TestStartRefsRejectsInvalidReferencesBeforeCreatingAJob(t *testing.T) {
	for _, tc := range []struct {
		name     string
		platform site.Platform
		ref      xhsapi.NoteRef
	}{
		{"unknown platform", site.Unknown, xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"XHS with KS ID", site.XHS, xhsapi.NoteRef{ID: "3xAbC123def"}},
		{"KS with XHS ID", site.Kuaishou, xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"long token", site.XHS, xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: strings.Repeat("t", 4097)}},
		{"long source", site.XHS, xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Source: strings.Repeat("s", 129)}},
		{"invalid author", site.Kuaishou, xhsapi.NoteRef{ID: "3xAbC123def", EID: "author/other"}},
		{"long author", site.Kuaishou, xhsapi.NoteRef{ID: "3xAbC123def", EID: strings.Repeat("a", 129)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No repository is installed: invalid references must be rejected
			// before account assignment, encryption or persistence.
			s := &Service{}
			if _, err := s.StartRefs(context.Background(), tc.platform, "account", 1, "invalid", []xhsapi.NoteRef{tc.ref}); err == nil {
				t.Fatal("invalid resolved reference accepted")
			}
		})
	}
}
