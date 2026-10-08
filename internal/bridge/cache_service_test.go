package bridge

import (
	"context"
	"encoding/json"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/search"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"testing"
)

type cacheBackend struct {
	search *search.Service
	users  *userspace.Service
}

func (b cacheBackend) WithSearch(ctx context.Context, call func(context.Context, *search.Service) error) error {
	return call(ctx, b.search)
}
func (b cacheBackend) WithUsers(ctx context.Context, call func(context.Context, *userspace.Service) error) error {
	return call(ctx, b.users)
}
func TestUnifiedCacheSnapshotIsReadOnlyAndContainsNoAccessReferences(t *testing.T) {
	s := search.NewService(nil, nil)
	defer s.Close()
	u := userspace.NewService(nil, nil)
	defer u.Close()
	service := NewCacheService(cacheBackend{s, u})
	first, err := service.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.SampledAtMS <= 0 || first.Search.Pages != second.Search.Pages || first.Users.Sessions != second.Users.Sessions || first.Users.PageCapacity != 400 || first.Users.ProfileCapacity != 64 {
		t.Fatal(first, second)
	}
	raw, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil || len(data) != 3 {
		t.Fatal("unexpected public snapshot", string(raw))
	}
}
