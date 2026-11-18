package app

import (
	"context"
	"database/sql"
	"errors"
	"github.com/cry5tallize/linkharbor/internal/modules/covers"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"os"
)

func validNoteIDs(ids []string, allowEmpty bool) error {
	if len(ids) > 200 || (!allowEmpty && len(ids) == 0) {
		return errors.New("每次请选择1至200条笔记")
	}
	for _, id := range ids {
		if !site.ValidNoteID(id) {
			return errors.New("笔记ID无效")
		}
	}
	return nil
}
func (r *Runtime) ParseDownloadDefaults(caller context.Context) (downloads.Config, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return downloads.Config{}, err
	}
	defer done()
	c, err := r.store.ParseDownloadDefaults(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		directory, e := r.resolveOutputDirectory(ctx)
		return downloads.Defaults(directory), e
	}
	return c, err
}
func (r *Runtime) SaveParseDownloadDefaults(caller context.Context, c downloads.Config) error {
	c.SchemaVersion = 2
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	if err = c.Validate(); err != nil {
		return err
	}
	if len(c.Selection.Images.ExcludedIndices) > 0 || len(c.Selection.Images.CandidateIDs) > 0 || len(c.Selection.Video.CandidateIDs) > 0 {
		return errors.New("默认配置不能包含单笔记媒体选择")
	}
	return r.store.SaveParseDownloadDefaults(ctx, c)
}
func (r *Runtime) EnsureNoteCovers(caller context.Context, ids []string) error {
	if err := validNoteIDs(ids, false); err != nil {
		return err
	}
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return r.covers.Ensure(ctx, ids)
}
func (r *Runtime) ClearNoteCovers(caller context.Context, ids []string) error {
	if err := validNoteIDs(ids, true); err != nil {
		return err
	}
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return r.covers.Clear(ctx, ids)
}
func (r *Runtime) RemoveNotes(caller context.Context, ids []string) error {
	if err := validNoteIDs(ids, false); err != nil {
		return err
	}
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	if err = r.store.RemoveNotes(ctx, ids); err != nil {
		return err
	}
	return r.covers.Clear(ctx, ids)
}
func (r *Runtime) OpenNoteCover(caller context.Context, id, snapshot string) (*os.File, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return nil, err
	}
	defer done()
	return r.covers.Open(ctx, id, snapshot)
}
func (r *Runtime) OpenVideoCover(caller context.Context, id, snapshot string) (*os.File, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return nil, err
	}
	defer done()
	return r.covers.OpenVideo(ctx, id, snapshot)
}
func (r *Runtime) NoteCoverStats(caller context.Context) (covers.Stats, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return covers.Stats{}, err
	}
	defer done()
	return r.covers.Stats(ctx)
}
func (r *Runtime) ReparseNotes(caller context.Context, input parsing.ReparseInput) (parsing.ReparseResult, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return parsing.ReparseResult{}, err
	}
	defer done()
	return r.parsing.Reparse(ctx, input)
}
