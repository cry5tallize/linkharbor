package storage

import (
	"context"
	"errors"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

func TestPlatformCollisionRollsBackNoteAndAuthor(t *testing.T) {
	for _, collision := range []string{"note", "author"} {
		t.Run(collision, func(t *testing.T) {
			store := openTestStore(t)
			ctx := context.Background()
			p := notes.Payload{Platform: site.Kuaishou, Note: content.Note{ID: "7433523124836060411", Type: "normal", Title: "original", User: content.NoteUser{ID: "MS4wLjABAAAA_TEST", Nickname: "original"}}}
			before := notes.NewSnapshot(p)
			if err := store.SaveNoteSnapshot(ctx, "", before, p); err != nil {
				t.Fatal(err)
			}
			other := p
			other.Platform = site.Douyin
			other.Note.Title = "replacement"
			other.Note.User.Nickname = "replacement"
			if collision == "author" {
				other.Note.ID = "7433523124836060412"
			}
			err := store.SaveNoteSnapshot(ctx, "", notes.NewSnapshot(other), other)
			var f *notes.Failure
			if !errors.As(err, &f) {
				t.Fatalf("collision accepted: %v", err)
			}
			got, err := store.GetNote(ctx, p.Note.ID)
			if err != nil || got.Snapshot.ID != before.Snapshot.ID || got.Note.User.Nickname != "original" {
				t.Fatalf("original changed: %+v %v", got, err)
			}
			if collision == "author" {
				if _, err = store.GetNote(ctx, other.Note.ID); !errors.Is(err, notes.ErrNotFound) {
					t.Fatal("partial note committed", err)
				}
			}
			if _, err = store.FindFreshParseSnapshot(ctx, parsing.Item{Platform: site.Douyin, NoteID: p.Note.ID}, 0); !errors.As(err, &f) {
				t.Fatal("cross-platform cache not rejected", err)
			}
		})
	}
}

func TestDownloadPlatformFollowsSnapshotAndLegacyMigration(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	p := notes.Payload{Platform: site.Douyin, Note: content.Note{ID: "7433523124836060411", Type: "normal"}}
	d := notes.NewSnapshot(p)
	if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
		t.Fatal(err)
	}
	plan := downloads.Plan{NoteID: d.Note.ID, SnapshotID: d.Snapshot.ID, Config: downloads.Defaults(t.TempDir()), Hash: "persisted-plan", RelativeDirectory: "test", Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
	if err := s.CreateDownloadTask(ctx, "task", "request", plan); err != nil {
		t.Fatal(err)
	}
	task, err := s.GetDownloadTask(ctx, "task")
	if err != nil || task.Platform != site.Douyin {
		t.Fatal(task.Platform, err)
	}
	if _, err = s.writer.ExecContext(ctx, "UPDATE download_tasks SET platform=1 WHERE id='task'"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version=12"); err != nil {
		t.Fatal(err)
	}
	dbPath := s.path
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	task, err = reopened.GetDownloadTask(ctx, "task")
	if err != nil || task.Platform != site.Douyin || task.PlanHash != "persisted-plan" {
		t.Fatal(task, err)
	}
}

func TestMixedBatchCannotMergeCrossPlatformWorkIDs(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	sources := []parsing.Source{}
	for index, p := range []site.Platform{site.Kuaishou, site.Douyin} {
		id := p.String()
		if err := s.CreateAccount(ctx, accounts.Credential{Account: accounts.Account{ID: id, Name: id, Platform: p}, Provider: accounts.SecretDPAPI, Ciphertext: []byte("test-only")}); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, parsing.Source{ID: id, JobID: "mixed", Platform: p, Index: index + 1, AccountID: id, CredentialVersion: 1, State: parsing.SourcePending, Provider: accounts.SecretDPAPI, InputBlob: []byte("test-only")})
	}
	j := parsing.Job{ID: "mixed", Mode: parsing.ModeNotes, Config: parsing.Defaults()}
	if err := s.CreateParseGroup(ctx, j, "mixed-request", "fingerprint", sources); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimParseGroup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for index, source := range sources {
		source.State = parsing.SourceComplete
		item := parsing.DiscoveredItem{SourceID: source.ID, RefBlob: []byte("test-only"), Item: parsing.Item{ID: source.ID, JobID: j.ID, Platform: source.Platform, NoteID: "7433523124836060411", AccountID: source.AccountID, CredentialVersion: 1, RefBlob: []byte("test-only"), Provider: accounts.SecretDPAPI}}
		err = s.SaveParsePage(ctx, j, source, []parsing.DiscoveredItem{item})
		if index == 0 && err != nil {
			t.Fatal(err)
		}
		if index == 1 && err == nil {
			t.Fatal("different platforms merged into one item")
		}
	}
	pending, err := s.PendingParseItems(ctx, j.ID, 10)
	if err != nil || len(pending) != 1 || pending[0].Platform != site.Kuaishou {
		t.Fatal(pending, err)
	}
}
