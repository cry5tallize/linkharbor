package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/workspace"
)

type WorkspaceBackend interface {
	WithWorkspace(context.Context, func(context.Context, *workspace.Service) error) error
}
type WorkspaceService struct{ backend WorkspaceBackend }

func NewWorkspaceService(b WorkspaceBackend) *WorkspaceService { return &WorkspaceService{backend: b} }
func (s *WorkspaceService) Snapshot(ctx context.Context, input workspace.Input) (out workspace.Snapshot, err error) {
	err = s.backend.WithWorkspace(ctx, func(ctx context.Context, w *workspace.Service) error { out, err = w.Snapshot(ctx, input); return err })
	return
}
