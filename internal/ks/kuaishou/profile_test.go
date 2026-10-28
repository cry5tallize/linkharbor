package kuaishou

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLiveMe(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/live_api/baseuser/userinfo" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		// The path is not on the signature whitelist.
		if got := r.URL.Query().Get("__NS_hxfalcon"); got != "" {
			t.Errorf("userinfo must not be signed, got %q", got)
		}
		io.WriteString(w, `{"data":{"ownerInfo":{"id":"3xme","name":"我自己",`+
			`"avatar":"https://p/a.jpg"},"kshellBalance":{"result":1,"error_msg":""}}}`)
	})

	me, err := c.LiveMe(context.Background())
	if err != nil {
		t.Fatalf("live me: %v", err)
	}
	if me.Source != "live" || me.ID != "3xme" || me.Name != "我自己" || me.Avatar != "https://p/a.jpg" {
		t.Fatalf("unexpected me %+v", me)
	}
}

// TestLiveMeExpiredSession pins the shape the dead cookie produces: ownerInfo is
// empty and kshellBalance carries the reason.
func TestLiveMeExpiredSession(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"ownerInfo":{"constellation":"","cityName":""},`+
			`"kshellBalance":{"result":6001,"error_msg":"当前登录失效，请重新登录。"}}}`)
	})
	_, err := c.LiveMe(context.Background())
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("want ErrLoginRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "当前登录失效") {
		t.Fatalf("the platform message should be surfaced: %v", err)
	}
}

func TestProfile(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v/profile/get" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if !strings.HasPrefix(r.URL.Query().Get("__NS_hxfalcon"), "HUDR_") {
			t.Error("profile/get is on the www signature whitelist")
		}
		io.WriteString(w, `{"result":1,"userName":"我自己","userHead":"https://p/b.jpg",`+
			`"eid":"3xme","userId":123456789}`)
	})
	me, err := c.Profile(context.Background())
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if me.Source != "www" || me.Name != "我自己" || me.ID != "3xme" || me.EID != "3xme" {
		t.Fatalf("unexpected me %+v", me)
	}
	if me.UserID != "123456789" {
		t.Fatalf("user id = %q", me.UserID)
	}
}

func TestProfileLoginRequired(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"result":109}`)
	})
	_, err := c.Profile(context.Background())
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("want ErrLoginRequired, got %v", err)
	}
}

// TestWhoAmIFallsBackToWWW covers a live-only cookie that the live endpoint
// rejects while the www session is still good.
func TestWhoAmIFallsBackToWWW(t *testing.T) {
	var sawWWW bool
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/v/profile/get" {
			sawWWW = true
			io.WriteString(w, `{"result":1,"userName":"只登录了 www","eid":"3xwww"}`)
			return
		}
		io.WriteString(w, `{"data":{"ownerInfo":{},"kshellBalance":{"result":6001,"error_msg":"expired"}}}`)
	})
	me, err := c.WhoAmI(context.Background())
	if err != nil {
		t.Fatalf("who am i: %v", err)
	}
	if !sawWWW || me.Source != "www" || me.EID != "3xwww" {
		t.Fatalf("me=%+v sawWWW=%v", me, sawWWW)
	}
}

func TestWhoAmIReportsBothFailures(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/v/profile/get" {
			io.WriteString(w, `{"result":109}`)
			return
		}
		io.WriteString(w, `{"data":{"ownerInfo":{},"kshellBalance":{"result":6001,"error_msg":"expired"}}}`)
	})
	_, err := c.WhoAmI(context.Background())
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("want ErrLoginRequired, got %v", err)
	}
	// Both sites must be mentioned so the user knows which cookie to refresh.
	if !strings.Contains(err.Error(), "live session") || !strings.Contains(err.Error(), "109") {
		t.Fatalf("both sources should be reported: %v", err)
	}
}
