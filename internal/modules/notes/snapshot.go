package notes

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"time"
)

func NewSnapshot(p Payload) Detail {
	if p.Platform == site.Unknown {
		p.Platform = site.XHS
	} // Legacy offline XHS payloads predate platform tagging.
	warnings := p.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	d := Detail{Note: p.Note, Snapshot: Snapshot{ID: rand.Text(), NoteID: p.Note.ID, Platform: p.Platform, AccountID: p.AccountID, CredentialVersion: p.CredentialVersion, ParserVersion: 1, Warnings: warnings, FetchedAtMS: time.Now().UnixMilli(), RawAvailable: len(p.Raw) > 0}}
	if len(p.Raw) > 0 {
		sum := sha256.Sum256(p.Raw)
		d.Snapshot.RawSHA256 = hex.EncodeToString(sum[:])
	}
	return d
}
