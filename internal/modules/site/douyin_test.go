package site

import "testing"

func TestDouyinInputsPreservePlatformAndIdentity(t *testing.T) {
	for _, value := range []string{"https://www.douyin.com/video/7433523124836060411", "https://www.douyin.com/note/7433523124836060411/", "https://www.douyin.com/slides/7433523124836060411?x=1#image", "https://www.douyin.com/user/MS4wLjABAAAA_TEST?modal_id=7433523124836060411"} {
		id, e := DouyinWorkID(value)
		if e != nil || id != "7433523124836060411" || Detect(value) != Douyin {
			t.Fatalf("%s: %s %v", value, id, e)
		}
	}
	for _, value := range []string{"https://www.douyin.com.evil.test/video/7433523124836060411", "http://www.douyin.com/video/7433523124836060411", "https://user@www.douyin.com/video/7433523124836060411", "https://www.douyin.com:444/video/7433523124836060411", "https://www.douyin.com/other?modal_id=7433523124836060411", "https://v.douyin.com/abc/"} {
		if id, e := DouyinWorkID(value); e == nil {
			t.Fatalf("accepted %s: %s", value, id)
		}
	}
	if Detect("7433523124836060411") != Kuaishou || Detect("MS4wLjABAAAA_TEST") != Kuaishou {
		t.Fatal("legacy bare IDs changed platform")
	}
	p, id, ok := AuthorRef("https://www.douyin.com/user/MS4wLjABAAAA_TEST/?from=share#tab")
	if !ok || p != Douyin || id != "MS4wLjABAAAA_TEST" {
		t.Fatal(p, id, ok)
	}
	if _, _, ok = AuthorRef("https://www.douyin.com/user/MS4wLjABAAAA_TEST?modal_id=7433523124836060411"); ok {
		t.Fatal("work modal mistaken for author")
	}
}
