package parsing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

// plainSecrets keeps the ref blob readable, so a test can assert what the item
// actually carries without pulling in the Windows protector.
type plainSecrets struct{}

func (plainSecrets) Provider() accounts.SecretProvider               { return accounts.SecretDPAPI }
func (plainSecrets) Protect(body []byte, _ string) ([]byte, error)   { return body, nil }
func (plainSecrets) Unprotect(body []byte, _ string) ([]byte, error) { return body, nil }

func discoverFor(t *testing.T, platform site.Platform, id string) (DiscoveredItem, error) {
	t.Helper()
	s := &Service{secrets: plainSecrets{}}
	source := Source{ID: "source", Platform: platform, AccountID: "account", CredentialVersion: 1}
	return s.discover(Job{ID: "job"}, source, UserNote{Ref: xhsapi.NoteRef{ID: id}})
}

// TestDiscoverAcceptsKuaishouIDs pins the bug that made a Kuaishou work link fail
// in the parse workspace with "列表笔记 ID 无效": the shared discovery step used to
// demand the 24-character 小红书 shape for every platform.
func TestDiscoverAcceptsKuaishouIDs(t *testing.T) {
	item, err := discoverFor(t, site.Kuaishou, "3x5sis96ki85stk")
	if err != nil {
		t.Fatalf("kuaishou work must be discovered: %v", err)
	}
	if item.Item.NoteID != "3x5sis96ki85stk" || item.Item.Platform != site.Kuaishou {
		t.Fatalf("unexpected item: %+v", item.Item)
	}
}

func TestDiscoverKeepsKuaishouCaseVerbatim(t *testing.T) {
	item, err := discoverFor(t, site.Kuaishou, "3xAbC123def")
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if item.Item.NoteID != "3xAbC123def" {
		t.Fatalf("kuaishou ids are case sensitive: got %q", item.Item.NoteID)
	}
}

func TestDiscoverNormalisesXHSIDs(t *testing.T) {
	item, err := discoverFor(t, site.XHS, "5F44C5840000000001008BAA")
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if item.Item.NoteID != "5f44c5840000000001008baa" {
		t.Fatalf("小红书 ids are lower-case hex: got %q", item.Item.NoteID)
	}
}

func TestDiscoverRejectsTheWrongShapeForThePlatform(t *testing.T) {
	for name, testCase := range map[string]struct {
		platform site.Platform
		id       string
	}{
		"小红书来源拿到快手 ID": {site.XHS, "3x5sis96ki85stk"},
		"快手来源拿到小红书 ID": {site.Kuaishou, "5f44c5840000000001008baa"},
		"未知平台":         {site.Unknown, "3x5sis96ki85stk"},
		"空 ID":         {site.XHS, ""},
	} {
		_, err := discoverFor(t, testCase.platform, testCase.id)
		var failure *notes.Failure
		if !errors.As(err, &failure) || !strings.Contains(failure.Message, "ID 无效") {
			t.Fatalf("%s: want a typed rejection, got %v", name, err)
		}
	}
}

type plainAccounts struct{ platform site.Platform }

func (a plainAccounts) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{Platform: a.platform, Enabled: true, HasCookie: true, CredentialVersion: 1}, nil
}
func (a plainAccounts) List(context.Context) ([]accounts.Account, error) {
	return []accounts.Account{{ID: "account", Platform: a.platform, Enabled: true, HasCookie: true, CredentialVersion: 1, IsDefault: true}}, nil
}

type recordingFetcher struct{ expanded int }

func (f *recordingFetcher) ExpandURL(_ context.Context, platform site.Platform, input string) (string, error) {
	f.expanded++
	return input, nil
}
func (f *recordingFetcher) FetchUser(context.Context, string, site.Platform, string) (User, error) {
	return User{}, errors.New("not used")
}
func (f *recordingFetcher) FetchUserPage(context.Context, string, site.Platform, xhsapi.UserRef, string) (UserPage, error) {
	return UserPage{}, errors.New("not used")
}
func (f *recordingFetcher) FetchNote(context.Context, string, site.Platform, xhsapi.NoteRef) (notes.Payload, error) {
	return notes.Payload{}, errors.New("not used")
}

// plainResolver parses the same link shapes the router does, without importing
// the adapter layer into a module test.
type plainResolver struct{}

func (plainResolver) ResolveNote(input string) (site.Platform, xhsapi.NoteRef, error) {
	ref, err := kuaishou.ParseWorkInput(input)
	return site.Kuaishou, xhsapi.NoteRef{ID: ref.ID, EID: ref.EID}, err
}
func (plainResolver) ResolveUser(string) (site.Platform, xhsapi.UserRef, error) {
	return site.Kuaishou, xhsapi.UserRef{}, errors.New("not used")
}

type recordingRepo struct {
	Repository
	saved []DiscoveredItem
}

func (r *recordingRepo) SaveParsePage(_ context.Context, _ Job, _ Source, items []DiscoveredItem) error {
	r.saved = append(r.saved, items...)
	return nil
}

// TestNoteSourceAcceptsAKuaishouWorkLink covers the reported flow end to end: a
// work link pasted into the parse workspace, from source creation to the item
// that would be fetched.
func TestNoteSourceAcceptsAKuaishouWorkLink(t *testing.T) {
	repo := &recordingRepo{}
	fetcher := &recordingFetcher{}
	s := &Service{repository: repo, accounts: plainAccounts{platform: site.Kuaishou}, secrets: plainSecrets{}, fetcher: fetcher, resolver: plainResolver{}}
	source := Source{
		ID: "source", Platform: site.Kuaishou, AccountID: "account", CredentialVersion: 1,
		Provider:  accounts.SecretDPAPI,
		InputBlob: []byte(`{"url":"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk"}`),
	}
	if err := s.noteSource(context.Background(), Job{ID: "job", Mode: ModeNotes, Config: Defaults()}, source); err != nil {
		t.Fatalf("a kuaishou work link must parse: %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("one item expected, got %d", len(repo.saved))
	}
	item := repo.saved[0].Item
	if item.NoteID != "3x5sis96ki85stk" || item.Platform != site.Kuaishou {
		t.Fatalf("unexpected item: %+v", item)
	}
	// The item stores the reference it will be fetched with, so the author eid the
	// link named has to be in there: an image set cannot be fetched without it,
	// and the reparse path reuses exactly this blob.
	var ref xhsapi.NoteRef
	if err := json.Unmarshal(repo.saved[0].RefBlob, &ref); err != nil {
		t.Fatalf("the item reference must be readable: %v", err)
	}
	if ref.ID != "3x5sis96ki85stk" || ref.EID != "3xgqbnzwbmekmqm" {
		t.Fatalf("the author eid must be stored with the item: %+v", ref)
	}
	if fetcher.expanded != 1 {
		t.Fatalf("the share-link expander should see the input once: %d", fetcher.expanded)
	}
}

func TestResolvedNoteSourceBypassesLinkResolution(t *testing.T) {
	for _, tc := range []struct {
		platform site.Platform
		ref      xhsapi.NoteRef
	}{
		{site.Kuaishou, xhsapi.NoteRef{ID: "3xAbC123def", EID: "3xgqbnzwbmekmqm"}},
		{site.XHS, xhsapi.NoteRef{ID: "5F44C5840000000001008BAA", Token: "a+b&c=中文", Source: "pc_search"}},
	} {
		t.Run(tc.platform.String(), func(t *testing.T) {
			repo := &recordingRepo{}
			fetcher := &recordingFetcher{}
			s := &Service{repository: repo, accounts: plainAccounts{platform: tc.platform}, secrets: plainSecrets{}, fetcher: fetcher}
			body, err := json.Marshal(SourceInput{Ref: &tc.ref})
			if err != nil {
				t.Fatal(err)
			}
			source := Source{ID: "source", Platform: tc.platform, AccountID: "account", CredentialVersion: 1, Provider: accounts.SecretDPAPI, InputBlob: body}
			if err := s.noteSource(context.Background(), Job{ID: "job", Mode: ModeNotes, Config: Defaults()}, source); err != nil {
				t.Fatal(err)
			}
			if fetcher.expanded != 0 || len(repo.saved) != 1 {
				t.Fatal("resolved reference went through link expansion")
			}
			var got xhsapi.NoteRef
			if err := json.Unmarshal(repo.saved[0].RefBlob, &got); err != nil {
				t.Fatal(err)
			}
			want := tc.ref
			if tc.platform == site.XHS {
				want.ID = strings.ToLower(want.ID)
			} else {
				want.Source = "pc_user"
				if repo.saved[0].Priority != 1 {
					t.Fatal("author-bearing reference must take priority over a bare work ID")
				}
			}
			if got != want {
				t.Fatalf("resolved reference changed: got %+v, want %+v", got, want)
			}
		})
	}
}
