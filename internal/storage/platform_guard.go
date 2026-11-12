package storage

import (
	"context"
	"database/sql"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Single-column legacy identities may never change platform, including when a
// response would update an existing author's profile before inserting a note.
func guardPlatform(ctx context.Context, q rowQuerier, platform site.Platform, note, author string) error {
	var conflict bool
	if err := q.QueryRowContext(ctx, query("notes/platform_conflict"), note, platform, author, platform).Scan(&conflict); err != nil {
		return err
	}
	if conflict {
		return &notes.Failure{Kind: notes.ErrorStorage, Message: "作品或作者 ID 与其他平台冲突，已有数据未修改"}
	}
	return nil
}
