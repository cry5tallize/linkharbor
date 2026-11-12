package content

// Search cards are summaries, not feed details or downloadable media snapshots.
type SearchCard struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	CoverURL     string `json:"cover_url"`
	AuthorID     string `json:"author_id"`
	AuthorName   string `json:"author_name"`
	AuthorAvatar string `json:"author_avatar"`
	Likes        string `json:"likes"`
}
type SearchEntry struct {
	Card SearchCard
	Ref  NoteRef
	// PublishedAtMS is retained when a list reports it. SearchCard remains the
	// public summary; parsing uses this metadata without refetching the list.
	PublishedAtMS *int64
}
type SearchNotesPage struct {
	NextCursor string
	SearchID   string
	Items      []SearchEntry
	HasMore    bool
	Warnings   []string
}

type UserProfile struct {
	ID          string `json:"id"`
	Nickname    string `json:"nickname"`
	AvatarURL   string `json:"avatar_url"`
	Description string `json:"description"`
}
type UserNotesPage struct {
	Items    []SearchEntry
	Cursor   string
	HasMore  bool
	Total    *int64
	Warnings []string
}
