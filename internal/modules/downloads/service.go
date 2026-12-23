package downloads

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
)

type Repository interface {
	GetSnapshot(context.Context, string) (notes.Detail, error)
	GetRawSnapshot(context.Context, string) (string, error)
	CreateDownloadTask(context.Context, string, string, Plan) error
	GetDownloadTask(context.Context, string) (Task, error)
	FindDownloadRequest(context.Context, string) (Task, error)
	ListDownloadTasks(context.Context, ListInput, bool) (Page, error)
	ListDownloadSummaries(context.Context, ListInput) (SummaryPage, error)
	DownloadActionTargets(context.Context, ListInput, BatchAction) ([]string, error)
	ActiveDownloadTasks(context.Context) ([]TaskProgress, error)
	DownloadMetricSeed(context.Context, int) ([]TaskProgress, error)
	CountActiveDownloads(context.Context) (int64, error)
	ClaimDownloadTask(context.Context) (Task, error)
	DownloadItems(context.Context, string) ([]Item, error)
	DownloadItemSummaries(context.Context, string) ([]ItemSummary, error)
	GetDownloadItem(context.Context, string) (Item, error)
	DownloadPreviews(context.Context, []string) (map[string]TaskPreview, error)
	RecordDownloadDuration(context.Context, string, int64) error
	StartDownloadItem(context.Context, Task, Item) error
	CheckpointDownload(context.Context, Task, Item) error
	SaveDownloadAttempt(context.Context, Attempt) error
	FinalizeDownloadItem(context.Context, string, Prepared) error
	DownloadJournals(context.Context) ([]FinalizeEntry, error)
	AbandonDownloadFinalization(context.Context, string) error
	SettleDownloadItem(context.Context, Item, ItemState, Result, *Failure) error
	FinishDownloadTask(context.Context, string, State, *Failure) error
	StopDownloadTask(context.Context, string, State) error
	ResumeDownloadTask(context.Context, string) error
	CoveredDownloadFiles(context.Context, Task, Item) ([]CoveredFile, error)
	RecoverDownloads(context.Context) error
	FindDownloadBatch(context.Context, string) (Batch, string, error)
	CreateDownloadBatch(context.Context, Batch, string, string, []Plan) error
	ListDownloadPresets(context.Context) ([]Preset, error)
	SaveDownloadPreset(context.Context, Preset) error
	DeleteDownloadPreset(context.Context, string) error
}
type activeTask struct {
	mu         sync.Mutex
	task       Task
	item       Item
	cancel     context.CancelFunc
	stop       State
	done       chan struct{}
	checkpoint time.Time
	started    time.Time
}
type Service struct {
	mu                     sync.Mutex
	submitMu               sync.Mutex
	repository             Repository
	executor               Executor
	ctx                    context.Context
	cancel                 context.CancelFunc
	hub                    *Hub
	active                 map[string]*activeTask
	max                    int
	wake                   chan struct{}
	workers                sync.WaitGroup
	dispatcher             chan struct{}
	closing                bool
	once                   sync.Once
	closeErr               error
	resolveOutputDirectory func(context.Context) (string, error)
	batchMu                sync.Mutex
	commands               map[string]*commandEntry
	commandOrder           []string
}

// SetOutputDirectoryResolver is wired once during startup, before commands run.
func (s *Service) SetOutputDirectoryResolver(resolve func(context.Context) (string, error)) {
	s.resolveOutputDirectory = resolve
}

func NewService(parent context.Context, r Repository, e Executor, max int, emit func(EventBatch)) (*Service, error) {
	if max < 1 || max > 32 {
		return nil, errors.New("笔记并发必须为 1～32")
	}
	// Resolve journaled, validated files before interrupting unfinished work.
	entries, err := r.DownloadJournals(parent)
	if err != nil {
		return nil, err
	}
	for _, v := range entries {
		result := Result{Root: v.Task.Config.Output.Directory, RelativePath: v.Item.RelativePath, Bytes: v.Prepared.Bytes, SHA256: v.Prepared.SHA256}
		if !e.Verify(parent, result, true) {
			part := result
			part.RelativePath = v.Prepared.TemporaryPath
			if !e.Verify(parent, part, true) {
				if err = r.AbandonDownloadFinalization(parent, v.Item.ID); err != nil {
					return nil, err
				}
				_ = e.Discard(v.Task.Config, v.Prepared)
				continue
			}
			result, err = e.Commit(parent, v.Task.Config, v.Item, v.Prepared)
			if err != nil {
				return nil, err
			}
		} else {
			if actual, exists, e2 := e.Existing(parent, v.Task.Config, v.Item); e2 == nil && exists {
				result.MtimeMS = actual.MtimeMS
			}
			_ = e.Discard(v.Task.Config, v.Prepared)
		}
		if err = r.SettleDownloadItem(parent, v.Item, ItemSucceeded, result, nil); err != nil {
			return nil, err
		}
	}
	if err = r.RecoverDownloads(parent); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Service{repository: r, executor: e, ctx: ctx, cancel: cancel, max: max, active: map[string]*activeTask{}, wake: make(chan struct{}, 1), dispatcher: make(chan struct{})}
	s.hub = NewHub(ctx, emit)
	// One extra row lets the sampler report its existing capacity limit.
	initial, err := r.DownloadMetricSeed(parent, metricsTaskLimit+1)
	if err != nil {
		s.hub.Close()
		cancel()
		return nil, err
	}
	s.hub.Seed(initial)
	go s.dispatchLoop()
	return s, nil
}
func (s *Service) BuildPlan(ctx context.Context, input PlanInput) (Plan, error) {
	return s.buildPlan(ctx, input, true)
}

func (s *Service) buildPlan(ctx context.Context, input PlanInput, fingerprint bool) (Plan, error) {
	if input.Config.Output.Directory == "" && s.resolveOutputDirectory != nil {
		directory, err := s.resolveOutputDirectory(ctx)
		if err != nil {
			return Plan{}, err
		}
		input.Config.Output.Directory = directory
	}
	d, err := s.repository.GetSnapshot(ctx, input.SnapshotID)
	if err != nil {
		return Plan{}, err
	}
	var raw []byte
	if input.Config.Media.Raw {
		v, err := s.repository.GetRawSnapshot(ctx, input.SnapshotID)
		if err != nil {
			return Plan{}, err
		}
		raw = []byte(v)
	}
	return buildPlan(d, input.Config, raw, fingerprint)
}
func (s *Service) CreateTask(ctx context.Context, input CreateTask) (Task, error) {
	input.RequestID = strings.TrimSpace(input.RequestID)
	if input.RequestID == "" || len(input.RequestID) > 128 {
		return Task{}, errors.New("需要有效的下载请求 ID")
	}
	ctx, finish, err := s.beginSubmission(ctx)
	if err != nil {
		return Task{}, err
	}
	defer finish()
	old, err := s.findTaskRequest(ctx, input)
	if !errors.Is(err, ErrNotFound) {
		return old, err
	}
	p, err := s.BuildPlan(ctx, PlanInput{input.SnapshotID, input.Config})
	if err != nil {
		return Task{}, err
	}
	var t Task
	created := false
	err = s.commitSubmission(ctx, func() error {
		var e error
		t, e = s.findTaskRequest(ctx, input)
		if !errors.Is(e, ErrNotFound) {
			return e
		}
		id := rand.Text()
		if e = s.repository.CreateDownloadTask(ctx, id, input.RequestID, p); e != nil {
			return e
		}
		t, e = s.repository.GetDownloadTask(ctx, id)
		created = e == nil
		return e
	})
	if err == nil && created {
		s.hub.Publish(t, true)
		s.signal()
	}
	return t, err
}
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) SetConcurrency(max int) { s.mu.Lock(); s.max = max; s.mu.Unlock(); s.signal() }
func (s *Service) dispatchLoop() {
	defer close(s.dispatcher)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
			s.dispatch()
		case <-ticker.C:
			s.dispatch()
		}
	}
}
func (s *Service) dispatch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return
	}
	for len(s.active) < s.max {
		t, err := s.repository.ClaimDownloadTask(s.ctx)
		if errors.Is(err, ErrNotFound) {
			return
		}
		if err != nil {
			slog.Error("claim download task", "error", err)
			return
		}
		ctx, cancel := context.WithCancel(s.ctx)
		a := &activeTask{task: t, cancel: cancel, stop: Interrupted, done: make(chan struct{}), started: time.Now()}
		s.active[t.ID] = a
		s.workers.Add(1)
		s.hub.Publish(t, true)
		go s.execute(ctx, a)
	}
}
func (s *Service) execute(ctx context.Context, a *activeTask) {
	defer func() {
		s.mu.Lock()
		delete(s.active, a.task.ID)
		s.mu.Unlock()
		close(a.done)
		s.workers.Done()
		s.signal()
	}()
	err := s.run(ctx, a)
	s.recordDuration(a)
	if ctx.Err() != nil || err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.mu.Lock()
		state := a.stop
		a.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			slog.Error("execute download task", "task_id", a.task.ID, "error", err)
			state = Interrupted
		}
		if e := s.repository.StopDownloadTask(cleanup, a.task.ID, state); e != nil && !errors.Is(e, ErrConflict) {
			slog.Error("stop download task", "task_id", a.task.ID, "error", e)
		}
		s.publishCurrent(cleanup, a.task.ID)
	}
}
func (s *Service) run(ctx context.Context, a *activeTask) error {
	items, err := s.repository.DownloadItems(ctx, a.task.ID)
	if err != nil {
		return err
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if item.State == ItemSucceeded || item.State == ItemSkipped {
			continue
		}
		if item.State != ItemPending {
			return ErrConflict
		}
		if err = s.repository.StartDownloadItem(ctx, a.task, item); err != nil {
			return err
		}
		t, err := s.repository.GetDownloadTask(ctx, a.task.ID)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.task = t
		a.item = item
		a.item.State = ItemRunning
		a.checkpoint = time.Now()
		a.mu.Unlock()
		s.hub.Publish(t, true)
		result, skip, err := s.findExisting(ctx, a.task, item)
		if err != nil {
			return err
		}
		if skip {
			if err = s.repository.SettleDownloadItem(ctx, item, ItemSkipped, result, nil); err != nil {
				return err
			}
			s.updateActive(ctx, a)
			continue
		}
		if item.Kind == MediaManifest {
			item.Inline, err = s.manifest(ctx, a.task)
			if err != nil {
				return err
			}
			size := int64(len(item.Inline))
			item.ExpectedBytes = &size
		}
		prepared, downloadErr := s.executor.Prepare(ctx, a.task.Config, item, func(p Progress) { s.progress(ctx, a, p) }, func(attempt Attempt) {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := s.repository.SaveDownloadAttempt(cleanup, attempt); err != nil {
				slog.Error("save download attempt", "item_id", item.ID, "error", err)
			}
		})
		if ctx.Err() != nil {
			if prepared.TemporaryPath != "" {
				_ = s.executor.Discard(a.task.Config, prepared)
			}
			s.checkpoint(a)
			return ctx.Err()
		}
		s.checkpoint(a)
		if downloadErr != nil {
			failure := asFailure(downloadErr)
			if err = s.repository.SettleDownloadItem(ctx, item, ItemFailed, Result{}, failure); err != nil {
				return err
			}
			s.updateActive(ctx, a)
			if !a.task.Config.Execution.ContinueOnError {
				break
			}
			continue
		}
		// Finalization completes under its own short deadline. Pause/cancel waits
		// for this worker and retains any file already committed successfully.
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err = s.repository.FinalizeDownloadItem(cleanup, item.ID, prepared); err != nil {
			cancel()
			_ = s.executor.Discard(a.task.Config, prepared)
			return err
		}
		result, err = s.executor.Commit(cleanup, a.task.Config, item, prepared)
		commitFailed := err != nil
		if err != nil {
			_ = s.executor.Discard(a.task.Config, prepared)
			err = s.repository.SettleDownloadItem(cleanup, item, ItemFailed, Result{}, asFailure(err))
		} else {
			err = s.repository.SettleDownloadItem(cleanup, item, ItemSucceeded, result, nil)
		}
		cancel()
		if err != nil {
			return err
		}
		s.updateActive(ctx, a)
		if commitFailed && !a.task.Config.Execution.ContinueOnError {
			break
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	t, err := s.repository.GetDownloadTask(ctx, a.task.ID)
	if err != nil {
		return err
	}
	state := Succeeded
	if t.SuccessfulItems+t.SkippedItems < t.PlannedItems || t.FailedItems > 0 {
		state = Failed
		if t.SuccessfulItems > 0 || t.FulfilledItems > 0 {
			state = Partial
		}
	}
	s.recordDuration(a)
	if err = s.repository.FinishDownloadTask(ctx, t.ID, state, nil); err != nil {
		return err
	}
	s.publishCurrent(ctx, t.ID)
	return nil
}
func (s *Service) recordDuration(a *activeTask) {
	a.mu.Lock()
	elapsed := time.Since(a.started).Milliseconds()
	a.started = a.started.Add(time.Duration(elapsed) * time.Millisecond)
	a.mu.Unlock()
	if elapsed <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repository.RecordDownloadDuration(ctx, a.task.ID, elapsed); err != nil {
		slog.Error("record download duration", "error", err)
	}
}
func (s *Service) Preview(ctx context.Context, id string) (TaskPreview, error) {
	previews, err := s.repository.DownloadPreviews(ctx, []string{id})
	if err != nil {
		return TaskPreview{}, err
	}
	preview, ok := previews[id]
	if !ok {
		return TaskPreview{}, ErrNotFound
	}
	return preview, nil
}
func (s *Service) File(ctx context.Context, taskID, itemID string) (Item, error) {
	i, err := s.repository.GetDownloadItem(ctx, itemID)
	if err != nil {
		return i, err
	}
	if i.TaskID != taskID || (i.State != ItemSucceeded && i.State != ItemSkipped) || i.Result.Root == "" || i.Result.RelativePath == "" {
		return Item{}, ErrNotFound
	}
	return i, nil
}
func asFailure(err error) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	return &Failure{Kind: ErrorNetwork, Message: "下载失败，请重试", Retryable: true}
}
func (s *Service) findExisting(ctx context.Context, t Task, i Item) (Result, bool, error) {
	if i.Kind != MediaManifest && t.Config.Dedup.Mode == SameOutput && !t.Config.Dedup.Force {
		files, err := s.repository.CoveredDownloadFiles(ctx, t, i)
		if err != nil {
			return Result{}, false, err
		}
		for _, file := range files {
			// Older plans used .bin for images with no explicit format. A new
			// image download must produce its usable extension instead of
			// silently reusing the legacy filename from history.
			if i.Kind == MediaImage && strings.EqualFold(filepath.Ext(file.Result.RelativePath), ".bin") && !strings.EqualFold(filepath.Ext(i.RelativePath), ".bin") {
				continue
			}
			if s.executor.Verify(ctx, file.Result, t.Config.Dedup.StrictHash) {
				result := file.Result
				result.SkipReason = SkipHistory
				result.ReusedItemID = file.ID
				return result, true, nil
			}
		}
	}
	if t.Config.Output.ExistingPolicy == SkipExisting {
		return s.executor.Existing(ctx, t.Config, i)
	}
	return Result{}, false, nil
}
func (s *Service) progress(ctx context.Context, a *activeTask, p Progress) {
	a.mu.Lock()
	a.item.CurrentBytes = p.CurrentBytes
	a.item.CurrentTotal = p.Total
	if a.item.Kind <= MediaMotion {
		a.item.TransferredBytes += p.Delta
	}
	a.task.CurrentBytes = p.CurrentBytes
	a.task.CurrentTotal = p.Total
	if a.item.Kind <= MediaMotion {
		a.task.TransferredBytes += p.Delta
	}
	a.task.UpdatedAtMS = time.Now().UnixMilli()
	task := a.task
	write := time.Since(a.checkpoint) >= time.Second
	if write {
		a.checkpoint = time.Now()
	}
	a.mu.Unlock()
	s.hub.Publish(task, false)
	if write {
		s.checkpoint(a)
	}
}
func (s *Service) checkpoint(a *activeTask) {
	s.recordDuration(a)
	a.mu.Lock()
	task, item := a.task, a.item
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.repository.CheckpointDownload(ctx, task, item); err != nil {
		slog.Error("checkpoint download", "task_id", task.ID, "error", err)
	}
}
func (s *Service) updateActive(ctx context.Context, a *activeTask) {
	t, err := s.repository.GetDownloadTask(ctx, a.task.ID)
	if err != nil {
		return
	}
	a.mu.Lock()
	a.task = t
	a.mu.Unlock()
	s.hub.Publish(t, true)
}
func (s *Service) publishCurrent(ctx context.Context, id string) {
	if t, err := s.repository.GetDownloadTask(ctx, id); err == nil {
		s.hub.Publish(t, true)
	}
}
func (s *Service) manifest(ctx context.Context, t Task) ([]byte, error) {
	items, err := s.repository.DownloadItems(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	type entry struct {
		Sequence       int            `json:"sequence"`
		Kind           MediaKind      `json:"kind"`
		Representation Representation `json:"representation"`
		State          ItemState      `json:"state"`
		Result         Result         `json:"result"`
		Failure        *Failure       `json:"failure"`
	}
	files := []entry{}
	for _, i := range items {
		if i.Kind == MediaManifest {
			continue
		}
		files = append(files, entry{i.Sequence, i.Kind, i.Representation, i.State, i.Result, i.Failure})
	}
	return json.MarshalIndent(struct {
		SchemaVersion int        `json:"schema_version"`
		TaskID        string     `json:"task_id"`
		NoteID        string     `json:"note_id"`
		SnapshotID    string     `json:"snapshot_id"`
		Title         string     `json:"title"`
		AuthorID      string     `json:"author_id"`
		Files         []entry    `json:"files"`
		LivePairs     []LivePair `json:"live_pairs"`
	}{1, t.ID, t.NoteID, t.SnapshotID, t.Title, t.AuthorID, files, t.LivePairs}, "", "  ")
}
func (s *Service) GetTask(ctx context.Context, id string) (Task, error) {
	t, err := s.repository.GetDownloadTask(ctx, id)
	if err != nil {
		return t, err
	}
	s.mu.Lock()
	a := s.active[id]
	s.mu.Unlock()
	if a != nil {
		a.mu.Lock()
		if a.task.Revision >= t.Revision {
			t = a.task
		}
		a.mu.Unlock()
	}
	return t, nil
}
func (s *Service) Items(ctx context.Context, id string) ([]Item, error) {
	return s.repository.DownloadItems(ctx, id)
}
func (s *Service) List(ctx context.Context, input ListInput, history bool) (Page, error) {
	if input.Limit == 0 {
		input.Limit = 50
	}
	if !validFilters(input) || input.Limit < 1 || input.Limit > 200 || input.Page < 0 || input.Page > 1000000 || (input.Page > 0 && (input.BeforeAtMS != 0 || input.BeforeID != "")) || input.BeforeAtMS < 0 || (input.Sort != "" && (history || input.Page == 0 || (input.Sort != "smart" && input.Sort != "newest" && input.Sort != "oldest"))) || (input.BeforeAtMS == 0) != (input.BeforeID == "") {
		return Page{}, errors.New("无效的下载查询参数")
	}
	return s.repository.ListDownloadTasks(ctx, input, history)
}

func (s *Service) Summaries(ctx context.Context, input ListInput) (SummaryPage, error) {
	if !validFilters(input) || input.Page < 1 || input.Page > 1000000 || input.Limit < 1 || input.Limit > 200 ||
		input.BeforeID != "" || input.BeforeAtMS != 0 || (input.Sort != "smart" && input.Sort != "oldest" && input.Sort != "newest") {
		return SummaryPage{}, errors.New("无效的下载分页参数")
	}
	return s.repository.ListDownloadSummaries(ctx, input)
}

func validFilters(input ListInput) bool {
	return input.SinceMS >= 0 && input.UntilMS >= 0 && (input.UntilMS == 0 || input.UntilMS > input.SinceMS) &&
		input.Group >= GroupAll && input.Group <= GroupEnded && input.State >= 0 && input.State <= Interrupted &&
		len(input.Search) <= 512 && len(input.BatchID) <= 128
}

// ActionTargets snapshots all eligible IDs across pages before confirmation.
func (s *Service) ActionTargets(ctx context.Context, input ListInput, action BatchAction) ([]string, error) {
	if !validFilters(input) || action < ActionPause || action > ActionDelete {
		return nil, errors.New("无效的批量任务筛选条件")
	}
	return s.repository.DownloadActionTargets(ctx, input, action)
}

// Control returns only the fields changed by a desktop task command.
func (s *Service) Control(ctx context.Context, id, action string) (TaskProgress, error) {
	var task Task
	var err error
	switch action {
	case "pause":
		task, err = s.Stop(ctx, id, Paused)
	case "cancel":
		task, err = s.Stop(ctx, id, Canceled)
	case "resume", "retry":
		task, err = s.Resume(ctx, id)
	default:
		return TaskProgress{}, errors.New("无效的下载操作")
	}
	return task.progress(), err
}

func (s *Service) Stop(ctx context.Context, id string, state State) (Task, error) {
	if state != Paused && state != Canceled {
		return Task{}, ErrConflict
	}
	s.mu.Lock()
	a := s.active[id]
	if a != nil {
		a.mu.Lock()
		a.stop = state
		a.cancel()
		a.mu.Unlock()
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return Task{}, ctx.Err()
		case <-a.done:
		}
		return s.GetTask(ctx, id)
	}
	err := s.repository.StopDownloadTask(ctx, id, state)
	s.mu.Unlock()
	if err != nil {
		return Task{}, err
	}
	s.publishCurrent(ctx, id)
	s.signal()
	return s.GetTask(ctx, id)
}
func (s *Service) Resume(ctx context.Context, id string) (Task, error) {
	s.mu.Lock()
	if s.closing || s.ctx.Err() != nil {
		s.mu.Unlock()
		return Task{}, ErrClosing
	}
	items, e := s.repository.DownloadItems(ctx, id)
	if e != nil {
		s.mu.Unlock()
		return Task{}, e
	}
	for _, item := range items {
		if item.State == ItemFinalizing {
			s.mu.Unlock()
			return Task{}, errors.New("存在未完成文件提交，请重启应用核对后再恢复")
		}
	}
	err := s.repository.ResumeDownloadTask(ctx, id)
	s.mu.Unlock()
	if err != nil {
		return Task{}, err
	}
	s.publishCurrent(ctx, id)
	s.signal()
	return s.GetTask(ctx, id)
}
func (s *Service) ActiveCount(ctx context.Context) (int64, error) {
	return s.repository.CountActiveDownloads(ctx)
}

// Transfers is bounded by worker concurrency, not by the size of the queue.
// Take the checkpoint first so changes during the copy can be replayed.
func (s *Service) Transfers() ActiveSnapshot {
	run, seq := s.hub.Checkpoint()
	s.mu.Lock()
	tasks := make([]TaskProgress, 0, len(s.active))
	for _, a := range s.active {
		a.mu.Lock()
		tasks = append(tasks, a.task.progress())
		a.mu.Unlock()
	}
	s.mu.Unlock()
	metrics := s.hub.Metrics()
	return ActiveSnapshot{RunID: run, Sequence: seq, Tasks: tasks, Metrics: &metrics}
}

func (s *Service) Active(ctx context.Context) (ActiveSnapshot, error) {
	run, seq := s.hub.Checkpoint()
	tasks, err := s.repository.ActiveDownloadTasks(ctx)
	if err != nil {
		return ActiveSnapshot{}, err
	}
	s.mu.Lock()
	for i, t := range tasks {
		if a := s.active[t.ID]; a != nil {
			a.mu.Lock()
			if a.task.Revision >= t.Revision {
				tasks[i] = a.task.progress()
			}
			a.mu.Unlock()
		}
	}
	s.mu.Unlock()
	metrics := s.hub.Metrics()
	return ActiveSnapshot{RunID: run, Sequence: seq, Tasks: tasks, Metrics: &metrics}, nil
}
func (s *Service) Changes(input ChangesInput) Changes { return s.hub.Since(input) }
func (s *Service) Close() error {
	s.once.Do(func() {
		s.mu.Lock()
		s.closing = true
		s.cancel()
		s.mu.Unlock()
		// Creation owns snapshot/raw reads as well as its short commit. Cancel
		// planning and drain it before recovery, executor and event shutdown.
		s.submitMu.Lock()
		s.submitMu.Unlock()
		<-s.dispatcher
		s.workers.Wait()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.closeErr = errors.Join(s.repository.RecoverDownloads(ctx), s.executor.Close())
		s.hub.Close()
	})
	return s.closeErr
}
