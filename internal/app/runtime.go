package app

import (
	"context"
	"errors"
	"fmt"
	dyadapter "github.com/cry5tallize/linkharbor/internal/adapters/douyin"
	ksadapter "github.com/cry5tallize/linkharbor/internal/adapters/ks"
	"github.com/cry5tallize/linkharbor/internal/adapters/mediahttp"
	"github.com/cry5tallize/linkharbor/internal/adapters/router"
	xhsadapter "github.com/cry5tallize/linkharbor/internal/adapters/xhs"
	"github.com/cry5tallize/linkharbor/internal/bridge/dto"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/covers"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/library"
	"github.com/cry5tallize/linkharbor/internal/modules/monitoring"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/search"
	"github.com/cry5tallize/linkharbor/internal/modules/settings"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"github.com/cry5tallize/linkharbor/internal/modules/thumbnailmetrics"
	"github.com/cry5tallize/linkharbor/internal/modules/userspace"
	"github.com/cry5tallize/linkharbor/internal/modules/workspace"
	"github.com/cry5tallize/linkharbor/internal/storage"
	"github.com/cry5tallize/linkharbor/internal/system/datalock"
	"github.com/cry5tallize/linkharbor/internal/system/paths"
	"github.com/cry5tallize/linkharbor/internal/system/secrets"
	"sync"
	"time"
)

const (
	Name       = "LinkHarbor"
	Version    = "0.1.0"
	Identifier = "com.cry5tallize.linkharbor"
)

var ErrNotReady = errors.New("application is not ready or is closing")

type Runtime struct {
	mu               sync.RWMutex
	profile          paths.Profile
	paths            paths.Paths
	state            dto.RuntimeState
	store            *storage.Store
	settings         *settings.Service
	accounts         *accounts.Service
	notes            *notes.Service
	sessions         *xhsadapter.Sessions
	ksSessions       *ksadapter.Sessions
	dySessions       *dyadapter.Sessions
	dyExpander       *dyadapter.Expander
	ksExpander       *ksadapter.Expander
	router           router.Router
	downloads        *downloads.Service
	parsing          *parsing.Service
	search           *search.Service
	users            *userspace.Service
	workspace        *workspace.Service
	library          *library.Service
	covers           *covers.Service
	monitoring       *monitoring.Service
	thumbnailMetrics *thumbnailmetrics.Service
	metricsStore     *storage.MetricsStore
	collection       *xhsadapter.CollectionFetcher
	parseFetcher     parsing.Fetcher
	dataLock         *datalock.Lock
	emitDownloads    func(downloads.EventBatch)
	emitNotes        func(string)
	cancel           context.CancelFunc
	ctx              context.Context
	closeErr         error
	closeOnce        sync.Once
	commands         sync.WaitGroup
}

type Option func(*Runtime)

// WithParsingFetcher supports explicitly invoked offline CLI fixtures.
func WithParsingFetcher(fetcher parsing.Fetcher) Option {
	return func(r *Runtime) { r.parseFetcher = fetcher }
}

func NewRuntime(profile paths.Profile, directory string, options ...Option) (*Runtime, error) {
	p, err := paths.Resolve(profile, directory)
	if err != nil {
		return nil, err
	}
	r := &Runtime{profile: profile, paths: p, state: dto.StateUnknown}
	for _, option := range options {
		option(r)
	}
	return r, nil
}

func (r *Runtime) Start(parent context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state == dto.StateReady {
		return nil
	}
	if r.state != dto.StateUnknown {
		return ErrNotReady
	}
	r.state = dto.StateStarting
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	r.ctx = ctx
	lock, err := datalock.Acquire(r.paths.DataDirectory)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return err
	}
	r.dataLock = lock
	store, err := storage.Open(ctx, r.paths.DatabasePath)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return fmt.Errorf("initialize application database: %w", err)
	}
	service := settings.NewService(store, time.Now)
	if err = service.Initialize(ctx); err != nil {
		cancel()
		r.state = dto.StateFailed
		return errors.Join(fmt.Errorf("initialize settings: %w", err), store.Close())
	}
	probe := &xhsadapter.AccountProbe{}
	ksProbe := &ksadapter.AccountProbe{}
	dyProbe := &dyadapter.AccountProbe{}
	protector := secrets.New()
	r.accounts = accounts.NewService(store, protector, map[site.Platform]accounts.Probe{
		site.XHS:      probe,
		site.Kuaishou: ksProbe,
		site.Douyin:   dyProbe,
	})
	r.sessions = xhsadapter.NewSessions(ctx, r.accounts)
	probe.Sessions = r.sessions
	r.ksSessions = ksadapter.NewSessions(ctx, r.accounts, ksadapter.Settings{})
	ksProbe.Sessions = r.ksSessions
	r.dySessions = dyadapter.NewSessions(ctx, r.accounts)
	dyProbe.Sessions = r.dySessions
	// One account id belongs to one platform, so invalidating both managers is
	// harmless: each only drops ids it owns.
	r.accounts.SetInvalidator(func(id string) {
		r.sessions.Invalidate(id)
		r.ksSessions.Invalidate(id)
		r.dySessions.Invalidate(id)
	})
	r.router = router.New(xhsadapter.NoteFetcher{Sessions: r.sessions}, ksadapter.NoteFetcher{Sessions: r.ksSessions})
	r.router.Douyin = dyadapter.NoteFetcher{Sessions: r.dySessions}
	r.router.DYAuthor = dyadapter.UserFetcher{Sessions: r.dySessions}
	r.dyExpander = dyadapter.NewExpander()
	r.router.DYExpander = r.dyExpander
	r.notes, err = notes.NewService(ctx, store, r.accounts, r.router, r.router)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return errors.Join(fmt.Errorf("initialize note parsing: %w", err), r.sessions.Close(), r.ksSessions.Close(), r.dySessions.Close(), r.dyExpander.Close(), store.Close())
	}
	general, err := service.Get(ctx)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return errors.Join(err, r.notes.Close(), r.sessions.Close(), r.ksSessions.Close(), r.dySessions.Close(), r.dyExpander.Close(), store.Close())
	}
	r.collection = xhsadapter.NewCollectionFetcher(r.sessions)
	r.ksExpander = ksadapter.NewExpander(ksadapter.Settings{})
	// The router dispatches every batch call by platform, so it is both the
	// resolver and the fetcher; the offline fixture replaces both when supplied.
	r.router.XHSAuthor = r.collection
	r.router.KSAuthor = ksadapter.UserFetcher{Sessions: r.ksSessions}
	r.router.Expander = r.ksExpander
	var resolver parsing.Resolver = r.router
	fetcher := parsing.Fetcher(r.router)
	if r.parseFetcher != nil {
		fetcher = r.parseFetcher
		if offline, ok := fetcher.(parsing.Resolver); ok {
			resolver = offline
		}
	}
	r.parsing, err = parsing.NewService(ctx, store, r.accounts, protector, resolver, fetcher)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return errors.Join(err, r.ksExpander.Close(), r.collection.Close(), r.notes.Close(), r.sessions.Close(), r.ksSessions.Close(), r.dySessions.Close(), r.dyExpander.Close(), store.Close())
	}
	executor := mediahttp.New(dyadapter.MediaPolicy())
	r.downloads, err = downloads.NewService(ctx, store, executor, general.MaxConcurrentNotes, r.emitDownloads)
	if err != nil {
		cancel()
		r.state = dto.StateFailed
		return errors.Join(err, executor.Close(), r.parsing.Close(), r.collection.Close(), r.notes.Close(), r.sessions.Close(), r.ksSessions.Close(), r.dySessions.Close(), r.dyExpander.Close(), store.Close())
	}
	r.downloads.SetOutputDirectoryResolver(r.resolveOutputDirectory)
	r.search = search.NewService(r.accounts, router.Search{Accounts: r.accounts, XHS: xhsadapter.SearchFetcher{Sessions: r.sessions}, DY: dyadapter.SearchFetcher{Sessions: r.dySessions}})
	r.users = userspace.NewService(r.accounts, router.Space{
		XHS: xhsadapter.UserFetcher{Sessions: r.sessions},
		KS:  ksadapter.SpaceFetcher{Sessions: r.ksSessions},
		DY:  dyadapter.SpaceFetcher{Sessions: r.dySessions},
	})
	r.workspace = workspace.NewService(store)
	r.library = library.NewService(store)
	r.covers, err = covers.New(ctx, store, r.paths.CacheDirectory, func(id string) {
		if r.emitNotes != nil {
			r.emitNotes(id)
		}
	}, dyadapter.MediaPolicy())
	if err != nil {
		cancel()
		return errors.Join(err, r.users.Close(), r.search.Close(), r.downloads.Close(), r.parsing.Close(), r.collection.Close(), r.notes.Close(), r.sessions.Close(), r.ksSessions.Close(), r.dySessions.Close(), r.dyExpander.Close(), store.Close())
	}
	// A metrics disk failure must not prevent downloads.
	r.metricsStore, err = storage.OpenMetrics(ctx, r.paths.MetricsDatabasePath)
	if err == nil {
		r.thumbnailMetrics, err = thumbnailmetrics.New(ctx, r.metricsStore)
	}
	if err != nil {
		if r.metricsStore != nil {
			_ = r.metricsStore.Close()
			r.metricsStore = nil
		}
		r.thumbnailMetrics, _ = thumbnailmetrics.New(ctx, nil)
		r.thumbnailMetrics.SetUnavailable()
	}
	r.store, r.settings, r.state = store, service, dto.StateReady
	r.monitoring = monitoring.Start(ctx, func() (monitoring.Business, error) {
		reader, writer := store.PoolStats()
		return monitoring.Business{Search: r.search.Stats(), Users: r.users.Stats(), Database: monitoring.Database{Reader: reader, Writer: writer}}, nil
	})
	return nil
}

func (r *Runtime) Close() error {
	r.closeOnce.Do(func() {
		r.mu.Lock()
		r.state = dto.StateClosing
		if r.cancel != nil {
			r.cancel()
		}
		r.mu.Unlock()
		// No new command can Add after closing. Even Wails' detached incoming
		// contexts are canceled before waiting, so no DB call outlives Close.
		r.commands.Wait()
		if r.monitoring != nil {
			r.closeErr = errors.Join(r.closeErr, r.monitoring.Close())
		}
		if r.thumbnailMetrics != nil {
			r.closeErr = errors.Join(r.closeErr, r.thumbnailMetrics.Close())
		}
		if r.metricsStore != nil {
			r.closeErr = errors.Join(r.closeErr, r.metricsStore.Close())
		}
		if r.covers != nil {
			r.closeErr = errors.Join(r.closeErr, r.covers.Close())
		}
		if r.search != nil {
			r.closeErr = errors.Join(r.closeErr, r.search.Close())
		}
		if r.users != nil {
			r.closeErr = errors.Join(r.closeErr, r.users.Close())
		}
		if r.downloads != nil {
			r.closeErr = errors.Join(r.closeErr, r.downloads.Close())
		}
		if r.parsing != nil {
			r.closeErr = errors.Join(r.closeErr, r.parsing.Close())
		}
		if r.collection != nil {
			r.closeErr = errors.Join(r.closeErr, r.collection.Close())
		}
		if r.notes != nil {
			r.closeErr = errors.Join(r.closeErr, r.notes.Close())
		}
		if r.sessions != nil {
			r.closeErr = errors.Join(r.closeErr, r.sessions.Close())
		}
		if r.dySessions != nil {
			r.closeErr = errors.Join(r.closeErr, r.dySessions.Close())
		}
		if r.dyExpander != nil {
			r.closeErr = errors.Join(r.closeErr, r.dyExpander.Close())
		}
		if r.ksSessions != nil {
			r.closeErr = errors.Join(r.closeErr, r.ksSessions.Close())
		}
		if r.ksExpander != nil {
			r.closeErr = errors.Join(r.closeErr, r.ksExpander.Close())
		}
		if r.store != nil {
			r.closeErr = errors.Join(r.closeErr, r.store.Close())
		}
		if r.dataLock != nil {
			r.closeErr = errors.Join(r.closeErr, r.dataLock.Close())
			r.dataLock = nil
		}
		r.mu.Lock()
		r.settings, r.accounts, r.notes, r.sessions, r.state = nil, nil, nil, nil, dto.StateClosed
		r.ksSessions = nil
		r.dySessions = nil
		r.dyExpander = nil
		r.ksExpander = nil
		r.downloads = nil
		r.parsing = nil
		r.search = nil
		r.users = nil
		r.workspace = nil
		r.library = nil
		r.collection = nil
		r.mu.Unlock()
	})
	return r.closeErr
}

func (r *Runtime) beginCommand(caller context.Context) (context.Context, func(), error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.state != dto.StateReady || r.ctx.Err() != nil {
		return nil, nil, ErrNotReady
	}
	r.commands.Add(1)
	ctx, cancel := context.WithCancel(caller)
	stop := context.AfterFunc(r.ctx, cancel)
	return ctx, func() { stop(); cancel(); r.commands.Done() }, nil
}

func (r *Runtime) RecordThumbnail(a thumbnailmetrics.Attempt) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.state == dto.StateReady && r.thumbnailMetrics != nil {
		r.thumbnailMetrics.Record(a)
	}
}

func (r *Runtime) ThumbnailSnapshot() thumbnailmetrics.Snapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.state != dto.StateReady || r.thumbnailMetrics == nil {
		return thumbnailmetrics.Snapshot{}
	}
	return r.thumbnailMetrics.Snapshot()
}

func (r *Runtime) GetGeneral(caller context.Context) (settings.General, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return settings.General{}, err
	}
	defer done()
	return r.settings.Get(ctx)
}

func (r *Runtime) MonitoringView(caller context.Context, input monitoring.Query) (monitoring.View, error) {
	_, done, err := r.beginCommand(caller)
	if err != nil {
		return monitoring.View{}, err
	}
	defer done()
	return r.monitoring.View(input), nil
}

func (r *Runtime) resolveOutputDirectory(ctx context.Context) (string, error) {
	g, err := r.settings.Get(ctx)
	if err != nil {
		return "", err
	}
	if g.OutputDirectory != "" {
		return g.OutputDirectory, nil
	}
	return r.paths.DownloadDirectory, nil
}

func (r *Runtime) GetDownloadDefaults(caller context.Context) (downloads.Config, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return downloads.Config{}, err
	}
	defer done()
	directory, err := r.resolveOutputDirectory(ctx)
	if err != nil {
		return downloads.Config{}, err
	}
	return downloads.Defaults(directory), nil
}

func (r *Runtime) WithAccounts(caller context.Context, call func(context.Context, *accounts.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.accounts)
}

func (r *Runtime) WithNotes(caller context.Context, call func(context.Context, *notes.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.notes)
}

func (r *Runtime) WithParsing(caller context.Context, call func(context.Context, *parsing.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.parsing)
}
func (r *Runtime) WithSearch(caller context.Context, call func(context.Context, *search.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.search)
}

func (r *Runtime) WithUsers(caller context.Context, call func(context.Context, *userspace.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.users)
}
func (r *Runtime) WithWorkspace(caller context.Context, call func(context.Context, *workspace.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.workspace)
}

func (r *Runtime) WithLibrary(caller context.Context, call func(context.Context, *library.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.library)
}

// SetDownloadEmitter is wired before Start; CLI runtimes leave it nil.
func (r *Runtime) SetDownloadEmitter(emit func(downloads.EventBatch)) { r.emitDownloads = emit }
func (r *Runtime) WithDownloads(caller context.Context, call func(context.Context, *downloads.Service) error) error {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return err
	}
	defer done()
	return call(ctx, r.downloads)
}

func (r *Runtime) UpdateGeneral(caller context.Context, input settings.UpdateGeneral) (settings.General, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return settings.General{}, err
	}
	defer done()
	result, err := r.settings.Update(ctx, input)
	if err == nil {
		r.downloads.SetConcurrency(result.MaxConcurrentNotes)
	}
	return result, err
}

func (r *Runtime) Bootstrap(caller context.Context) (dto.Bootstrap, error) {
	ctx, done, err := r.beginCommand(caller)
	if err != nil {
		return dto.Bootstrap{}, err
	}
	defer done()
	g, err := r.settings.Get(ctx)
	if err != nil {
		return dto.Bootstrap{}, err
	}
	return dto.Bootstrap{Name: Name, Version: Version, Profile: r.profile, State: dto.StateReady,
		DataDirectory: r.paths.DataDirectory, DefaultDownloadDirectory: r.paths.DownloadDirectory, SchemaVersion: r.store.SchemaVersion(), Settings: g}, nil
}
