package downloads

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"
)

type commandEntry struct {
	fingerprint [32]byte
	expires     time.Time
	results     map[string]CommandResult
}

func (s *Service) ApplyBatch(ctx context.Context, input BatchCommand) (BatchResult, error) {
	out := BatchResult{Items: []CommandResult{}}
	if input.RequestID == "" || len(input.RequestID) > 128 || len(input.TaskIDs) < 1 || len(input.TaskIDs) > 200 || input.Action < ActionPause || input.Action > ActionDelete || (input.DeleteFiles && input.Action != ActionDelete) {
		return out, errors.New("批量任务操作参数无效")
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range input.TaskIDs {
		if id == "" || len(id) > 128 {
			return out, errors.New("任务ID无效")
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	input.TaskIDs = ids
	raw, _ := json.Marshal(input)
	fingerprint := sha256.Sum256(raw)
	s.batchMu.Lock()
	defer s.batchMu.Unlock()
	if s.commands == nil {
		s.commands = map[string]*commandEntry{}
	}
	for len(s.commandOrder) > 0 {
		id := s.commandOrder[0]
		if time.Now().Before(s.commands[id].expires) {
			break
		}
		delete(s.commands, id)
		s.commandOrder = s.commandOrder[1:]
	}
	entry := s.commands[input.RequestID]
	if entry != nil && entry.fingerprint != fingerprint {
		return out, ErrConflict
	}
	if entry == nil {
		if len(s.commandOrder) >= 32 {
			old := s.commandOrder[0]
			delete(s.commands, old)
			s.commandOrder = s.commandOrder[1:]
		}
		entry = &commandEntry{fingerprint: fingerprint, expires: time.Now().Add(30 * time.Minute), results: map[string]CommandResult{}}
		s.commands[input.RequestID] = entry
		s.commandOrder = append(s.commandOrder, input.RequestID)
	}
	if input.Action == ActionDelete {
		var pending []string
		for _, id := range ids {
			if _, cached := entry.results[id]; !cached {
				pending = append(pending, id)
			}
		}
		// Include committed file cleanups even if a later item is canceled.
		defer func() {
			deleted := pending[:0]
			for _, id := range pending {
				if result, ok := entry.results[id]; ok && result.Error == "" && result.State != Unknown {
					deleted = append(deleted, id)
				}
			}
			if len(deleted) > 0 && s.hub != nil {
				s.hub.RemoveMany(deleted)
			}
		}()
		if repo, ok := s.repository.(batchRecordRemover); ok && !input.DeleteFiles && len(pending) > 0 {
			if err := s.removeRecords(ctx, repo, pending, entry.results); err != nil {
				return out, err
			}
		}
	}
	// Reuse one encoded selection for every shared-file check in this batch.
	var selectedJSON string
	if input.DeleteFiles {
		selected, err := json.Marshal(ids)
		if err != nil {
			return out, err
		}
		selectedJSON = string(selected)
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if old, ok := entry.results[id]; ok {
			out.Items = append(out.Items, old)
			continue
		}
		if input.Action == ActionDelete {
			counts, err := s.removeRecord(ctx, id, selectedJSON, input.DeleteFiles)
			result := CommandResult{ID: id, State: counts.State, DeletedFiles: counts.DeletedFiles, RetainedFiles: counts.RetainedFiles}
			if err != nil {
				result.Error = err.Error()
			}
			entry.results[id] = result
			out.Items = append(out.Items, result)
			continue
		}
		t, err := s.GetTask(ctx, id)
		if err == nil {
			switch input.Action {
			case ActionPause:
				if t.State != Paused {
					if t.State != Queued && t.State != Running && t.State != Resolving && t.State != WaitingRetry {
						err = ErrConflict
					} else {
						t, err = s.Stop(ctx, id, Paused)
					}
				}
			case ActionResume:
				if t.State != Queued && t.State != Running {
					if t.State != Paused && t.State != Interrupted {
						err = ErrConflict
					} else {
						t, err = s.Resume(ctx, id)
					}
				}
			case ActionRetry:
				if t.State != Queued && t.State != Running {
					if t.State != Failed && t.State != Partial {
						err = ErrConflict
					} else {
						t, err = s.Resume(ctx, id)
					}
				}
			}
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		result := CommandResult{ID: id, State: t.State}
		if err != nil {
			result.Error = err.Error()
		}
		entry.results[id] = result
		out.Items = append(out.Items, result)
	}
	return out, nil
}
