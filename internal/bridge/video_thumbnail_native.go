package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"sync"

	h264decoder "github.com/Eyevinn/hi264/pkg/decoder"
	h264frame "github.com/Eyevinn/hi264/pkg/frame"
	hi265decoder "github.com/Eyevinn/hi265/pkg/decoder"
	hi265frame "github.com/Eyevinn/hi265/pkg/frame"
	"github.com/Eyevinn/mp4ff/avc"
	"github.com/Eyevinn/mp4ff/hevc"
	"github.com/Eyevinn/mp4ff/mp4"
	xdraw "golang.org/x/image/draw"
)

var errNativeThumbnailUnsupported = errors.New("native thumbnail unsupported")

const (
	maxNativeSampleBytes = 64 << 20
	maxNativePixels      = 50_000_000
)

type nativeThumbnailProvider struct {
	mu    sync.Mutex
	codec string
}

func (p *nativeThumbnailProvider) name() string {
	return "pure_go"
}

func (p *nativeThumbnailProvider) lastCodec() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.codec
}

func (p *nativeThumbnailProvider) setCodec(codec string) {
	p.mu.Lock()
	p.codec = codec
	p.mu.Unlock()
}

type nativeCodec uint8

const (
	nativeCodecH264 nativeCodec = iota + 1
	nativeCodecHEVC
)

func nativeCodecName(codec nativeCodec) string {
	switch codec {
	case nativeCodecH264:
		return "h264"
	case nativeCodecHEVC:
		return "hevc"
	default:
		return "unknown"
	}
}

type nativeVideoTrack struct {
	track   *mp4.TrakBox
	codec   nativeCodec
	params  [][]byte
	trackID uint32
	display nativeDisplayTransform
}

type nativeDisplayTransform struct {
	pixelAspectWidth  uint32
	pixelAspectHeight uint32
	rotation          int
}

func nativeDisplayFor(track *mp4.TrakBox, entry *mp4.VisualSampleEntryBox) nativeDisplayTransform {
	display := nativeDisplayTransform{pixelAspectWidth: 1, pixelAspectHeight: 1}
	if entry.Pasp != nil && entry.Pasp.HSpacing > 0 && entry.Pasp.VSpacing > 0 {
		display.pixelAspectWidth = entry.Pasp.HSpacing
		display.pixelAspectHeight = entry.Pasp.VSpacing
	}
	if track.Tkhd != nil {
		display.rotation = nativeRotation(track.Tkhd.Matrix)
	}
	return display
}

func nativeRotation(matrix [9]int32) int {
	const unit = int32(0x10000)
	switch {
	case matrix[0] == 0 && matrix[1] == unit && matrix[3] == -unit && matrix[4] == 0:
		return 90
	case matrix[0] == -unit && matrix[1] == 0 && matrix[3] == 0 && matrix[4] == -unit:
		return 180
	case matrix[0] == 0 && matrix[1] == -unit && matrix[3] == unit && matrix[4] == 0:
		return 270
	default:
		return 0
	}
}

type nativeYUVFrame struct {
	width, height    int
	strideY, strideC int
	y, cb, cr        []byte
	matrix           uint
	fullRange        bool
}

func (p *nativeThumbnailProvider) frame(ctx context.Context, path string, _ os.FileInfo) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.setCodec("")
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	parsed, err := mp4.DecodeFile(file, mp4.WithDecodeMode(mp4.DecModeLazyMdat))
	if err != nil {
		return nil, fmt.Errorf("decode mp4: %w", err)
	}
	if parsed.Moov == nil {
		return nil, fmt.Errorf("%w: no moov box", errNativeThumbnailUnsupported)
	}
	track, err := findNativeVideoTrack(parsed)
	if err != nil {
		return nil, err
	}
	p.setCodec(nativeCodecName(track.codec))
	var decoded nativeYUVFrame
	if samples := track.track.GetNrSamples(); samples > 0 {
		decoded, err = decodeProgressiveNative(ctx, parsed, file, track, samples)
	} else if len(parsed.Segments) > 0 {
		decoded, err = decodeFragmentedNative(ctx, parsed, file, track)
	} else {
		err = fmt.Errorf("%w: no video samples", errNativeThumbnailUnsupported)
	}
	if err != nil {
		return nil, err
	}
	return encodeNativeJPEG(decoded, track.display)
}

func findNativeVideoTrack(file *mp4.File) (*nativeVideoTrack, error) {
	for _, track := range file.Moov.Traks {
		if track.Mdia == nil || track.Mdia.Hdlr == nil || track.Mdia.Hdlr.HandlerType != "vide" {
			continue
		}
		if track.Tkhd == nil || track.Mdia.Minf == nil || track.Mdia.Minf.Stbl == nil || track.Mdia.Minf.Stbl.Stsd == nil {
			return nil, fmt.Errorf("%w: video track metadata is incomplete", errNativeThumbnailUnsupported)
		}
		stsd := track.Mdia.Minf.Stbl.Stsd
		if stsd.AvcX != nil && stsd.AvcX.AvcC != nil {
			params := make([][]byte, 0, len(stsd.AvcX.AvcC.SPSnalus)+len(stsd.AvcX.AvcC.PPSnalus))
			params = append(params, stsd.AvcX.AvcC.SPSnalus...)
			params = append(params, stsd.AvcX.AvcC.PPSnalus...)
			if len(params) == 0 {
				return nil, fmt.Errorf("%w: empty avcC", errNativeThumbnailUnsupported)
			}
			return &nativeVideoTrack{track: track, codec: nativeCodecH264, params: params, trackID: track.Tkhd.TrackID, display: nativeDisplayFor(track, stsd.AvcX)}, nil
		}
		if stsd.HvcX != nil && stsd.HvcX.HvcC != nil {
			var params [][]byte
			for _, kind := range []hevc.NaluType{hevc.NALU_VPS, hevc.NALU_SPS, hevc.NALU_PPS} {
				params = append(params, stsd.HvcX.HvcC.GetNalusForType(kind)...)
			}
			if len(params) == 0 {
				return nil, fmt.Errorf("%w: empty hvcC", errNativeThumbnailUnsupported)
			}
			return &nativeVideoTrack{track: track, codec: nativeCodecHEVC, params: params, trackID: track.Tkhd.TrackID, display: nativeDisplayFor(track, stsd.HvcX)}, nil
		}
		return nil, fmt.Errorf("%w: unsupported video sample entry", errNativeThumbnailUnsupported)
	}
	return nil, fmt.Errorf("%w: no video track", errNativeThumbnailUnsupported)
}

func decodeProgressiveNative(ctx context.Context, file *mp4.File, input io.ReadSeeker, track *nativeVideoTrack, sampleCount uint32) (nativeYUVFrame, error) {
	sampleNr := nativeProgressiveSyncSample(track.track, sampleCount)
	if err := ctx.Err(); err != nil {
		return nativeYUVFrame{}, err
	}
	ranges, err := track.track.GetRangesForSampleInterval(sampleNr, sampleNr)
	if err != nil {
		return nativeYUVFrame{}, fmt.Errorf("get sample %d range: %w", sampleNr, err)
	}
	var sampleSize uint64
	for _, dataRange := range ranges {
		sampleSize += uint64(dataRange.Size)
		if sampleSize > maxNativeSampleBytes {
			return nativeYUVFrame{}, fmt.Errorf("%w: sample exceeds limit", errNativeThumbnailUnsupported)
		}
	}
	var sample bytes.Buffer
	for _, dataRange := range ranges {
		data, err := file.Mdat.ReadData(int64(dataRange.Offset), int64(dataRange.Size), input)
		if err != nil {
			return nativeYUVFrame{}, fmt.Errorf("read sample %d: %w", sampleNr, err)
		}
		if _, err := sample.Write(data); err != nil {
			return nativeYUVFrame{}, err
		}
	}
	return decodeNativeSample(track.codec, track.params, sample.Bytes())
}

func nativeProgressiveSyncSample(track *mp4.TrakBox, sampleCount uint32) uint32 {
	target := sampleCount / 2
	if target == 0 {
		target = 1
	}
	stss := track.Mdia.Minf.Stbl.Stss
	if stss == nil || len(stss.SampleNumber) == 0 {
		return target
	}
	best := stss.SampleNumber[0]
	bestDistance := absSampleDistance(best, target)
	for _, sampleNr := range stss.SampleNumber[1:] {
		if distance := absSampleDistance(sampleNr, target); distance < bestDistance {
			best, bestDistance = sampleNr, distance
		}
	}
	return best
}

func absSampleDistance(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}

func decodeFragmentedNative(ctx context.Context, file *mp4.File, input io.ReaderAt, track *nativeVideoTrack) (nativeYUVFrame, error) {
	if track.track.Tkhd == nil {
		return nativeYUVFrame{}, fmt.Errorf("%w: video track has no tkhd", errNativeThumbnailUnsupported)
	}
	var trex *mp4.TrexBox
	if file.Moov.Mvex != nil {
		trex, _ = file.Moov.Mvex.GetTrex(track.trackID)
	}
	for _, segment := range file.Segments {
		for _, fragment := range segment.Fragments {
			for _, traf := range fragment.Moof.Trafs {
				if traf.Tfhd.TrackID != track.trackID {
					continue
				}
				for _, trun := range traf.Truns {
					trun.AddSampleDefaultValues(traf.Tfhd, trex)
					baseOffset := fragment.Moof.StartPos
					if traf.Tfhd.HasBaseDataOffset() {
						baseOffset = traf.Tfhd.BaseDataOffset
					}
					if trun.HasDataOffset() {
						baseOffset = uint64(int64(baseOffset) + int64(trun.DataOffset))
					}
					sampleOffset := uint64(0)
					for _, sample := range trun.Samples {
						if err := ctx.Err(); err != nil {
							return nativeYUVFrame{}, err
						}
						if sample.IsSync() {
							if sample.Size > maxNativeSampleBytes {
								return nativeYUVFrame{}, fmt.Errorf("%w: sample exceeds limit", errNativeThumbnailUnsupported)
							}
							data := make([]byte, sample.Size)
							if _, err := input.ReadAt(data, int64(baseOffset+sampleOffset)); err != nil {
								return nativeYUVFrame{}, fmt.Errorf("read fragment sample: %w", err)
							}
							return decodeNativeSample(track.codec, track.params, data)
						}
						sampleOffset += uint64(sample.Size)
					}
				}
			}
		}
	}
	return nativeYUVFrame{}, fmt.Errorf("%w: no sync sample", errNativeThumbnailUnsupported)
}

func decodeNativeSample(codec nativeCodec, params [][]byte, sample []byte) (decoded nativeYUVFrame, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			decoded = nativeYUVFrame{}
			err = fmt.Errorf("%w: decoder panic: %v", errNativeThumbnailUnsupported, recovered)
		}
	}()
	nalus, err := avc.GetNalusFromSample(sample)
	if err != nil {
		return nativeYUVFrame{}, fmt.Errorf("split sample NALUs: %w", err)
	}
	nalus = append(append([][]byte{}, params...), nalus...)
	switch codec {
	case nativeCodecH264:
		decoded, err := h264decoder.New().DecodeNALUs(nalus)
		if err != nil {
			return nativeYUVFrame{}, fmt.Errorf("decode H.264: %w", err)
		}
		return nativeYUVFrameFromH264(decoded), nil
	case nativeCodecHEVC:
		decoded, err := hi265decoder.New().DecodeNALUs(nalus)
		if err != nil {
			return nativeYUVFrame{}, fmt.Errorf("decode H.265: %w", err)
		}
		if len(decoded) == 0 {
			return nativeYUVFrame{}, fmt.Errorf("decode H.265: no frame")
		}
		return nativeYUVFrameFromHEVC(decoded[0]), nil
	default:
		return nativeYUVFrame{}, fmt.Errorf("%w: unknown codec", errNativeThumbnailUnsupported)
	}
}

func nativeYUVFrameFromH264(frame *h264frame.Frame) nativeYUVFrame {
	return nativeYUVFrame{
		width: frame.Width, height: frame.Height, strideY: frame.StrideY, strideC: frame.StrideC,
		y: frame.Y, cb: frame.Cb, cr: frame.Cr, matrix: frame.MatrixCoefficients, fullRange: frame.VideoFullRangeFlag,
	}
}

func nativeYUVFrameFromHEVC(frame *hi265frame.Frame) nativeYUVFrame {
	return nativeYUVFrame{
		width: frame.Width, height: frame.Height, strideY: frame.StrideY, strideC: frame.StrideC,
		y: frame.Y, cb: frame.Cb, cr: frame.Cr, matrix: 5,
	}
}

func encodeNativeJPEG(frame nativeYUVFrame, display nativeDisplayTransform) ([]byte, error) {
	if frame.width <= 0 || frame.height <= 0 || int64(frame.width)*int64(frame.height) > maxNativePixels || frame.strideY < frame.width || frame.strideC < (frame.width+1)/2 {
		return nil, fmt.Errorf("invalid decoded frame dimensions")
	}
	if len(frame.y) < frame.strideY*frame.height || len(frame.cb) < frame.strideC*((frame.height+1)/2) || len(frame.cr) < frame.strideC*((frame.height+1)/2) {
		return nil, fmt.Errorf("invalid decoded frame planes")
	}
	picture := image.NewRGBA(image.Rect(0, 0, frame.width, frame.height))
	for y := 0; y < frame.height; y++ {
		for x := 0; x < frame.width; x++ {
			luma := float64(frame.y[y*frame.strideY+x])
			cb := float64(frame.cb[(y/2)*frame.strideC+x/2]) - 128
			cr := float64(frame.cr[(y/2)*frame.strideC+x/2]) - 128
			if !frame.fullRange {
				luma = (luma - 16) * 255 / 219
				cb *= 255 / 224
				cr *= 255 / 224
			}
			r, g, b := nativeYCbCrToRGB(luma, cb, cr, frame.matrix)
			picture.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	picture = nativeApplyDisplayTransform(picture, display)
	if max(picture.Bounds().Dx(), picture.Bounds().Dy()) > 640 {
		width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
		if width >= height {
			height = max(1, height*640/width)
			width = 640
		} else {
			width = max(1, width*640/height)
			height = 640
		}
		resized := image.NewRGBA(image.Rect(0, 0, width, height))
		xdraw.ApproxBiLinear.Scale(resized, resized.Bounds(), picture, picture.Bounds(), xdraw.Src, nil)
		picture = resized
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, picture, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func nativeApplyDisplayTransform(source *image.RGBA, display nativeDisplayTransform) *image.RGBA {
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	if display.pixelAspectWidth > 0 && display.pixelAspectHeight > 0 && display.pixelAspectWidth != display.pixelAspectHeight {
		if int64(width)*int64(display.pixelAspectWidth) >= int64(height)*int64(display.pixelAspectHeight) {
			width = max(1, int(int64(width)*int64(display.pixelAspectWidth)/int64(display.pixelAspectHeight)))
		} else {
			height = max(1, int(int64(height)*int64(display.pixelAspectHeight)/int64(display.pixelAspectWidth)))
		}
		stretched := image.NewRGBA(image.Rect(0, 0, width, height))
		xdraw.ApproxBiLinear.Scale(stretched, stretched.Bounds(), source, source.Bounds(), xdraw.Src, nil)
		source = stretched
	}
	if display.rotation == 0 {
		return source
	}
	width, height = source.Bounds().Dx(), source.Bounds().Dy()
	if display.rotation == 180 {
		rotated := image.NewRGBA(image.Rect(0, 0, width, height))
		for y := range height {
			for x := range width {
				rotated.SetRGBA(width-1-x, height-1-y, source.RGBAAt(x, y))
			}
		}
		return rotated
	}
	rotated := image.NewRGBA(image.Rect(0, 0, height, width))
	for y := range height {
		for x := range width {
			switch display.rotation {
			case 90:
				rotated.SetRGBA(height-1-y, x, source.RGBAAt(x, y))
			case 270:
				rotated.SetRGBA(y, width-1-x, source.RGBAAt(x, y))
			}
		}
	}
	return rotated
}

func nativeYCbCrToRGB(y, cb, cr float64, matrix uint) (uint8, uint8, uint8) {
	var r, g, b float64
	switch matrix {
	case 1, 9:
		r = y + 1.5748*cr
		g = y - 0.1873*cb - 0.4681*cr
		b = y + 1.8556*cb
	default:
		r = y + 1.402*cr
		g = y - 0.344136*cb - 0.714136*cr
		b = y + 1.772*cb
	}
	return nativeClampByte(r), nativeClampByte(g), nativeClampByte(b)
}

func nativeClampByte(value float64) uint8 {
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}
