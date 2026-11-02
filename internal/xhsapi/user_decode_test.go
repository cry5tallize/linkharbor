package xhsapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUserListSummaryAndExplicitTotal(t *testing.T) {
	r := &Response{Data: json.RawMessage(`{"notes":[{"note_id":"AAAAAAAAAAAAAAAAAAAAAAAA","display_title":"A note","type":"normal","xsec_token":"private-note-token","cover":{"info_list":[{"url":"https://cdn.test/cover"}]},"user":{"user_id":"bbbbbbbbbbbbbbbbbbbbbbbb","nickname":"Author"},"interact_info":{"liked_count":12}}],"cursor":"next","has_more":true,"total_count":"42"}`)}
	p, err := r.DecodeUserNotes()
	if err != nil || len(p.Items) != 1 || p.Total == nil || *p.Total != 42 || p.Cursor != "next" || !p.HasMore {
		t.Fatal(p, err)
	}
	entry := p.Items[0]
	if entry.Card.ID != "aaaaaaaaaaaaaaaaaaaaaaaa" || entry.Card.CoverURL != "https://cdn.test/cover" || entry.Card.Likes != "12" || entry.Ref.Token != "private-note-token" {
		t.Fatal(entry)
	}
	public, _ := json.Marshal(entry.Card)
	var fields map[string]any
	if err = json.Unmarshal(public, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["xsec_token"]; ok {
		t.Fatal("token exposed")
	}
}
func TestUserListUnknownTotalsEmptyPrivateAndMalformed(t *testing.T) {
	for _, raw := range []string{
		`{"notes":[],"has_more":false,"interactions":[{"type":"collect","count":"999"}]}`,
		`{"notes":[],"has_more":false,"total":"1.2万"}`,
	} {
		p, err := (&Response{Data: json.RawMessage(raw)}).DecodeUserNotes()
		if err != nil || p.Total != nil || p.HasMore || len(p.Items) != 0 {
			t.Fatal(p, err)
		}
	}
	for _, raw := range []string{
		`{"notes":[],"has_more":true,"cursor":"next"}`,
		`{"notes":[],"has_more":false,"is_private":true}`,
		`{"notes":[],"has_more":"yes"}`,
		`{"notes":null,"has_more":false}`,
		`{"notes":[]}`,
	} {
		if _, err := (&Response{Data: json.RawMessage(raw)}).DecodeUserNotes(); err == nil {
			t.Fatal("accepted malformed/private list", raw)
		}
	}
	p, err := (&Response{Data: json.RawMessage(`{"notes":[],"has_more":false,"total":0}`)}).DecodeUserNotes()
	if err != nil || p.Total == nil || *p.Total != 0 {
		t.Fatal(p, err)
	}
}
func TestUserProfileDecoder(t *testing.T) {
	p, err := (&Response{Data: json.RawMessage(`{"basic_info":{"nickname":"Author","imageb":"https://cdn.test/avatar","desc":"Biography"}}`)}).DecodeUserProfile("aaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil || p.Description != "Biography" || p.AvatarURL != "https://cdn.test/avatar" || p.ID == "" {
		t.Fatal(p, err)
	}
	if _, err = (&Response{Data: json.RawMessage(`{}`)}).DecodeUserProfile("id"); err == nil {
		t.Fatal("missing profile accepted")
	}
}

func TestUserListDecodersEnforceSharedLimits(t *testing.T) {
	const entry = `{"note_id":"aaaaaaaaaaaaaaaaaaaaaaaa"}`
	for _, data := range []string{
		`{"notes":[` + strings.Repeat(entry+",", 200) + entry + `],"has_more":false}`,
		`{"notes":[],"has_more":false}` + strings.Repeat(" ", 16*1024*1024),
	} {
		r := &Response{Data: json.RawMessage(data)}
		for _, decode := range []func() (UserNotesPage, error){r.DecodeUserNotes, r.DecodeUserNotesStrict} {
			if _, err := decode(); err == nil {
				t.Fatal("oversized user page accepted")
			}
		}
	}
	var missing *Response
	if _, err := missing.DecodeUserNotesStrict(); err == nil {
		t.Fatal("nil response accepted")
	}
}
