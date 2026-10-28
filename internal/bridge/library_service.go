package bridge

import (
	"context"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/library"
)

type LibraryBackend interface {
	WithLibrary(context.Context, func(context.Context, *library.Service) error) error
}

// LibraryService exposes read-only projections of files already on disk. Media
// bytes stay behind the existing /download-media handler.
type LibraryService struct{ backend LibraryBackend }

func NewLibraryService(b LibraryBackend) *LibraryService { return &LibraryService{backend: b} }

func (s *LibraryService) Items(ctx context.Context, input library.Input) (library.Page, error) {
	return withLibrary(ctx, s.backend, func(ctx context.Context, l *library.Service) (library.Page, error) {
		return l.Items(ctx, input)
	})
}

func (s *LibraryService) Authors(ctx context.Context, input library.AuthorInput) (library.AuthorPage, error) {
	return withLibrary(ctx, s.backend, func(ctx context.Context, l *library.Service) (library.AuthorPage, error) {
		return l.Authors(ctx, input)
	})
}

func (s *LibraryService) Author(ctx context.Context, id string) (library.Author, error) {
	return withLibrary(ctx, s.backend, func(ctx context.Context, l *library.Service) (library.Author, error) {
		return l.Author(ctx, id)
	})
}

func withLibrary[T any](ctx context.Context, b LibraryBackend, call func(context.Context, *library.Service) (T, error)) (result T, err error) {
	err = b.WithLibrary(ctx, func(ctx context.Context, l *library.Service) error {
		var e error
		result, e = call(ctx, l)
		return e
	})
	return
}
