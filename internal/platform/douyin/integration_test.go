package douyin

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveUserInfo is an opt-in smoke test.  It is skipped unless both
// DY_COOKIES and DY_TEST_USER_URL are set.
func TestLiveUserInfo(t *testing.T) {
	cookie := os.Getenv("DY_COOKIES")
	target := os.Getenv("DY_TEST_USER_URL")
	if cookie == "" || target == "" {
		t.Skip("set DY_COOKIES and DY_TEST_USER_URL to run the live smoke test")
	}

	client, err := New(Config{Cookie: cookie, Logger: NewNoopLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	profile, err := client.GetUserInfo(ctx, target)
	if err != nil {
		t.Fatalf("GetUserInfo: %v", err)
	}
	if profile.User == nil || profile.User.Nickname == "" {
		t.Fatalf("unexpected profile: %+v", profile)
	}

	works, err := client.GetUserWorks(ctx, target, "")
	if err != nil {
		t.Fatalf("GetUserWorks: %v", err)
	}
	if works.AwemeList == nil && works.StatusCode == 0 {
		t.Fatalf("unexpected works page: %+v", works)
	}
}

// TestLiveMyIdentity is the opt-in counterpart for the uid/sec_uid helpers.
func TestLiveMyIdentity(t *testing.T) {
	cookie := os.Getenv("DY_COOKIES")
	if cookie == "" {
		t.Skip("set DY_COOKIES to run the live identity test")
	}
	client, err := New(Config{Cookie: cookie, Logger: NewNoopLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	uid, err := client.GetMyUID(ctx)
	if err != nil {
		t.Fatalf("GetMyUID: %v", err)
	}
	if uid == 0 {
		t.Fatal("GetMyUID returned 0")
	}
}
