package kuaishou

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestFetchWorkWithRawPreservesSelectedResponse(t *testing.T) {
	var detail struct{ Data json.RawMessage }
	if err := json.Unmarshal([]byte(detailResponse), &detail); err != nil {
		t.Fatal(err)
	}
	const unavailable = `{"data":{"visionVideoDetail":{"status":1040,"photo":null}}}`
	for _, tc := range []struct {
		name, id, www, live, wantRaw string
		wantFallback, wantErr        error
		wantCalls                    int
	}{
		{name: "www video", id: "3xabc", www: detailResponse, wantRaw: string(detail.Data), wantCalls: 1},
		{name: "live image set", id: "3x5sis96ki85stk", www: unavailable, live: "\n  " + liveWorkPayload + "\n", wantRaw: "\n  " + liveWorkPayload + "\n", wantFallback: ErrWorkUnavailable, wantCalls: 2},
		{name: "missing author", id: "3x5sis96ki85stk", www: unavailable, live: `{"data":{"result":21}}`, wantFallback: ErrWorkUnavailable, wantErr: ErrWorkAuthorRequired, wantCalls: 2},
		{name: "live login required", id: "3x5sis96ki85stk", www: unavailable, live: `{"result":109}`, wantFallback: ErrWorkUnavailable, wantErr: ErrLoginRequired, wantCalls: 2},
		{name: "www challenge", id: "3xabc", www: `{"data":{"result":400002,"url":"https://captcha.invalid"}}`, wantErr: ErrRiskControl, wantCalls: 1},
		{name: "live challenge", id: "3x5sis96ki85stk", www: unavailable, live: `{"data":{"result":2}}`, wantFallback: ErrWorkUnavailable, wantErr: ErrRiskControl, wantCalls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			client := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				switch r.URL.Path {
				case "/graphql":
					io.WriteString(w, tc.www)
				case "/live_api/profile/feedbyid":
					if got := r.URL.Query().Get("principalId"); got != "3xau" {
						t.Errorf("principalId = %q, want 3xau", got)
					}
					io.WriteString(w, tc.live)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
				}
			})
			result, err := client.FetchWorkWithRaw(context.Background(), WorkRef{ID: tc.id, EID: "3xau"})
			if !errors.Is(err, tc.wantErr) || !errors.Is(result.FallbackCause, tc.wantFallback) {
				t.Fatalf("final error = %v, fallback = %v; want %v, %v", err, result.FallbackCause, tc.wantErr, tc.wantFallback)
			}
			if len(paths) != tc.wantCalls || paths[0] != "/graphql" || (len(paths) == 2 && paths[1] != "/live_api/profile/feedbyid") {
				t.Fatalf("unexpected request sequence: %v", paths)
			}
			if string(result.Raw) != tc.wantRaw {
				t.Fatal("raw did not retain the selected response bytes")
			}
			if err != nil {
				if result.Work != nil || result.Raw != nil || errors.Is(err, tc.wantFallback) && tc.wantFallback != nil {
					t.Fatal("failed result contains content or combines the earlier refusal with the final error")
				}
			} else if result.Work == nil || result.Work.ID != tc.id {
				t.Fatalf("decoded work does not match the selected response: %+v", result.Work)
			}
		})
	}
}

func TestFetchWorkKeepsBothEndpointFailures(t *testing.T) {
	client := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graphql" {
			io.WriteString(w, `{"data":{"visionVideoDetail":{"status":1040,"photo":null}}}`)
			return
		}
		io.WriteString(w, `{"data":{"result":21}}`)
	})
	work, err := client.FetchWork(context.Background(), WorkRef{ID: "3x5sis96ki85stk"})
	if work != nil || !errors.Is(err, ErrWorkUnavailable) || !errors.Is(err, ErrWorkAuthorRequired) {
		t.Fatalf("legacy fetch lost endpoint failures: work=%+v, err=%v", work, err)
	}
}

func TestFetchWorkWithRawStopsOnCanceledContext(t *testing.T) {
	for _, expired := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		want := context.Canceled
		if expired {
			cancel()
			ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			want = context.DeadlineExceeded
		}
		cancel()
		client := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("canceled fetch sent a request to %s", r.URL.Path)
		})
		result, err := client.FetchWorkWithRaw(ctx, WorkRef{ID: "3xabc"})
		if !errors.Is(err, want) || result.FallbackCause != nil || result.Work != nil || result.Raw != nil {
			t.Fatalf("canceled fetch = %+v, %v; want %v without fallback", result, err, want)
		}
	}
}
