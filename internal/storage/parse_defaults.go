package storage

import (
	"context"
	"encoding/json"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"time"
)

func (s *Store) ParseDownloadDefaults(ctx context.Context) (downloads.Config, error) {
	var raw string
	var c downloads.Config
	err := s.reader.QueryRowContext(ctx, query("settings/parse_download_get")).Scan(&raw)
	if err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(raw), &c)
	return c, err
}
func (s *Store) SaveParseDownloadDefaults(ctx context.Context, c downloads.Config) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = s.writer.ExecContext(ctx, query("settings/parse_download_save"), string(raw), time.Now().UnixMilli())
	return err
}
