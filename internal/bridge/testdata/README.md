# Thumbnail video fixtures

These three tiny, silent videos are generated test material (a solid blue frame),
not downloaded user media. Tests decode them using Go without requiring FFmpeg.

Reproduce with FFmpeg (libx264 and libx265 enabled), from the repository root:

```powershell
ffmpeg -f lavfi -i 'color=c=0x4f6bff:s=160x96:r=1' -frames:v 1 -c:v libx264 -threads 1 -pix_fmt yuv420p -colorspace bt709 -color_primaries bt709 -color_trc bt709 -y internal/bridge/testdata/thumbnail-h264.mp4
ffmpeg -f lavfi -i 'color=c=0x4f6bff:s=160x96:r=1' -frames:v 1 -c:v libx265 -threads 1 -x265-params 'pools=none:frame-threads=1:log-level=error' -pix_fmt yuv420p -colorspace bt709 -color_primaries bt709 -color_trc bt709 -y internal/bridge/testdata/thumbnail-hevc.mp4
ffmpeg -i internal/bridge/testdata/thumbnail-h264.mp4 -c copy -movflags frag_keyframe+empty_moov -y internal/bridge/testdata/thumbnail-fragmented.mp4
```
