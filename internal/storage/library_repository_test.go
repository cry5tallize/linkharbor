package storage

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/library"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

type librarySeedFile struct {
	id        string
	kind      downloads.MediaKind
	bytes     int64
	width     int64
	height    int64
	path      string
	completed int64
	sequence  int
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
			plan, err := json.Marshal(map[string]any{
				"sequence":   file.sequence,
				"kind":       file.kind,
				"asset_key":  file.id,
				"media_kind": file.kind,
				"representation": map[string]any{
					"width": file.width, "height": file.height, "format": "webp",
				},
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
				{id: "file-a1", kind: downloads.MediaImage, bytes: 1200, width: 1080, height: 1440, path: `a\image_001.webp`, completed: 5100, sequence: 1},
				{id: "file-a2", kind: downloads.MediaImage, bytes: 900, width: 1080, height: 1080, path: `a\image_002.webp`, completed: 5200, sequence: 2},
				{id: "file-a3", kind: downloads.MediaText, bytes: 300, width: 0, height: 0, path: `a\note.txt`, completed: 5300, sequence: 3},
			},
		},
		{
			id: "task-b", noteID: "note-b", authorID: "author-b", title: "山路的视频", finished: 6000, platform: site.Kuaishou,
			files: []librarySeedFile{
				{id: "file-b1", kind: downloads.MediaVideo, bytes: 24000, width: 1920, height: 1080, path: `b\video.mp4`, completed: 6100, sequence: 1},
				{id: "file-b2", kind: downloads.MediaMotion, bytes: 8000, width: 1080, height: 1920, path: `b\motion.mp4`, completed: 6200, sequence: 2},
			},
		},
		{
			id: "task-c", noteID: "note-a", authorID: "author-a", title: "海边的清晨（重下）", finished: 7000, platform: site.XHS,
			files: []librarySeedFile{
				// Same physical path as file-a1: the newer task must win and the
				// older row must not appear as a second card.
				{id: "file-c1", kind: downloads.MediaImage, bytes: 1200, width: 1080, height: 1440, path: `a\image_001.webp`, completed: 7100, sequence: 1},
				{id: "file-c2", kind: downloads.MediaImage, bytes: 1500, width: 1440, height: 1920, path: `a\image_002.webp`, completed: 7200, sequence: 2},
			},
		},
	})
	return store, root
}

func TestLibraryItemsProjectionFiltersAndCursor(t *testing.T) {
	store, root := librarySeed(t)
	ctx := context.Background()
	first, err := store.LibraryItems(ctx, library.Input{Limit: 2, Sort: library.SortOldest})
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || len(first.Items) != 2 {
		t.Fatalf("first page: %+v", first)
	}
	// Five physical files remain after collapsing duplicated paths.
	if first.Total != 5 || first.Facets.Files != 5 || first.Facets.Images != 2 || first.Facets.Authors != 2 {
		t.Fatalf("facets: %+v total=%d", first.Facets, first.Total)
	}
	if first.Facets.Documents != 1 || first.Facets.Videos != 1 || first.Facets.Motions != 1 {
		t.Fatalf("media facets: %+v", first.Facets)
	}
	if first.Bytes != 35_000 || first.Authors != 2 {
		t.Fatalf("filtered totals: bytes=%d authors=%d", first.Bytes, first.Authors)
	}
	if first.Items[0].ID != "file-a3" || first.Items[1].ID != "file-b1" {
		t.Fatalf("oldest order: %+v", first.Items)
	}
	if first.Items[1].AbsolutePath != filepath.Join(root, `b\video.mp4`) {
		t.Fatalf("absolute path: %q", first.Items[1].AbsolutePath)
	}
	if first.Items[1].Width == nil || *first.Items[1].Width != 1920 || first.Items[1].Height == nil {
		t.Fatalf("dimensions: %+v", first.Items[1])
	}

	seen := map[string]bool{}
	for _, item := range first.Items {
		seen[item.ID] = true
	}
	cursor := first.Next
	for pageNumber := 0; pageNumber < 5; pageNumber++ {
		page, err := store.LibraryItems(ctx, library.Input{Limit: 2, Sort: library.SortOldest, After: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 0 || page.Facets.Files != 0 {
			t.Fatalf("facets must only load on the first page: %+v", page.Facets)
		}
		for _, item := range page.Items {
			if seen[item.ID] {
				t.Fatalf("cursor repeated %s", item.ID)
			}
			seen[item.ID] = true
		}
		if !page.HasMore {
			if len(seen) != 5 {
				t.Fatalf("cursor ended after %d files", len(seen))
			}
			break
		}
		cursor = page.Next
	}

	images, err := store.LibraryItems(ctx, library.Input{Limit: 10, Media: library.FilterImages})
	if err != nil {
		t.Fatal(err)
	}
	if images.Total != 2 || images.Facets.Files != 5 {
		t.Fatalf("media filter / stable facets: total=%d facets=%+v", images.Total, images.Facets)
	}
	if images.Bytes != 2700 || images.Authors != 1 {
		t.Fatalf("media-filtered totals: bytes=%d authors=%d", images.Bytes, images.Authors)
	}
	for _, item := range images.Items {
		if item.Kind != downloads.MediaImage {
			t.Fatalf("unexpected media kind: %+v", item)
		}
	}

	largest, err := store.LibraryItems(ctx, library.Input{Limit: 2, Sort: library.SortLargest})
	if err != nil {
		t.Fatal(err)
	}
	if largest.Items[0].ID != "file-b1" || largest.Items[1].ID != "file-b2" {
		t.Fatalf("largest order: %+v", largest.Items)
	}

	search, err := store.LibraryItems(ctx, library.Input{Limit: 10, Search: "海边"})
	if err != nil || search.Total != 3 {
		t.Fatalf("search: %+v %v", search, err)
	}
	platform, err := store.LibraryItems(ctx, library.Input{Limit: 10, Platform: site.Kuaishou})
	if err != nil || platform.Total != 2 {
		t.Fatalf("platform: %+v %v", platform, err)
	}
	author, err := store.LibraryItems(ctx, library.Input{Limit: 10, AuthorID: "author-a"})
	if err != nil || author.Total != 3 {
		t.Fatalf("author: %+v %v", author, err)
	}
	if author.Items[0].Title != "海边的清晨（重下）" {
		t.Fatalf("newest duplicate title: %q", author.Items[0].Title)
	}
}

func TestLibraryAuthorsAndAuthorDetail(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	seedLibrary(t, store, t.TempDir(), []librarySeedTask{
		{
			id: "task-a", noteID: "note-a", authorID: "author-a", title: "笔记 A", finished: 2000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-a1", kind: downloads.MediaImage, bytes: 100, path: `a\1.webp`, completed: 2100, sequence: 1},
				{id: "file-a2", kind: downloads.MediaVideo, bytes: 200, path: `a\2.mp4`, completed: 2200, sequence: 2},
			},
		},
		{
			id: "task-b", noteID: "note-b", authorID: "author-a", title: "笔记 B", finished: 3000, platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-b1", kind: downloads.MediaImage, bytes: 300, path: `b\1.webp`, completed: 3100, sequence: 1},
			},
		},
		{
			id: "task-c", noteID: "note-c", authorID: "author-c", title: "笔记 C", finished: 1000, platform: site.Kuaishou,
			files: []librarySeedFile{
				{id: "file-c1", kind: downloads.MediaVideo, bytes: 400, path: `c\1.mp4`, completed: 1100, sequence: 1},
			},
		},
	})

	page, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Sort: library.AuthorRecent})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != "author-a" {
		t.Fatalf("authors: %+v", page)
	}
	first := page.Items[0]
	if first.Files != 3 || first.Notes != 2 || first.Images != 2 || first.Videos != 1 || first.Bytes != 600 || first.Platform != site.XHS {
		t.Fatalf("author aggregate: %+v", first)
	}
	if first.CoverFileID != "file-b1" || first.CoverTaskID != "task-b" {
		t.Fatalf("cover must prefer the latest image: %+v", first)
	}
	byFiles, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Sort: library.AuthorFiles})
	if err != nil || byFiles.Items[0].ID != "author-a" || byFiles.Items[1].ID != "author-c" {
		t.Fatalf("author files order: %+v %v", byFiles, err)
	}
	search, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Search: "author-c"})
	if err != nil || search.Total != 1 || search.Items[0].ID != "author-c" {
		t.Fatalf("author search: %+v %v", search, err)
	}
	platform, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 10, Platform: site.Kuaishou})
	if err != nil || platform.Total != 1 || platform.Items[0].ID != "author-c" {
		t.Fatalf("author platform: %+v %v", platform, err)
	}

	detail, err := store.LibraryAuthor(ctx, "author-a")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Name != "作者-author-a" || detail.Files != 3 || detail.LastAtMS != 3000 || detail.CoverFileID != "file-b1" {
		t.Fatalf("author detail: %+v", detail)
	}
	if _, err = store.LibraryAuthor(ctx, "missing"); !errors.Is(err, library.ErrNotFound) {
		t.Fatalf("missing author: %v", err)
	}

	// Cursor pagination walks authors without repeats.
	firstPage, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 1, Sort: library.AuthorRecent})
	if err != nil || !firstPage.HasMore || firstPage.Next.ID != "author-a" {
		t.Fatalf("author first page: %+v %v", firstPage, err)
	}
	secondPage, err := store.LibraryAuthors(ctx, library.AuthorInput{Limit: 1, Sort: library.AuthorRecent, After: firstPage.Next})
	if err != nil || len(secondPage.Items) != 1 || secondPage.Items[0].ID != "author-c" || secondPage.HasMore {
		t.Fatalf("author second page: %+v %v", secondPage, err)
	}
}

func TestLibraryProjectionIgnoresUnfinishedAndMissingPaths(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	root := t.TempDir()
	seedLibrary(t, store, root, []librarySeedTask{
		{
			id: "task-a", noteID: "note-a", authorID: "author-a", title: "笔记", finished: time.Now().UnixMilli(), platform: site.XHS,
			files: []librarySeedFile{
				{id: "file-a1", kind: downloads.MediaImage, bytes: 100, path: `a\1.webp`, completed: 1, sequence: 1},
			},
		},
	})
	if _, err := store.writer.ExecContext(ctx, `INSERT INTO download_files(id,task_id,item_sequence,media_kind,asset_key,identity_confidence,plan_json,inline_blob,state,transferred_bytes,current_bytes,current_total,result_json,error_json,attempts,created_at_ms,completed_at_ms,updated_at_ms) VALUES('pending','task-a',2,2,'pending',2,'{}',NULL,1,0,0,NULL,'{}',NULL,0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.writer.ExecContext(ctx, `INSERT INTO download_files(id,task_id,item_sequence,media_kind,asset_key,identity_confidence,plan_json,inline_blob,state,transferred_bytes,current_bytes,current_total,result_json,error_json,attempts,created_at_ms,completed_at_ms,updated_at_ms) VALUES('nopath','task-a',3,2,'nopath',2,'{}',NULL,5,0,0,NULL,'{}',NULL,0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	page, err := store.LibraryItems(ctx, library.Input{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != "file-a1" {
		t.Fatalf("unfinished rows leaked: %+v", page)
	}
	// A second page seeded with a missing result path stays invisible and still
	// reports an accurate total.
	if _, err := store.writer.ExecContext(ctx, `UPDATE download_files SET result_json='{"root":"","relative_path":""}' WHERE id='file-a1'`); err != nil {
		t.Fatal(err)
	}
	page, err = store.LibraryItems(ctx, library.Input{Limit: 10})
	if err != nil || page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("missing path leaked: %+v %v", page, err)
	}
}

func TestLibraryItemsFacetsOnlyOnFirstPage(t *testing.T) {
	store, _ := librarySeed(t)
	ctx := context.Background()
	page, err := store.LibraryItems(ctx, library.Input{Limit: 1, Sort: library.SortRecent})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 5 || page.Facets.Bytes == 0 {
		t.Fatalf("first page facets: %+v", page.Facets)
	}
	next, err := store.LibraryItems(ctx, library.Input{Limit: 1, Sort: library.SortRecent, After: page.Next})
	if err != nil {
		t.Fatal(err)
	}
	if next.Total != 0 || next.Facets.Files != 0 {
		t.Fatalf("subsequent page computed facets: %+v", next.Facets)
	}
}
