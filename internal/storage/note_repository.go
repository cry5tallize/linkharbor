package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func (s *Store) SaveNoteSnapshot(ctx context.Context, job string, d notes.Detail, p notes.Payload) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = saveNoteSnapshotTx(ctx, tx, d, p); err != nil {
		return err
	}
	if job != "" {
		at := d.Snapshot.FetchedAtMS
		r, e := tx.ExecContext(ctx, query("parsing/complete"), d.Snapshot.ID, at, at, job)
		if err = accountResult(r, e, notes.ErrConflict); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func saveNoteSnapshotTx(ctx context.Context, tx *sql.Tx, d notes.Detail, p notes.Payload) error {
	if d.Snapshot.Platform == site.Unknown {
		d.Snapshot.Platform = site.XHS
	}
	pretty, err := json.Marshal(d.Note)
	if err != nil {
		return err
	}
	warnings, err := json.Marshal(d.Snapshot.Warnings)
	if err != nil {
		return err
	}
	profile, err := json.Marshal(d.Note.User)
	if err != nil {
		return err
	}
	if d.Snapshot.AccountID != "" {
		account, err := scanAccount(tx.QueryRowContext(ctx, query("accounts/get"), d.Snapshot.AccountID))
		if err != nil {
			return err
		}
		if !account.Enabled || account.Platform != d.Snapshot.Platform || account.CredentialVersion != d.Snapshot.CredentialVersion {
			return accounts.ErrChanged
		}
	}
	if err := guardPlatform(ctx, tx, d.Snapshot.Platform, d.Note.ID, d.Note.User.ID); err != nil {
		return err
	}
	projection := notes.Project(d)
	at := d.Snapshot.FetchedAtMS
	platform := d.Snapshot.Platform
	if projection.AuthorID != "" {
		if _, err = tx.ExecContext(ctx, query("notes/upsert_author"), projection.AuthorID, d.Note.User.Nickname, d.Note.User.AvatarURL, string(profile), at, at, at, platform); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, query("notes/upsert_note"), projection.ID, nullString(projection.AuthorID), projection.Kind, projection.RawKind, projection.Title, projection.Description,
		projection.HasLivePhoto, projection.ImageCount, projection.VideoStreamCount, projection.MotionStreamCount, projection.CoverURL, projection.PublishedAtMS, projection.ModifiedAtMS,
		at, d.Snapshot.ID, at, at, platform, p.StartedAtMS); err != nil {
		return err
	}
	var version any
	raw := p.Raw
	if len(raw) == 0 {
		raw = []byte("null")
	}
	if d.Snapshot.AccountID != "" {
		version = d.Snapshot.CredentialVersion
	}
	if _, err = tx.ExecContext(ctx, query("notes/create_snapshot"), d.Snapshot.ID, d.Snapshot.NoteID, d.Snapshot.ParserVersion, nullString(d.Snapshot.AccountID), version,
		string(pretty), string(raw), d.Snapshot.RawSHA256, string(warnings), at, platform); err != nil {
		return err
	}
	// Video posters are scheduled only when the user creates a video download.
	if projection.Kind != notes.KindVideo {
		_, err = tx.ExecContext(ctx, query("notes/cover_refresh"), d.Note.ID)
	}
	return err
}
func (s *Store) ListNotes(ctx context.Context, input notes.ListInput) (notes.Page, error) {
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return notes.Page{}, err
	}
	defer tx.Rollback()
	args := []any{sql.Named("search", input.Search), sql.Named("author", input.AuthorID), sql.Named("exclude_downloaded", input.ExcludeDownloaded), sql.Named("kind", input.Kind), sql.Named("live", input.LiveFilter)}
	page := notes.Page{Items: []notes.Summary{}}
	if err = tx.QueryRowContext(ctx, query("notes/count"), args...).Scan(&page.Total); err != nil {
		return page, err
	}
	if err = tx.QueryRowContext(ctx, query("notes/facets"), args[:3]...).Scan(&page.Facets.All, &page.Facets.Images, &page.Facets.Videos, &page.Facets.Live); err != nil {
		return page, err
	}
	rows, err := tx.QueryContext(ctx, query("notes/list"), append(args, sql.Named("cursor", input.BeforeID), sql.Named("at", input.BeforeAtMS), sql.Named("sort", input.Sort), sql.Named("limit", input.Limit+1))...)
	if err != nil {
		return notes.Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var n notes.Summary
		if err = rows.Scan(&n.ID, &n.AuthorID, &n.AuthorName, &n.AuthorAvatar, &n.AccountID, &n.Kind, &n.RawKind, &n.Title, &n.Description, &n.HasLivePhoto, &n.ImageCount, &n.VideoStreamCount, &n.MotionStreamCount,
			&n.CoverURL, &n.PublishedAtMS, &n.ModifiedAtMS, &n.FetchedAtMS, &n.SnapshotID, &n.Platform); err != nil {
			return notes.Page{}, err
		}
		page.Items = append(page.Items, n)
	}
	if err = rows.Err(); err != nil {
		return notes.Page{}, err
	}
	if len(page.Items) > input.Limit {
		page.HasMore = true
		page.Items = page.Items[:input.Limit]
		last := page.Items[len(page.Items)-1]
		page.NextAtMS, page.NextID = last.FetchedAtMS, last.ID
		if input.Sort == notes.SortPublished {
			page.NextAtMS = 1
			if last.PublishedAtMS != nil {
				page.NextAtMS = *last.PublishedAtMS + 2
			}
		}
	}
	if err = rows.Close(); err != nil {
		return notes.Page{}, err
	}
	return page, tx.Commit()
}
func (s *Store) ResolveNoteSummaries(ctx context.Context, ids []string) (notes.Resolved, error) {
	raw, err := json.Marshal(ids)
	if err != nil {
		return notes.Resolved{}, err
	}
	rows, err := s.reader.QueryContext(ctx, query("notes/resolve"), string(raw))
	if err != nil {
		return notes.Resolved{}, err
	}
	defer rows.Close()
	out := notes.Resolved{Items: []notes.Summary{}, MissingIDs: []string{}}
	seen := map[string]bool{}
	for rows.Next() {
		var n notes.Summary
		if err = rows.Scan(&n.ID, &n.AuthorID, &n.AuthorName, &n.AuthorAvatar, &n.AccountID, &n.Kind, &n.RawKind, &n.Title, &n.Description, &n.HasLivePhoto, &n.ImageCount, &n.VideoStreamCount, &n.MotionStreamCount, &n.CoverURL, &n.PublishedAtMS, &n.ModifiedAtMS, &n.FetchedAtMS, &n.SnapshotID, &n.Platform); err != nil {
			return out, err
		}
		out.Items = append(out.Items, n)
		seen[n.ID] = true
	}
	for _, id := range ids {
		if !seen[id] {
			out.MissingIDs = append(out.MissingIDs, id)
		}
	}
	return out, rows.Err()
}
func scanDetail(row scanner) (notes.Detail, error) {
	var d notes.Detail
	var pretty, warnings string
	err := row.Scan(&d.Snapshot.ID, &d.Snapshot.NoteID, &d.Snapshot.AccountID, &d.Snapshot.CredentialVersion, &d.Snapshot.ParserVersion, &warnings, &d.Snapshot.FetchedAtMS, &d.Snapshot.RawSHA256, &pretty, &d.Snapshot.Platform)
	d.Snapshot.RawAvailable = d.Snapshot.RawSHA256 != ""
	if errors.Is(err, sql.ErrNoRows) {
		return d, notes.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal([]byte(warnings), &d.Snapshot.Warnings); err != nil {
		return d, err
	}
	return d, json.Unmarshal([]byte(pretty), &d.Note)
}
func (s *Store) GetNote(ctx context.Context, id string) (notes.Detail, error) {
	return scanDetail(s.reader.QueryRowContext(ctx, query("notes/get"), id))
}
func (s *Store) GetSnapshot(ctx context.Context, id string) (notes.Detail, error) {
	return scanDetail(s.reader.QueryRowContext(ctx, query("notes/get_snapshot"), id))
}
func (s *Store) ListSnapshots(ctx context.Context, id string) ([]notes.Snapshot, error) {
	rows, err := s.reader.QueryContext(ctx, query("notes/list_snapshots"), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []notes.Snapshot{}
	for rows.Next() {
		var n notes.Snapshot
		var warnings string
		if err = rows.Scan(&n.ID, &n.NoteID, &n.AccountID, &n.CredentialVersion, &n.ParserVersion, &warnings, &n.FetchedAtMS, &n.RawSHA256, &n.Platform); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(warnings), &n.Warnings); err != nil {
			return nil, err
		}
		n.RawAvailable = n.RawSHA256 != ""
		out = append(out, n)
	}
	return out, rows.Err()
}
func (s *Store) GetRawSnapshot(ctx context.Context, id string) (string, error) {
	var raw string
	err := s.reader.QueryRowContext(ctx, query("notes/get_raw"), id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = notes.ErrNotFound
	}
	if err == nil && raw == "null" {
		return "", notes.ErrRawUnavailable
	}
	return raw, err
}
