package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/thumbnailmetrics"
)

//go:embed metrics/0001_thumbnail.sql
var thumbnailMetricsSchema string

type MetricsStore struct{ db *sql.DB }

// OpenMetrics has its own schema history; application migrations never run here.
func OpenMetrics(ctx context.Context, path string) (*MetricsStore, error) {
	if path == "" {
		return nil, errors.New("metrics database path must be nonempty")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", connectionDSN(path, false))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	ready := false
	defer func() {
		if !ready {
			_ = db.Close()
		}
	}()
	canonical := strings.ReplaceAll(thumbnailMetricsSchema, "\r\n", "\n")
	schema := migration{version: 1, filename: "0001_thumbnail.sql", checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(canonical))), sql: canonical}
	if _, err = migrate(ctx, db, path, []migration{schema}); err != nil {
		return nil, err
	}
	s := &MetricsStore{db: db}
	if err := s.Prune(ctx); err != nil {
		return nil, err
	}
	ready = true
	return s, nil
}

func (s *MetricsStore) Close() error { return s.db.Close() }

// Prune never changes lifetime aggregates. It also runs while extraction is idle.
func (s *MetricsStore) Prune(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM thumbnail_attempts WHERE at_ms < ? OR id IN (SELECT id FROM thumbnail_attempts ORDER BY at_ms DESC, id DESC LIMIT -1 OFFSET 10000)", time.Now().AddDate(0, 0, -30).UnixMilli())
	return err
}

func (s *MetricsStore) Load(ctx context.Context) (thumbnailmetrics.Totals, []thumbnailmetrics.Attempt, error) {
	var totals thumbnailmetrics.Totals
	var payload string
	err := s.db.QueryRowContext(ctx, "SELECT payload FROM thumbnail_totals WHERE id = 1").Scan(&payload)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return totals, nil, err
	}
	if err == nil {
		if err = json.Unmarshal([]byte(payload), &totals); err != nil {
			return totals, nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, "SELECT payload FROM thumbnail_attempts WHERE at_ms >= ? ORDER BY at_ms DESC, id DESC LIMIT 32", time.Now().AddDate(0, 0, -30).UnixMilli())
	if err != nil {
		return totals, nil, err
	}
	defer rows.Close()
	recent := []thumbnailmetrics.Attempt{}
	for rows.Next() {
		var a thumbnailmetrics.Attempt
		if err = rows.Scan(&payload); err != nil {
			return totals, nil, err
		}
		if err = json.Unmarshal([]byte(payload), &a); err != nil {
			return totals, nil, err
		}
		recent = append(recent, a)
	}
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}
	return totals, recent, rows.Err()
}

func (s *MetricsStore) Append(ctx context.Context, batch []thumbnailmetrics.Attempt) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var totals thumbnailmetrics.Totals
	var payload string
	var lastBatchID string
	err = tx.QueryRowContext(ctx, "SELECT payload, last_batch_id FROM thumbnail_totals WHERE id = 1").Scan(&payload, &lastBatchID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// The single writer retries the same batch until it commits. This marker
	// survives detail retention, including a successful commit with a lost ack.
	if err == nil && lastBatchID == batch[len(batch)-1].ID {
		return nil
	}
	if err == nil {
		if err = json.Unmarshal([]byte(payload), &totals); err != nil {
			return err
		}
	}
	for _, a := range batch {
		if a.ID == "" {
			return errors.New("thumbnail metric requires an event id")
		}
		body, err := json.Marshal(a)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "INSERT INTO thumbnail_attempts(id, at_ms, payload) VALUES(?, ?, ?) ON CONFLICT(id) DO NOTHING", a.ID, a.AtMS, string(body))
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n > 0 {
			totals.Add(a)
		}
	}
	body, err := json.Marshal(totals)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO thumbnail_totals(id, payload, last_batch_id) VALUES(1, ?, ?) ON CONFLICT(id) DO UPDATE SET payload = excluded.payload, last_batch_id = excluded.last_batch_id", string(body), batch[len(batch)-1].ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM thumbnail_attempts WHERE at_ms < ? OR id IN (SELECT id FROM thumbnail_attempts ORDER BY at_ms DESC, id DESC LIMIT -1 OFFSET 10000)", time.Now().AddDate(0, 0, -30).UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}
