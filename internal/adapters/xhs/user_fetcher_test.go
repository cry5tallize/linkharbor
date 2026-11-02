package xhs

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
	"strings"
	"testing"
	"time"
)

type userTransport struct {
	urls []string
	data string
}

func (t *userTransport) Close() error { return nil }
func (t *userTransport) Do(_ context.Context, request xhsapi.HTTPRequest) (xhsapi.HTTPResponse, error) {
	t.urls = append(t.urls, request.URL)
	data := t.data
	if data == "" {
		data = `{"notes":[],"has_more":false}`
	}
	return xhsapi.HTTPResponse{StatusCode: 200, Body: []byte(`{"success":true,"code":0,"data":` + data + `}`)}, nil
}
func TestUserFetcherUsesCorrectEndpointAndScopedAccessContext(t *testing.T) {
	s := NewSessions(context.Background(), &testCookies{version: 1, enabled: true})
	defer s.Close()
	transport := &userTransport{}
	s.newClient = func(cookie string) (*xhsapi.Client, error) {
		return xhsapi.NewClient(cookie, xhsapi.Options{Transport: transport, DSL: "1790999998000", Clock: func() time.Time { return time.UnixMilli(1791000000000) }})
	}
	f := UserFetcher{Sessions: s}
	ref := xhsapi.UserRef{ID: strings.Repeat("a", 24), Token: "user-token", Source: "pc_user"}
	for _, kind := range []userspace.Kind{userspace.Posted, userspace.Collected} {
		if _, err := f.Fetch(context.Background(), site.XHS, "account", 1, ref, kind, "next cursor"); err != nil {
			t.Fatal(err)
		}
	}
	if len(transport.urls) != 2 || !strings.Contains(transport.urls[0], "/api/sns/web/v1/user_posted?") || !strings.Contains(transport.urls[1], "/api/sns/web/v2/note/collect/page?") {
		t.Fatal(transport.urls)
	}
	for _, url := range transport.urls {
		if !strings.Contains(url, "num=30") || !strings.Contains(url, "cursor=next+cursor") || !strings.Contains(url, "xsec_token=user-token") {
			t.Fatal(url)
		}
	}
	if _, err := f.Fetch(context.Background(), site.XHS, "account", 2, ref, userspace.Posted, ""); err == nil || len(transport.urls) != 2 {
		t.Fatal("wrong credential reached transport")
	}
}
