// Package douyin adapts the internal Douyin SDK to the shared desktop pipeline.
package douyin

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func urls(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		u, e := url.Parse(v)
		if e != nil || u.Host == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
func firstImage(images ...*dysdk.Image) string {
	for _, image := range images {
		if image != nil {
			if v := urls(image.URLList); len(v) > 0 {
				return v[0]
			}
		}
	}
	return ""
}
func integer(v dysdk.FlexInt64) *int64 {
	n := int64(v)
	if n <= 0 {
		return nil
	}
	return &n
}
func millis(seconds dysdk.FlexInt64) *int64 {
	if seconds <= 0 || int64(seconds) > math.MaxInt64/1000 {
		return nil
	}
	n := int64(seconds) * 1000
	return &n
}
func extension(address string) string {
	u, e := url.Parse(address)
	if e != nil {
		return ""
	}
	v := strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
	switch v {
	case "mp4", "mov", "webm", "jpg", "png", "webp", "avif", "gif":
		return v
	case "jpeg":
		return "jpg"
	}
	return ""
}

func videoStreams(v *dysdk.Video) []content.VideoStream {
	out := []content.VideoStream{}
	if v == nil {
		return out
	}
	add := func(image *dysdk.Image, source, codec, quality string, bitrate int64) {
		if image == nil {
			return
		}
		addresses := urls(image.URLList)
		if len(addresses) == 0 {
			return
		}
		stream := content.VideoStream{CodecGroup: codec, Codec: codec, URL: addresses[0], BackupURLs: addresses[1:], Sources: []content.VideoStreamSource{{Name: source, CodecGroup: codec}}, Extra: map[string]json.RawMessage{}}
		stream.Format = extension(addresses[0])
		stream.QualityType = quality
		stream.Width = integer(image.Width)
		stream.Height = integer(image.Height)
		stream.SizeBytes = integer(image.DataSize)
		if stream.Width == nil {
			stream.Width = integer(v.Width)
		}
		if stream.Height == nil {
			stream.Height = integer(v.Height)
		}
		if v.Duration > 0 {
			d := float64(v.Duration)
			stream.DurationMS = &d
		}
		if bitrate > 0 {
			stream.AverageBitrate = &bitrate
		}
		// Keep distinct renditions even if the server reuses an address.
		out = append(out, stream)
	}
	for i, b := range v.BitRate {
		before := len(out)
		codec := ""
		if b.IsH265 == 1 || b.IsByteVC1 == 1 {
			codec = "hevc"
		}
		add(b.PlayAddr, "bit_rate/"+strconv.Itoa(i), codec, b.GearName, int64(b.BitRate))
		if len(out) > before && b.FPS > 0 {
			fps := float64(b.FPS)
			out[len(out)-1].FPS = &fps
		}
	}
	codec := ""
	if v.IsH265 == 1 || v.IsByteVC1 == 1 {
		codec = "hevc"
	}
	add(v.PlayAddr, "play_addr", codec, "", 0)
	add(v.PlayAddrH264, "play_addr_h264", "h264", "", 0)
	add(v.PlayAddr265, "play_addr_265", "hevc", "", 0)
	add(v.PlayAddrLowBR, "play_addr_lowbr", codec, "", 0)
	add(v.DownloadAddr, "download_addr", codec, "", 0)
	add(v.DownloadSuffixLogoAddr, "download_suffix_logo_addr", codec, "", 0)
	return out
}

func imageVariants(display, download []string, w, h *int64) []content.ImageVariant {
	out := []content.ImageVariant{}
	seen := map[string]bool{}
	for _, group := range []struct {
		name   string
		values []string
	}{{"url_list", display}, {"download_url_list", download}} {
		values := urls(group.values)
		if len(values) == 0 || seen[values[0]] {
			continue
		}
		seen[values[0]] = true
		out = append(out, content.ImageVariant{Index: len(out), Scene: "WebDft", Source: group.name, URL: values[0], BackupURLs: values[1:], Format: extension(values[0]), Width: w, Height: h, Sources: []content.ImageVariantSource{{Scene: "WebDft", Source: group.name}}})
	}
	return out
}

// Note preserves all reported media; it never supplies invented codecs or sizes.
func Note(a *dysdk.Aweme, raw json.RawMessage) (content.Note, []string, error) {
	if a == nil || !site.ValidNoteIDFor(site.Douyin, a.AwemeID.String()) || a.IsAds.Bool() {
		return content.Note{}, nil, errors.New("抖音未返回有效作品")
	}
	n := content.Note{ID: a.AwemeID.String(), Title: strings.TrimSpace(a.ItemTitle), Description: a.Desc, Images: []content.NoteImageInfo{}, Tags: []content.NoteTag{}, MentionedUsers: []content.NoteUser{}, Extra: map[string]json.RawMessage{}, CreatedAtMS: millis(a.CreateTime)}
	if n.Title == "" {
		title := []rune(strings.TrimSpace(a.Desc))
		if len(title) > 80 {
			title = title[:80]
		}
		n.Title = string(title)
	}
	warnings := []string{}
	if a.Author != nil {
		n.User = content.NoteUser{ID: a.Author.SecUID, Nickname: a.Author.Nickname, AvatarURL: firstImage(a.Author.AvatarLarger, a.Author.AvatarMedium, a.Author.AvatarThumb)}
	}
	if !site.ValidDouyinUserID(n.User.ID) {
		n.User.ID = ""
		warnings = append(warnings, "作品缺少有效 sec_uid，无法关联作者主页")
	}
	// Raw presence preserves the distinction between absent and zero statistics.
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	var stats map[string]json.RawMessage
	_ = json.Unmarshal(fields["statistics"], &stats)
	count := func(key string) *int64 {
		b, ok := stats[key]
		if !ok || string(b) == "null" {
			return nil
		}
		var value dysdk.FlexInt64
		if json.Unmarshal(b, &value) != nil {
			return nil
		}
		n := int64(value)
		return &n
	}
	n.Interactions = content.NoteInteractions{Likes: count("digg_count"), Comments: count("comment_count"), Collections: count("collect_count"), Shares: count("share_count")}
	for _, tag := range a.TextExtra {
		if tag.HashtagName != "" {
			n.Tags = append(n.Tags, content.NoteTag{ID: tag.HashtagID.String(), Name: tag.HashtagName, Type: "hashtag"})
		}
		if site.ValidDouyinUserID(tag.SecUID) {
			n.MentionedUsers = append(n.MentionedUsers, content.NoteUser{ID: tag.SecUID})
		}
	}
	for _, key := range []string{"aweme_type", "media_type", "music", "video_tag", "prevent_download", "share_url"} {
		if b := fields[key]; len(b) > 0 {
			n.Extra[key] = b
		}
	}
	if len(a.Images) > 0 {
		n.Type = "normal"
		for i, image := range a.Images {
			variants := imageVariants(image.URLList, image.DownloadURLList, integer(image.Width), integer(image.Height))
			motion := videoStreams(image.Video)
			live := len(motion) > 0
			if len(variants) == 0 {
				return content.Note{}, warnings, errors.New("抖音图集中存在缺少地址的图片，请重解析")
			}
			n.Images = append(n.Images, content.NoteImageInfo{Index: i, FileID: image.URI, Width: integer(image.Width), Height: integer(image.Height), Variants: variants, MotionStreams: motion, LivePhoto: &live})
			n.HasLivePhoto = n.HasLivePhoto || live
			if !live && (image.LivePhotoType > 0 || image.ClipType > 0) {
				warnings = append(warnings, "部分实况图片没有提供动态素材")
			}
		}
	} else {
		streams := videoStreams(a.Video)
		if len(streams) == 0 {
			return content.Note{}, warnings, errors.New("这个抖音作品没有可下载的媒体")
		}
		n.Type = "video"
		n.Video = &content.NoteVideoInfo{VideoID: n.ID, Streams: streams}
		if a.Video.Duration > 0 {
			d := float64(a.Video.Duration) / 1000
			n.Video.Metadata.DurationSec = &d
		}
		n.Video.Metadata.Width = integer(a.Video.Width)
		n.Video.Metadata.Height = integer(a.Video.Height)
		variants := []content.ImageVariant{}
		for _, image := range []*dysdk.Image{a.Video.OriginCover, a.Video.Cover, a.Video.CoverOriginalScale, a.Video.RawCover, a.Video.DynamicCover} {
			if image == nil {
				continue
			}
			v := imageVariants(image.URLList, nil, integer(image.Width), integer(image.Height))
			for _, item := range v {
				item.Index = len(variants)
				variants = append(variants, item)
			}
		}
		if len(variants) > 0 {
			n.Video.CoverVariants = variants
			// Keep the existing optional cover-download and gallery candidates.
			n.Images = append(n.Images, content.NoteImageInfo{Index: 0, Variants: variants})
		}
	}
	return n, warnings, nil
}
