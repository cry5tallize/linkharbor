package douyin

import (
	"encoding/json"
	"testing"
)

func TestImagePostDecode(t *testing.T) {
	data := []byte(`{
		"aweme_detail": {
			"aweme_id": "1",
			"aweme_type": 68,
			"media_type": 42,
			"duration": 0,
			"images": [
				{
					"uri": "img-1",
					"url_list": ["https://img/1.jpg"],
					"download_url_list": ["https://img/1-dl.jpg"],
					"width": 1080,
					"height": 1920,
					"clip_type": 5,
					"live_photo_type": 1,
					"resolution_log_param": {
						"image_publish_width": 1080,
						"image_publish_height": 1920,
						"video_publish_width": 1080,
						"video_publish_height": 1920
					},
					"video": {
						"play_addr": {"url_list": ["https://video/1.mp4"]},
						"is_bytevc1": 1,
						"play_addr_lowbr": {"url_list": ["https://video/low.mp4"]}
					}
				},
				{
					"uri": "img-2",
					"url_list": ["https://img/2.jpg"],
					"download_url_list": ["https://img/2-dl.jpg"],
					"clip_type": 2,
					"live_photo_type": 0,
					"resolution_log_param": {
						"image_publish_width": 1152,
						"image_publish_height": 2048
					}
				}
			],
			"image_album_music_info": {"begin_time": 1100, "end_time": 60004, "volume": 100},
			"image_comment": {"comment_highlight_text": "hint"},
			"image_crop_ctrl": 0
		},
		"status_code": 0
	}`)

	var detail WorkDetail
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	a := detail.AwemeDetail
	if a == nil {
		t.Fatal("aweme_detail is nil")
	}
	if a.AwemeType.Int64() != 68 || a.MediaType.Int64() != 42 {
		t.Fatalf("aweme_type/media_type = %d/%d", a.AwemeType, a.MediaType)
	}
	if len(a.Images) != 2 {
		t.Fatalf("images = %d", len(a.Images))
	}

	img := a.Images[0]
	if img.URI != "img-1" || img.URLList[0] != "https://img/1.jpg" {
		t.Fatalf("unexpected image base fields: %+v", img.Image)
	}
	if img.Width.Int64() != 1080 || img.Height.Int64() != 1920 {
		t.Fatalf("unexpected image size: %+v", img.Image)
	}
	if img.ClipType.Int64() != 5 || img.LivePhotoType.Int64() != 1 {
		t.Fatalf("unexpected image flags: %+v", img)
	}
	if len(img.DownloadURLList) != 1 || img.DownloadURLList[0] != "https://img/1-dl.jpg" {
		t.Fatalf("unexpected download_url_list: %+v", img.DownloadURLList)
	}
	if img.ResolutionLogParam.ImagePublishWidth.Int64() != 1080 ||
		img.ResolutionLogParam.ImagePublishHeight.Int64() != 1920 {
		t.Fatalf("unexpected resolution_log_param: %+v", img.ResolutionLogParam)
	}
	if img.Video == nil || img.Video.PlayAddr == nil ||
		img.Video.PlayAddr.URLList[0] != "https://video/1.mp4" {
		t.Fatalf("unexpected live-photo video: %+v", img.Video)
	}
	if img.Video.IsByteVC1.Int64() != 1 || img.Video.PlayAddrLowBR == nil {
		t.Fatalf("unexpected video flags: %+v", img.Video)
	}

	if a.Images[1].Video != nil {
		t.Fatalf("second image should not have video: %+v", a.Images[1].Video)
	}
	if a.ImageAlbumMusicInfo == nil ||
		a.ImageAlbumMusicInfo.BeginTime.Int64() != 1100 ||
		a.ImageAlbumMusicInfo.EndTime.Int64() != 60004 ||
		a.ImageAlbumMusicInfo.Volume.Int64() != 100 {
		t.Fatalf("unexpected image_album_music_info: %+v", a.ImageAlbumMusicInfo)
	}
	if a.ImageComment == nil || a.ImageComment.CommentHighlightText != "hint" {
		t.Fatalf("unexpected image_comment: %+v", a.ImageComment)
	}
	if a.ImageCropCtrl.Int64() != 0 {
		t.Fatalf("unexpected image_crop_ctrl: %d", a.ImageCropCtrl)
	}
}
