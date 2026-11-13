package bridge

import (
	"context"
	"github.com/cry5tallize/linkharbor/internal/modules/settings"
)

type SettingsProvider interface {
	GetGeneral(context.Context) (settings.General, error)
	UpdateGeneral(context.Context, settings.UpdateGeneral) (settings.General, error)
}

type SettingsService struct {
	backend     SettingsProvider
	thumbnailer *videoThumbnailer
}

func NewSettingsService(backend SettingsProvider, thumbnailers ...*videoThumbnailer) *SettingsService {
	var thumbnailer *videoThumbnailer
	if len(thumbnailers) > 0 {
		thumbnailer = thumbnailers[0]
	}
	return &SettingsService{backend: backend, thumbnailer: thumbnailer}
}

func (s *SettingsService) GetThumbnailDiagnostics(_ context.Context) VideoThumbnailDiagnostics {
	if s.thumbnailer == nil {
		return VideoThumbnailDiagnostics{}
	}
	return s.thumbnailer.Diagnostics()
}

func (s *SettingsService) GetGeneral(ctx context.Context) (settings.General, error) {
	return s.backend.GetGeneral(ctx)
}

func (s *SettingsService) UpdateGeneral(ctx context.Context, input settings.UpdateGeneral) (settings.General, error) {
	return s.backend.UpdateGeneral(ctx, input)
}
