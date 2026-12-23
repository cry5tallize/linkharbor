package storage

import (
	"context"
	"database/sql"
	"slices"
	"sync"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
)

type downloadCounts [downloads.Interrupted + 1]int64

// Compose only embedded fragments and reuse the fixed statements across pages.
var downloadPageSQL = sync.OnceValue(func() map[string]string {
	statements := make(map[string]string)
	for _, order := range []string{"newest", "oldest", "started", "queue", "attention", "paused", "ended"} {
		statements[order] = query("downloads/list") + "\n" + query("downloads/order_"+order)
	}
	return statements
})

func (counts downloadCounts) sum(group downloads.ListGroup) int64 {
	var total int64
	for _, state := range downloadGroups[group] {
		total += counts[state]
	}
	return total
}

// Count each state once, before the tab filter. The default path only needs
// the covering queue index, not the task payloads or the history table.
func countDownloads(ctx context.Context, tx *sql.Tx, input downloads.ListInput, history bool, p *downloads.Page) (downloadCounts, error) {
	var counts downloadCounts
	name := "downloads/counts_all"
	var args []any
	if history || input.NoteID != "" || input.AuthorID != "" || input.Search != "" || input.BatchID != "" || input.SinceMS != 0 || input.UntilMS != 0 {
		name = "downloads/counts"
		args = append(downloadScopeArgs(input), sql.Named("history", history))
	}
	rows, err := tx.QueryContext(ctx, query(name), args...)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var state downloads.State
		var n int64
		if err := rows.Scan(&state, &n); err != nil {
			return counts, err
		}
		counts[state] = n
		p.Facets.All += n
	}
	if err := rows.Err(); err != nil {
		return counts, err
	}
	f := &p.Facets
	f.Transferring = counts.sum(downloads.GroupTransferring)
	f.Waiting = counts.sum(downloads.GroupWaiting)
	f.Paused = counts.sum(downloads.GroupPaused)
	f.Active = counts.sum(downloads.GroupActive)
	f.Ongoing = counts.sum(downloads.GroupOngoing)
	f.Ended = counts.sum(downloads.GroupEnded)
	f.Attention = counts.sum(downloads.GroupAttention)
	f.Finished = counts.sum(downloads.GroupFinished)
	f.Pending = counts.sum(downloads.GroupPending)

	for state, n := range counts {
		if matchesDownloadState(downloads.State(state), input) {
			p.Total += n
		} else {
			counts[state] = 0
		}
	}
	return counts, nil
}

var downloadGroups = map[downloads.ListGroup][]downloads.State{
	downloads.GroupPending:      {downloads.Queued, downloads.Resolving, downloads.Running, downloads.Paused, downloads.WaitingRetry, downloads.Partial, downloads.Failed, downloads.Interrupted},
	downloads.GroupActive:       {downloads.Queued, downloads.Resolving, downloads.Running, downloads.WaitingRetry},
	downloads.GroupPaused:       {downloads.Paused},
	downloads.GroupAttention:    {downloads.Partial, downloads.Failed, downloads.Interrupted},
	downloads.GroupOngoing:      {downloads.Queued, downloads.Resolving, downloads.Running, downloads.Paused, downloads.WaitingRetry, downloads.Interrupted},
	downloads.GroupFinished:     {downloads.Succeeded, downloads.Partial, downloads.Failed, downloads.Canceled},
	downloads.GroupTransferring: {downloads.Resolving, downloads.Running},
	downloads.GroupWaiting:      {downloads.Queued, downloads.WaitingRetry},
	downloads.GroupEnded:        {downloads.Succeeded, downloads.Canceled},
}

func matchesDownloadState(state downloads.State, input downloads.ListInput) bool {
	if input.State != downloads.Unknown {
		return state == input.State
	}
	return input.Group == downloads.GroupAll || slices.Contains(downloadGroups[input.Group], state)
}

// Read only buckets intersecting the page, in the same snapshot as the counts.
// In particular, queued tasks use (state, created_at_ms, id) in FIFO order.
func smartDownloadPage(ctx context.Context, tx *sql.Tx, args []any, counts downloadCounts, offset int64, limit int, p *downloads.Page) error {
	for _, bucket := range []struct {
		order string
		state downloads.State
		size  int64
	}{
		{"started", downloads.Running, counts[downloads.Running]},
		{"started", downloads.Resolving, counts[downloads.Resolving]},
		{"queue", downloads.WaitingRetry, counts[downloads.WaitingRetry]},
		{"queue", downloads.Queued, counts[downloads.Queued]},
		{"attention", 0, counts.sum(downloads.GroupAttention)},
		{"paused", 0, counts[downloads.Paused]},
		{"ended", 0, counts.sum(downloads.GroupEnded) + counts[downloads.Unknown]},
	} {
		if offset >= bucket.size {
			offset -= bucket.size
			continue
		}
		params := args
		if bucket.state != 0 {
			params = append(params, sql.Named("bucket", bucket.state))
		}
		statement := downloadPageSQL()[bucket.order]
		if err := readDownloadPage(ctx, tx, statement, params, offset, limit-len(p.Items), p); err != nil {
			return err
		}
		if len(p.Items) == limit {
			break
		}
		offset = 0
	}
	return nil
}

func readDownloadPage(ctx context.Context, tx *sql.Tx, statement string, args []any, offset int64, limit int, p *downloads.Page) error {
	rows, err := tx.QueryContext(ctx, statement, append(args, sql.Named("limit", limit), sql.Named("offset", offset))...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return err
		}
		p.Items = append(p.Items, task)
	}
	return rows.Err()
}
