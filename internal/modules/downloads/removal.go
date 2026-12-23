package downloads

import (
	"context"
	"errors"
)

type RemovalCounts struct {
	State                       State
	DeletedFiles, RetainedFiles int
}
type ResultRemover interface {
	RemoveResult(context.Context, Result) (bool, error)
}
type RecordRemover interface {
	RemoveDownloadRecord(context.Context, string, string, func(Task, Item, bool) (bool, error)) (RemovalCounts, error)
}

type batchRecordRemover interface {
	RemoveDownloadRecords(context.Context, []string) ([]CommandResult, error)
}

func (s *Service) removeRecords(ctx context.Context, repo batchRecordRemover, ids []string, results map[string]CommandResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return ErrClosing
	}
	pending := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, cached := results[id]; cached {
			continue
		}
		if _, active := s.active[id]; active {
			results[id] = CommandResult{ID: id, Error: "任务尚未停止，请稍后删除"}
			continue
		}
		pending = append(pending, id)
	}
	if len(pending) == 0 {
		return nil
	}
	committed, err := repo.RemoveDownloadRecords(ctx, pending)
	if err != nil {
		return err
	}
	for _, result := range committed {
		results[result.ID] = result
	}
	return nil
}

func (s *Service) removeRecord(ctx context.Context, id, selectedJSON string, deleteFiles bool) (RemovalCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.ctx.Err() != nil {
		return RemovalCounts{}, ErrClosing
	}
	if _, ok := s.active[id]; ok {
		return RemovalCounts{}, errors.New("任务尚未停止，请稍后删除")
	}
	repo, ok := s.repository.(RecordRemover)
	if !ok {
		return RemovalCounts{}, errors.New("当前存储不支持删除下载记录")
	}
	var cleanup func(Task, Item, bool) (bool, error)
	if deleteFiles {
		remover, ok := s.executor.(ResultRemover)
		if !ok {
			return RemovalCounts{}, errors.New("当前执行器不支持文件清理")
		}
		cleanup = func(task Task, item Item, shared bool) (bool, error) {
			if shared {
				return false, nil
			}
			if item.Result.Root == "" || item.Result.RelativePath == "" {
				return false, nil
			}
			return remover.RemoveResult(ctx, item.Result)
		}
	}
	return repo.RemoveDownloadRecord(ctx, id, selectedJSON, cleanup)
}
