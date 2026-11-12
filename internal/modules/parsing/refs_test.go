package parsing

import (
	"context"
	"strings"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/site"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)

func TestStartRefsRejectsInvalidReferencesBeforeCreatingAJob(t *testing.T) {
	for _, tc := range []struct {
		name     string
		platform site.Platform
		ref      xhssdk.NoteRef
	}{
		{"unknown platform", site.Unknown, xhssdk.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"XHS with KS ID", site.XHS, xhssdk.NoteRef{ID: "3xAbC123def"}},
		{"KS with XHS ID", site.Kuaishou, xhssdk.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"long token", site.XHS, xhssdk.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: strings.Repeat("t", 4097)}},
		{"long source", site.XHS, xhssdk.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Source: strings.Repeat("s", 129)}},
		{"invalid author", site.Kuaishou, xhssdk.NoteRef{ID: "3xAbC123def", EID: "author/other"}},
		{"long author", site.Kuaishou, xhssdk.NoteRef{ID: "3xAbC123def", EID: strings.Repeat("a", 129)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No repository is installed: invalid references must be rejected
			// before account assignment, encryption or persistence.
			s := &Service{}
			if _, err := s.StartRefs(context.Background(), tc.platform, "account", 1, "invalid", []xhssdk.NoteRef{tc.ref}); err == nil {
				t.Fatal("invalid resolved reference accepted")
			}
		})
	}
}
