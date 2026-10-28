package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/search"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

type SearchBackend interface {
	ParsingBackend
	WithSearch(context.Context, func(context.Context, *search.Service) error) error
}
type SearchService struct{ backend SearchBackend }

func NewSearchService(backend SearchBackend) *SearchService { return &SearchService{backend: backend} }
func (s *SearchService) CacheStats(ctx context.Context) (result search.CacheMetrics, err error) {
	err = s.backend.WithSearch(ctx, func(_ context.Context, service *search.Service) error { result = service.Stats(); return nil })
	return
}
func (s *SearchService) Start(ctx context.Context, input search.Input) (result search.Page, err error) {
	err = s.backend.WithSearch(ctx, func(ctx context.Context, service *search.Service) error {
		var err error
		result, err = service.Start(ctx, input)
		return err
	})
	return
}
func (s *SearchService) Next(ctx context.Context, input search.PageInput) (result search.Page, err error) {
	err = s.backend.WithSearch(ctx, func(ctx context.Context, service *search.Service) error {
		var err error
		result, err = service.Next(ctx, input)
		return err
	})
	return
}
func (s *SearchService) Prepare(ctx context.Context, input search.Selection) (result parsing.Job, err error) {
	err = s.backend.WithSearch(ctx, func(ctx context.Context, service *search.Service) error {
		account, version, refs, err := service.Resolve(ctx, input)
		if err != nil {
			return err
		}
		return s.backend.WithParsing(ctx, func(ctx context.Context, p *parsing.Service) error {
			var err error
			result, err = p.StartRefs(ctx, site.XHS, account, version, input.RequestID, refs)
			return err
		})
	})
	return
}
