package bridge

import (
	"context"
	"fmt"

	"github.com/gen2brain/h265/hevc"
)

// decodeNativeHEVC consumes one MP4 access unit, including its parameter sets.
// The decoder is local to the request: files never share parameter/reference state.
func decodeNativeHEVC(ctx context.Context, nalus [][]byte) (nativeYUVFrame, error) {
	if len(nalus) > 4096 {
		return nativeYUVFrame{}, thumbnailFailure("sample_limit", errNativeThumbnailUnsupported)
	}
	var decoder hevc.Decoder
	decoder.Threads(1)
	decoder.FrameSizeLimit(maxNativePixels)
	defer decoder.Reset()

	var frame nativeYUVFrame
	count := 0
	firstSlices := 0
	consume := func(pictures []*hevc.Picture) error {
		var firstErr error
		for _, picture := range pictures {
			func() {
				defer picture.Release()
				count++
				if count != 1 {
					firstErr = thumbnailFailure("frame_unsupported", fmt.Errorf("%w: multiple HEVC pictures in one sample", errNativeThumbnailUnsupported))
					return
				}
				frame, firstErr = copyNativeHEVCPicture(ctx, picture)
			}()
		}
		return firstErr
	}

	for _, body := range nalus {
		if err := ctx.Err(); err != nil {
			return nativeYUVFrame{}, err
		}
		nal, ok := hevc.ParseNAL(body)
		if !ok {
			return nativeYUVFrame{}, thumbnailFailure("parse_error", errNativeThumbnailUnsupported)
		}
		if nal.LayerID == 0 && nal.Type <= 31 && len(nal.RBSP) > 0 && nal.RBSP[0]&0x80 != 0 {
			firstSlices++
			if firstSlices > 1 {
				return nativeYUVFrame{}, thumbnailFailure("frame_unsupported", fmt.Errorf("%w: multiple HEVC pictures in one sample", errNativeThumbnailUnsupported))
			}
		}
		pictures, err := decoder.DecodeNAL(nal)
		copyErr := consume(pictures)
		if err != nil {
			return nativeYUVFrame{}, thumbnailFailure("decode_error", err)
		}
		if copyErr != nil {
			return nativeYUVFrame{}, copyErr
		}
	}
	if err := ctx.Err(); err != nil {
		return nativeYUVFrame{}, err
	}
	// Even an independently decodable IDR may be held for display reordering.
	if err := consume(decoder.Flush()); err != nil {
		return nativeYUVFrame{}, err
	}
	if count == 0 {
		return nativeYUVFrame{}, thumbnailFailure("frame_unsupported", fmt.Errorf("%w: no HEVC picture", errNativeThumbnailUnsupported))
	}
	return frame, ctx.Err()
}

// The JPEG path deliberately remains 8-bit YUV420. Copy the visible planes
// before Release/Reset; neither the crop nor decoder-owned memory may escape.
func copyNativeHEVCPicture(ctx context.Context, picture *hevc.Picture) (nativeYUVFrame, error) {
	if picture == nil || picture.Corrupt {
		return nativeYUVFrame{}, thumbnailFailure("decode_error", fmt.Errorf("%w: corrupt HEVC picture", errNativeThumbnailUnsupported))
	}
	if picture.BitDepth != 8 || picture.BitDepthC != 8 || picture.ChromaFormat != 1 {
		return nativeYUVFrame{}, thumbnailFailure("format_unsupported", errNativeThumbnailUnsupported)
	}
	if picture.Width <= 0 || picture.Height <= 0 || picture.Width > 8192 || picture.Height > 8192 || int64(picture.Width)*int64(picture.Height) > maxNativePixels {
		return nativeYUVFrame{}, thumbnailFailure("pixel_limit", errNativeThumbnailUnsupported)
	}
	x, y, width, height := picture.CropX, picture.CropY, picture.CropW, picture.CropH
	if width <= 0 || height <= 0 || x < 0 || y < 0 || x > picture.Width-width || y > picture.Height-height || x%2 != 0 || y%2 != 0 {
		return nativeYUVFrame{}, thumbnailFailure("output_invalid", errNativeThumbnailUnsupported)
	}
	cw, ch := (width+1)/2, (height+1)/2
	validPlane := func(plane []byte, stride, px, py, w, h int) bool {
		return stride > 0 && w <= stride && px <= stride-w && h <= len(plane)/stride && py <= len(plane)/stride-h
	}
	if !validPlane(picture.Y, picture.StrideY, x, y, width, height) ||
		!validPlane(picture.Cb, picture.StrideC, x/2, y/2, cw, ch) ||
		!validPlane(picture.Cr, picture.StrideC, x/2, y/2, cw, ch) {
		return nativeYUVFrame{}, thumbnailFailure("output_invalid", errNativeThumbnailUnsupported)
	}
	if err := ctx.Err(); err != nil {
		return nativeYUVFrame{}, err
	}
	buffer := make([]byte, width*height+2*cw*ch)
	frame := nativeYUVFrame{
		width: width, height: height, strideY: width, strideC: cw,
		y: buffer[:width*height], cb: buffer[width*height : width*height+cw*ch], cr: buffer[width*height+cw*ch:],
		matrix: uint(picture.ColorMatrix), fullRange: picture.FullRange,
	}
	if frame.matrix == 2 {
		frame.matrix = 5 // Unspecified: the same default matrix policy as the preflight.
	}
	copyPlane := func(dst, src []byte, stride, px, py, w, h int) error {
		for row := 0; row < h; row++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			start := (py+row)*stride + px
			copy(dst[row*w:(row+1)*w], src[start:start+w])
		}
		return nil
	}
	if err := copyPlane(frame.y, picture.Y, picture.StrideY, x, y, width, height); err != nil {
		return nativeYUVFrame{}, err
	}
	if err := copyPlane(frame.cb, picture.Cb, picture.StrideC, x/2, y/2, cw, ch); err != nil {
		return nativeYUVFrame{}, err
	}
	if err := copyPlane(frame.cr, picture.Cr, picture.StrideC, x/2, y/2, cw, ch); err != nil {
		return nativeYUVFrame{}, err
	}
	return frame, nil
}
