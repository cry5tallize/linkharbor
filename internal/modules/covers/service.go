package covers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/mediarequest"
)

type State int8

const (
	Missing State = 0
	Pending State = 1
	Ready   State = 2
	Failed  State = 3
	Working State = 4
)

type Record struct {
	NoteID, SnapshotID string
	Platform           site.Platform
	CachedSnapshotID   string
	Generation         int64
	State              State
	Suppressed         bool
	Bytes, CachedAtMS  int64
	Error              string
}
type Stats struct {
	Count  int64 `json:"count"`
	Bytes  int64 `json:"bytes"`
	Failed int64 `json:"failed"`
}
type Repository interface {
	ClaimCover(context.Context) (Record, error)
	GetCover(context.Context, string) (Record, error)
	FinishCover(context.Context, Record, State, int64, string) error
	ClearCovers(context.Context, []string) ([]Record, error)
	EnsureCovers(context.Context, []string) error
	RecoverCovers(context.Context) error
	GetSnapshot(context.Context, string) (notes.Detail, error)
	CoverStats(context.Context) (Stats, error)
}
type Service struct {
	policy    mediarequest.Policy
	repo      Repository
	root      string
	ctx       context.Context
	cancel    context.CancelFunc
	client    *http.Client
	transport *http.Transport
	wg        sync.WaitGroup
	publish   sync.Mutex
	notify    func(string)
	active    map[string]coverWork
}
type coverWork struct {
	generation int64
	cancel     context.CancelFunc
}

func New(parent context.Context, r Repository, root string, notify func(string), policies ...mediarequest.Policy) (*Service, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if err := r.RecoverCovers(parent); err != nil {
		return nil, err
	}
	stale, _ := filepath.Glob(filepath.Join(root, ".cover-*.tmp"))
	sharded, _ := filepath.Glob(filepath.Join(root, "[0-9a-f][0-9a-f]", ".cover-*.tmp"))
	stale = append(stale, sharded...)
	for _, name := range stale {
		_ = os.Remove(name)
	}
	ctx, cancel := context.WithCancel(parent)
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 4
	t.MaxIdleConnsPerHost = 2
	t.ResponseHeaderTimeout = 10 * time.Second
	s := &Service{repo: r, root: root, ctx: ctx, cancel: cancel, transport: t, client: &http.Client{Transport: t, Timeout: 15 * time.Second}}
	if len(policies) > 0 {
		s.policy = policies[0]
	}
	s.notify = notify
	s.active = make(map[string]coverWork)
	for n := 0; n < 2; n++ {
		s.wg.Add(1)
		go s.worker()
	}
	return s, nil
}
func legacyPath(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:]) + ".webp"
}

func (r Record) path() string {
	h := sha256.Sum256([]byte(strconv.Itoa(int(r.Platform)) + "\x00" + r.NoteID))
	key := hex.EncodeToString(h[:])
	return filepath.Join(key[:2], key+".webp")
}

func (s *Service) openFile(r Record) (*os.File, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(r.path())
	if errors.Is(err, os.ErrNotExist) {
		return root.Open(legacyPath(r.NoteID))
	}
	return f, err
}
func (s *Service) worker() {
	defer s.wg.Done()
	for {
		if s.ctx.Err() != nil {
			return
		}
		r, err := s.repo.ClaimCover(s.ctx)
		if err != nil {
			timer := time.NewTimer(2 * time.Second)
			select {
			case <-s.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		s.build(r)
	}
}
func candidateURLs(d notes.Detail) []string {
	var variants []content.ImageVariant
	if d.Note.Type == "video" {
		variants = d.Note.VideoCover()
	} else if len(d.Note.Images) > 0 {
		variants = d.Note.Images[0].Variants
	}
	if len(variants) == 0 {
		return nil
	}
	variants = slices.Clone(variants)
	rank := func(scene, source string) int {
		v := strings.ToUpper(scene)
		if strings.Contains(v, "DFT") || source == "url_default" {
			return 0
		}
		if strings.Contains(v, "PRV") || strings.Contains(v, "PRE") || source == "url_pre" {
			return 1
		}
		return 2
	}
	if d.Note.Type != "video" || d.Note.Video == nil || len(d.Note.Video.CoverVariants) == 0 {
		slices.SortStableFunc(variants, func(a, b content.ImageVariant) int { return rank(a.Scene, a.Source) - rank(b.Scene, b.Source) })
	}
	out := []string{}
	seen := map[string]bool{}
	for _, v := range variants {
		for _, address := range append([]string{v.URL}, v.BackupURLs...) {
			address = strings.TrimSpace(address)
			u, err := url.Parse(address)
			if err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && !seen[address] {
				seen[address] = true
				out = append(out, address)
			}
		}
	}
	return out
}
func (s *Service) build(r Record) {
	s.publish.Lock()
	latest, err := s.repo.GetCover(s.ctx, r.NoteID)
	if err != nil || latest.Generation != r.Generation || latest.Suppressed {
		s.publish.Unlock()
		return
	}
	if old, ok := s.active[r.NoteID]; ok {
		old.cancel()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.active[r.NoteID] = coverWork{r.Generation, cancel}
	s.publish.Unlock()
	defer func() {
		cancel()
		s.publish.Lock()
		if current, ok := s.active[r.NoteID]; ok && current.generation == r.Generation {
			delete(s.active, r.NoteID)
		}
		s.publish.Unlock()
	}()
	d, err := s.repo.GetSnapshot(ctx, r.SnapshotID)
	var body []byte
	if err == nil {
		if s.reuseVideoCover(ctx, r, d) {
			return
		}
		body, err = s.fetchCover(ctx, d)
	}
	if err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "封面缓存失败，可重新解析后重试")
		return
	}
	dest := filepath.Join(s.root, r.path())
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "缓存目录不可写")
		return
	}
	temp, err := os.CreateTemp(filepath.Dir(dest), ".cover-*.tmp")
	if err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "缓存目录不可写")
		return
	}
	name := temp.Name()
	defer os.Remove(name)
	_, err = temp.Write(body)
	closeErr := temp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "封面文件无法写入")
		return
	}
	s.publish.Lock()
	defer s.publish.Unlock()
	current, err := s.repo.GetCover(s.ctx, r.NoteID)
	if err != nil || current.Generation != r.Generation || current.Suppressed {
		return
	}
	if err = replaceFile(name, dest); err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "封面文件无法更新")
		return
	}
	_ = s.repo.FinishCover(s.ctx, r, Ready, int64(len(body)), "")
	if s.notify != nil {
		s.notify(r.NoteID)
	}
}

// A reparse that returns the same poster candidates does not need to fetch
// them again. Keep the generation check used by ordinary publishing.
func (s *Service) reuseVideoCover(ctx context.Context, r Record, d notes.Detail) bool {
	if d.Note.Type != "video" || r.Bytes == 0 || r.CachedSnapshotID == "" {
		return false
	}
	previous, err := s.repo.GetSnapshot(ctx, r.CachedSnapshotID)
	urls := candidateURLs(d)
	if err != nil || previous.Note.Type != "video" || len(urls) == 0 || !slices.Equal(urls, candidateURLs(previous)) {
		return false
	}
	s.publish.Lock()
	defer s.publish.Unlock()
	current, err := s.repo.GetCover(ctx, r.NoteID)
	if err != nil || current.Generation != r.Generation || current.Suppressed {
		return false
	}
	f, err := s.openFile(current)
	if err != nil {
		return false
	}
	defer f.Close()
	if !validVideoCover(f) {
		return false
	}
	if err = s.repo.FinishCover(ctx, r, Ready, r.Bytes, ""); err != nil {
		return false
	}
	if s.notify != nil {
		s.notify(r.NoteID)
	}
	return true
}
func (s *Service) fetchCover(ctx context.Context, d notes.Detail) ([]byte, error) {
	if d.Note.Type == "video" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
	}
	urls := candidateURLs(d)
	for n, address := range urls {
		if n >= 4 {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", s.policy.UserAgent(req.URL.Hostname()))
		req.Header.Set("Referer", mediarequest.Referer(req.URL.Hostname()))
		response, err := s.client.Do(req)
		if err != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(response.Body, 12*1024*1024+1))
		response.Body.Close()
		if e != nil || response.StatusCode != 200 || len(raw) > 12*1024*1024 {
			continue
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(raw))
		if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16*1024*1024 {
			continue
		}
		img, _, e := image.Decode(bytes.NewReader(raw))
		if e != nil {
			continue
		}
		w, h := cfg.Width, cfg.Height
		if max(w, h) > 640 {
			scale := 640 / float64(max(w, h))
			w = max(1, int(float64(w)*scale))
			h = max(1, int(float64(h)*scale))
			dst := image.NewNRGBA(image.Rect(0, 0, w, h))
			draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
			img = dst
		}
		var out bytes.Buffer
		if e = webp.Encode(&out, img, webp.Options{Quality: 99, Method: 6}); e == nil {
			return out.Bytes(), nil
		}
	}
	return nil, errors.New("no decodable cover")
}
func (s *Service) Ensure(ctx context.Context, ids []string) error {
	s.publish.Lock()
	defer s.publish.Unlock()
	for _, id := range ids {
		record, err := s.repo.GetCover(ctx, id)
		if err == nil && !record.Suppressed && record.State == Ready && record.Bytes > 0 {
			var f *os.File
			if f, err = s.openFile(record); errors.Is(err, os.ErrNotExist) {
				_ = s.repo.FinishCover(ctx, record, Missing, 0, "")
			} else if err == nil {
				_ = f.Close()
			}
		}
	}
	return s.repo.EnsureCovers(ctx, ids)
}
func (s *Service) Clear(ctx context.Context, ids []string) error {
	s.publish.Lock()
	defer s.publish.Unlock()
	removed, err := s.repo.ClearCovers(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range removed {
		if work, ok := s.active[r.NoteID]; ok {
			work.cancel()
		}
		for _, path := range []string{r.path(), legacyPath(r.NoteID)} {
			if e := os.Remove(filepath.Join(s.root, path)); e != nil && !errors.Is(e, os.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}
	if s.notify != nil {
		s.notify("")
	}
	return err
}
func (s *Service) Open(ctx context.Context, id, snapshot string) (*os.File, error) {
	s.publish.Lock()
	defer s.publish.Unlock()
	r, err := s.repo.GetCover(ctx, id)
	if err != nil || r.Suppressed || r.Bytes == 0 || (snapshot != "" && snapshot != r.CachedSnapshotID) {
		return nil, os.ErrNotExist
	}
	return s.openFile(r)
}

func validVideoCover(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return false
	}
	cfg, err := webp.DecodeConfig(io.LimitReader(f, 2<<20))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 640 || cfg.Height > 640 {
		return false
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	if _, err = webp.Decode(io.LimitReader(f, 2<<20)); err != nil {
		return false
	}
	_, err = f.Seek(0, io.SeekStart)
	return err == nil
}

// OpenVideo gives an already queued video poster a bounded head start without
// holding the decode gate. A matching poster from a reparse can serve older downloads.
func (s *Service) OpenVideo(ctx context.Context, id, snapshot string) (*os.File, error) {
	if snapshot == "" {
		return nil, os.ErrNotExist
	}
	var requested []string
	var loaded, videoSnapshot bool
	loadRequested := func() {
		if !loaded {
			loaded = true
			d, err := s.repo.GetSnapshot(ctx, snapshot)
			videoSnapshot = err == nil && d.Note.ID == id && d.Note.Type == "video"
			if videoSnapshot {
				requested = candidateURLs(d)
			}
		}
	}
	var poll *time.Ticker
	var deadline *time.Timer
	for {
		s.publish.Lock()
		r, err := s.repo.GetCover(ctx, id)
		if err != nil || r.Suppressed {
			s.publish.Unlock()
			return nil, os.ErrNotExist
		}
		var f *os.File
		if r.Bytes > 0 && r.CachedSnapshotID != "" {
			f, _ = s.openFile(r)
		}
		s.publish.Unlock()
		if f != nil {
			matches := r.CachedSnapshotID == snapshot
			if !matches {
				loadRequested()
				if videoSnapshot {
					cached, err := s.repo.GetSnapshot(ctx, r.CachedSnapshotID)
					// A historical video without a poster can use the poster found by
					// a later parse of the same work. Do not replace a different poster.
					matches = err == nil && cached.Note.ID == id && cached.Note.Type == "video" &&
						(len(requested) == 0 || slices.Equal(requested, candidateURLs(cached)))
				}
			}
			if matches && validVideoCover(f) {
				return f, nil
			}
			_ = f.Close()
		}
		if r.SnapshotID != snapshot || (r.State != Pending && r.State != Working) {
			return nil, os.ErrNotExist
		}
		loadRequested()
		if len(requested) == 0 {
			return nil, os.ErrNotExist
		}
		if poll == nil {
			poll = time.NewTicker(100 * time.Millisecond)
			defer poll.Stop()
			deadline = time.NewTimer(15 * time.Second)
			defer deadline.Stop()
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, os.ErrNotExist
		case <-poll.C:
		}
	}
}
func (s *Service) Stats(ctx context.Context) (Stats, error) { return s.repo.CoverStats(ctx) }
func (s *Service) Close() error {
	s.cancel()
	s.wg.Wait()
	s.transport.CloseIdleConnections()
	return nil
}
