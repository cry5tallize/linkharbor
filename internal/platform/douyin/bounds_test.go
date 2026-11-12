package douyin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientRejectsUntrustedCertificateAndOversizedMetadata(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) }))
	defer secure.Close()
	c, e := New(Config{Cookie: "a=1", Logger: NewNoopLogger()})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if _, e = c.RawGet(context.Background(), secure.URL, nil); e == nil {
		t.Fatal("untrusted certificate accepted")
	}
	large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(strings.Repeat("x", (16<<20)+1))) }))
	defer large.Close()
	if _, e = c.RawGet(context.Background(), large.URL, nil); e == nil || !strings.Contains(e.Error(), "16 MiB") {
		t.Fatal("oversized metadata accepted", e)
	}
}
