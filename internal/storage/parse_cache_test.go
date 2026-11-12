package storage

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)

func TestFindFreshParseSnapshotPreservesDetail(t *testing.T) {
	for _, platform := range []site.Platform{site.XHS, site.Kuaishou} {
		t.Run(platform.String(), func(t *testing.T) {
			store := openTestStore(t)
			createNoteAccount(t, store)
			ctx := context.Background()
			if _, err := store.writer.ExecContext(ctx, "UPDATE accounts SET platform=? WHERE id=?", platform, "test"); err != nil {
				t.Fatal(err)
			}
			p := notePayloads(t)[0]
			p.Platform, p.AccountID, p.CredentialVersion = platform, "test", 1
			want := notes.NewSnapshot(p)
			if err := store.SaveNoteSnapshot(ctx, "", want, p); err != nil {
				t.Fatal(err)
			}
			item := parsing.Item{NoteID: p.Note.ID, AccountID: p.AccountID, CredentialVersion: p.CredentialVersion, Platform: platform}
			got, err := store.FindFreshParseSnapshot(ctx, item, want.Snapshot.FetchedAtMS)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			gotJSON, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatal("cached snapshot metadata or note content changed")
			}
		})
	}
}

func TestSearchSelectionReusesCachedSnapshot(t *testing.T) {
	store, fixture, service := groupSetup(t)
	ctx := context.Background()
	p := fixture.Payloads[0]
	p.Platform, p.AccountID, p.CredentialVersion = site.XHS, "test", 1
	want := notes.NewSnapshot(p)
	if err := store.SaveNoteSnapshot(ctx, "", want, p); err != nil {
		t.Fatal(err)
	}
	job, err := service.StartRefs(ctx, site.XHS, "test", 1, "cached-search-selection", []xhssdk.NoteRef{{ID: p.Note.ID, Token: "search-token", Source: "pc_search"}})
	if err != nil {
		t.Fatal(err)
	}
	waitCollection(t, service, job.ID, parsing.Succeeded)
	page, err := service.Items(ctx, parsing.ItemQuery{JobID: job.ID, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].SnapshotID != want.Snapshot.ID || page.Items[0].Platform != site.XHS {
		t.Fatalf("cached search result missing: %+v", page)
	}
	if fixture.Count(p.Note.ID) != 0 {
		t.Fatal("cached note fetched again")
	}
}
