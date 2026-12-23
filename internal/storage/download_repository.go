package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
)

func outputKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}
func jsonText(value any) string {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(body)
}
func failureJSON(f *downloads.Failure) any {
	if f == nil {
		return nil
	}
	return jsonText(f)
}
func scanTask(row scanner) (downloads.Task, error) {
	var t downloads.Task
	var config, pairs string
	var failure sql.NullString
	err := row.Scan(&t.ID, &t.NoteID, &t.SnapshotID, &t.Title, &t.AuthorID, &t.AuthorName, &t.AccountID, &t.State, &config, &t.RelativeDirectory, &t.PlanHash, &t.PlannedItems,
		&t.SuccessfulItems, &t.SkippedItems, &t.FailedItems, &t.FulfilledItems, &t.CompletedBytes, &t.TransferredBytes, &t.CurrentItemID, &t.CurrentSequence, &t.CurrentBytes, &t.CurrentTotal, &failure,
		&t.CreatedAtMS, &t.StartedAtMS, &t.FinishedAtMS, &t.UpdatedAtMS, &t.Revision, &t.BatchID, &pairs, &t.Platform)
	if errors.Is(err, sql.ErrNoRows) {
		return t, downloads.ErrNotFound
	}
	if err != nil {
		return t, err
	}
	if err = json.Unmarshal([]byte(config), &t.Config); err != nil {
		return t, err
	}
	if failure.Valid {
		err = json.Unmarshal([]byte(failure.String), &t.Failure)
	}
	if err == nil {
		err = json.Unmarshal([]byte(pairs), &t.LivePairs)
	}
	return t, err
}
func scanDownloadItem(row scanner) (downloads.Item, error) {
	var i downloads.Item
	var plan, result string
	var failure sql.NullString
	var inline []byte
	err := row.Scan(&i.ID, &i.TaskID, &plan, &inline, &i.State, &i.TransferredBytes, &i.CurrentBytes, &i.CurrentTotal, &result, &failure, &i.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return i, downloads.ErrNotFound
	}
	if err != nil {
		return i, err
	}
	if err = json.Unmarshal([]byte(plan), &i.PlannedItem); err != nil {
		return i, err
	}
	i.Inline = inline
	if err = json.Unmarshal([]byte(result), &i.Result); err != nil {
		return i, err
	}
	if failure.Valid {
		err = json.Unmarshal([]byte(failure.String), &i.Failure)
	}
	return i, err
}
func (s *Store) CreateDownloadTask(ctx context.Context, id, request string, p downloads.Plan) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRowContext(ctx, query("downloads/queued_count")).Scan(&count); err != nil {
		return err
	}
	if count >= 1000 {
		return errors.New("下载队列已满，请稍后创建")
	}
	at := time.Now().UnixMilli()
	if err = createDownloadTaskTx(ctx, tx, id, request, "", p, at); err != nil {
		return err
	}
	return tx.Commit()
}
func createDownloadTaskTx(ctx context.Context, tx *sql.Tx, id, request, batch string, p downloads.Plan, at int64) error {
	if p.LivePairs == nil {
		p.LivePairs = []downloads.LivePair{}
	}
	if _, err := tx.ExecContext(ctx, query("downloads/create_task"), id, request, p.NoteID, p.SnapshotID, p.Title, nullString(p.AuthorID), p.AuthorName, nullString(p.AccountID), downloads.Queued, jsonText(p.Config), p.RelativeDirectory, p.Hash, outputKey(p.Config.Output.Directory), len(p.Items), at, at, nullString(batch), jsonText(p.LivePairs)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, query("downloads/create_metrics"), id); err != nil {
		return err
	}
	var hasVideo bool
	for _, item := range p.Items {
		if _, err := tx.ExecContext(ctx, query("downloads/create_item"), rand.Text(), id, item.Sequence, item.Kind, item.AssetKey, item.Confidence, jsonText(item), item.Inline, at, at); err != nil {
			return err
		}
		hasVideo = hasVideo || item.Kind == downloads.MediaVideo
	}
	if hasVideo {
		// Both single and batch submissions reach this point only for new tasks.
		// The worker can see the cover job only after the download transaction commits.
		_, err := tx.ExecContext(ctx, query("notes/cover_enqueue_video"), p.NoteID, p.SnapshotID)
		return err
	}
	return nil
}
func (s *Store) GetDownloadTask(ctx context.Context, id string) (downloads.Task, error) {
	return scanTask(s.reader.QueryRowContext(ctx, query("downloads/get"), id))
}
func (s *Store) FindDownloadRequest(ctx context.Context, id string) (downloads.Task, error) {
	task, err := scanTask(s.reader.QueryRowContext(ctx, query("downloads/find_request"), id))
	if errors.Is(err, downloads.ErrNotFound) {
		var deleted bool
		if e := s.reader.QueryRowContext(ctx, query("downloads/deleted_request"), id).Scan(&deleted); e != nil {
			return task, e
		}
		if deleted {
			return task, errors.New("下载记录已删除，请发起新的下载请求")
		}
	}
	return task, err
}
func downloadScopeArgs(input downloads.ListInput) []any {
	return []any{
		sql.Named("note", input.NoteID), sql.Named("author", input.AuthorID),
		sql.Named("search", input.Search), sql.Named("since", input.SinceMS),
		sql.Named("until", input.UntilMS), sql.Named("batch", input.BatchID),
	}
}

func downloadFilterArgs(input downloads.ListInput) []any {
	return append(downloadScopeArgs(input), sql.Named("state", input.State), sql.Named("group", input.Group))
}

func (s *Store) DownloadActionTargets(ctx context.Context, input downloads.ListInput, action downloads.BatchAction) ([]string, error) {
	args := append(downloadFilterArgs(input), sql.Named("action", action))
	rows, err := s.reader.QueryContext(ctx, query("downloads/action_targets"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) ListDownloadSummaries(ctx context.Context, input downloads.ListInput) (downloads.SummaryPage, error) {
	var page downloads.SummaryPage
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	var metadata downloads.Page
	counts, err := countDownloads(ctx, tx, input, false, &metadata)
	if err != nil {
		return page, err
	}
	page.Total, page.Facets = metadata.Total, metadata.Facets
	offset := int64(input.Page-1) * int64(input.Limit)
	page.Items = make([]downloads.TaskSummary, 0, min(int64(input.Limit), max(0, page.Total-offset)))
	args := append(downloadFilterArgs(input), sql.Named("at", 0), sql.Named("cursor", ""))
	if input.Sort == "smart" {
		err = smartDownloadPage(ctx, tx, args, counts, offset, input.Limit, summaryPageSQL(), scanSummary, &page.Items)
	} else {
		err = readDownloadPage(ctx, tx, summaryPageSQL()[input.Sort], args, offset, input.Limit, scanSummary, &page.Items)
	}
	if err != nil {
		return page, err
	}
	page.HasMore = offset+int64(len(page.Items)) < page.Total
	var queue queuePage
	ids := make([]string, len(page.Items))
	for i := range page.Items {
		task := &page.Items[i]
		ids[i] = task.ID
		if task.State == downloads.Queued {
			queue.add(task.ID, task.CreatedAtMS, &task.QueuePosition)
		}
	}
	if err := queue.populate(ctx, tx); err != nil {
		return page, err
	}
	if err := tx.Commit(); err != nil {
		return page, err
	}
	previews, err := s.DownloadPreviews(ctx, ids)
	if err != nil {
		return page, err
	}
	for i := range page.Items {
		if preview, ok := previews[ids[i]]; ok {
			page.Items[i].Preview = &preview
		}
	}
	return page, nil
}

func (s *Store) ListDownloadTasks(ctx context.Context, input downloads.ListInput, history bool) (downloads.Page, error) {
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return downloads.Page{}, err
	}
	defer tx.Rollback()
	p := downloads.Page{Items: []downloads.Task{}}
	counts, err := countDownloads(ctx, tx, input, history, &p)
	if err != nil {
		return p, err
	}
	var offset int64
	if input.Page > 0 {
		offset = int64(input.Page-1) * int64(input.Limit)
	}
	args := append(downloadFilterArgs(input), sql.Named("at", input.BeforeAtMS), sql.Named("cursor", input.BeforeID))
	if !history && input.Sort == "smart" {
		// Counts share this snapshot. Avoid sorting the next bucket just to
		// probe for an extra row when the page ends on a bucket boundary.
		err = smartDownloadPage(ctx, tx, args, counts, offset, input.Limit, downloadPageSQL(), scanTask, &p.Items)
		p.HasMore = offset+int64(len(p.Items)) < p.Total
	} else {
		var statement string
		switch {
		case history:
			statement = query("downloads/history")
		case input.Group == downloads.GroupFinished && input.Sort == "":
			statement = query("downloads/finished")
		case input.Sort == "oldest":
			statement = downloadPageSQL()["oldest"]
		default:
			statement = downloadPageSQL()["newest"]
		}
		err = readDownloadPage(ctx, tx, statement, args, offset, input.Limit+1, scanTask, &p.Items)
	}
	if err != nil {
		return p, err
	}
	if history || input.Group == downloads.GroupFinished {
		for i := range p.Items {
			last := &p.Items[i]
			last.HistoryAtMS = last.CreatedAtMS
			if last.StartedAtMS != nil {
				last.HistoryAtMS = *last.StartedAtMS
			}
			if last.FinishedAtMS != nil {
				last.HistoryAtMS = *last.FinishedAtMS
			}
		}
	}
	if len(p.Items) > input.Limit {
		p.HasMore = true
		p.Items = p.Items[:input.Limit]
	}
	if p.HasMore && len(p.Items) > 0 {
		last := p.Items[len(p.Items)-1]
		p.NextAtMS, p.NextID = last.CreatedAtMS, last.ID
		if history || input.Group == downloads.GroupFinished {
			p.NextAtMS = last.HistoryAtMS
		}
	}
	if input.Page > 0 && !history {
		var queue queuePage
		for i := range p.Items {
			task := &p.Items[i]
			if task.State == downloads.Queued {
				queue.add(task.ID, task.CreatedAtMS, &task.QueuePosition)
			}
		}
		if err := queue.populate(ctx, tx); err != nil {
			return p, err
		}
	}
	if err = tx.Commit(); err != nil {
		return p, err
	}
	ids := make([]string, len(p.Items))
	for i := range p.Items {
		ids[i] = p.Items[i].ID
	}
	previews, err := s.DownloadPreviews(ctx, ids)
	if err != nil {
		return p, err
	}
	for i := range p.Items {
		if preview, ok := previews[p.Items[i].ID]; ok {
			p.Items[i].Preview = &preview
		}
	}
	return p, nil
}

type queuePage struct {
	positions map[string]*int
	ids       []string
	lastAt    int64
	lastID    string
}

func (q *queuePage) add(id string, created int64, position *int) {
	if q.positions == nil {
		q.positions = make(map[string]*int)
	}
	q.positions[id] = position
	q.ids = append(q.ids, id)
	if created > q.lastAt || (created == q.lastAt && id > q.lastID) {
		q.lastAt, q.lastID = created, id
	}
}

func (q *queuePage) populate(ctx context.Context, tx *sql.Tx) error {
	if len(q.ids) == 0 {
		return nil
	}
	raw, err := json.Marshal(q.ids)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, query("downloads/queue_positions"), q.lastAt, q.lastID, string(raw))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var position int
		if err := rows.Scan(&id, &position); err != nil {
			return err
		}
		*q.positions[id] = position
	}
	return rows.Err()
}

func (s *Store) RecordDownloadDuration(ctx context.Context, id string, milliseconds int64) error {
	_, err := s.writer.ExecContext(ctx, query("downloads/record_duration"), milliseconds, id)
	return err
}
func (s *Store) DownloadPreviews(ctx context.Context, ids []string) (map[string]downloads.TaskPreview, error) {
	out := make(map[string]downloads.TaskPreview)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, query("downloads/previews"), jsonText(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, files string
		var p downloads.TaskPreview
		if err := rows.Scan(&id, &p.CoverURL, &p.Images, &p.Videos, &p.Motions, &p.Texts, &p.Extras, &p.Reused, &files, &p.ActiveMillis); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(files), &p.Files); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}
func (s *Store) CountActiveDownloads(ctx context.Context) (int64, error) {
	var n int64
	err := s.reader.QueryRowContext(ctx, query("downloads/active_count")).Scan(&n)
	return n, err
}

func (s *Store) DownloadMetricSeed(ctx context.Context, limit int) ([]downloads.TaskProgress, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/metric_seed"), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []downloads.TaskProgress{}
	for rows.Next() {
		var t downloads.TaskProgress
		if err := rows.Scan(&t.ID, &t.State, &t.TransferredBytes, &t.UpdatedAtMS, &t.Revision); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ActiveDownloadTasks(ctx context.Context) ([]downloads.TaskProgress, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/progress_columns")+"\n"+query("downloads/active"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []downloads.TaskProgress{}
	for rows.Next() {
		var t downloads.TaskProgress
		if err := scanProgress(rows, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Store) ClaimDownloadTask(ctx context.Context) (downloads.Task, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return downloads.Task{}, err
	}
	defer tx.Rollback()
	t, err := scanTask(tx.QueryRowContext(ctx, query("downloads/next")))
	if err != nil {
		return t, err
	}
	at := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, query("downloads/claim_note"), t.NoteID, t.ID, at); err != nil {
		return t, err
	}
	r, err := tx.ExecContext(ctx, query("downloads/start_task"), at, at, t.ID)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return t, err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/start_history"), t.ID, at); err != nil {
		return t, err
	}
	if err = tx.Commit(); err != nil {
		return t, err
	}
	return s.GetDownloadTask(ctx, t.ID)
}
func (s *Store) DownloadItemSummaries(ctx context.Context, id string) ([]downloads.ItemSummary, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/item_summaries"), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []downloads.ItemSummary{}
	for rows.Next() {
		var item downloads.ItemSummary
		var message sql.NullString
		r := &item.Representation
		if err := rows.Scan(&item.ID, &item.Kind, &item.AssetKey, &item.State, &item.RelativePath, &item.ExpectedBytes,
			&r.Width, &r.Height, &r.Format, &r.CodecGroup, &item.Result.RelativePath, &item.Result.Bytes,
			&item.Result.SkipReason, &message); err != nil {
			return nil, err
		}
		if message.Valid {
			item.Failure = &downloads.ItemFailure{Message: message.String}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) DownloadItems(ctx context.Context, id string) ([]downloads.Item, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/items"), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []downloads.Item{}
	for rows.Next() {
		i, err := scanDownloadItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}
func (s *Store) GetDownloadItem(ctx context.Context, id string) (downloads.Item, error) {
	return scanDownloadItem(s.reader.QueryRowContext(ctx, query("downloads/get_item"), id))
}
func (s *Store) StartDownloadItem(ctx context.Context, t downloads.Task, i downloads.Item) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	// The claim is atomic with the item state change. A duplicate path is a
	// scheduling conflict, not permission to overwrite another active file.
	r, err := tx.ExecContext(ctx, query("downloads/claim_path"), outputKey(filepath.Join(t.Config.Output.Directory, i.RelativePath)), t.ID, i.ID)
	if err = accountResult(r, err, downloads.ErrBusy); err != nil {
		return err
	}
	r, err = tx.ExecContext(ctx, query("downloads/start_item"), at, i.ID)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	r, err = tx.ExecContext(ctx, query("downloads/current"), i.ID, i.Sequence, at, t.ID)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CheckpointDownload(ctx context.Context, t downloads.Task, i downloads.Item) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, query("downloads/checkpoint_item"), i.TransferredBytes, i.CurrentBytes, i.CurrentTotal, at, i.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/checkpoint_task"), t.TransferredBytes, i.CurrentBytes, i.CurrentTotal, at, t.ID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) SaveDownloadAttempt(ctx context.Context, a downloads.Attempt) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, query("downloads/attempt"), a.ItemID, a.Number, a.EndpointIndex, a.Status, a.Error, a.StartedAtMS, a.FinishedAtMS); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/attempt_count"), a.Number, a.ItemID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) FinalizeDownloadItem(ctx context.Context, id string, p downloads.Prepared) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	r, err := tx.ExecContext(ctx, query("downloads/finalizing"), at, id)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/journal"), id, p.TemporaryPath, p.Bytes, p.SHA256, at); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) DownloadJournals(ctx context.Context) ([]downloads.FinalizeEntry, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/journals"))
	if err != nil {
		return nil, err
	}
	var pending []struct {
		id string
		p  downloads.Prepared
	}
	for rows.Next() {
		var v struct {
			id string
			p  downloads.Prepared
		}
		if err = rows.Scan(&v.id, &v.p.TemporaryPath, &v.p.Bytes, &v.p.SHA256); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []downloads.FinalizeEntry{}
	for _, v := range pending {
		i, err := s.GetDownloadItem(ctx, v.id)
		if err != nil {
			return nil, err
		}
		t, err := s.GetDownloadTask(ctx, i.TaskID)
		if err != nil {
			return nil, err
		}
		out = append(out, downloads.FinalizeEntry{Item: i, Task: t, Prepared: v.p})
	}
	return out, nil
}
func refreshDownloads(ctx context.Context, tx *sql.Tx, id string, at int64) error {
	_, err := tx.ExecContext(ctx, query("downloads/refresh"), id, id, id, id, id, id, at, id)
	return err
}
func (s *Store) SettleDownloadItem(ctx context.Context, i downloads.Item, state downloads.ItemState, result downloads.Result, failure *downloads.Failure) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	r, err := tx.ExecContext(ctx, query("downloads/settle"), state, jsonText(result), failureJSON(failure), at, at, i.ID)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	for _, name := range []string{"history_item", "release_path", "delete_journal"} {
		if _, err = tx.ExecContext(ctx, query("downloads/"+name), i.ID); err != nil {
			return err
		}
	}
	if err = refreshDownloads(ctx, tx, i.TaskID, at); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) FinishDownloadTask(ctx context.Context, id string, state downloads.State, failure *downloads.Failure) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	r, err := tx.ExecContext(ctx, query("downloads/finish_task"), state, failureJSON(failure), at, at, id)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/stop_files"), downloads.ItemCanceled, at, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/history_all"), id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/release_note"), id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) StopDownloadTask(ctx context.Context, id string, state downloads.State) error {
	if state != downloads.Paused && state != downloads.Canceled && state != downloads.Interrupted {
		return downloads.ErrConflict
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	var finished any
	if state == downloads.Canceled || state == downloads.Interrupted {
		finished = at
	}
	r, err := tx.ExecContext(ctx, query("downloads/stop_task"), state, finished, at, id)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	itemstate := downloads.ItemPaused
	if state == downloads.Canceled {
		itemstate = downloads.ItemCanceled
	}
	if state == downloads.Interrupted {
		itemstate = downloads.ItemInterrupted
	}
	if _, err = tx.ExecContext(ctx, query("downloads/stop_files"), itemstate, at, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/history_all"), id); err != nil {
		return err
	}
	for _, name := range []string{"release_note", "release_task_paths"} {
		if _, err = tx.ExecContext(ctx, query("downloads/"+name), id); err != nil {
			return err
		}
	}
	if err = refreshDownloads(ctx, tx, id, at); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) AbandonDownloadFinalization(ctx context.Context, id string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, query("downloads/abandon_finalize"), failureJSON(&downloads.Failure{Kind: downloads.ErrorFileSystem, Message: "上次提交的文件无法校验，需要重新下载"}), time.Now().UnixMilli(), id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/delete_journal"), id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) ResumeDownloadTask(ctx context.Context, id string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	r, err := tx.ExecContext(ctx, query("downloads/resume"), at, id)
	if err = accountResult(r, err, downloads.ErrConflict); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/reset_files"), at, id); err != nil {
		return err
	}
	if err = refreshDownloads(ctx, tx, id, at); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CoveredDownloadFiles(ctx context.Context, t downloads.Task, i downloads.Item) ([]downloads.CoveredFile, error) {
	rows, err := s.reader.QueryContext(ctx, query("downloads/covered"), i.AssetKey, t.NoteID, outputKey(t.Config.Output.Directory))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []downloads.CoveredFile{}
	for rows.Next() {
		var f downloads.CoveredFile
		var raw string
		if err = rows.Scan(&f.ID, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &f.Result); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
func (s *Store) RecoverDownloads(ctx context.Context) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	at := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, query("downloads/recover_tasks"), at, at); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, query("downloads/recover_files"), at); err != nil {
		return err
	}
	for _, name := range []string{"clear_notes", "clear_paths"} {
		if _, err = tx.ExecContext(ctx, query("downloads/"+name)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
