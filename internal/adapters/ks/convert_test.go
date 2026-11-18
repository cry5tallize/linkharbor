package ks

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	kssdk "github.com/cry5tallize/linkharbor/internal/platform/ks"
)

func videoWork() *kssdk.Work {
	return &kssdk.Work{
		ID:      "3x5sis96ki85stk",
		Kind:    "video",
		Caption: "  一条测试文案  ",
		Author:  kssdk.Author{ID: "3xgqbnzwbmekmqm", Name: "憨憨2.0", Avatar: "https://cdn.test/a.webp"},
		Tags:    []kssdk.Tag{{Type: "1", Name: "日常"}, {Type: "1", Name: " "}},
		Streams: []kssdk.StreamVariant{
			// Deliberately out of order: the manifest order is not quality order.
			{URL: "https://cdn.test/v/high.mp4", Codec: "h264", QualityType: "HIGH", Width: 720, Height: 1280, AvgBitrate: 1200},
			{URL: "https://cdn.test/v/4k.mp4", Codec: "h265", QualityType: "UHD_4K", Width: 2160, Height: 3840, AvgBitrate: 6000, BackupURL: "https://cdn.test/v/4k-backup.mp4"},
			{URL: "https://cdn.test/v/standard.mp4", Codec: "avc", QualityType: "STANDARD", Width: 540, Height: 960, AvgBitrate: 600},
		},
		VideoURL:     "https://cdn.test/v/play.mp4",
		DurationMS:   15000,
		Width:        720,
		Height:       1280,
		LikeCount:    3086,
		CommentCount: 25,
		CreatedAtMS:  1793154392128,
	}
}

func TestNoteMapsVideoWork(t *testing.T) {
	work := videoWork()
	work.CoverURL = "https://cdn.test/poster.jpg"
	note, warnings, err := Note(work)
	if err != nil {
		t.Fatalf("convert video work: %v", err)
	}
	if note.ID != "3x5sis96ki85stk" || note.Type != "video" {
		t.Fatalf("identity mismatch: id=%q type=%q", note.ID, note.Type)
	}
	if note.Title != "一条测试文案" {
		t.Fatalf("caption should become the title verbatim, trimmed: %q", note.Title)
	}
	if note.Description != "" {
		t.Fatalf("description must not repeat the caption: %q", note.Description)
	}
	if note.User.ID != "3xgqbnzwbmekmqm" || note.User.Nickname != "憨憨2.0" || note.User.AvatarURL != "https://cdn.test/a.webp" {
		t.Fatalf("author not carried over: %+v", note.User)
	}
	if note.CreatedAtMS == nil || *note.CreatedAtMS != 1793154392128 {
		t.Fatalf("created timestamp lost: %v", note.CreatedAtMS)
	}
	if note.Interactions.Likes == nil || *note.Interactions.Likes != 3086 || note.Interactions.Comments == nil || *note.Interactions.Comments != 25 {
		t.Fatalf("counters lost: %+v", note.Interactions)
	}
	if len(note.Tags) != 1 || note.Tags[0].Name != "日常" {
		t.Fatalf("blank tags should be dropped and real ones kept: %+v", note.Tags)
	}
	if note.HasLivePhoto {
		t.Fatal("kuaishou has no LivePhoto; the flag must stay false")
	}
	if len(note.Images) != 0 {
		t.Fatalf("a video work must not invent images: %d", len(note.Images))
	}
	if variants := note.VideoCover(); len(variants) != 1 || variants[0].URL != "https://cdn.test/poster.jpg" {
		t.Fatalf("missing platform poster: %+v", variants)
	}
	if len(warnings) != 0 {
		t.Fatalf("this work should convert without warnings: %v", warnings)
	}

	if note.Video == nil {
		t.Fatal("video node missing")
	}
	if note.Video.Metadata.DurationSec == nil || *note.Video.Metadata.DurationSec != 15 {
		t.Fatalf("duration not converted from ms: %v", note.Video.Metadata.DurationSec)
	}
	if len(note.Video.Streams) != 4 {
		t.Fatalf("every rendition plus the standalone play address must survive: %d", len(note.Video.Streams))
	}
	// Best first, so the planner's "best" mode picks the 4K rendition.
	want := []string{"https://cdn.test/v/4k.mp4", "https://cdn.test/v/high.mp4", "https://cdn.test/v/standard.mp4", "https://cdn.test/v/play.mp4"}
	for index, stream := range note.Video.Streams {
		if stream.URL != want[index] {
			t.Fatalf("rendition %d out of order: got %q want %q", index, stream.URL, want[index])
		}
	}
	best := note.Video.Streams[0]
	if best.Codec != "hevc" {
		t.Fatalf("h265 must normalize to hevc: %q", best.Codec)
	}
	if best.Format != "mp4" {
		t.Fatalf("container should come from the URL: %q", best.Format)
	}
	if best.Width == nil || *best.Width != 2160 || best.Height == nil || *best.Height != 3840 {
		t.Fatalf("dimensions lost: %v x %v", best.Width, best.Height)
	}
	if best.AverageBitrate == nil || *best.AverageBitrate != 6000 {
		t.Fatalf("bitrate lost: %v", best.AverageBitrate)
	}
	if len(best.BackupURLs) != 1 || best.BackupURLs[0] != "https://cdn.test/v/4k-backup.mp4" {
		t.Fatalf("backup address lost: %v", best.BackupURLs)
	}
	if note.Video.Streams[2].Codec != "h264" {
		t.Fatalf("avc must normalize to h264: %q", note.Video.Streams[2].Codec)
	}
}

func TestNoteMapsImageSet(t *testing.T) {
	work := &kssdk.Work{
		ID:     "3x5sis96ki85stk",
		Kind:   "images",
		Author: kssdk.Author{ID: "3xgqbnzwbmekmqm", Name: "憨憨2.0"},
		Images: []kssdk.Image{
			{URL: "https://cdn.test/i/0.webp", Width: 1080, Height: 1920},
			{URL: "https://cdn.test/i/1.jpg", Width: 1080, Height: 1440},
			{URL: "", Width: 1080, Height: 1440},
			{URL: "https://cdn.test/i/3.webp"},
		},
	}
	note, warnings, err := Note(work)
	if err != nil {
		t.Fatalf("convert image set: %v", err)
	}
	if note.Type != "normal" {
		t.Fatalf("an image set maps to the canonical normal kind: %q", note.Type)
	}
	if note.Video != nil {
		t.Fatal("an image set must not carry a video node")
	}
	if len(note.Images) != 3 {
		t.Fatalf("the address-less picture must be dropped: %d", len(note.Images))
	}
	for index, image := range note.Images {
		if image.Index != index {
			t.Fatalf("image indexes must stay contiguous: image %d has index %d", index, image.Index)
		}
		if len(image.Variants) != 1 || image.Variants[0].URL == "" {
			t.Fatalf("image %d lost its variant: %+v", index, image.Variants)
		}
	}
	if note.Images[0].Variants[0].Format != "webp" || note.Images[1].Variants[0].Format != "jpg" {
		t.Fatalf("image containers should come from the URL: %q %q", note.Images[0].Variants[0].Format, note.Images[1].Variants[0].Format)
	}
	if note.Images[2].Width != nil {
		t.Fatal("a 0x0 size means unknown and must stay nil rather than become a confident zero")
	}
	if len(warnings) != 2 {
		t.Fatalf("expected one skipped-picture and one missing-title warning: %v", warnings)
	}
}

func TestNoteRejectsWorkWithoutMedia(t *testing.T) {
	for name, work := range map[string]*kssdk.Work{
		"unknown kind": {ID: "3xabc", Author: kssdk.Author{ID: "eid"}},
		"no payload":   {Kind: "video", ID: "3xabc"},
	} {
		if _, _, err := Note(work); !errors.Is(err, ErrNoMedia) {
			t.Fatalf("%s: want ErrNoMedia, got %v", name, err)
		}
	}
	if _, _, err := Note(nil); err == nil {
		t.Fatal("a nil work must be rejected")
	}
	if _, _, err := Note(&kssdk.Work{Kind: "video"}); err == nil {
		t.Fatal("a work without an ID must be rejected")
	}
}

func TestNoteDoesNotDuplicateThePlayableAddress(t *testing.T) {
	work := &kssdk.Work{
		ID:       "3xabc",
		Kind:     "video",
		VideoURL: "https://cdn.test/v/same.mp4",
		Streams:  []kssdk.StreamVariant{{URL: "https://cdn.test/v/same.mp4", QualityType: "HIGH"}},
	}
	note, _, err := Note(work)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(note.Video.Streams) != 1 {
		t.Fatalf("the same address must appear once: %d", len(note.Video.Streams))
	}
}

// TestConvertedNoteDrivesThePlanner is the point of the translation layer: the
// existing download pipeline has to accept the converted note unchanged.
func TestConvertedNoteDrivesThePlanner(t *testing.T) {
	directory := t.TempDir()
	video, _, err := Note(videoWork())
	if err != nil {
		t.Fatalf("convert video work: %v", err)
	}
	plan, err := downloads.BuildPlan(notes.Detail{Snapshot: notes.Snapshot{ID: "snapshot-video"}, Note: video}, downloads.Defaults(directory), nil)
	if err != nil {
		t.Fatalf("plan video: %v", err)
	}
	videos := 0
	for _, item := range plan.Items {
		if item.Kind == downloads.MediaVideo {
			videos++
			if len(item.URLs) == 0 || item.URLs[0] != "https://cdn.test/v/4k.mp4" {
				t.Fatalf("best-video mode must pick the highest rendition: %v", item.URLs)
			}
			if filepath.Ext(item.RelativePath) != ".mp4" {
				t.Fatalf("video extension lost: %q", item.RelativePath)
			}
		}
	}
	if videos != 1 {
		t.Fatalf("best-video mode should plan exactly one download: %d", videos)
	}

	images := &kssdk.Work{
		ID:     "3ximages",
		Kind:   "images",
		Author: kssdk.Author{ID: "3xgqbnzwbmekmqm", Name: "憨憨2.0"},
		Images: []kssdk.Image{
			{URL: "https://cdn.test/i/0.webp", Width: 1080, Height: 1920},
			{URL: "https://cdn.test/i/1.jpg", Width: 1080, Height: 1440},
		},
	}
	note, _, err := Note(images)
	if err != nil {
		t.Fatalf("convert image set: %v", err)
	}
	plan, err = downloads.BuildPlan(notes.Detail{Snapshot: notes.Snapshot{ID: "snapshot-images"}, Note: note}, downloads.Defaults(directory), nil)
	if err != nil {
		t.Fatalf("plan image set: %v", err)
	}
	planned := 0
	for _, item := range plan.Items {
		if item.Kind != downloads.MediaImage {
			continue
		}
		planned++
		extension := filepath.Ext(item.RelativePath)
		if extension != ".webp" && extension != ".jpg" {
			t.Fatalf("image extension lost: %q", item.RelativePath)
		}
	}
	if planned != 2 {
		t.Fatalf("best-image mode should plan one file per picture: %d", planned)
	}
	if plan.RelativeDirectory == "" || plan.AuthorName != "憨憨2.0" {
		t.Fatalf("plan metadata lost: %+v", plan)
	}
}
