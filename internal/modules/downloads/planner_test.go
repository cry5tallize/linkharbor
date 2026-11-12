package downloads

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)

func TestImagePlanUsesWebPForRealCDNResponses(t *testing.T) {
	raw, err := os.ReadFile("../../platform/xhs/testdata/note_response.json")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := xhssdk.ParseNoteItems(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := Defaults(t.TempDir())
	c.Media.VideoCover = true
	images := 0
	for index, note := range parsed {
		plan, err := BuildPlan(notes.Detail{Note: note, Snapshot: notes.Snapshot{ID: fmt.Sprint(index)}}, c, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range plan.Items {
			if item.Kind != MediaImage {
				continue
			}
			images++
			if ext := filepath.Ext(item.RelativePath); ext != ".webp" {
				t.Errorf("image %s: got extension %q, want .webp", item.RelativePath, ext)
			}
		}
	}
	if images == 0 {
		t.Fatal("fixture did not exercise any images")
	}
}

func TestImagePlanExtensionWithMissingFormatAndCustomNaming(t *testing.T) {
	for _, test := range []struct {
		name, format, url, extension string
	}{
		{"default", "", "https://cdn.invalid/image-id", ".webp"},
		{"webp transform", "", "https://cdn.invalid/image-id!nd_dft_wlteh_webp_3", ".webp"},
		{"avif transform", "", "https://cdn.invalid/image-id!nd_dft_wlteh_avif_3?sig=webp", ".avif"},
		{"jpeg transform", "", "https://cdn.invalid/image-id!nd_dft_wlteh_jpg_3", ".jpg"},
		{"explicit format", "png", "https://cdn.invalid/image-id", ".png"},
		{"format alias", "JPEG", "https://cdn.invalid/image-id", ".jpg"},
		{"url extension", "", "https://cdn.invalid/image.PNG?signature=1", ".png"},
	} {
		t.Run(test.name, func(t *testing.T) {
			detail := notes.Detail{Snapshot: notes.Snapshot{ID: "snapshot"}, Note: xhssdk.Note{
				ID: "note", Type: "normal", Title: "图片", User: xhssdk.NoteUser{ID: "author", Nickname: "作者"},
				Images: []xhssdk.NoteImageInfo{{Variants: []xhssdk.ImageVariant{{Scene: "WebDft", Format: test.format, URL: test.url}}}},
			}}
			for _, template := range []string{"", "{media_kind}_{image_index}_{variant_key}"} {
				c := Defaults(t.TempDir())
				c.Media.Pretty, c.Media.Manifest = false, false
				c.Naming.FileTemplate = template
				plan, err := BuildPlan(detail, c, nil)
				if err != nil || len(plan.Items) != 1 {
					t.Fatalf("plan = %+v, error = %v", plan, err)
				}
				if ext := filepath.Ext(plan.Items[0].RelativePath); ext != test.extension {
					t.Errorf("template %q: got %q, want %q", template, ext, test.extension)
				}
			}
		})
	}
}
