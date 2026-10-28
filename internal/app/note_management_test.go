package app

import "testing"

// TestValidNoteIDsAcceptsBothPlatforms pins the regression that made Kuaishou
// notes unusable: these ids reach cover handling, note removal and reparse, and
// the guard used to demand the 24-character 小红书 shape.
func TestValidNoteIDsAcceptsBothPlatforms(t *testing.T) {
	if err := validNoteIDs([]string{"5f44c5840000000001008baa", "3x5sis96ki85stk"}, false); err != nil {
		t.Fatalf("both platforms must be accepted: %v", err)
	}
	if err := validNoteIDs([]string{"3xabc"}, false); err == nil {
		t.Fatal("an id that is too short must be rejected")
	}
	if err := validNoteIDs(nil, false); err == nil {
		t.Fatal("an empty selection must be rejected")
	}
	if err := validNoteIDs(nil, true); err != nil {
		t.Fatalf("clearing with no ids is allowed: %v", err)
	}
	if err := validNoteIDs([]string{"\u5feb\u624b\u4f5c\u54c1"}, false); err == nil {
		t.Fatal("a non-id must be rejected")
	}
}
