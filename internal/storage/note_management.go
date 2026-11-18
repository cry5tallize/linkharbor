package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/cry5tallize/linkharbor/internal/modules/covers"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"time"
)

func scanCover(row scanner) (covers.Record, error) {
	var r covers.Record
	err := row.Scan(&r.NoteID, &r.SnapshotID, &r.Generation, &r.State, &r.Suppressed, &r.Bytes, &r.CachedAtMS, &r.Error, &r.CachedSnapshotID, &r.Platform)
	return r, err
}
func (s *Store) ClaimCover(ctx context.Context) (covers.Record, error) {
	return scanCover(s.writer.QueryRowContext(ctx, query("notes/cover_claim")))
}
func (s *Store) GetCover(ctx context.Context, id string) (covers.Record, error) {
	return scanCover(s.reader.QueryRowContext(ctx, query("notes/cover_get"), id))
}
func (s *Store) FinishCover(ctx context.Context, r covers.Record, state covers.State, size int64, message string) error {
	_, err := s.writer.ExecContext(ctx, query("notes/cover_finish"), sql.Named("state", state), sql.Named("bytes", size), sql.Named("at", time.Now().UnixMilli()), sql.Named("error", message), sql.Named("note", r.NoteID), sql.Named("generation", r.Generation))
	return err
}
func (s *Store) EnsureCovers(ctx context.Context, ids []string) error {
	raw, _ := json.Marshal(ids)
	_, err := s.writer.ExecContext(ctx, query("notes/cover_enqueue"), string(raw))
	return err
}
func (s *Store) RecoverCovers(ctx context.Context) error {
	_, err := s.writer.ExecContext(ctx, query("notes/cover_recover"))
	return err
}
func (s *Store) ClearCovers(ctx context.Context, ids []string) ([]covers.Record, error) {
	raw, _ := json.Marshal(ids)
	if ids == nil {
		raw = []byte("[]")
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, query("notes/cover_suppress"), string(raw), string(raw)); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, query("notes/cover_clear"), string(raw), string(raw))
	if err != nil {
		return nil, err
	}
	out := []covers.Record{}
	for rows.Next() {
		var r covers.Record
		if err = rows.Scan(&r.NoteID, &r.Platform); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}
func (s *Store) CoverStats(ctx context.Context) (covers.Stats, error) {
	var out covers.Stats
	err := s.reader.QueryRowContext(ctx, query("notes/cover_stats")).Scan(&out.Count, &out.Bytes, &out.Failed)
	return out, err
}
func (s *Store) RemoveNotes(ctx context.Context, ids []string) error {
	raw, _ := json.Marshal(ids)
	at := time.Now().UnixMilli()
	_, err := s.writer.ExecContext(ctx, query("notes/remove"), at, at, string(raw))
	return err
}
func (s *Store) ReparseRef(ctx context.Context, id string) (parsing.Item, error) {
	var i parsing.Item
	err := s.reader.QueryRowContext(ctx, query("notes/reparse_ref"), id).Scan(&i.JobID, &i.NoteID, &i.AccountID, &i.CredentialVersion, &i.RefBlob, &i.Provider, &i.Platform)
	if errors.Is(err, sql.ErrNoRows) {
		return i, parsing.ErrNotFound
	}
	return i, err
}
