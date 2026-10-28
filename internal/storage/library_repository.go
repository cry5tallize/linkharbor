package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/library"
)

// The library is a projection over persisted download results. Every query
// filters to successfully saved or reused files, ignores plan rows that never
// produced a path, and collapses rows that point at the same physical file so a
// re-download does not duplicate a card.

func scanLibraryItem(row scanner) (library.Item, error) {
	var item library.Item
	var root string
	var width, height, imageIndex sql.NullInt64
	err := row.Scan(&item.ID, &item.TaskID, &item.NoteID, &item.SnapshotID, &item.Title,
		&item.AuthorID, &item.AuthorName, &item.AuthorAvatar, &item.Platform, &item.Kind,
		&item.RelativePath, &root, &item.Bytes, &width, &height, &item.Format, &item.CodecGroup,
		&imageIndex, &item.CoverURL, &item.DownloadedAtMS, &item.CompletedAtMS, &item.Sequence)
	if errors.Is(err, sql.ErrNoRows) {
		return item, library.ErrNotFound
	}
	if err != nil {
		return item, err
	}
	item.AbsolutePath = filepath.Join(root, item.RelativePath)
	if root == "" {
		item.AbsolutePath = item.RelativePath
	}
	item.Width = nullableInt64(width)
	item.Height = nullableInt64(height)
	item.ImageIndex = nullableInt(imageIndex)
	return item, nil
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

func libraryCursor(input library.Input, item library.Item) library.Cursor {
	rank := -item.DownloadedAtMS
	switch input.Sort {
	case library.SortOldest:
		rank = item.DownloadedAtMS
	case library.SortLargest:
		rank = -item.Bytes
	}
	return library.Cursor{Rank: rank, Sequence: item.Sequence, ID: item.ID}
}

func authorCursor(input library.AuthorInput, author library.Author) library.Cursor {
	rank := -author.LastAtMS
	if input.Sort == library.AuthorFiles {
		rank = -author.Files
	}
	return library.Cursor{Rank: rank, ID: author.ID}
}

func hasCursor(cursor library.Cursor) int {
	if cursor.ID == "" {
		return 0
	}
	return 1
}

func (s *Store) LibraryItems(ctx context.Context, input library.Input) (library.Page, error) {
	page := library.Page{Items: []library.Item{}}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	if hasCursor(input.After) == 0 {
		if err = tx.QueryRowContext(ctx, query("library/facets"),
			sql.Named("media", int(input.Media)),
			sql.Named("platform", int(input.Platform)),
			sql.Named("author", input.AuthorID),
			sql.Named("search", input.Search),
		).Scan(&page.Facets.Files, &page.Facets.Images, &page.Facets.Videos,
			&page.Facets.Motions, &page.Facets.Documents, &page.Facets.Authors,
			&page.Facets.Bytes, &page.Total, &page.Bytes, &page.Authors); err != nil {
			return page, err
		}
	}
	rows, err := tx.QueryContext(ctx, query("library/files"),
		sql.Named("media", int(input.Media)),
		sql.Named("platform", int(input.Platform)),
		sql.Named("author", input.AuthorID),
		sql.Named("search", input.Search),
		sql.Named("sort", int(input.Sort)),
		sql.Named("has_after", hasCursor(input.After)),
		sql.Named("after", input.After.Rank),
		sql.Named("after_seq", input.After.Sequence),
		sql.Named("after_id", input.After.ID),
		sql.Named("limit", input.Limit+1),
	)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanLibraryItem(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	rows.Close()
	if len(page.Items) > input.Limit {
		page.Items = page.Items[:input.Limit]
		page.HasMore = true
	}
	if len(page.Items) > 0 {
		page.Next = libraryCursor(input, page.Items[len(page.Items)-1])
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
			&author.Files, &author.Notes, &author.Images, &author.Videos, &author.Motions,
			&author.Documents, &author.Bytes, &author.LastAtMS, &total); err != nil {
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
		&author.ID, &author.Name, &author.AvatarURL, &author.Platform, &author.Files,
		&author.Notes, &author.Images, &author.Videos, &author.Motions, &author.Documents,
		&author.Bytes, &author.LastAtMS)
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
