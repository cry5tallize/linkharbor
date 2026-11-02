package downloads

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"
)

// Creation is serialized separately from dispatch and task commands. Planning
// can read large snapshots/raw bodies without occupying the scheduler mutex.
// Close cancels the preparation context, then drains this submission lock.
func (s *Service) beginSubmission(ctx context.Context) (context.Context, func(), error) {
	s.submitMu.Lock()
	s.mu.Lock()
	closing := s.closing || s.ctx.Err() != nil
	s.mu.Unlock()
	if closing {
		s.submitMu.Unlock()
		return nil, nil, ErrClosing
	}
	if err := ctx.Err(); err != nil {
		s.submitMu.Unlock()
		return nil, nil, err
	}
	request, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return request, func() {
		stop()
		cancel()
		s.submitMu.Unlock()
	}, nil
}

// Only the final persistence step shares the scheduler lock. Recheck shutdown
// and cancellation here because they may have changed while preparing plans.
func (s *Service) commitSubmission(ctx context.Context, write func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return ErrClosing
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return write()
}

func (s *Service) findTaskRequest(ctx context.Context, input CreateTask) (Task, error) {
	old, err := s.repository.FindDownloadRequest(ctx, input.RequestID)
	if err != nil {
		return old, err
	}
	// An omitted directory reuses the original task's resolved location,
	// including when global settings changed since the first submission.
	if input.Config.Output.Directory == "" {
		input.Config.Output.Directory = old.Config.Output.Directory
	}
	oldConfig, _ := json.Marshal(old.Config)
	newConfig, _ := json.Marshal(input.Config)
	if old.SnapshotID != input.SnapshotID || string(oldConfig) != string(newConfig) {
		return Task{}, ErrConflict
	}
	return old, nil
}

func (s *Service) findBatchRequest(ctx context.Context, request, fingerprint string) (Batch, error) {
	old, hash, err := s.repository.FindDownloadBatch(ctx, request)
	if err == nil && hash != fingerprint {
		return Batch{}, ErrConflict
	}
	return old, err
}

func (s *Service) submitBatch(ctx context.Context, request, fingerprint string, prepare func(context.Context) ([]Plan, error)) (Batch, error) {
	ctx, finish, err := s.beginSubmission(ctx)
	if err != nil {
		return Batch{}, err
	}
	defer finish()
	old, err := s.findBatchRequest(ctx, request, fingerprint)
	if !errors.Is(err, ErrNotFound) {
		return old, err
	}
	plans, err := prepare(ctx)
	if err != nil {
		return Batch{}, err
	}
	var batch Batch
	created := false
	err = s.commitSubmission(ctx, func() error {
		var e error
		batch, e = s.findBatchRequest(ctx, request, fingerprint)
		if !errors.Is(e, ErrNotFound) {
			return e
		}
		batch = Batch{ID: rand.Text(), TaskIDs: make([]string, len(plans)), CreatedAtMS: time.Now().UnixMilli()}
		for i := range batch.TaskIDs {
			batch.TaskIDs[i] = rand.Text()
		}
		if e = s.repository.CreateDownloadBatch(ctx, batch, request, fingerprint, plans); e != nil {
			return e
		}
		created = true
		return nil
	})
	if err != nil {
		return Batch{}, err
	}
	if created {
		for _, id := range batch.TaskIDs {
			s.publishCurrent(ctx, id)
		}
		s.signal()
	}
	return batch, nil
}
