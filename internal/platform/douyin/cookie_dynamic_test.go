package douyin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDynamicCookie(t *testing.T) {
	var seen []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Cookie"))
		if len(seen) == 1 {
			http.SetCookie(w, &http.Cookie{Name: "c", Value: "3", Path: "/"})
		}
		fmt.Fprint(w, `{"ok":1}`)
	}))
	defer server.Close()

	client, err := New(Config{Cookie: "a=1; b=2", Logger: NewNoopLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	headers := BuildGETHeaders(client.Fingerprint(), "", "")
	if _, err := client.doHTTPGet(context.Background(), server.URL, headers); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen[0], "a=1") || !strings.Contains(seen[0], "b=2") {
		t.Fatalf("first cookie header = %q", seen[0])
	}

	// The server set c=3.  Rotating the whole cookie must drop it and the old
	// a/b values; otherwise a tls-client jar would leak them into the header.
	client.SetCookies("x=9")
	if _, err := client.doHTTPGet(context.Background(), server.URL, headers); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen[1], "x=9") {
		t.Fatalf("rotated cookie header = %q", seen[1])
	}
	for _, stale := range []string{"a=1", "b=2", "c=3"} {
		if strings.Contains(seen[1], stale) {
			t.Fatalf("stale cookie %q leaked into %q", stale, seen[1])
		}
	}

	client.SetCookie("y", "8")
	if _, err := client.doHTTPGet(context.Background(), server.URL, headers); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen[2], "x=9") || !strings.Contains(seen[2], "y=8") {
		t.Fatalf("single-cookie update header = %q", seen[2])
	}
	if client.CookieString() == "" {
		t.Fatal("CookieString is empty")
	}
}
