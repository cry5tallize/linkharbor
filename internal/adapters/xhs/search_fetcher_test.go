package xhs

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/search"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)

type searchTransport struct{ requests []xhssdk.HTTPRequest }

func (s *searchTransport) Close() error { return nil }
func (s *searchTransport) Do(_ context.Context, request xhssdk.HTTPRequest) (xhssdk.HTTPResponse, error) {
	s.requests = append(s.requests, request)
	return xhssdk.HTTPResponse{StatusCode: 200, Body: []byte(`{"success":true,"code":0,"data":{"items":[],"has_more":false}}`)}, nil
}

func TestSearchFetcherPreservesFiltersAndCredentialScope(t *testing.T) {
	ctx := t.Context()
	sessions := NewSessions(ctx, &testCookies{version: 1, enabled: true})
	t.Cleanup(func() { sessions.Close() })
	transport := &searchTransport{}
	sessions.newClient = func(cookie string) (*xhssdk.Client, error) {
		return xhssdk.NewClient(cookie, xhssdk.Options{
			Transport: transport, DSL: "1790999998000",
			Clock: func() time.Time { return time.UnixMilli(1791000000000) },
		})
	}
	fetcher := SearchFetcher{Sessions: sessions}
	options := search.FetchOptions{SearchID: "session-search", Page: 2, PageSize: 20, Sort: search.SortLatest, Kind: 1, Time: 2, Range: 3}
	page, err := fetcher.Fetch(ctx, "account", 1, "旅行", options)
	if err != nil || page.HasMore || len(page.Items) != 0 {
		t.Fatalf("unexpected search page: %+v %v", page, err)
	}
	if len(transport.requests) != 1 {
		t.Fatal("unexpected request count", len(transport.requests))
	}
	request := transport.requests[0]
	if request.Method != "POST" || !strings.HasSuffix(request.URL, "/api/sns/web/v2/search/notes") {
		t.Fatal("wrong search endpoint", request.Method, request.URL)
	}
	var body struct {
		Keyword  string `json:"keyword"`
		SearchID string `json:"search_id"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
		Sort     string `json:"sort"`
		Kind     int    `json:"note_type"`
		Filters  []struct {
			Type string   `json:"type"`
			Tags []string `json:"tags"`
		} `json:"filters"`
	}
	if err := json.Unmarshal(request.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Keyword != "旅行" || body.SearchID != options.SearchID || body.Page != 2 || body.PageSize != 20 || body.Sort != "time_descending" || body.Kind != 1 {
		t.Fatalf("search options changed: %+v", body)
	}
	filters := map[string]string{}
	for _, filter := range body.Filters {
		filters[filter.Type] = strings.Join(filter.Tags, ",")
	}
	if filters["filter_note_time"] != "一周内" || filters["filter_note_range"] != "已关注" || filters["filter_note_type"] != "视频笔记" {
		t.Fatal("search filters changed", filters)
	}
	if _, err := fetcher.Fetch(ctx, "account", 2, "旅行", options); err == nil || len(transport.requests) != 1 {
		t.Fatal("changed credentials reached the transport")
	}
}
