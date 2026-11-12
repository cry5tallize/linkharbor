package douyin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExchangeMSTokenFromHeader(t *testing.T) {
	var requestBody []byte
	var contentType string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestBody, _ = io.ReadAll(r.Body)
		contentType = r.Header.Get("Content-Type")
		w.Header().Set("X-Ms-Token", "HEADER_TOKEN")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := New(Config{
		Cookie:     "a=1",
		MSTokenURL: srv.URL + "/web/r/token?ms_appid=6383",
		Logger:     NewNoopLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	token, err := client.exchangeMSToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if token != "HEADER_TOKEN" {
		t.Fatalf("token = %q", token)
	}
	if contentType != "text/plain;charset=UTF-8" {
		t.Fatalf("content-type = %q", contentType)
	}

	var envelope struct {
		Magic         int64  `json:"magic"`
		Version       int64  `json:"version"`
		DataType      int64  `json:"dataType"`
		StrData       string `json:"strData"`
		TspFromClient int64  `json:"tspFromClient"`
		Ulr           int64  `json:"ulr"`
	}
	if err := json.Unmarshal(requestBody, &envelope); err != nil {
		t.Fatalf("invalid request body: %v", err)
	}
	if envelope.Magic != 538969122 || envelope.Version != 1 || envelope.DataType != 8 {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if envelope.StrData == "" {
		t.Fatal("strData is empty")
	}
}

func TestExchangeMSTokenFromSetCookie(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "msToken=COOKIE_TOKEN; Path=/; Domain=.bytedance.com")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client, err := New(Config{
		Cookie:     "a=1",
		MSTokenURL: srv.URL + "/web/r/token?ms_appid=6383",
		Logger:     NewNoopLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	token, err := client.exchangeMSToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if token != "COOKIE_TOKEN" {
		t.Fatalf("token = %q", token)
	}
}
