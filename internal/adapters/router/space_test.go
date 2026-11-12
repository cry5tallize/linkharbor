package router

import (
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

func TestSpaceAuthorResolutionPreservesSignedAccess(t *testing.T) {
	platform, ref, err := (Space{}).ResolveUser("https://www.xiaohongshu.com/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_token=old&xsec_token=secret%2Btoken%3D&xsec_source=pc_user")
	if err != nil || platform != site.XHS || ref.ID != "aaaaaaaaaaaaaaaaaaaaaaaa" || ref.Token != "secret+token=" || ref.Source != "pc_user" {
		t.Fatalf("lost signed author context: %v %+v %v", platform, ref, err)
	}
	platform, ref, err = (Space{}).ResolveUser("https://live.kuaishou.com/u/3xgqbnzwbmekmqm")
	if err != nil || platform != site.Kuaishou || ref.ID != "3xgqbnzwbmekmqm" || ref.Token != "" {
		t.Fatalf("incorrect Kuaishou author: %v %+v %v", platform, ref, err)
	}
	if _, _, err := (Space{}).ResolveUser("https://www.xiaohongshu.com.attacker.test/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		t.Fatal("foreign host accepted")
	}
}
