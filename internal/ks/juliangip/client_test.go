package juliangip

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestFetchAndAcquire(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodPost || r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Fatal("unexpected request")
		}
		if r.URL.RawQuery != "" {
			t.Fatal("credentials must not be placed in the request URL")
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{
			"trade_no": "order", "sign": "secret-sign", "num": "2", "pt": "1",
			"result_type": "json", "auto_white": "1", "preserved": "yes",
		} {
			if r.Form.Get(key) != want {
				t.Fatalf("%s=%q, want %q", key, r.Form.Get(key), want)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"code": 200, "msg": "ok",
			"data": map[string]any{"count": 2, "proxy_list": []string{"127.0.0.1:8001", "127.0.0.1:8002"}},
		})
	}))
	defer server.Close()
	client, err := NewClient(Config{
		Endpoint: server.URL + "?preserved=yes&result_type=text", TradeNo: "order", Sign: "secret-sign",
		AutoWhite: true, MinInterval: time.Nanosecond, AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	proxies, err := client.Fetch(context.Background(), 2)
	if err != nil || len(proxies) != 2 || requests != 1 {
		t.Fatalf("proxies=%+v err=%v requests=%d", proxies, err, requests)
	}
	proxyURL, err := proxies[0].URL()
	if err != nil || proxyURL.Scheme != "http" || proxyURL.Host != "127.0.0.1:8001" || proxyURL.User != nil {
		t.Fatalf("proxy URL=%v err=%v", proxyURL, err)
	}
	authURL, err := (Proxy{Address: "127.0.0.1:8001", Username: "user", Password: "password"}).URL()
	if err != nil || authURL.User.Username() != "user" {
		t.Fatalf("authenticated proxy URL=%v err=%v", authURL, err)
	}
	password, ok := authURL.User.Password()
	if !ok || password != "password" {
		t.Fatal("proxy password missing")
	}
}

func TestResponseShapesAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       int
		apiCode    int
	}{
		{"string list", `{"code":200,"msg":"ok","data":{"count":1,"proxy_list":"127.0.0.1:1"}}`, 200, 1, 0},
		{"business error array data", `{"code":401,"msg":"bad sign do-not-leak","data":[]}`, 200, 0, 401},
		{"bad JSON", `<html>login</html>`, 200, 0, 0},
		{"bad proxy", `{"code":200,"msg":"ok","data":{"count":1,"proxy_list":["bad"]}}`, 200, 0, 0},
		{"missing count", `{"code":200,"msg":"ok","data":{"proxy_list":["127.0.0.1:1"]}}`, 200, 0, 0},
		{"zero count", `{"code":200,"msg":"ok","data":{"count":0,"proxy_list":["127.0.0.1:1"]}}`, 200, 0, 0},
		{"count mismatch", `{"code":200,"msg":"ok","data":{"count":2,"proxy_list":["127.0.0.1:1"]}}`, 200, 0, 0},
		{"HTTP error", `private signed response`, 503, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client, err := NewClient(Config{Endpoint: server.URL, TradeNo: "order", Sign: "do-not-leak", MinInterval: time.Nanosecond, AllowInsecureHTTP: true})
			if err != nil {
				t.Fatal(err)
			}
			proxies, err := client.Fetch(context.Background(), 1)
			if tc.want > 0 {
				if err != nil || len(proxies) != tc.want {
					t.Fatalf("proxies=%+v err=%v", proxies, err)
				}
				return
			}
			if err == nil || strings.Contains(err.Error(), "do-not-leak") || strings.Contains(err.Error(), "private signed response") {
				t.Fatalf("unsafe or missing error: %v", err)
			}
			if tc.apiCode != 0 {
				var apiErr *APIError
				if !errors.As(err, &apiErr) || apiErr.Code != tc.apiCode {
					t.Fatalf("error=%v", err)
				}
			}
		})
	}
}

func TestValidationAndCancellation(t *testing.T) {
	for _, config := range []Config{
		{}, {TradeNo: "order", Sign: "sign", Endpoint: "file:///tmp/api"},
		{TradeNo: "order", Sign: "sign", Endpoint: "http://example.test/api"},
		{TradeNo: "order\n", Sign: "sign"}, {TradeNo: "order", Sign: "sign\n"},
		{TradeNo: "order", Sign: "sign", ProxyType: 2},
		{TradeNo: "order", Sign: "sign", Username: "user"},
		{TradeNo: "order", Sign: "sign", AutoWhite: true, Username: "user", Password: "password"},
		{TradeNo: "order", Sign: "sign", Timeout: -time.Second},
	} {
		if _, err := NewClient(config); err == nil {
			t.Fatalf("accepted invalid config: %+v", config)
		}
	}
	client, err := NewClient(Config{TradeNo: "order", Sign: "sign", MinInterval: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	client.nextRequest = time.Now().Add(time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Fetch(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	for _, count := range []int{0, -1, 201} {
		if _, err := client.Fetch(context.Background(), count); err == nil {
			t.Fatalf("accepted count %d", count)
		}
	}
	for _, address := range []string{"bad", "proxy.example:80", "attacker@127.0.0.1:80", "127.0.0.1:0", "127.0.0.1:65536"} {
		if _, err := (Proxy{Address: address}).URL(); err == nil {
			t.Fatalf("accepted proxy %q", address)
		}
	}
	if _, err := (Proxy{Address: "127.0.0.1:80", Password: "password"}).URL(); err == nil {
		t.Fatal("accepted proxy password without username")
	}
	if _, err := url.Parse(DefaultEndpoint); err != nil {
		t.Fatal(err)
	}
}

func TestFetchRequiresRequestedCount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":200,"msg":"ok","data":{"count":1,"proxy_list":["127.0.0.1:8080"]}}`)
	}))
	defer server.Close()
	client, err := NewClient(Config{Endpoint: server.URL, TradeNo: "order", Sign: "sign", AllowInsecureHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Fetch(context.Background(), 2); err == nil {
		t.Fatal("accepted fewer proxies than requested")
	}
}

func TestRequestTimeoutClassification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()
	client, err := NewClient(Config{
		Endpoint: server.URL, TradeNo: "order", Sign: "sign",
		Timeout: time.Millisecond, AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Acquire(context.Background())
	if !errors.Is(err, ErrRequestFailed) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error=%v", err)
	}
}

func TestAcquire(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("num") != "1" {
			t.Fatalf("form=%v err=%v", r.Form, err)
		}
		io.WriteString(w, `{"code":200,"msg":"ok","data":{"count":1,"proxy_list":["127.0.0.1:8080"]}}`)
	}))
	defer server.Close()
	client, err := NewClient(Config{Endpoint: server.URL, TradeNo: "order", Sign: "sign", AllowInsecureHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := client.Acquire(context.Background())
	if err != nil || proxy.Address != "127.0.0.1:8080" {
		t.Fatalf("proxy=%+v err=%v", proxy, err)
	}
}
