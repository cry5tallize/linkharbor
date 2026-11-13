package bridge

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/Eyevinn/mp4ff/mp4"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeContainerColorOverridesAndRejectsHDR(t *testing.T) {
	entry := &mp4.VisualSampleEntryBox{Children: []mp4.Box{&mp4.ColrBox{ColorType: "nclx", MatrixCoefficients: 1, FullRangeFlag: true}}}
	f, err := nativeContainerColor(nativeYUVFrame{matrix: 5}, entry)
	if err != nil || f.matrix != 1 || !f.fullRange {
		t.Fatalf("container color lost: %+v %v", f, err)
	}
	entry.Children = []mp4.Box{&mp4.ColrBox{ColorType: "nclx", MatrixCoefficients: 9, TransferCharacteristics: 16}}
	if _, err := nativeContainerColor(f, entry); thumbnailFallbackReason(err) != "color_unsupported" {
		t.Fatalf("HDR accepted: %v", err)
	}
}

func TestNativeNALUBounds(t *testing.T) {
	for _, sample := range [][]byte{{0, 0, 0, 8, 1}, {0, 0, 0, 0}, {0, 1}} {
		if _, err := boundedNativeNALUs(sample); err == nil {
			t.Fatal("invalid NALU accepted")
		}
	}
	many := bytes.Repeat([]byte{0, 0, 0, 1, 1}, 4097)
	if _, err := boundedNativeNALUs(many); thumbnailFallbackReason(err) != "sample_limit" {
		t.Fatalf("NALU limit: %v", err)
	}
}

func TestNativeThumbnailRealContainers(t *testing.T) {
	for _, name := range []string{"thumbnail-h264.mp4", "thumbnail-hevc.mp4", "thumbnail-fragmented.mp4"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata", name)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			v := &videoThumbnailer{cacheDir: t.TempDir(), providers: []videoThumbnailProvider{&nativeThumbnailProvider{}}, diagnostics: &thumbnailDiagnostics{}}
			body, err := v.frame(context.Background(), path, info)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := jpeg.Decode(bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds().Dx() != 160 || decoded.Bounds().Dy() != 96 {
				t.Fatal(decoded.Bounds())
			}
			r, g, b, _ := decoded.At(80, 48).RGBA()
			if b < 200*257 || b <= r || b <= g {
				t.Fatalf("expected blue image, got %d %d %d", r/257, g/257, b/257)
			}
			stats := v.Diagnostics().Session
			if stats.NativeSuccesses != 1 || stats.Fallbacks != 0 || stats.Recent[0].Codec == "" || stats.Recent[0].TotalDurationMS <= 0 {
				t.Fatalf("native diagnostics: %+v", stats)
			}
			if _, err := v.frame(context.Background(), path, info); err != nil {
				t.Fatal(err)
			}
			if v.Diagnostics().Session.Attempts != 1 {
				t.Fatal("disk cache hit counted as extraction")
			}
		})
	}
}

func TestNativeRejectsMalformedContainerAndHonorsCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.mp4")
	data := make([]byte, 16)
	binary.BigEndian.PutUint32(data, 1)
	copy(data[4:], "moov")
	binary.BigEndian.PutUint64(data[8:], ^uint64(0))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p := &nativeThumbnailProvider{}
	if _, _, err := p.frameWithCodec(context.Background(), path); thumbnailFallbackReason(err) != "parse_error" {
		t.Fatalf("malformed input: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := p.frameWithCodec(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestNativeEncodingBoundsExtremeAspectAndChecksContext(t *testing.T) {
	f := nativeYUVFrame{width: 2, height: 2, strideY: 2, strideC: 1, y: []byte{128, 128, 128, 128}, cb: []byte{128}, cr: []byte{128}, matrix: 1}
	body, err := encodeNativeJPEG(f, nativeDisplayTransform{pixelAspectWidth: ^uint32(0), pixelAspectHeight: 1, rotation: 90})
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(body))
	if err != nil || config.Width != 1 || config.Height != 640 {
		t.Fatalf("bounded output: %+v, %v", config, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := encodeNativeJPEGContext(ctx, f, nativeDisplayTransform{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("encode cancellation: %v", err)
	}
	f.strideY = int(^uint(0) >> 1)
	if _, err := encodeNativeJPEG(f, nativeDisplayTransform{}); err == nil {
		t.Fatal("overflowing plane stride accepted")
	}
}

func TestNativeMatrix2020UsesDistinctCoefficients(t *testing.T) {
	r709, g709, b709 := nativeYCbCrToRGB(128, 40, 40, 1)
	r2020, g2020, b2020 := nativeYCbCrToRGB(128, 40, 40, 9)
	if r709 == r2020 || g709 == g2020 || b709 == b2020 {
		t.Fatalf("color matrices collapsed: %v %v %v / %v %v %v", r709, g709, b709, r2020, g2020, b2020)
	}
}

func TestThumbnailDurationUsesMonotonicClock(t *testing.T) {
	a := (thumbnailTrace{atMS: 1, started: time.Now(), status: "failed"}).attempt()
	if a.TotalDurationMS < 0 || a.TotalDurationMS > 1000 {
		t.Fatalf("duration depends on wall timestamp: %v", a.TotalDurationMS)
	}
}

func TestNativeDisplayTransformRotation(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	source.SetRGBA(1, 0, color.RGBA{B: 255, A: 255})

	rotated := nativeApplyDisplayTransform(source, nativeDisplayTransform{pixelAspectWidth: 1, pixelAspectHeight: 1, rotation: 90})
	if rotated.Bounds().Dx() != 1 || rotated.Bounds().Dy() != 2 {
		t.Fatalf("rotated bounds = %v", rotated.Bounds())
	}
	if got := rotated.RGBAAt(0, 0); got.R != 255 || got.B != 0 {
		t.Fatalf("top pixel = %#v", got)
	}
	if got := rotated.RGBAAt(0, 1); got.B != 255 || got.R != 0 {
		t.Fatalf("bottom pixel = %#v", got)
	}
}

func TestNativeDisplayTransformPixelAspect(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	stretched := nativeApplyDisplayTransform(source, nativeDisplayTransform{pixelAspectWidth: 2, pixelAspectHeight: 1})
	if stretched.Bounds().Dx() != 4 || stretched.Bounds().Dy() != 1 {
		t.Fatalf("stretched bounds = %v", stretched.Bounds())
	}
}

func TestNativeRotation(t *testing.T) {
	unit := int32(0x10000)
	cases := []struct {
		name   string
		matrix [9]int32
		want   int
	}{
		{name: "identity", matrix: [9]int32{unit, 0, 0, 0, unit, 0, 0, 0, 0x40000000}, want: 0},
		{name: "clockwise", matrix: [9]int32{0, unit, 0, -unit, 0, 0, 0, 0, 0x40000000}, want: 90},
		{name: "half", matrix: [9]int32{-unit, 0, 0, 0, -unit, 0, 0, 0, 0x40000000}, want: 180},
		{name: "counterclockwise", matrix: [9]int32{0, -unit, 0, unit, 0, 0, 0, 0, 0x40000000}, want: 270},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := nativeRotation(test.matrix); got != test.want {
				t.Fatalf("rotation = %d, want %d", got, test.want)
			}
		})
	}
}
