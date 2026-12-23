package bridge

import (
	"context"
	"errors"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"path/filepath"
)

func init() { application.RegisterEvent[downloads.EventBatch]("downloads:changed") }

type DownloadBackend interface {
	WithDownloads(context.Context, func(context.Context, *downloads.Service) error) error
	GetDownloadDefaults(context.Context) (downloads.Config, error)
}
type DownloadService struct {
	backend       DownloadBackend
	openDirectory func(string) error
}

func NewDownloadService(b DownloadBackend, openDirectory func(string) error) *DownloadService {
	return &DownloadService{backend: b, openDirectory: openDirectory}
}

func (s *DownloadService) OpenDirectory(ctx context.Context, id string) error {
	return s.backend.WithDownloads(ctx, func(ctx context.Context, d *downloads.Service) error {
		t, err := d.GetTask(ctx, id)
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(t.Config.Output.Directory)
		if err != nil {
			return errors.New("下载目录不存在或不可访问")
		}
		defer root.Close()
		info, err := root.Stat(t.RelativeDirectory)
		if err != nil || !info.IsDir() {
			return errors.New("笔记目录尚未创建")
		}
		if s.openDirectory == nil {
			return errors.New("当前环境不支持打开目录")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.openDirectory(filepath.Join(t.Config.Output.Directory, t.RelativeDirectory))
	})
}
func withDownloads[T any](ctx context.Context, b DownloadBackend, call func(context.Context, *downloads.Service) (T, error)) (result T, err error) {
	err = b.WithDownloads(ctx, func(ctx context.Context, s *downloads.Service) error { var e error; result, e = call(ctx, s); return e })
	return
}
func (s *DownloadService) GetDefaultConfig(ctx context.Context) (downloads.Config, error) {
	return s.backend.GetDownloadDefaults(ctx)
}
func (s *DownloadService) BuildPlan(ctx context.Context, i downloads.PlanInput) (downloads.Plan, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Plan, error) { return d.BuildPlan(ctx, i) })
}
func (s *DownloadService) GetCandidateOptions(ctx context.Context, id string) (downloads.CandidateOptions, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.CandidateOptions, error) {
		return d.CandidateOptions(ctx, id)
	})
}

func (s *DownloadService) GetCandidates(ctx context.Context, id string) (downloads.CandidateCatalog, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.CandidateCatalog, error) {
		return d.GetCandidates(ctx, id)
	})
}
func (s *DownloadService) CreateTasks(ctx context.Context, i downloads.CreateBatch) (downloads.Batch, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Batch, error) { return d.CreateTasks(ctx, i) })
}
func (s *DownloadService) PreviewConfiguredPlans(ctx context.Context, i downloads.ConfiguredInput) ([]downloads.ConfiguredPreview, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.ConfiguredPreview, error) {
		return d.PreviewConfiguredPlans(ctx, i)
	})
}
func (s *DownloadService) CreateConfiguredTasks(ctx context.Context, i downloads.ConfiguredInput) (downloads.Batch, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Batch, error) {
		return d.CreateConfiguredTasks(ctx, i)
	})
}
func (s *DownloadService) BuildPlans(ctx context.Context, i downloads.BatchPlanInput) ([]downloads.Plan, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.Plan, error) { return d.BuildPlans(ctx, i) })
}
func (s *DownloadService) PreviewPlans(ctx context.Context, i downloads.BatchPlanInput) ([]downloads.PlanPreview, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.PlanPreview, error) {
		return d.PreviewPlans(ctx, i)
	})
}
func (s *DownloadService) ListPresets(ctx context.Context) ([]downloads.Preset, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.Preset, error) { return d.ListPresets(ctx) })
}
func (s *DownloadService) SavePreset(ctx context.Context, i downloads.SavePreset) (downloads.Preset, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Preset, error) { return d.SavePreset(ctx, i) })
}
func (s *DownloadService) DeletePreset(ctx context.Context, id string) error {
	return s.backend.WithDownloads(ctx, func(ctx context.Context, d *downloads.Service) error { return d.DeletePreset(ctx, id) })
}
func (s *DownloadService) CreateTask(ctx context.Context, i downloads.CreateTask) (downloads.Task, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Task, error) { return d.CreateTask(ctx, i) })
}
func (s *DownloadService) GetTask(ctx context.Context, id string) (downloads.Task, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Task, error) { return d.GetTask(ctx, id) })
}
func (s *DownloadService) GetPreview(ctx context.Context, id string) (downloads.TaskPreview, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.TaskPreview, error) {
		return d.Preview(ctx, id)
	})
}
func (s *DownloadService) OpenFile(ctx context.Context, taskID, itemID string) error {
	return s.backend.WithDownloads(ctx, func(ctx context.Context, d *downloads.Service) error {
		item, err := d.File(ctx, taskID, itemID)
		if err != nil {
			return err
		}
		file, err := openResult(item.Result)
		if err != nil {
			return errors.New("文件不存在或不可访问")
		}
		file.Close()
		if s.openDirectory == nil {
			return errors.New("当前环境不支持打开文件")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.openDirectory(filepath.Join(item.Result.Root, item.Result.RelativePath))
	})
}
func (s *DownloadService) ListItemSummaries(ctx context.Context, id string) ([]downloads.ItemSummary, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.ItemSummary, error) {
		return d.ItemSummaries(ctx, id)
	})
}

func (s *DownloadService) ListTaskItems(ctx context.Context, id string) ([]downloads.Item, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]downloads.Item, error) { return d.Items(ctx, id) })
}
func (s *DownloadService) ActionTargets(ctx context.Context, input downloads.ListInput, action downloads.BatchAction) ([]string, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) ([]string, error) {
		return d.ActionTargets(ctx, input, action)
	})
}

func (s *DownloadService) ListSummaries(ctx context.Context, i downloads.ListInput) (downloads.SummaryPage, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.SummaryPage, error) {
		return d.Summaries(ctx, i)
	})
}

func (s *DownloadService) ListTasks(ctx context.Context, i downloads.ListInput) (downloads.Page, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Page, error) { return d.List(ctx, i, false) })
}
func (s *DownloadService) QueryHistory(ctx context.Context, i downloads.ListInput) (downloads.Page, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Page, error) { return d.List(ctx, i, true) })
}
func (s *DownloadService) Control(ctx context.Context, id, action string) (downloads.TaskProgress, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.TaskProgress, error) {
		return d.Control(ctx, id, action)
	})
}

func (s *DownloadService) Pause(ctx context.Context, id string) (downloads.Task, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Task, error) {
		return d.Stop(ctx, id, downloads.Paused)
	})
}
func (s *DownloadService) Cancel(ctx context.Context, id string) (downloads.Task, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Task, error) {
		return d.Stop(ctx, id, downloads.Canceled)
	})
}
func (s *DownloadService) Resume(ctx context.Context, id string) (downloads.Task, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Task, error) { return d.Resume(ctx, id) })
}
func (s *DownloadService) RetryFailed(ctx context.Context, id string) (downloads.Task, error) {
	return s.Resume(ctx, id)
}
func (s *DownloadService) ApplyBatch(ctx context.Context, input downloads.BatchCommand) (downloads.BatchResult, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.BatchResult, error) {
		return d.ApplyBatch(ctx, input)
	})
}
func (s *DownloadService) ActiveCount(ctx context.Context) (int64, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (int64, error) {
		return d.ActiveCount(ctx)
	})
}

func (s *DownloadService) TransferSnapshot(ctx context.Context) (downloads.ActiveSnapshot, error) {
	return withDownloads(ctx, s.backend, func(_ context.Context, d *downloads.Service) (downloads.ActiveSnapshot, error) {
		return d.Transfers(), nil
	})
}

func (s *DownloadService) GetActiveSnapshots(ctx context.Context) (downloads.ActiveSnapshot, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.ActiveSnapshot, error) {
		return d.Active(ctx)
	})
}
func (s *DownloadService) GetChangesSince(ctx context.Context, i downloads.ChangesInput) (downloads.Changes, error) {
	return withDownloads(ctx, s.backend, func(ctx context.Context, d *downloads.Service) (downloads.Changes, error) { return d.Changes(i), nil })
}
