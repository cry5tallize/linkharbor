package xhsapi

import "testing"

func TestProfileNoteURLKeepsNoteIDAndAccessParameters(t *testing.T) {
	const user = "6ac0ea510000000013030c02"
	const note = "6ac23ae3000000000a02226b"
	input := "https://www.xiaohongshu.com/user/profile/" + user + "/" + note + "?xsec_token=test%2Btoken%3D&xsec_source=pc_user"
	ref, err := ParseNoteURL(input)
	if err != nil || ref.ID != note || ref.Token != "test+token=" || ref.Source != "pc_user" {
		t.Fatal(ref, err)
	}
	if _, err = ParseUserURL(input); err == nil {
		t.Fatal("note link interpreted as user")
	}
	profile := "https://www.xiaohongshu.com/user/profile/" + user
	if _, err = ParseNoteURL(profile); err == nil {
		t.Fatal("user page interpreted as note")
	}
	if ref, err := ParseUserURL(profile); err != nil || ref.ID != user {
		t.Fatal(ref, err)
	}
}
