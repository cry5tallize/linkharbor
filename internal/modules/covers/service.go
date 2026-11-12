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
	"strings"
	"sync"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/notes"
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
	ClearCovers(context.Context, []string) ([]string, error)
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
func Path(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:]) + ".webp"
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
	if len(d.Note.Images) == 0 {
		return nil
	}
	variants := slices.Clone(d.Note.Images[0].Variants)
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
	slices.SortStableFunc(variants, func(a, b content.ImageVariant) int { return rank(a.Scene, a.Source) - rank(b.Scene, b.Source) })
	out := []string{}
	seen := map[string]bool{}
	for _, v := range variants {
		if v.URL != "" && !seen[v.URL] {
			seen[v.URL] = true
			out = append(out, v.URL)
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
		body, err = s.fetchCover(ctx, d)
	}
	if err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "封面缓存失败，可重新解析后重试")
		return
	}
	temp, err := os.CreateTemp(s.root, ".cover-*.tmp")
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
		return
	}
	s.publish.Lock()
	defer s.publish.Unlock()
	current, err := s.repo.GetCover(s.ctx, r.NoteID)
	if err != nil || current.Generation != r.Generation || current.Suppressed {
		return
	}
	if err = replaceFile(name, filepath.Join(s.root, Path(r.NoteID))); err != nil {
		_ = s.repo.FinishCover(s.ctx, r, Failed, 0, "封面文件无法更新")
		return
	}
	_ = s.repo.FinishCover(s.ctx, r, Ready, int64(len(body)), "")
	if s.notify != nil {
		s.notify(r.NoteID)
	}
}
func (s *Service) fetchCover(ctx context.Context, d notes.Detail) ([]byte, error) {
	urls := candidateURLs(d)
	for n, address := range urls {
		if n >= 4 {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		u, err := url.Parse(address)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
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
		if err == nil && !record.Suppressed && record.Bytes > 0 {
			if _, err = os.Stat(filepath.Join(s.root, Path(id))); errors.Is(err, os.ErrNotExist) {
				_ = s.repo.FinishCover(ctx, record, Missing, 0, "")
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
	for _, id := range removed {
		if work, ok := s.active[id]; ok {
			work.cancel()
		}
		if e := os.Remove(filepath.Join(s.root, Path(id))); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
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
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(Path(id))
}
func (s *Service) Stats(ctx context.Context) (Stats, error) { return s.repo.CoverStats(ctx) }
func (s *Service) Close() error {
	s.cancel()
	s.wg.Wait()
	s.transport.CloseIdleConnections()
	return nil
}
