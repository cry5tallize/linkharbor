package bridge_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/app"
	"github.com/cry5tallize/linkharbor/internal/bridge"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
	"github.com/cry5tallize/linkharbor/internal/system/paths"
)

func TestDownloadHistoryOpensPersistedNoteDirectory(t *testing.T) {
	ctx := context.Background()
	runtime, err := app.NewRuntime(paths.Development, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	var detail notes.Detail
	err = runtime.WithNotes(ctx, func(ctx context.Context, service *notes.Service) error {
		var err error
		detail, err = service.ImportPayload(ctx, notes.Payload{Raw: []byte(`{}`), Note: xhssdk.Note{
			ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Title: "笔记 #100%", User: xhssdk.NoteUser{ID: "author", Nickname: "作者 昵称"},
		}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var opened string
	var launchError error
	service := bridge.NewDownloadService(runtime, func(path string) error {
		opened = path
		return launchError
	})
	config := downloads.Defaults(filepath.Join(t.TempDir(), "下载目录 #100%"))
	task, err := service.CreateTask(ctx, downloads.CreateTask{RequestID: "directory-test", SnapshotID: detail.Snapshot.ID, Config: config})
	if err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for task.State != downloads.Succeeded {
		select {
		case <-deadline.Done():
			t.Fatalf("download did not finish: %+v", task)
		case <-ticker.C:
		}
		task, err = service.GetTask(ctx, task.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	summary, err := service.ListSummaries(ctx, downloads.ListInput{Page: 1, Limit: 20, Sort: "smart"})
	if err != nil || len(summary.Items) != 1 || summary.Items[0].ID != task.ID || summary.Items[0].Preview == nil {
		t.Fatalf("summary = %+v, error = %v", summary, err)
	}
	original, err := service.GetTask(ctx, summary.Items[0].ID)
	if err != nil || original.Config.Output.Directory != config.Output.Directory || original.SnapshotID != summary.Items[0].SnapshotID {
		t.Fatalf("original download configuration unavailable: %v", err)
	}
	history, err := service.QueryHistory(ctx, downloads.ListInput{Limit: 50})
	if err != nil || len(history.Items) != 1 {
		t.Fatalf("history = %+v, error = %v", history, err)
	}
	want := filepath.Join(task.Config.Output.Directory, task.RelativeDirectory)
	if err = service.OpenDirectory(ctx, history.Items[0].ID); err != nil || opened != want {
		t.Fatalf("opened = %q, want %q, error = %v", opened, want, err)
	}
	launchError = errors.New("native launch failed")
	if err = service.OpenDirectory(ctx, task.ID); !errors.Is(err, launchError) {
		t.Fatalf("native launch failure was hidden: %v", err)
	}
	if err = os.Rename(want, want+"_moved"); err != nil {
		t.Fatal(err)
	}
	opened = ""
	if err = service.OpenDirectory(ctx, task.ID); err == nil || opened != "" {
		t.Fatal("missing note directory reached the native opener", err)
	}
	if err = os.Rename(task.Config.Output.Directory, task.Config.Output.Directory+"_moved"); err != nil {
		t.Fatal(err)
	}
	if err = service.OpenDirectory(ctx, task.ID); err == nil || opened != "" {
		t.Fatal("missing output root reached the native opener", err)
	}
}
