package bridge

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/covers"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/wailsapp/wails/v3/pkg/application"
	"net/http"
	"os"
	"strings"
)

func init() { application.RegisterEvent[string]("notes:changed") }

type NoteManagementBackend interface {
	ParseDownloadDefaults(context.Context) (downloads.Config, error)
	SaveParseDownloadDefaults(context.Context, downloads.Config) error
	EnsureNoteCovers(context.Context, []string) error
	ClearNoteCovers(context.Context, []string) error
	RemoveNotes(context.Context, []string) error
	ReparseNotes(context.Context, parsing.ReparseInput) (parsing.ReparseResult, error)
	NoteCoverStats(context.Context) (covers.Stats, error)
	OpenNoteCover(context.Context, string, string) (*os.File, error)
}

func (s *NoteManagementService) GetDownloadDefaults(ctx context.Context) (downloads.Config, error) {
	return s.backend.ParseDownloadDefaults(ctx)
}
func (s *NoteManagementService) SaveDownloadDefaults(ctx context.Context, c downloads.Config) error {
	return s.backend.SaveParseDownloadDefaults(ctx, c)
}

type NoteManagementService struct{ backend NoteManagementBackend }

func NewNoteManagementService(b NoteManagementBackend) *NoteManagementService {
	return &NoteManagementService{b}
}
func (s *NoteManagementService) EnsureCovers(ctx context.Context, ids []string) error {
	return s.backend.EnsureNoteCovers(ctx, ids)
}
func (s *NoteManagementService) ClearCovers(ctx context.Context, ids []string) error {
	return s.backend.ClearNoteCovers(ctx, ids)
}
func (s *NoteManagementService) Remove(ctx context.Context, ids []string) error {
	return s.backend.RemoveNotes(ctx, ids)
}
func (s *NoteManagementService) Reparse(ctx context.Context, input parsing.ReparseInput) (parsing.ReparseResult, error) {
	return s.backend.ReparseNotes(ctx, input)
}
func (s *NoteManagementService) CoverStats(ctx context.Context) (covers.Stats, error) {
	return s.backend.NoteCoverStats(ctx)
}
func NoteCoverHandler(b NoteManagementBackend, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/note-cover/") {
			next.ServeHTTP(w, r)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/note-cover/")
		if !site.ValidNoteID(id) || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		f, err := b.OpenNoteCover(r.Context(), id, r.URL.Query().Get("snapshot"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, "cover.webp", info.ModTime(), f)
	})
}
