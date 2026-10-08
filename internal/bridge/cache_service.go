package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/search"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"time"
)

type CacheSnapshot struct {
	SampledAtMS int64                  `json:"sampled_at_ms"`
	Search      search.CacheMetrics    `json:"search"`
	Users       userspace.CacheMetrics `json:"users"`
}
type CacheBackend interface {
	WithSearch(context.Context, func(context.Context, *search.Service) error) error
	WithUsers(context.Context, func(context.Context, *userspace.Service) error) error
}
type CacheService struct{ backend CacheBackend }

func NewCacheService(backend CacheBackend) *CacheService { return &CacheService{backend: backend} }
func (s *CacheService) Snapshot(ctx context.Context) (out CacheSnapshot, err error) {
	err = s.backend.WithSearch(ctx, func(_ context.Context, v *search.Service) error { out.Search = v.Stats(); return nil })
	if err != nil {
		return out, err
	}
	err = s.backend.WithUsers(ctx, func(_ context.Context, v *userspace.Service) error { out.Users = v.Stats(); return nil })
	out.SampledAtMS = time.Now().UnixMilli()
	return
}
