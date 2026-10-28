package storage

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/library"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

type librarySeedFile struct {
	id         string
	kind       downloads.MediaKind
	bytes      int64
	width      int64
	height     int64
	imageIndex int // -1 renders a JSON null
	path       string
	completed  int64
	sequence   int
	format     string
}

type librarySeedTask struct {
	id       string
	noteID   string
	authorID string
	title    string
	finished int64
	platform site.Platform
	files    []librarySeedFile
}

func seedLibrary(t *testing.T, s *Store, root string, tasks []librarySeedTask) {
	t.Helper()
	ctx := context.Background()
	authors := map[string]bool{}
	notes := map[string]bool{}
	for _, task := range tasks {
		if !authors[task.authorID] {
			authors[task.authorID] = true
			if _, err := s.writer.ExecContext(ctx, `INSERT INTO authors(user_id,nickname,avatar_url,profile_json,fetched_at_ms,created_at_ms,updated_at_ms,platform) VALUES(?,?,?,?,?,?,?,?)`,
				task.authorID, "作者-"+task.authorID, "https://avatar/"+task.authorID, `{}`, 1, 1, 1, task.platform); err != nil {
				t.Fatal(err)
			}
		}
		if !notes[task.noteID] {
			notes[task.noteID] = true
			snapshot := "snapshot-" + task.noteID
			if _, err := s.writer.ExecContext(ctx, `INSERT INTO notes(note_id,author_user_id,kind,raw_kind,title,description,has_live_photo,image_count,video_stream_count,motion_stream_count,cover_url,published_at_ms,modified_at_ms,fetched_at_ms,current_snapshot_id,created_at_ms,updated_at_ms,platform) VALUES(?,?,1,'normal',?,'',0,1,0,0,?,NULL,NULL,?,NULL,?,?,?)`,
				task.noteID, task.authorID, task.title, "https://cover/"+task.noteID, 10, 10, 10, task.platform); err != nil {
				t.Fatal(err)
			}
			if _, err := s.writer.ExecContext(ctx, `INSERT INTO note_snapshots(id,note_id,parser_version,account_id,credential_version,pretty_json,raw_json,raw_sha256,warnings_json,fetched_at_ms,platform) VALUES(?,?,1,NULL,NULL,'{}','{}','sha','[]',?,?)`,
				snapshot, task.noteID, 10, task.platform); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.writer.ExecContext(ctx, `INSERT INTO download_tasks(id,request_id,note_id,snapshot_id,title,author_user_id,author_name,account_id,state,config_json,relative_directory,plan_hash,output_root_key,planned_items,successful_items,skipped_items,failed_items,fulfilled_items,completed_bytes,transferred_bytes,current_item_id,current_sequence,current_bytes,current_total,error_json,created_at_ms,started_at_ms,finished_at_ms,updated_at_ms,revision,platform) VALUES(?,?,?,?,?,?,?,NULL,6,'{}',?,'hash',?,1,1,0,0,1,0,0,'',0,0,NULL,NULL,?,?,?,?,1,?)`,
			task.id, "request-"+task.id, task.noteID, "snapshot-"+task.noteID, task.title, task.authorID, "作者-"+task.authorID,
			"笔记-"+task.noteID, filepath.Dir(filepath.Join(root, task.files[0].path)), task.finished, task.finished, task.finished, task.finished, task.platform); err != nil {
			t.Fatal(err)
		}
		for _, file := range task.files {
			representation := map[string]any{
				"width":  file.width,
				"height": file.height,
				"format": file.format,
			}
			if file.imageIndex >= 0 {
				representation["image_index"] = file.imageIndex
			}
			plan, err := json.Marshal(map[string]any{
				"sequence":       file.sequence,
				"kind":           file.kind,
				"asset_key":      file.id,
				"media_kind":     file.kind,
				"representation": representation,
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := json.Marshal(map[string]any{
				"root": root, "relative_path": file.path, "bytes": file.bytes, "sha256": "sha", "mtime_ms": file.completed,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.writer.ExecContext(ctx, `INSERT INTO download_files(id,task_id,item_sequence,media_kind,asset_key,identity_confidence,plan_json,inline_blob,state,transferred_bytes,current_bytes,current_total,result_json,error_json,attempts,created_at_ms,completed_at_ms,updated_at_ms) VALUES(?,?,?,?,?,2,?,NULL,5,0,0,NULL,?,NULL,1,?,?,?)`,
				file.id, task.id, file.sequence, file.kind, file.id, string(plan), string(result), file.completed, file.completed, file.completed); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func librarySeed(t *testing.T) (*Store, string) {
	t.Helper()
	store := openTestStore(t)
	root := t.TempDir()
	seedLibrary(t, store, root, []librarySeedTask{
		{
			id: "task-a", noteID: "note-a", authorID: "author-a", title: "海边的清晨", finished: 5000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-a1", kind: downloads.MediaImage, bytes: 1200, width: 900, height: 1200, imageIndex: 0, path: `a\image_001.webp`, completed: 5100, sequence: 1, format: "webp"},
				{id: "file-a2", kind: downloads.MediaImage, bytes: 900, width: 1200, height: 1200, imageIndex: 1, path: `a\image_002.webp`, completed: 5200, sequence: 2, format: "webp"},
				{id: "file-a3", kind: downloads.MediaText, bytes: 300, width: 0, height: 0, imageIndex: -1, path: `a\note.txt`, completed: 5300, sequence: 3, format: "txt"},
				{id: "file-a4", kind: downloads.MediaManifest, bytes: 200, width: 0, height: 0, imageIndex: -1, path: `a\manifest.json`, completed: 5400, sequence: 4, format: "json"},
			},
		},
		{
			id: "task-b", noteID: "note-b", authorID: "author-b", title: "山路上的风景", finished: 6000, platform: site.Kuaishou,
			files: []librarySeedFile{
				{id: "file-b1", kind: downloads.MediaVideo, bytes: 24000, width: 1920, height: 1080, imageIndex: -1, path: `b\video.mp4`, completed: 6100, sequence: 1, format: "mp4"},
				{id: "file-b2", kind: downloads.MediaImage, bytes: 800, width: 1920, height: 1080, imageIndex: 0, path: `b\cover.webp`, completed: 6200, sequence: 2, format: "webp"},
				{id: "file-b3", kind: downloads.MediaRaw, bytes: 100, width: 0, height: 0, imageIndex: -1, path: `b\raw.json`, completed: 6300, sequence: 3, format: "json"},
			},
		},
		{
			// The newer task only replaces image 0 and adds image 2; image 1 stays.
			id: "task-c", noteID: "note-a", authorID: "author-a", title: "海边的清晨", finished: 7000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-c1", kind: downloads.MediaImage, bytes: 1200, width: 900, height: 1200, imageIndex: 0, path: `a\image_001.webp`, completed: 7100, sequence: 1, format: "webp"},
				{id: "file-c2", kind: downloads.MediaImage, bytes: 1500, width: 900, height: 1600, imageIndex: 2, path: `a\image_003.webp`, completed: 7200, sequence: 2, format: "webp"},
			},
		},
		{
			id: "task-d", noteID: "note-c", authorID: "author-a", title: "晨雾里的实况", finished: 4000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-d1", kind: downloads.MediaMotion, bytes: 8000, width: 960, height: 1200, imageIndex: -1, path: `c\motion.mp4`, completed: 4100, sequence: 1, format: "mp4"},
				{id: "file-d2", kind: downloads.MediaImage, bytes: 700, width: 960, height: 1200, imageIndex: 0, path: `c\static.webp`, completed: 4200, sequence: 2, format: "webp"},
			},
		},
		{
			id: "task-e", noteID: "note-d", authorID: "author-a", title: "窗边的植物", finished: 3000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-e1", kind: downloads.MediaImage, bytes: 500, width: 1080, height: 1080, imageIndex: 0, path: `d\image_001.webp`, completed: 3100, sequence: 1, format: "webp"},
			},
		},
		{
			// A note with only documents must not appear as a media work.
			id: "task-f", noteID: "note-e", authorID: "author-c", title: "山间记录", finished: 2000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-f1", kind: downloads.MediaText, bytes: 250, width: 0, height: 0, imageIndex: -1, path: `e\note.txt`, completed: 2100, sequence: 1, format: "txt"},
				{id: "file-f2", kind: downloads.MediaManifest, bytes: 150, width: 0, height: 0, imageIndex: -1, path: `e\manifest.json`, completed: 2200, sequence: 2, format: "json"},
			},
		},
	})
	return store, root
}

func findWork(t *testing.T, page library.Page, noteID string) library.Work {
	t.Helper()
	for _, work := range page.Items {
		if work.NoteID == noteID {
			return work
		}
	}
	t.Fatalf("work %s not found in %+v", noteID, page.Items)
	return library.Work{}
}

func mediaIDs(work library.Work) []string {
	ids := make([]string, len(work.Media))
	for index, media := range work.Media {
		ids[index] = media.ID
	}
	return ids
}

func TestLibraryWorksGroupNoteMediaAndIgnoreDocuments(t *testing.T) {
	store, root := librarySeed(t)
	ctx := context.Background()
	page, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Sort: library.SortRecent})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 4 || page.Total != 4 {
		t.Fatalf("works: %+v", page.Items)
	}
	if page.Facets.Works != 4 || page.Facets.Images != 2 || page.Facets.Videos != 1 || page.Facets.Motions != 1 {
		t.Fatalf("facets: %+v", page.Facets)
	}
	if page.Bytes != 37_600 || page.Authors != 2 {
		t.Fatalf("filtered totals: bytes=%d authors=%d", page.Bytes, page.Authors)
	}

	imageWork := findWork(t, page, "note-a")
	if imageWork.Kind != library.WorkImages || imageWork.MediaCount != 3 || imageWork.ImageCount != 3 {
		t.Fatalf("image work: %+v", imageWork)
	}
	if imageWork.Bytes != 3600 || imageWork.CoverMediaID != "file-c1" {
		t.Fatalf("image work totals/cover: %+v", imageWork)
	}
	wantImageIDs := []string{"file-c1", "file-a2", "file-c2"}
	if got := mediaIDs(imageWork); len(got) != len(wantImageIDs) || got[0] != wantImageIDs[0] || got[1] != wantImageIDs[1] || got[2] != wantImageIDs[2] {
		t.Fatalf("image media order: %v", got)
	}
	if imageWork.Media[0].AbsolutePath != filepath.Join(root, `a\image_001.webp`) || imageWork.Media[0].ImageIndex == nil || *imageWork.Media[0].ImageIndex != 0 {
		t.Fatalf("first media: %+v", imageWork.Media[0])
	}
	for _, media := range imageWork.Media {
		if media.Kind == downloads.MediaText || media.Kind == downloads.MediaManifest || media.Kind == downloads.MediaRaw {
			t.Fatalf("document leaked into work: %+v", media)
		}
	}

	videoWork := findWork(t, page, "note-b")
	if videoWork.Kind != library.WorkVideo || videoWork.VideoCount != 1 || videoWork.ImageCount != 1 || videoWork.CoverMediaID != "file-b2" {
		t.Fatalf("video work: %+v", videoWork)
	}
	if got := mediaIDs(videoWork); len(got) != 2 || got[0] != "file-b1" || got[1] != "file-b2" {
		t.Fatalf("video media order: %v", got)
	}
	motionWork := findWork(t, page, "note-c")
	if motionWork.Kind != library.WorkMotion || motionWork.MotionCount != 1 || motionWork.CoverMediaID != "file-d2" {
		t.Fatalf("motion work: %+v", motionWork)
	}
	if got := mediaIDs(motionWork); len(got) != 2 || got[0] != "file-d1" || got[1] != "file-d2" {
		t.Fatalf("motion media order: %v", got)
	}
	plant := findWork(t, page, "note-d")
	if plant.MediaCount != 1 || plant.CoverMediaID != "file-e1" {
		t.Fatalf("single image work: %+v", plant)
	}
	for _, work := range page.Items {
		if work.NoteID == "note-e" {
			t.Fatalf("document-only note must not become a work")
		}
	}
}

func TestLibraryWorksFiltersPaginationAndSort(t *testing.T) {
	store, _ := librarySeed(t)
	ctx := context.Background()
	videos, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Media: library.FilterVideos})
	if err != nil || videos.Total != 1 || len(videos.Items) != 1 || videos.Items[0].NoteID != "note-b" {
		t.Fatalf("video filter: %+v %v", videos, err)
	}
	if videos.Bytes != 24_800 || videos.Authors != 1 || videos.Facets.Works != 4 {
		t.Fatalf("video filter totals: bytes=%d authors=%d facets=%+v", videos.Bytes, videos.Authors, videos.Facets)
	}
	images, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Media: library.FilterImages})
	if err != nil || images.Total != 2 || images.Bytes != 4100 || images.Authors != 1 {
		t.Fatalf("image filter: %+v %v", images, err)
	}
	for _, work := range images.Items {
		if work.Kind != library.WorkImages {
			t.Fatalf("non-image work in image filter: %+v", work)
		}
	}
	motions, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Media: library.FilterMotions})
	if err != nil || motions.Total != 1 || motions.Items[0].NoteID != "note-c" || motions.Bytes != 8700 {
		t.Fatalf("motion filter: %+v %v", motions, err)
	}

	first, err := store.LibraryWorks(ctx, library.Input{Limit: 2, Sort: library.SortRecent})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || len(first.Items) != 2 || first.Items[0].NoteID != "note-a" || first.Items[1].NoteID != "note-b" {
		t.Fatalf("first work page: %+v", first)
	}
	second, err := store.LibraryWorks(ctx, library.Input{Limit: 2, Sort: library.SortRecent, After: first.Next})
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore || len(second.Items) != 2 || second.Items[0].NoteID != "note-c" || second.Items[1].NoteID != "note-d" {
		t.Fatalf("second work page: %+v", second)
	}
	if second.Total != 0 || second.Facets.Works != 0 {
		t.Fatalf("facets must only load on the first page: %+v", second.Facets)
	}

	largest, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Sort: library.SortLargest})
	if err != nil {
		t.Fatal(err)
	}
	order := []string{}
	for _, work := range largest.Items {
		order = append(order, work.NoteID)
	}
	want := []string{"note-b", "note-c", "note-a", "note-d"}
	for index := range want {
		if order[index] != want[index] {
			t.Fatalf("largest order: %v", order)
		}
	}
	search, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Search: "海边"})
	if err != nil || search.Total != 1 || search.Items[0].NoteID != "note-a" {
		t.Fatalf("search: %+v %v", search, err)
	}
	platform, err := store.LibraryWorks(ctx, library.Input{Limit: 10, Platform: site.Kuaishou})
	if err != nil || platform.Total != 1 || platform.Items[0].NoteID != "note-b" {
		t.Fatalf("platform: %+v %v", platform, err)
	}
	author, err := store.LibraryWorks(ctx, library.Input{Limit: 10, AuthorID: "author-a"})
	if err != nil || author.Total != 3 {
		t.Fatalf("author filter: %+v %v", author, err)
	}
}

func TestLibraryAuthorsAndAuthorDetail(t *testing.T) {
	store, _ := librarySeed(t)
	ctx := context.Background()
	page, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Sort: library.AuthorRecent})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != "author-a" {
		t.Fatalf("authors: %+v", page)
	}
	first := page.Items[0]
	if first.Works != 3 || first.Images != 5 || first.Motions != 1 || first.Videos != 0 || first.Bytes != 12_800 || first.LastAtMS != 7000 {
		t.Fatalf("author aggregate: %+v", first)
	}
	if first.CoverFileID != "file-c1" || first.CoverTaskID != "task-c" {
		t.Fatalf("author cover: %+v", first)
	}
	second := page.Items[1]
	if second.Works != 1 || second.Images != 1 || second.Videos != 1 || second.Bytes != 24_800 || second.CoverFileID != "file-b2" {
		t.Fatalf("second author: %+v", second)
	}
	byWorks, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Sort: library.AuthorWorks})
	if err != nil || byWorks.Items[0].ID != "author-a" || byWorks.Items[1].ID != "author-b" {
		t.Fatalf("author works order: %+v %v", byWorks, err)
	}
	search, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Search: "author-b"})
	if err != nil || search.Total != 1 || search.Items[0].ID != "author-b" {
		t.Fatalf("author search: %+v %v", search, err)
	}
	platform, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Platform: site.Kuaishou})
	if err != nil || platform.Total != 1 || platform.Items[0].ID != "author-b" {
		t.Fatalf("author platform: %+v %v", platform, err)
	}

	detail, err := store.LibraryAuthor(ctx, "author-a")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Name != "作者-author-a" || detail.Works != 3 || detail.Images != 5 || detail.Motions != 1 || detail.Bytes != 12_800 || detail.LastAtMS != 7000 || detail.CoverFileID != "file-c1" {
		t.Fatalf("author detail: %+v", detail)
	}
	if _, err = store.LibraryAuthor(ctx, "missing"); !errors.Is(err, library.ErrNotFound) {
		t.Fatalf("missing author: %v", err)
	}

	firstPage, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 1, Sort: library.AuthorRecent})
	if err != nil || !firstPage.HasMore || firstPage.Next.ID != "author-a" {
		t.Fatalf("author first page: %+v %v", firstPage, err)
	}
	secondPage, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 1, Sort: library.AuthorRecent, After: firstPage.Next})
	if err != nil || len(secondPage.Items) != 1 || secondPage.Items[0].ID != "author-b" || secondPage.HasMore {
		t.Fatalf("author second page: %+v %v", secondPage, err)
	}
}

func TestLibraryWorksIgnoreUnfinishedAndPathlessMedia(t *testing.T) {
	store, _ := librarySeed(t)
	ctx := context.Background()
	if _, err := store.writer.ExecContext(ctx, `INSERT INTO download_files(id,task_id,item_sequence,media_kind,asset_key,identity_confidence,plan_json,inline_blob,state,transferred_bytes,current_bytes,current_total,result_json,error_json,attempts,created_at_ms,completed_at_ms,updated_at_ms) VALUES('pending','task-e',2,2,'pending',2,'{}',NULL,1,0,0,NULL,'{}',NULL,0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.writer.ExecContext(ctx, `INSERT INTO download_files(id,task_id,item_sequence,media_kind,asset_key,identity_confidence,plan_json,inline_blob,state,transferred_bytes,current_bytes,current_total,result_json,error_json,attempts,created_at_ms,completed_at_ms,updated_at_ms) VALUES('nopath','task-e',3,2,'nopath',2,'{}',NULL,5,0,0,NULL,'{}',NULL,0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	page, err := store.LibraryWorks(ctx, library.Input{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 4 || len(page.Items) != 4 {
		t.Fatalf("unfinished rows leaked: %+v", page)
	}
	plant := findWork(t, page, "note-d")
	if plant.MediaCount != 1 || len(plant.Media) != 1 {
		t.Fatalf("unfinished/pathless media leaked into work: %+v", plant)
	}
}
