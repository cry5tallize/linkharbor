# Thumbnail video fixtures

The initial three tiny, silent videos contain a solid blue frame. The additional
HEVC fixtures contain 12 generated test-pattern frames with display reordering,
cropping, multiple slices/WPP, or 10-bit pixels. None are downloaded user media.
Tests decode them using Go without requiring FFmpeg.

The AVC multislice fixture uses a 12-frame x264 High stream with four slices.
The AVC crop fixture adds left=8, top=4 SPS cropping (visible size 312x176).

Reproduce with FFmpeg (libx264 and libx265 enabled), from the repository root:

```powershell
ffmpeg -f lavfi -i 'color=c=0x4f6bff:s=160x96:r=1' -frames:v 1 -c:v libx264 -threads 1 -pix_fmt yuv420p -colorspace bt709 -color_primaries bt709 -color_trc bt709 -y internal/bridge/testdata/thumbnail-h264.mp4
ffmpeg -f lavfi -i 'color=c=0x4f6bff:s=160x96:r=1' -frames:v 1 -c:v libx265 -threads 1 -x265-params 'pools=none:frame-threads=1:log-level=error' -pix_fmt yuv420p -colorspace bt709 -color_primaries bt709 -color_trc bt709 -y internal/bridge/testdata/thumbnail-hevc.mp4
ffmpeg -i internal/bridge/testdata/thumbnail-h264.mp4 -c copy -movflags frag_keyframe+empty_moov -y internal/bridge/testdata/thumbnail-fragmented.mp4
ffmpeg -filter_threads 1 -f lavfi -i 'testsrc2=size=320x180:rate=24' -frames:v 12 -c:v libx264 -preset fast -threads 1 -pix_fmt yuv420p -g 12 -bf 3 -x264-params 'aud=1:keyint=12:min-keyint=12:scenecut=0:slices=4' -colorspace bt709 -color_primaries bt709 -color_trc bt709 -y internal/bridge/testdata/thumbnail-avc-multislice.mp4
ffmpeg -i internal/bridge/testdata/thumbnail-avc-multislice.mp4 -c copy -bsf:v 'h264_metadata=crop_left=8:crop_top=4' -y internal/bridge/testdata/thumbnail-avc-crop.mp4
ffmpeg -filter_threads 1 -f lavfi -i 'testsrc2=size=318x178:rate=24' -frames:v 12 -c:v libx265 -preset fast -threads 1 -pix_fmt yuv420p -g 12 -bf 3 -x265-params 'pools=none:frame-threads=1:log-level=error:keyint=12:min-keyint=12:scenecut=0' -colorspace bt709 -color_primaries bt709 -color_trc bt709 -tag:v hvc1 -y internal/bridge/testdata/thumbnail-hevc-crop.mp4
ffmpeg -i internal/bridge/testdata/thumbnail-hevc-crop.mp4 -c copy -tag:v hvc1 -movflags frag_keyframe+empty_moov -y internal/bridge/testdata/thumbnail-hevc-fragmented.mp4
ffmpeg -filter_threads 1 -f lavfi -i 'testsrc2=size=640x360:rate=24' -frames:v 12 -c:v libx265 -preset fast -threads 1 -pix_fmt yuv420p -g 12 -bf 3 -x265-params 'pools=2:frame-threads=1:log-level=error:keyint=12:min-keyint=12:scenecut=0:wpp=1:slices=3' -colorspace bt709 -color_primaries bt709 -color_trc bt709 -tag:v hvc1 -y internal/bridge/testdata/thumbnail-hevc-multislice.mp4
ffmpeg -filter_threads 1 -f lavfi -i 'testsrc2=size=320x180:rate=24' -frames:v 12 -c:v libx265 -preset fast -threads 1 -pix_fmt yuv420p10le -g 12 -bf 3 -x265-params 'pools=none:frame-threads=1:log-level=error:keyint=12:min-keyint=12:scenecut=0' -colorspace bt709 -color_primaries bt709 -color_trc bt709 -tag:v hvc1 -y internal/bridge/testdata/thumbnail-hevc-10bit.mp4
```

The crop fixture's first visible frame, decoded by FFmpeg to planar yuv420p,
has SHA-256 `05b0916c52d6b50194e28fbd7a11aba80ec61c09145648e1dd4e5874e1daa88b`.
The 10-bit fixture verifies fallback; it is not an enabled native JPEG format.
