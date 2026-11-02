package xhs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// These digests pin the existing JSON and candidate IDs before ownership of
// the normalized model moves out of the protocol package.
func TestSharedModelKeepsSnapshotJSONAndCandidateIdentity(t *testing.T) {
	raw, err := os.ReadFile("../../xhsapi/testdata/note_response.json")
	if err != nil {
		t.Fatal(err)
	}
	payloads, err := DecodeFixture(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{
		{"de66cdebd20012e1acdbab6afaefc65a42ceacb6efd72abcda46cc5b2a9eb214", "55f214b408f7ac6c63bea8794c22aa0c878f10dde0500b7fe3b6ee2866f10a0a"},
		{"d508461b79308757ec352c8a4f83c3eb7df3c8e1fd818283112cfa3714c7d71e", "ef4f249c8ffaa3076826edcad845c28c54695d743cf40ae9ceb5953b0a5de3f1"},
		{"3c166df8f9bf3c0b9297d8b6c8c29695eb7c15f212798e2df24ceeeece76daa0", "ad5516551c144a6f780813b8ce4bc304a7ae795ffc26a45361529d87ad4c0b3c"},
	}
	if len(payloads) != len(want) {
		t.Fatal("fixture count changed")
	}
	for i, p := range payloads {
		d := notes.Detail{Snapshot: notes.Snapshot{ID: fmt.Sprintf("compat-snapshot-%d", i), NoteID: p.Note.ID, Platform: site.XHS, FetchedAtMS: 1700000000000, Warnings: []string{}}, Note: p.Note}
		body, err := json.Marshal(d.Note)
		if err != nil {
			t.Fatal(err)
		}
		catalog, err := json.Marshal(downloads.Catalog(d))
		if err != nil {
			t.Fatal(err)
		}
		noteSum, catalogSum := sha256.Sum256(body), sha256.Sum256(catalog)
		got := [2]string{hex.EncodeToString(noteSum[:]), hex.EncodeToString(catalogSum[:])}
		if got != want[i] {
			t.Errorf("fixture %d compatibility digests: %q", i, got)
		}
		var persisted notes.Detail
		persisted.Snapshot = d.Snapshot
		if err := json.Unmarshal(body, &persisted.Note); err != nil {
			t.Fatal(err)
		}
		config := downloads.Defaults(t.TempDir())
		before, err := downloads.BuildPlan(d, config, nil)
		if err != nil {
			t.Fatal(err)
		}
		after, err := downloads.BuildPlan(persisted, config, nil)
		if err != nil || before.Hash != after.Hash {
			t.Fatal("persisted snapshot changed the download plan", err)
		}
	}
}
