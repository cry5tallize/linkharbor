package bridge

import (
	"context"
	"errors"
	"fmt"

	avc "github.com/cry5tallize/goavc"
	"github.com/cry5tallize/goavc/decoder"
)

// The MP4 reader already supplies one complete AU. Keep each decoder local to
// the request and copy its output before releasing frames and reference state.
func decodeNativeAVC(ctx context.Context, nalus [][]byte) (nativeYUVFrame, error) {
	if err := ctx.Err(); err != nil {
		return nativeYUVFrame{}, err
	}
	cfg := avc.DefaultDecoderConfig()
	cfg.Threads = 1
	cfg.MaxWidth, cfg.MaxHeight = 8192, 8192
	cfg.MaxFrameSize = maxNativePixels * 3 / 2
	cfg.MaxNALSize = maxNativeSampleBytes
	d, err := decoder.New(cfg)
	if err != nil {
		return nativeYUVFrame{}, nativeAVCError(err)
	}
	defer d.Close()
	var input []byte
	for _, n := range nalus {
		input = append(input, 0, 0, 0, 1)
		input = append(input, n...)
	}
	if err := d.SendPacket(avc.Packet{Data: input}); err != nil {
		return nativeYUVFrame{}, nativeAVCError(err)
	}
	if err := ctx.Err(); err != nil {
		return nativeYUVFrame{}, err
	}
	if err := d.Flush(); err != nil {
		return nativeYUVFrame{}, nativeAVCError(err)
	}
	var result nativeYUVFrame
	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return nativeYUVFrame{}, err
		}
		f, err := d.ReceiveFrame()
		if errors.Is(err, avc.ErrEOF) {
			break
		}
		if err != nil {
			return nativeYUVFrame{}, nativeAVCError(err)
		}
		count++
		if count != 1 {
			f.Release()
			return nativeYUVFrame{}, thumbnailFailure("frame_unsupported", errNativeThumbnailUnsupported)
		}
		result, err = copyNativeAVCFrame(f)
		f.Release()
		if err != nil {
			return nativeYUVFrame{}, err
		}
	}
	if count == 0 {
		return nativeYUVFrame{}, thumbnailFailure("frame_unsupported", fmt.Errorf("%w: no AVC picture", errNativeThumbnailUnsupported))
	}
	return result, ctx.Err()
}

func copyNativeAVCFrame(f *avc.Frame) (nativeYUVFrame, error) {
	if f.Format != avc.YUV420P {
		return nativeYUVFrame{}, thumbnailFailure("format_unsupported", errNativeThumbnailUnsupported)
	}
	if err := f.Validate(); err != nil {
		return nativeYUVFrame{}, thumbnailFailure("output_invalid", err)
	}
	if int64(f.Width)*int64(f.Height) > maxNativePixels {
		return nativeYUVFrame{}, thumbnailFailure("pixel_limit", errNativeThumbnailUnsupported)
	}
	f = f.Clone()
	return nativeYUVFrame{width: f.Width, height: f.Height, strideY: f.Planes[0].Stride, strideC: f.Planes[1].Stride,
		y: f.Planes[0].Data, cb: f.Planes[1].Data, cr: f.Planes[2].Data}, nil
}

func nativeAVCError(err error) error {
	reason := "decode_error"
	if errors.Is(err, avc.ErrResourceLimit) {
		reason = "sample_limit"
	} else if errors.Is(err, avc.ErrUnsupported) {
		reason = "frame_unsupported"
	}
	return thumbnailFailure(reason, err)
}
