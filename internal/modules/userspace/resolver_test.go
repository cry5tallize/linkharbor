package userspace

import (
	"strings"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type resolvingFetcher struct {
	*fakeFetcher
	platform site.Platform
	ref      content.UserRef
}

func (f resolvingFetcher) ResolveUser(string) (site.Platform, content.UserRef, error) {
	return f.platform, f.ref, nil
}

func TestAuthorResolutionValidatesAdapterResult(t *testing.T) {
	const id = "aaaaaaaaaaaaaaaaaaaaaaaa"
	for _, testCase := range []struct {
		name     string
		platform site.Platform
		ref      content.UserRef
	}{
		{"wrong platform", site.Kuaishou, content.UserRef{ID: id}},
		{"wrong author", site.XHS, content.UserRef{ID: "bbbbbbbbbbbbbbbbbbbbbbbb"}},
		{"oversized token", site.XHS, content.UserRef{ID: id, Token: strings.Repeat("t", 4097)}},
		{"oversized source", site.XHS, content.UserRef{ID: id, Source: strings.Repeat("s", 129)}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			s := NewService(&fakeAccount{}, resolvingFetcher{&fakeFetcher{}, testCase.platform, testCase.ref})
			t.Cleanup(func() { s.Close() })
			if _, _, err := s.parseUser(id); err == nil {
				t.Fatal("invalid adapter reference accepted")
			}
		})
	}
	s := NewService(&fakeAccount{}, resolvingFetcher{&fakeFetcher{}, site.XHS, content.UserRef{ID: strings.ToUpper(id), Token: "token", Source: "pc_user"}})
	t.Cleanup(func() { s.Close() })
	platform, ref, err := s.parseUser(id)
	if err != nil || platform != site.XHS || ref.ID != id || ref.Token != "token" || ref.Source != "pc_user" {
		t.Fatal("normalized access context changed", platform, ref, err)
	}
}
