package bridge

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"

	"github.com/Eyevinn/mp4ff/avc"
	"github.com/Eyevinn/mp4ff/hevc"
	"github.com/Eyevinn/mp4ff/mp4"
)

func nativeContainerColor(frame nativeYUVFrame, entry *mp4.VisualSampleEntryBox) (nativeYUVFrame, error) {
	if entry == nil {
		return frame, nil
	}
	for _, child := range entry.Children {
		colr, ok := child.(*mp4.ColrBox)
		if !ok {
			continue
		}
		if colr.ColorType != mp4.ColorTypeOnScreenColors && colr.ColorType != mp4.QuickTimeColorParameters {
			return frame, thumbnailFailure("color_unsupported", errNativeThumbnailUnsupported)
		}
		if colr.TransferCharacteristics == 16 || colr.TransferCharacteristics == 18 {
			return frame, thumbnailFailure("color_unsupported", errNativeThumbnailUnsupported)
		}
		switch colr.MatrixCoefficients {
		case 1, 5, 6, 9:
			frame.matrix = uint(colr.MatrixCoefficients)
		case 2: // Unspecified: retain the codec metadata/default.
		default:
			return frame, thumbnailFailure("color_unsupported", errNativeThumbnailUnsupported)
		}
		if colr.ColorType == mp4.ColorTypeOnScreenColors {
			frame.fullRange = colr.FullRangeFlag
		}
	}
	return frame, nil
}

func boundedNativeNALUs(sample []byte) ([][]byte, error) {
	if len(sample) > maxNativeSampleBytes {
		return nil, thumbnailFailure("sample_limit", errNativeThumbnailUnsupported)
	}
	nalus := make([][]byte, 0, 16)
	for offset := 0; offset < len(sample); {
		if len(nalus) >= 4096 {
			return nil, thumbnailFailure("sample_limit", errNativeThumbnailUnsupported)
		}
		if len(sample)-offset < 4 {
			return nil, thumbnailFailure("parse_error", io.ErrUnexpectedEOF)
		}
		n := uint64(binary.BigEndian.Uint32(sample[offset : offset+4]))
		offset += 4
		if n == 0 || n > uint64(len(sample)-offset) {
			return nil, thumbnailFailure("parse_error", io.ErrUnexpectedEOF)
		}
		nalus = append(nalus, sample[offset:offset+int(n)])
		offset += int(n)
	}
	return nalus, nil
}

// Check box extents before handing metadata to the parser. Lazy mdat alone
// does not bound a malicious moov or a huge number of small boxes.
func validateNativeContainer(ctx context.Context, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	var metadata int64
	var header [16]byte
	for offset, boxes := int64(0), 0; offset < info.Size(); boxes++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if boxes >= 4096 {
			return thumbnailFailure("metadata_limit", errNativeThumbnailUnsupported)
		}
		if _, err := file.ReadAt(header[:8], offset); err != nil {
			return thumbnailFailure("parse_error", err)
		}
		size := uint64(binary.BigEndian.Uint32(header[:4]))
		headerSize := uint64(8)
		if size == 1 {
			if _, err := file.ReadAt(header[8:], offset+8); err != nil {
				return thumbnailFailure("parse_error", err)
			}
			size, headerSize = binary.BigEndian.Uint64(header[8:]), 16
		} else if size == 0 {
			size = uint64(info.Size() - offset)
		}
		if size < headerSize || size > uint64(info.Size()-offset) {
			return thumbnailFailure("parse_error", io.ErrUnexpectedEOF)
		}
		if string(header[4:8]) != "mdat" {
			metadata += int64(size)
			if metadata > 16<<20 {
				return thumbnailFailure("metadata_limit", errNativeThumbnailUnsupported)
			}
		}
		offset += int64(size)
	}
	_, err = file.Seek(0, io.SeekStart)
	return err
}

// Parse every parameter set, including in-band replacements, before invoking
// either decoder. The decoder APIs are synchronous and have no context hook;
// cancellation is checked at their boundaries, never by abandoning a goroutine.
func validateNativeParameters(codec nativeCodec, nalus [][]byte) (uint, bool, error) {
	matrix, fullRange, found := uint(5), false, false
	for _, nalu := range nalus {
		if len(nalu) == 0 {
			continue
		}
		var width, height uint64
		var chroma byte
		var depthLuma, depthChroma uint
		var transfer uint
		switch {
		case codec == nativeCodecH264 && nalu[0]&31 == 7:
			sps, err := avc.ParseSPSNALUnit(nalu, true)
			if err != nil {
				return 0, false, thumbnailFailure("codec_or_parameters", err)
			}
			width, height = uint64(sps.PicWidthInMbsMinus1+1)*16, uint64(sps.PicHeightInMapUnitsMinus1+1)*16
			if !sps.FrameMbsOnlyFlag {
				height *= 2
			}
			chroma, depthLuma, depthChroma = sps.ChromaFormatIDC, sps.BitDepthLumaMinus8, sps.BitDepthChromaMinus8
			matrix, fullRange = 5, false
			if sps.VUI != nil {
				fullRange = sps.VUI.VideoFullRangeFlag
				if sps.VUI.ColourDescriptionFlag {
					matrix, transfer = sps.VUI.MatrixCoefficients, sps.VUI.TransferCharacteristics
				}
			}
		case codec == nativeCodecHEVC && (nalu[0]>>1)&63 == 33:
			sps, err := hevc.ParseSPSNALUnit(nalu)
			if err != nil {
				return 0, false, thumbnailFailure("codec_or_parameters", err)
			}
			width, height = uint64(sps.PicWidthInLumaSamples), uint64(sps.PicHeightInLumaSamples)
			chroma, depthLuma, depthChroma = sps.ChromaFormatIDC, uint(sps.BitDepthLumaMinus8), uint(sps.BitDepthChromaMinus8)
			matrix, fullRange = 5, false
			if sps.VUI != nil {
				fullRange = sps.VUI.VideoFullRangeFlag
				if sps.VUI.ColourDescriptionFlag {
					matrix, transfer = uint(sps.VUI.MatrixCoefficients), uint(sps.VUI.TransferCharacteristics)
				}
			}
		default:
			continue
		}
		found = true
		if width == 0 || height == 0 || width > 8192 || height > 8192 || width*height > maxNativePixels {
			return 0, false, thumbnailFailure("pixel_limit", errNativeThumbnailUnsupported)
		}
		if chroma != 1 || depthLuma != 0 || depthChroma != 0 {
			return 0, false, thumbnailFailure("format_unsupported", errNativeThumbnailUnsupported)
		}
		if transfer == 16 || transfer == 18 {
			return 0, false, thumbnailFailure("color_unsupported", errNativeThumbnailUnsupported)
		}
		switch matrix {
		case 1, 5, 6, 9:
		case 2:
			matrix = 5
		default:
			return 0, false, thumbnailFailure("color_unsupported", errNativeThumbnailUnsupported)
		}
	}
	if !found {
		return 0, false, thumbnailFailure("codec_or_parameters", fmt.Errorf("%w: missing SPS", errNativeThumbnailUnsupported))
	}
	return matrix, fullRange, nil
}

func nativeDisplaySize(width, height int, display nativeDisplayTransform) (int, int) {
	w, h := float64(width), float64(height)
	if display.pixelAspectWidth > 0 && display.pixelAspectHeight > 0 {
		ratio := float64(display.pixelAspectWidth) / float64(display.pixelAspectHeight)
		if ratio >= 1 {
			w *= ratio
		} else {
			h /= ratio
		}
	}
	scale := math.Min(1, 640/math.Max(w, h))
	return max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale)))
}

type nativeFrameImage struct{ frame nativeYUVFrame }

func (p nativeFrameImage) ColorModel() color.Model { return color.RGBAModel }
func (p nativeFrameImage) Bounds() image.Rectangle {
	return image.Rect(0, 0, p.frame.width, p.frame.height)
}
func (p nativeFrameImage) At(x, y int) color.Color {
	f := p.frame
	if !image.Pt(x, y).In(p.Bounds()) {
		return color.RGBA{}
	}
	luma := float64(f.y[y*f.strideY+x])
	cb, cr := float64(f.cb[(y/2)*f.strideC+x/2])-128, float64(f.cr[(y/2)*f.strideC+x/2])-128
	if !f.fullRange {
		luma = (luma - 16) * 255 / 219
		cb *= 255.0 / 224
		cr *= 255.0 / 224
	}
	r, g, b := nativeYCbCrToRGB(luma, cb, cr, f.matrix)
	return color.RGBA{R: r, G: g, B: b, A: 255}
}
