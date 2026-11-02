package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/adapters/router"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/platform/secrets"
	"github.com/cry5tallize/xhs_spider_desktop/internal/testkit/parsefixture"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

type referenceFetch struct {
	*parsefixture.Fixture
	mu         sync.Mutex
	refs       []xhsapi.NoteRef
	expansions int
	allowURLs  bool
}

func (f *referenceFetch) ExpandURL(_ context.Context, _ site.Platform, input string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expansions++
	if !f.allowURLs {
		return "", errors.New("resolved input must not expand a URL")
	}
	return input, nil
}

func (f *referenceFetch) FetchNote(_ context.Context, account string, platform site.Platform, ref xhsapi.NoteRef) (notes.Payload, error) {
	f.mu.Lock()
	f.refs = append(f.refs, ref)
	f.mu.Unlock()
	p := f.Payloads[0]
	p.Note.ID = ref.ID
	p.Platform, p.AccountID, p.CredentialVersion = platform, account, 1
	return p, nil
}

func (f *referenceFetch) requests() ([]xhsapi.NoteRef, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]xhsapi.NoteRef(nil), f.refs...), f.expansions
}

func referenceStore(t *testing.T) *Store {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI fixture requires Windows")
	}
	store := openTestStore(t)
	createNoteAccount(t, store)
	at := time.Now().UnixMilli()
	if err := store.CreateAccount(context.Background(), accounts.Credential{Account: accounts.Account{ID: "ks", Name: "KS", Platform: site.Kuaishou, CreatedAtMS: at, UpdatedAtMS: at}, Provider: accounts.SecretDPAPI, Ciphertext: []byte("protected")}); err != nil {
		t.Fatal(err)
	}
	return store
}

func referenceService(t *testing.T, store *Store, allowURLs bool) (*parsing.Service, *referenceFetch) {
	t.Helper()
	f := &referenceFetch{Fixture: parsefixture.New(notePayloads(t)), allowURLs: allowURLs}
	s, err := parsing.NewService(context.Background(), store, groupAccounts{store}, secrets.New(), router.Router{}, f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s, f
}

func TestResolvedSelectionsPreserveReferencesAndOrigins(t *testing.T) {
	for _, tc := range []struct {
		platform site.Platform
		account  string
		ref      xhsapi.NoteRef
	}{
		{site.XHS, "test", xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: "a+b&c=中文", Source: "pc_search"}},
		{site.Kuaishou, "ks", xhsapi.NoteRef{ID: "3xAbC123def", EID: "3xAuthor_123"}},
	} {
		t.Run(tc.platform.String(), func(t *testing.T) {
			store := referenceStore(t)
			s, f := referenceService(t, store, false)
			ctx := context.Background()
			refs := []xhsapi.NoteRef{{ID: tc.ref.ID}, tc.ref}
			job, err := s.StartRefs(ctx, tc.platform, tc.account, 1, "selection", refs)
			if err != nil {
				t.Fatal(err)
			}
			waitCollection(t, s, job.ID, parsing.Succeeded)
			calls, expansions := f.requests()
			want := tc.ref
			if tc.platform == site.Kuaishou {
				want.Source = "pc_user"
			}
			if len(calls) != 1 || calls[0] != want || expansions != 0 {
				t.Fatalf("resolved references were lost or expanded: calls=%+v, expansions=%d", calls, expansions)
			}
			page, err := s.Items(ctx, parsing.ItemQuery{JobID: job.ID, Limit: 10})
			if err != nil || len(page.Items) != 1 || page.Items[0].OriginCount != 2 {
				t.Fatalf("duplicate origins lost: %+v, %v", page, err)
			}
			sources, err := s.Sources(ctx, job.ID)
			if err != nil || len(sources) != 2 {
				t.Fatal(sources, err)
			}
			for _, source := range sources {
				body, err := secrets.New().Unprotect(source.InputBlob, "parse-source/"+source.ID)
				if err != nil {
					t.Fatal(err)
				}
				var input parsing.SourceInput
				err = json.Unmarshal(body, &input)
				clear(body)
				if err != nil || input.Ref == nil || input.URL != "" || input.Ref.ID != tc.ref.ID {
					t.Fatal("source was not persisted as a resolved reference", err)
				}
				secret := tc.ref.Token + tc.ref.EID
				if secret != "" && strings.Contains(string(source.InputBlob), secret) {
					t.Fatal("reference stored in plaintext")
				}
			}
			again, err := s.StartRefs(ctx, tc.platform, tc.account, 1, "selection", refs)
			if err != nil || again.ID != job.ID {
				t.Fatal("duplicate request did not reuse the job", err)
			}
			changed := append([]xhsapi.NoteRef(nil), refs...)
			if tc.platform == site.XHS {
				changed[1].Token += "changed"
			} else {
				changed[1].EID += "changed"
			}
			if _, err := s.StartRefs(ctx, tc.platform, tc.account, 1, "selection", changed); !errors.Is(err, parsing.ErrConflict) {
				t.Fatalf("changed reference accepted under the same request ID: %v", err)
			}
			if _, err := s.StartRefs(ctx, tc.platform, tc.account, 2, "stale-version", refs); err == nil {
				t.Fatal("stale credential version accepted")
			}
		})
	}
}

func TestReferenceSourceFormatsRecoverAcrossRestart(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		for _, tc := range []struct {
			name, account, url string
			platform           site.Platform
			ref                xhsapi.NoteRef
		}{
			{"xhs", "test", "https://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_source=pc_search&xsec_token=legacy-token", site.XHS, xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: "legacy-token", Source: "pc_search"}},
			{"ks", "ks", "https://live.kuaishou.com/u/3xAuthor_123/3xAbC123def", site.Kuaishou, xhsapi.NoteRef{ID: "3xAbC123def", EID: "3xAuthor_123"}},
		} {
			name := tc.name + "/resolved"
			if legacy {
				name = tc.name + "/legacy"
			}
			t.Run(name, func(t *testing.T) {
				store := referenceStore(t)
				ctx := context.Background()
				input := parsing.Start{RequestID: "recovered", Mode: parsing.ModeNotes, AccountID: tc.account, Text: tc.url, Config: parsing.Defaults()}
				encoded, _ := json.Marshal(input)
				sum := sha256.Sum256(encoded)
				fingerprint := hex.EncodeToString(sum[:])
				sourceInput := parsing.SourceInput{URL: tc.url}
				if !legacy {
					sourceInput = parsing.SourceInput{Ref: &tc.ref}
				}
				body, _ := json.Marshal(sourceInput)
				blob, err := secrets.New().Protect(body, "parse-source/source")
				if err != nil {
					t.Fatal(err)
				}
				at := time.Now().UnixMilli()
				job := parsing.Job{ID: "old-job", Mode: parsing.ModeNotes, Config: input.Config, CreatedAtMS: at, UpdatedAtMS: at}
				source := parsing.Source{ID: "source", Platform: tc.platform, AccountID: tc.account, CredentialVersion: 1, Index: 1, State: parsing.SourcePending, Provider: accounts.SecretDPAPI, InputBlob: blob}
				if err := store.CreateParseGroup(ctx, job, input.RequestID, fingerprint, []parsing.Source{source}); err != nil {
					t.Fatal(err)
				}
				s, f := referenceService(t, store, legacy)
				if legacy {
					again, err := s.StartRefs(ctx, tc.platform, tc.account, 1, input.RequestID, []xhsapi.NoteRef{tc.ref})
					if err != nil || again.ID != job.ID || again.State != parsing.Interrupted {
						t.Fatal("legacy request retry did not reuse its interrupted job", err)
					}
					changed := tc.ref
					changed.ID = "bbbbbbbbbbbbbbbbbbbbbbbb"
					if tc.platform == site.Kuaishou {
						changed.ID = "3xOther123"
					}
					if _, err := s.StartRefs(ctx, tc.platform, tc.account, 1, input.RequestID, []xhsapi.NoteRef{changed}); !errors.Is(err, parsing.ErrConflict) {
						t.Fatalf("legacy request accepted changed content: %v", err)
					}
				}
				if _, err := s.Resume(ctx, job.ID, false); err != nil {
					t.Fatal(err)
				}
				waitCollection(t, s, job.ID, parsing.Succeeded)
				calls, expansions := f.requests()
				want := tc.ref
				if tc.platform == site.Kuaishou {
					want.Source = "pc_user"
				}
				if len(calls) != 1 || calls[0] != want || legacy && expansions != 1 || !legacy && expansions != 0 {
					t.Fatalf("recovered source changed: calls=%+v, expansions=%d", calls, expansions)
				}
			})
		}
	}
}

func TestReparseReusesEncryptedReferences(t *testing.T) {
	for _, tc := range []struct {
		platform site.Platform
		account  string
		ref      xhsapi.NoteRef
	}{
		{site.XHS, "test", xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: "a+b&c=中文", Source: "pc_user"}},
		{site.Kuaishou, "ks", xhsapi.NoteRef{ID: "3xAbC123def", EID: "3xAuthor_123"}},
	} {
		t.Run(tc.platform.String(), func(t *testing.T) {
			store := referenceStore(t)
			s, f := referenceService(t, store, false)
			ctx := context.Background()
			ref := tc.ref
			job, err := s.StartRefs(ctx, tc.platform, tc.account, 1, "initial", []xhsapi.NoteRef{ref})
			if err != nil {
				t.Fatal(err)
			}
			waitCollection(t, s, job.ID, parsing.Succeeded)
			// Older KS items had priority zero even when the encrypted ref had an EID.
			if tc.platform == site.Kuaishou {
				if _, err := store.writer.ExecContext(ctx, "UPDATE parse_items SET ref_priority=0 WHERE group_id=?", job.ID); err != nil {
					t.Fatal(err)
				}
			}
			stored, err := store.ReparseRef(ctx, ref.ID)
			if err != nil || stored.Platform != tc.platform || stored.AccountID != tc.account {
				t.Fatal("stored reference was excluded", err)
			}
			input := parsing.ReparseInput{RequestID: "reparse", NoteIDs: []string{ref.ID, ref.ID}}
			out, err := s.Reparse(ctx, input)
			if err != nil || len(out.Items) != 1 || out.Items[0].Error != "" {
				t.Fatal(out, err)
			}
			reparsed := waitCollection(t, s, out.Items[0].JobID, parsing.Succeeded)
			if reparsed.Config.CacheMode != parsing.ForceRefresh {
				t.Fatal("reparse reused the cache")
			}
			calls, expansions := f.requests()
			if len(calls) != 2 || calls[1].ID != ref.ID || calls[1].EID != ref.EID || calls[1].Token != ref.Token || tc.platform == site.XHS && calls[1].Source != ref.Source || expansions != 0 {
				t.Fatalf("reparse lost access parameters or formatted a URL: %+v, expansions=%d", calls, expansions)
			}
			again, err := s.Reparse(ctx, input)
			if err != nil || len(again.Items) != 1 || again.Items[0].JobID != reparsed.ID || again.Items[0].Error != "" {
				t.Fatal("duplicate reparse request changed jobs", again, err)
			}
		})
	}
}

func TestReparsePrefersAuthorBearingReferenceOverANewerBareID(t *testing.T) {
	store := referenceStore(t)
	s, _ := referenceService(t, store, false)
	ctx := context.Background()
	ref := xhsapi.NoteRef{ID: "3xAbC123def", EID: "3xAuthor_123"}
	strong, err := s.StartRefs(ctx, site.Kuaishou, "ks", 1, "with-author", []xhsapi.NoteRef{ref})
	if err != nil {
		t.Fatal(err)
	}
	waitCollection(t, s, strong.ID, parsing.Succeeded)
	bare, err := s.StartRefs(ctx, site.Kuaishou, "ks", 1, "bare-id", []xhsapi.NoteRef{{ID: ref.ID}})
	if err != nil {
		t.Fatal(err)
	}
	waitCollection(t, s, bare.ID, parsing.Succeeded)
	stored, err := store.ReparseRef(ctx, ref.ID)
	if err != nil || stored.JobID != strong.ID {
		t.Fatal("a newer bare ID displaced the saved author reference", err)
	}
}
