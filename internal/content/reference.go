package content

// NoteRef carries the access context needed to fetch one work. Token and
// Source are optional XHS access parameters; EID is the optional KS author ID.
// Field names and order retain existing encrypted reference compatibility.
type NoteRef struct{ ID, Token, Source, EID string }
type UserRef struct{ ID, Token, Source string }
