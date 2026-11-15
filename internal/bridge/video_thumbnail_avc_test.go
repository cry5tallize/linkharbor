package bridge

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func TestNativeAVCGoAVCCropAndStrictSlices(t *testing.T) {
	params, sample := nativeFixtureSample(t, "thumbnail-avc-crop.mp4", nativeCodecH264)
	f, err := decodeNativeSampleContext(context.Background(), nativeCodecH264, params, sample)
	if err != nil {
		t.Fatal(err)
	}
	if f.width != 312 || f.height != 176 {
		t.Fatalf("crop: %dx%d", f.width, f.height)
	}
	// Visible samples from FFmpeg, including the nonzero left/top crop origin.
	for _, p := range []struct {
		x, y         int
		luma, cb, cr byte
	}{
		{0, 0, 29, 115, 151}, {41, 17, 60, 102, 132}, {137, 83, 217, 16, 138}, {311, 175, 188, 153, 15},
	} {
		ci := (p.y/2)*f.strideC + p.x/2
		if f.y[p.y*f.strideY+p.x] != p.luma || f.cb[ci] != p.cb || f.cr[ci] != p.cr {
			t.Fatalf("pixel differs at %d,%d", p.x, p.y)
		}
	}
	params, sample = nativeFixtureSample(t, "thumbnail-avc-multislice.mp4", nativeCodecH264)
	nalus, err := boundedNativeNALUs(sample)
	if err != nil {
		t.Fatal(err)
	}
	var damaged []byte
	dropped := false
	for _, n := range nalus {
		if !dropped && len(n) > 1 && n[0]&31 == 5 && n[1]&0x80 == 0 {
			dropped = true
			continue
		}
		damaged = binary.BigEndian.AppendUint32(damaged, uint32(len(n)))
		damaged = append(damaged, n...)
	}
	if !dropped {
		t.Fatal("fixture has no continuation slice")
	}
	if _, err := decodeNativeSampleContext(context.Background(), nativeCodecH264, params, damaged); thumbnailFallbackReason(err) != "decode_error" {
		t.Fatalf("missing slice was not rejected: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decodeNativeSampleContext(ctx, nativeCodecH264, params, sample); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled AVC: %v", err)
	}
}
