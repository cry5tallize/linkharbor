package kuaishou

import (
	"strings"
	"testing"
)

func TestUnavailableSpecificationFallback(t *testing.T) {
	body := []byte(`{"liveStream":{"playUrls":{"h264":{"adaptationSet":{"representation":[{"url":"https://cdn.example/high.flv","bitrate":2000,"qualityType":"HIGH","name":"high","level":50}]}},"hevc":{}}},"isLiving":true}`)
	info, err := ParseLive(body, origin+"/u/test")
	if err != nil {
		t.Fatal(err)
	}
	stream, err := SelectStream(info, SelectionOptions{Codec: "hevc", Quality: QualityBlueRay})
	if err != nil {
		t.Fatal(err)
	}
	if stream.Codec != "h264" || stream.QualityType != "HIGH" || stream.RecordURL != "https://cdn.example/high.flv" || !stream.Fallback || stream.FallbackReason == "" || stream.RequestedCodec != "hevc" || stream.Quality == nil || *stream.Quality != QualityBlueRay || stream.SelectedStream.Quality == nil || *stream.SelectedStream.Quality != QualityHigh {
		t.Fatalf("unexpected fallback: %+v", stream)
	}
	if strings.Contains(stream.FallbackReason, "https://") || len(info.FLVURLList) != 1 || len(info.Warnings) != 1 {
		t.Fatal("fallback leaked URL or changed candidates")
	}
}

func TestPageRateLimitIsNotOffline(t *testing.T) {
	body := []byte(`{"liveroom":{"playList":[{"liveStream":{},"author":{},"isLiving":false,"errorType":{"type":2,"title":"request too fast","content":"private diagnostic"}}]}}`)
	info, err := ParseLive(body, origin+"/u/test")
	if err == nil || !strings.Contains(err.Error(), "request too fast") || strings.Contains(err.Error(), "private diagnostic") || info.IsLive != nil {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if _, err := SelectStream(info, SelectionOptions{}); err == nil {
		t.Fatal("fabricated fallback for a page with no stream data")
	}
}
