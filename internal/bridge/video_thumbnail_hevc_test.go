package bridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/gen2brain/h265/hevc"
)

func nativeFixtureSample(t *testing.T, name string, expected nativeCodec) ([][]byte, []byte) {
	t.Helper()
	file, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	parsed, err := mp4.DecodeFile(file, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
	if err != nil {
		t.Fatal(err)
	}
	track, err := findNativeVideoTrack(parsed)
	if err != nil || track.codec != expected {
		t.Fatalf("HEVC track: %v", err)
	}
	ranges, err := track.track.GetRangesForSampleInterval(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	var sample []byte
	for _, r := range ranges {
		data, err := parsed.Mdat.ReadData(int64(r.Offset), int64(r.Size), file)
		if err != nil {
			t.Fatal(err)
		}
		sample = append(sample, data...)
	}
	return track.params, sample
}

func TestNativeHEVCContainerVariants(t *testing.T) {
	for _, test := range []struct {
		name          string
		width, height int
	}{
		{"thumbnail-hevc-crop.mp4", 318, 178},
		{"thumbnail-hevc-fragmented.mp4", 318, 178},
		{"thumbnail-hevc-multislice.mp4", 640, 360},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, codec, err := (&nativeThumbnailProvider{}).frameWithCodec(context.Background(), filepath.Join("testdata", test.name))
			if err != nil || codec != "hevc" {
				t.Fatalf("native HEVC: %s %v", codec, err)
			}
			config, err := jpeg.DecodeConfig(bytes.NewReader(body))
			if err != nil || config.Width != test.width || config.Height != test.height {
				t.Fatalf("JPEG dimensions: %+v %v", config, err)
			}
		})
	}
}

func TestNativeHEVCReorderedIDRMatchesReference(t *testing.T) {
	params, sample := nativeFixtureSample(t, "thumbnail-hevc-crop.mp4", nativeCodecHEVC)
	frame, err := decodeNativeSampleContext(context.Background(), nativeCodecHEVC, params, sample)
	if err != nil {
		t.Fatal(err)
	}
	if frame.width != 318 || frame.height != 178 {
		t.Fatalf("visible dimensions: %dx%d", frame.width, frame.height)
	}
	packed := append(append(append([]byte{}, frame.y...), frame.cb...), frame.cr...)
	// FFmpeg first visible frame, planar yuv420p. The decoder's Flush must emit
	// this IDR even though the SPS advertises B-picture display reordering.
	if got := fmt.Sprintf("%x", sha256.Sum256(packed)); got != "05b0916c52d6b50194e28fbd7a11aba80ec61c09145648e1dd4e5874e1daa88b" {
		t.Fatalf("visible YUV differs from FFmpeg: %s", got)
	}
}

func TestNativeHEVCCorruptionAndHighDepthFallBack(t *testing.T) {
	params, sample := nativeFixtureSample(t, "thumbnail-hevc-multislice.mp4", nativeCodecHEVC)
	nalus, err := boundedNativeNALUs(sample)
	if err != nil {
		t.Fatal(err)
	}
	var damaged []byte
	dropped := false
	for _, n := range nalus {
		if !dropped && len(n) > 2 && (n[0]>>1)&63 <= 31 && n[2]&0x80 == 0 {
			dropped = true
			continue
		}
		damaged = binary.BigEndian.AppendUint32(damaged, uint32(len(n)))
		damaged = append(damaged, n...)
	}
	if !dropped {
		t.Fatal("fixture has no continuation slice to remove")
	}
	deepParams, deepSample := nativeFixtureSample(t, "thumbnail-hevc-10bit.mp4", nativeCodecHEVC)
	for _, test := range []struct {
		name   string
		params [][]byte
		sample []byte
		reason string
	}{
		{"corrupt_slice", params, damaged, "decode_error"},
		{"10bit_stays_on_fallback", deepParams, deepSample, "format_unsupported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fallbacks := 0
			v := &videoThumbnailer{cacheDir: t.TempDir(), diagnostics: &thumbnailDiagnostics{}, providers: []videoThumbnailProvider{
				namedThumbnailProvider{"pure_go", func(ctx context.Context, _ string, _ os.FileInfo) ([]byte, error) {
					f, e := decodeNativeSampleContext(ctx, nativeCodecHEVC, test.params, test.sample)
					if e != nil {
						return nil, e
					}
					return encodeNativeJPEG(f, nativeDisplayTransform{})
				}},
				namedThumbnailProvider{"ffmpeg", func(context.Context, string, os.FileInfo) ([]byte, error) {
					fallbacks++
					return testThumbnailJPEG(t), nil
				}},
			}}
			source := filepathForThumbnailTest(t)
			info, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := v.frame(context.Background(), source, info); err != nil {
				t.Fatal(err)
			}
			stats := v.Diagnostics().Session
			if fallbacks != 1 || stats.NativeSuccesses != 0 || stats.FFmpegSuccesses != 1 || stats.Recent[0].FallbackReason != test.reason {
				t.Fatalf("unsafe frame did not fall back correctly: %+v", stats)
			}
		})
	}
}

func TestNativeHEVCRequiresOneCompletePictureAndChecksCancellation(t *testing.T) {
	params, sample := nativeFixtureSample(t, "thumbnail-hevc-crop.mp4", nativeCodecHEVC)
	nalus, err := boundedNativeNALUs(sample)
	if err != nil {
		t.Fatal(err)
	}
	all := append(append([][]byte{}, params...), nalus...)
	for _, test := range []struct {
		name   string
		nalus  [][]byte
		reason string
	}{
		{"no_picture", params, "frame_unsupported"},
		{"malformed_nal", [][]byte{{1}}, "parse_error"},
		{"multiple_pictures", append(append([][]byte{}, all...), nalus...), "frame_unsupported"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodeNativeHEVC(context.Background(), test.nalus); thumbnailFallbackReason(err) != test.reason {
				t.Fatalf("unexpected HEVC outcome: %v", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decodeNativeHEVC(ctx, all); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled decode: %v", err)
	}
}

func hevcPictureForTest() *hevc.Picture {
	p := &hevc.Picture{Width: 8, Height: 8, CropX: 2, CropY: 2, CropW: 4, CropH: 4, ChromaFormat: 1, BitDepth: 8, BitDepthC: 8, StrideY: 8, StrideC: 4, ColorMatrix: 1, Y: make([]byte, 64), Cb: make([]byte, 16), Cr: make([]byte, 16)}
	for i := range p.Y {
		p.Y[i] = byte(i)
	}
	for i := range p.Cb {
		p.Cb[i] = byte(i + 64)
		p.Cr[i] = byte(i + 128)
	}
	return p
}

func TestNativeHEVCCopiesCropOriginAndOwnsPlanes(t *testing.T) {
	p := hevcPictureForTest()
	p.FullRange = true
	f, err := copyNativeHEVCPicture(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if f.width != 4 || f.height != 4 || f.strideY != 4 || f.strideC != 2 || f.y[0] != 18 || f.cb[0] != 69 || f.cr[0] != 133 || f.matrix != 1 || !f.fullRange {
		t.Fatalf("crop origin was lost: %+v", f)
	}
	p.Y[18] = 0
	p.Cb[5] = 0
	p.Cr[5] = 0
	if f.y[0] != 18 || f.cb[0] != 69 || f.cr[0] != 133 {
		t.Fatal("returned planes alias decoder storage")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := copyNativeHEVCPicture(ctx, p); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled copy: %v", err)
	}
}

func TestNativeHEVCRejectsUnsafePictures(t *testing.T) {
	for _, test := range []struct {
		name, reason string
		change       func(*hevc.Picture)
	}{
		{"corrupt", "decode_error", func(p *hevc.Picture) { p.Corrupt = true }},
		{"deep", "format_unsupported", func(p *hevc.Picture) { p.BitDepth = 10 }},
		{"chroma", "format_unsupported", func(p *hevc.Picture) { p.ChromaFormat = 3 }},
		{"pixels", "pixel_limit", func(p *hevc.Picture) { p.Width = 8193 }},
		{"crop", "output_invalid", func(p *hevc.Picture) { p.CropW = 10 }},
		{"unaligned_crop", "output_invalid", func(p *hevc.Picture) { p.CropX = 1 }},
		{"plane", "output_invalid", func(p *hevc.Picture) { p.Cb = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := hevcPictureForTest()
			test.change(p)
			if _, err := copyNativeHEVCPicture(context.Background(), p); thumbnailFallbackReason(err) != test.reason {
				t.Fatalf("unsafe picture accepted: %v", err)
			}
		})
	}
}
