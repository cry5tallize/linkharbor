// Package ks adapts the Kuaishou client to this application's note model.
//
// Kuaishou is a second platform behind the same note, snapshot and download
// pipeline. The adapter is a translation layer: it produces the canonical
// content.Note that storage, the download planner and the UI already understand,
// so nothing downstream needs a platform switch.
//
// Scope is works and authors. Live streaming has no counterpart in the current
// pipeline and is deliberately not wired here.
package ks

import (
	"errors"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/cry5tallize/linkharbor/internal/content"
	kssdk "github.com/cry5tallize/linkharbor/internal/platform/ks"
)

// ErrNoMedia reports a parsed work that carries nothing downloadable.
var ErrNoMedia = errors.New("ks: 作品没有可下载内容")

// Kuaishou has no format or container field, so it is read from the URL and
// left empty when the URL does not say. An empty value is honest: the planner
// then falls back to the URL itself and finally to its own default.
var videoContainers = map[string]bool{"mp4": true, "webm": true, "mov": true, "flv": true, "m4v": true}
var imageContainers = map[string]bool{"jpg": true, "jpeg": true, "png": true, "webp": true, "avif": true, "gif": true}

// Note converts one work into the canonical note model and reports what the
// Kuaishou payload could not supply.
//
// The mapping is lossy on purpose. Kuaishou carries no xsec token, no image
// scenes, no LivePhoto and no codec group, so those stay zero instead of being
// invented. Everything the planner needs — media URLs, dimensions, bitrates,
// codecs and quality labels — is carried over unchanged.
func Note(work *kssdk.Work) (content.Note, []string, error) {
	if work == nil {
		return content.Note{}, nil, errors.New("ks: 作品数据为空")
	}
	id := strings.TrimSpace(work.ID)
	if id == "" {
		return content.Note{}, nil, errors.New("ks: 作品缺少 ID")
	}
	warnings := []string{}
	note := content.Note{
		ID: id,
		// Kuaishou's caption is its only text field, and an image set has none
		// at all. It becomes the title because that is what naming templates
		// and the text item read; Description stays empty rather than repeating
		// the same blob twice.
		Title: strings.TrimSpace(work.Caption),
		User: content.NoteUser{
			ID:        strings.TrimSpace(work.Author.ID),
			Nickname:  work.Author.Name,
			AvatarURL: work.Author.Avatar,
		},
	}
	if note.User.ID == "" {
		warnings = append(warnings, "作品作者 ID 缺失，笔记将无法关联作者")
	}
	if work.CreatedAtMS > 0 {
		created := work.CreatedAtMS
		note.CreatedAtMS = &created
	}
	if work.LikeCount > 0 {
		likes := int64(work.LikeCount)
		note.Interactions.Likes = &likes
	}
	if work.CommentCount > 0 {
		comments := int64(work.CommentCount)
		note.Interactions.Comments = &comments
	}
	for _, tag := range work.Tags {
		if strings.TrimSpace(tag.Name) == "" {
			continue
		}
		note.Tags = append(note.Tags, content.NoteTag{Name: tag.Name, Type: tag.Type})
	}

	// Kuaishou reports kind as "video" or "images"; derive it from the payload
	// when the field is missing so a work is never stored as an empty shell.
	kind := strings.ToLower(strings.TrimSpace(work.Kind))
	if kind == "" {
		switch {
		case len(work.Images) > 0:
			kind = "images"
		case work.VideoURL != "" || len(work.Streams) > 0:
			kind = "video"
		}
	}
	switch kind {
	case "video":
		note.Type = "video"
	case "images":
		note.Type = "normal"
	default:
		return content.Note{}, nil, ErrNoMedia
	}

	// Indexes must stay contiguous: the planner addresses images by Index+1 and
	// validates excluded indexes against it, so a skipped entry cannot leave a
	// hole.
	for _, image := range work.Images {
		if strings.TrimSpace(image.URL) == "" {
			warnings = append(warnings, "图集里有一张图片没有地址，已跳过")
			continue
		}
		index := len(note.Images)
		variant := content.ImageVariant{Index: 0, Source: "kuaishou", URL: image.URL, Format: urlFormat(image.URL, imageContainers)}
		if image.Width > 0 && image.Height > 0 {
			width, height := int64(image.Width), int64(image.Height)
			variant.Width, variant.Height = &width, &height
		}
		note.Images = append(note.Images, content.NoteImageInfo{
			Index:    index,
			Width:    variant.Width,
			Height:   variant.Height,
			Variants: []content.ImageVariant{variant},
		})
	}

	note.Video = videoInfo(work)
	// A kind is only kept when the payload actually backs it: a video node with
	// no rendition and an image set with no address would both store a
	// snapshot that promises media it cannot deliver.
	switch note.Type {
	case "video":
		if note.Video == nil || len(note.Video.Streams) == 0 {
			return content.Note{}, warnings, ErrNoMedia
		}
		if cover := strings.TrimSpace(work.CoverURL); cover != "" {
			note.Video.CoverVariants = []content.ImageVariant{{URL: cover, Source: "poster", Format: urlFormat(cover, imageContainers)}}
		}
	case "normal":
		if len(note.Images) == 0 {
			return content.Note{}, warnings, ErrNoMedia
		}
	}
	// Image sets served by the live endpoint carry no caption, and www refuses
	// image sets outright; this gap belongs to the upstream payload, not to the
	// conversion.
	if note.Type == "normal" && note.Title == "" {
		warnings = append(warnings, "图集作品没有标题：快手该接口不返回文案")
	}
	return note, warnings, nil
}

// videoInfo builds the video node. A video work may expose its playable address
// on the work node instead of the rendition list, so that address is kept as a
// single stream rather than dropped.
//
// Renditions are ordered best first. The download planner's "best" video mode
// takes the first matching candidate, so this order is what makes the choice
// mean anything; Kuaishou's own list order follows its manifest, not quality.
func videoInfo(work *kssdk.Work) *content.NoteVideoInfo {
	type rendition struct {
		stream  content.VideoStream
		tier    int
		bitrate int64
	}
	renditions := make([]rendition, 0, len(work.Streams)+1)
	seen := map[string]bool{}
	for _, variant := range work.Streams {
		if strings.TrimSpace(variant.URL) == "" || seen[variant.URL] {
			continue
		}
		seen[variant.URL] = true
		stream := content.VideoStream{
			Codec: normalizeCodec(variant.Codec),
			StreamMetadata: content.StreamMetadata{
				Format:      urlFormat(variant.URL, videoContainers),
				QualityType: variant.QualityType,
			},
			URL: variant.URL,
		}
		if variant.Width > 0 && variant.Height > 0 {
			width, height := int64(variant.Width), int64(variant.Height)
			stream.Width, stream.Height = &width, &height
		}
		if variant.AvgBitrate > 0 {
			bitrate := variant.AvgBitrate
			stream.AverageBitrate = &bitrate
		}
		if backup := strings.TrimSpace(variant.BackupURL); backup != "" {
			stream.BackupURLs = []string{backup}
		}
		renditions = append(renditions, rendition{stream: stream, tier: qualityTier(variant.QualityType), bitrate: variant.AvgBitrate})
	}
	playable := strings.TrimSpace(work.VideoURL)
	if playable != "" && !seen[playable] {
		renditions = append(renditions, rendition{stream: content.VideoStream{StreamMetadata: content.StreamMetadata{Format: urlFormat(playable, videoContainers)}, URL: playable}})
	}
	if len(renditions) == 0 {
		return nil
	}
	sort.SliceStable(renditions, func(i, j int) bool {
		if renditions[i].tier != renditions[j].tier {
			return renditions[i].tier > renditions[j].tier
		}
		return renditions[i].bitrate > renditions[j].bitrate
	})
	video := &content.NoteVideoInfo{VideoID: work.ID, Streams: make([]content.VideoStream, 0, len(renditions))}
	for _, item := range renditions {
		video.Streams = append(video.Streams, item.stream)
	}
	if work.DurationMS > 0 {
		seconds := float64(work.DurationMS) / 1000
		video.Metadata.DurationSec = &seconds
	}
	if work.Width > 0 && work.Height > 0 {
		width, height := int64(work.Width), int64(work.Height)
		video.Metadata.Width, video.Metadata.Height = &width, &height
	}
	return video
}

// qualityTier ranks the platform labels the library recognises. An unknown or
// absent label ranks below every known tier and then falls back to bitrate.
var qualityTiers = map[string]int{"STANDARD": 1, "HIGH": 2, "SUPER": 3, "BLUE_RAY": 4, "UHD_4K": 5}

func qualityTier(qualityType string) int {
	return qualityTiers[strings.ToUpper(strings.TrimSpace(qualityType))]
}

// normalizeCodec matches the aliases the library itself accepts, so a stream
// keeps its identity across both sites.
func normalizeCodec(codec string) string {
	switch codec = strings.ToLower(strings.TrimSpace(codec)); codec {
	case "h265":
		return "hevc"
	case "avc":
		return "h264"
	default:
		return codec
	}
}

// urlFormat reads the container from the URL path. Query strings never carry it.
func urlFormat(raw string, allowed map[string]bool) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	extension := strings.ToLower(strings.TrimPrefix(path.Ext(parsed.Path), "."))
	if extension == "jpeg" {
		extension = "jpg"
	}
	if allowed[extension] {
		return extension
	}
	return ""
}
