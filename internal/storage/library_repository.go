package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/library"
)

// The library is a note-level projection over persisted download results.
// Every query keeps only images, videos and live-photo motion, collapses rows
// that point at the same physical file, and then groups those media by note so
// the UI renders one card per work.

func scanLibraryWork(row scanner, rank *int64) (library.Work, error) {
	var work library.Work
	var mediaCount, imageCount, videoCount, motionCount int64
	err := row.Scan(&work.NoteID, &work.Title, &work.AuthorID, &work.AuthorName,
		&work.AuthorAvatar, &work.Platform, &work.CoverURL, &work.DownloadedAtMS,
		&mediaCount, &imageCount, &videoCount, &motionCount, &work.Bytes, rank)
	if errors.Is(err, sql.ErrNoRows) {
		return work, library.ErrNotFound
	}
	if err != nil {
		return work, err
	}
	work.MediaCount, work.ImageCount, work.VideoCount, work.MotionCount = mediaCount, imageCount, videoCount, motionCount
	work.Kind = workKind(videoCount, motionCount)
	work.Media = []library.Media{}
	return work, nil
}

func scanLibraryMedia(row scanner) (string, library.Media, error) {
	var noteID string
	var media library.Media
	var root string
	var width, height, imageIndex sql.NullInt64
	err := row.Scan(&noteID, &media.ID, &media.TaskID, &media.Kind, &media.RelativePath,
		&root, &media.Bytes, &width, &height, &media.Format, &media.CodecGroup,
		&imageIndex, &media.Sequence, &media.DownloadedAtMS)
	if err != nil {
		return noteID, media, err
	}
	media.AbsolutePath = filepath.Join(root, media.RelativePath)
	if root == "" {
		media.AbsolutePath = media.RelativePath
	}
	media.Width = nullableInt64(width)
	media.Height = nullableInt64(height)
	media.ImageIndex = nullableInt(imageIndex)
	return noteID, media, nil
}

func nullableInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

func nullableInt(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int64)
	return &result
}

func workKind(videos, motions int64) library.WorkKind {
	if videos > 0 {
		return library.WorkVideo
	}
	if motions > 0 {
		return library.WorkMotion
	}
	return library.WorkImages
}

func imageOrder(media library.Media) int {
	if media.ImageIndex == nil {
		return int(^uint(0) >> 1)
	}
	return *media.ImageIndex
}

func sortWorkMedia(media []library.Media, kind library.WorkKind) {
	priority := func(k downloads.MediaKind) int {
		switch kind {
		case library.WorkVideo:
			if k == downloads.MediaVideo {
				return 0
			}
			if k == downloads.MediaImage {
				return 1
			}
			return 2
		case library.WorkMotion:
			if k == downloads.MediaMotion {
				return 0
			}
			if k == downloads.MediaImage {
				return 1
			}
			return 2
		default:
			if k == downloads.MediaImage {
				return 0
			}
			return 1
		}
	}
	sort.SliceStable(media, func(i, j int) bool {
		pi, pj := priority(media[i].Kind), priority(media[j].Kind)
		if pi != pj {
			return pi < pj
		}
		if media[i].Kind == downloads.MediaImage {
			ii, ij := imageOrder(media[i]), imageOrder(media[j])
			if ii != ij {
				return ii < ij
			}
		}
		if media[i].DownloadedAtMS != media[j].DownloadedAtMS {
			return media[i].DownloadedAtMS > media[j].DownloadedAtMS
		}
		if media[i].Sequence != media[j].Sequence {
			return media[i].Sequence < media[j].Sequence
		}
		return media[i].ID < media[j].ID
	})
}

// Cover selection prefers image index 0, then the newest image, so a later
// re-download can replace the card cover without moving the work.
func workCoverID(media []library.Media) string {
	var cover *library.Media
	for index := range media {
		candidate := &media[index]
		if candidate.Kind != downloads.MediaImage {
			continue
		}
		if cover == nil {
			cover = candidate
			continue
		}
		ci, ni := imageOrder(*cover), imageOrder(*candidate)
		if ni < ci ||
			(ni == ci && candidate.DownloadedAtMS > cover.DownloadedAtMS) ||
			(ni == ci && candidate.DownloadedAtMS == cover.DownloadedAtMS && candidate.ID < cover.ID) {
			cover = candidate
		}
	}
	if cover == nil {
		return ""
	}
	return cover.ID
}

func fillLibraryWork(work *library.Work) {
	var images, videos, motions, bytes int64
	for _, media := range work.Media {
		switch media.Kind {
		case downloads.MediaImage:
			images++
		case downloads.MediaVideo:
			videos++
		case downloads.MediaMotion:
			motions++
		}
		bytes += media.Bytes
	}
	work.Kind = workKind(videos, motions)
	work.MediaCount, work.ImageCount, work.VideoCount, work.MotionCount = int64(len(work.Media)), images, videos, motions
	work.Bytes = bytes
	sortWorkMedia(work.Media, work.Kind)
	work.CoverMediaID = workCoverID(work.Media)
}

func workCursor(input library.Input, work library.Work) library.Cursor {
	rank := -work.DownloadedAtMS
	switch input.Sort {
	case library.SortOldest:
		rank = work.DownloadedAtMS
	case library.SortLargest:
		rank = -work.Bytes
	}
	return library.Cursor{Rank: rank, ID: work.NoteID}
}

func authorCursor(input library.AuthorInput, author library.Author) library.Cursor {
	rank := -author.LastAtMS
	if input.Sort == library.AuthorWorks {
		rank = -author.Works
	}
	return library.Cursor{Rank: rank, ID: author.ID}
}

func hasCursor(cursor library.Cursor) int {
	if cursor.ID == "" {
		return 0
	}
	return 1
}

func (s *Store) LibraryWorks(ctx context.Context, input library.Input) (library.Page, error) {
	page := library.Page{Items: []library.Work{}}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	if hasCursor(input.After) == 0 {
		if err = tx.QueryRowContext(ctx, query("library/work_facets"),
			sql.Named("platform", int(input.Platform)),
			sql.Named("author", input.AuthorID),
			sql.Named("search", input.Search),
			sql.Named("media", int(input.Media)),
		).Scan(&page.Facets.Works, &page.Facets.Images, &page.Facets.Videos,
			&page.Facets.Motions, &page.Total, &page.Bytes, &page.Authors); err != nil {
			return page, err
		}
	}
	rows, err := tx.QueryContext(ctx, query("library/works"),
		sql.Named("platform", int(input.Platform)),
		sql.Named("author", input.AuthorID),
		sql.Named("search", input.Search),
		sql.Named("sort", int(input.Sort)),
		sql.Named("seed", input.Seed),
		sql.Named("media", int(input.Media)),
		sql.Named("has_after", hasCursor(input.After)),
		sql.Named("after", input.After.Rank),
		sql.Named("after_id", input.After.ID),
		sql.Named("limit", input.Limit+1),
	)
	if err != nil {
		return page, err
	}
	ranks := make(map[string]int64)
	for rows.Next() {
		var rank int64
		work, err := scanLibraryWork(rows, &rank)
		if err != nil {
			rows.Close()
			return page, err
		}
		page.Items = append(page.Items, work)
		ranks[work.NoteID] = rank
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if len(page.Items) > input.Limit {
		page.Items = page.Items[:input.Limit]
		page.HasMore = true
	}
	if len(page.Items) == 0 {
		return page, tx.Commit()
	}
	ids := make([]string, len(page.Items))
	for index, work := range page.Items {
		ids[index] = work.NoteID
	}
	body, err := json.Marshal(ids)
	if err != nil {
		return page, err
	}
	mediaRows, err := tx.QueryContext(ctx, query("library/work_media"), sql.Named("notes", string(body)))
	if err != nil {
		return page, err
	}
	byNote := make(map[string][]library.Media, len(page.Items))
	for mediaRows.Next() {
		noteID, media, err := scanLibraryMedia(mediaRows)
		if err != nil {
			mediaRows.Close()
			return page, err
		}
		byNote[noteID] = append(byNote[noteID], media)
	}
	err = mediaRows.Err()
	mediaRows.Close()
	if err != nil {
		return page, err
	}
	for index := range page.Items {
		page.Items[index].Media = byNote[page.Items[index].NoteID]
		fillLibraryWork(&page.Items[index])
	}
	page.Next = workCursor(input, page.Items[len(page.Items)-1])
	if input.Sort == library.SortShuffle {
		page.Next.Rank = ranks[page.Next.ID]
	}
	return page, tx.Commit()
}

func (s *Store) LibraryAuthors(ctx context.Context, input library.AuthorInput) (library.AuthorPage, error) {
	page := library.AuthorPage{Items: []library.Author{}}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, query("library/authors"),
		sql.Named("sort", int(input.Sort)),
		sql.Named("platform", int(input.Platform)),
		sql.Named("search", input.Search),
		sql.Named("has_after", hasCursor(input.After)),
		sql.Named("after", input.After.Rank),
		sql.Named("after_id", input.After.ID),
		sql.Named("limit", input.Limit+1),
	)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		var author library.Author
		var total int64
		if err = rows.Scan(&author.ID, &author.Name, &author.AvatarURL, &author.Platform,
			&author.Works, &author.Images, &author.Videos, &author.Motions, &author.Bytes,
			&author.LastAtMS, &total); err != nil {
			rows.Close()
			return page, err
		}
		page.Total = total
		page.Items = append(page.Items, author)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if len(page.Items) > input.Limit {
		page.Items = page.Items[:input.Limit]
		page.HasMore = true
	}
	if len(page.Items) > 0 {
		page.Next = authorCursor(input, page.Items[len(page.Items)-1])
	}
	if err = libraryAuthorCovers(ctx, tx, page.Items); err != nil {
		return page, err
	}
	return page, tx.Commit()
}

func libraryAuthorCovers(ctx context.Context, tx *sql.Tx, authors []library.Author) error {
	if len(authors) == 0 {
		return nil
	}
	ids := make([]string, len(authors))
	for index, author := range authors {
		ids[index] = author.ID
	}
	body, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, query("library/author_covers"), sql.Named("authors", string(body)))
	if err != nil {
		return err
	}
	defer rows.Close()
	covers := make(map[string]struct {
		file string
		task string
	}, len(authors))
	for rows.Next() {
		var id, file, task string
		if err = rows.Scan(&id, &file, &task); err != nil {
			return err
		}
		covers[id] = struct {
			file string
			task string
		}{file, task}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for index := range authors {
		if cover, found := covers[authors[index].ID]; found {
			authors[index].CoverFileID, authors[index].CoverTaskID = cover.file, cover.task
		}
	}
	return nil
}

func (s *Store) LibraryAuthor(ctx context.Context, id string) (library.Author, error) {
	author := library.Author{}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return author, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, query("library/author"), sql.Named("author", id)).Scan(
		&author.ID, &author.Name, &author.AvatarURL, &author.Platform, &author.Works,
		&author.Images, &author.Videos, &author.Motions, &author.Bytes, &author.LastAtMS)
	if errors.Is(err, sql.ErrNoRows) {
		return author, library.ErrNotFound
	}
	if err != nil {
		return author, err
	}
	err = tx.QueryRowContext(ctx, query("library/author_cover"), sql.Named("author", id)).
		Scan(&author.CoverFileID, &author.CoverTaskID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return author, err
	}
	return author, tx.Commit()
}
