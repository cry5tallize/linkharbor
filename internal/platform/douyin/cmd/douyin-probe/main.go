package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
	"github.com/joho/godotenv"
)

func main() {
	var (
		dir         = flag.String("dir", ".", "包含 .env / targets.json 的目录；输出也默认放在这里")
		envPath     = flag.String("env", "", "显式指定 .env 路径（优先于 -dir）")
		outDir      = flag.String("out", "", "显式指定输出目录")
		targetsPath = flag.String("targets", "", "显式指定 targets.json 路径")
		maxPages    = flag.Int("pages", 0, "每个用户最多抓取的作品页数（0 = 全部）")
		timeout     = flag.Duration("timeout", 60*time.Second, "单次请求超时")
		noDynamic   = flag.Bool("no-dynamic-mstoken", false, "关闭 mssdk 动态 msToken，改用随机 token")
		debug       = flag.Bool("debug", false, "打开 SDK debug 日志")
		replay      = flag.String("replay", "", "重新解码已有 probe 输出目录（不发新请求）")
	)
	flag.Parse()

	if *replay != "" {
		if err := Replay(*replay); err != nil {
			fmt.Fprintln(os.Stderr, "replay error:", err)
			os.Exit(1)
		}
		return
	}

	if err := run(*dir, *envPath, *outDir, *targetsPath, *maxPages, *timeout, *noDynamic, *debug); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(dir, envPath, outDir, targetsPath string, maxPages int, timeout time.Duration, noDynamic, debug bool) error {
	envFile, err := resolveEnv(dir, envPath)
	if err != nil {
		return err
	}
	if err := godotenv.Overload(envFile); err != nil {
		return fmt.Errorf("load %s: %w", envFile, err)
	}
	cookie := strings.TrimSpace(os.Getenv("DY_COOKIES"))
	if cookie == "" {
		return fmt.Errorf("DY_COOKIES 为空；请在 %s 中配置", envFile)
	}

	resolvedTargets := targetsPath
	if resolvedTargets == "" {
		candidate := filepath.Join(dir, "targets.json")
		if fileExists(candidate) {
			resolvedTargets = candidate
		}
	}
	targets, err := loadTargets(resolvedTargets)
	if err != nil {
		return err
	}
	if len(targets.UserURLs) == 0 && len(targets.WorkURLs) == 0 &&
		len(targets.SearchQueries) == 0 && !boolValue(targets.CheckMyIdentity) {
		return fmt.Errorf("没有目标：编辑 cmd/douyin-probe/targets.go，或在 %s 放 targets.json", dir)
	}

	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	logger := douyin.NewSlogLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	client, err := douyin.New(douyin.Config{
		Cookie:                cookie,
		Timeout:               timeout,
		Logger:                logger,
		DisableDynamicMSToken: noDynamic,
	})
	if err != nil {
		return err
	}
	defer client.Close()

	runID := time.Now().Format("20060102-150405")
	output := outDir
	if output == "" {
		output = filepath.Join(dir, "probe_out", runID)
	}
	recorder, err := NewRecorder(output, runID)
	if err != nil {
		return err
	}
	defer recorder.Close()

	fmt.Printf("env:     %s\n", envFile)
	if resolvedTargets != "" {
		fmt.Printf("targets: %s\n", resolvedTargets)
	} else {
		fmt.Println("targets: cmd/douyin-probe/targets.go")
	}
	fmt.Printf("output:  %s\n", output)

	ctx := context.Background()
	if boolValue(targets.CheckMyIdentity) {
		runIdentity(ctx, client, recorder, timeout)
	}
	for _, userURL := range targets.UserURLs {
		runUser(ctx, client, recorder, userURL, maxPages, timeout)
	}
	for _, workURL := range targets.WorkURLs {
		runWork(ctx, client, recorder, workURL, timeout)
	}
	for _, query := range targets.SearchQueries {
		for _, searchType := range targets.SearchTypes {
			runSearch(ctx, client, recorder, query, searchType, timeout)
		}
	}

	fmt.Printf("\nprobe complete: %d requests, %d errors\noutput: %s\n", recorder.Total(), recorder.ErrorCount(), recorder.Dir())
	return nil
}

func runIdentity(ctx context.Context, client *douyin.Client, recorder *Recorder, timeout time.Duration) {
	start := time.Now()
	reqCtx, cancel := withTimeout(ctx, timeout)
	uidResp, err := client.GetMyUIDRaw(reqCtx)
	cancel()
	printEntry(recorder.Record("my_uid", "self", "/aweme/v1/web/query/user/", 0, start, responsePtr(uidResp), err, "MyUID"))

	start = time.Now()
	reqCtx, cancel = withTimeout(ctx, timeout)
	secUID, err := client.GetMySecUID(reqCtx)
	cancel()
	printEntry(recorder.RecordValue("my_sec_uid", "self", "creator user/info + /user/self", start, secUID, err))
}

func runUser(ctx context.Context, client *douyin.Client, recorder *Recorder, userURL string, maxPages int, timeout time.Duration) {
	start := time.Now()
	reqCtx, cancel := withTimeout(ctx, timeout)
	info, err := client.GetUserInfoRaw(reqCtx, userURL)
	cancel()
	printEntry(recorder.Record("user_info", userURL, "/aweme/v1/web/user/profile/other/", 0, start, responsePtr(info), err, "UserProfile"))

	cursor := "0"
	for page := 1; ; page++ {
		if maxPages > 0 && page > maxPages {
			break
		}
		start := time.Now()
		reqCtx, cancel := withTimeout(ctx, timeout)
		resp, err := client.GetUserWorksRaw(reqCtx, userURL, cursor)
		cancel()
		entry := recorder.Record("user_works", userURL, "/aweme/v1/web/aweme/post/", page, start, responsePtr(resp), err, "UserWorksPage")
		printEntry(entry)
		if !hasResponse(resp) {
			break
		}
		var payload struct {
			MaxCursor douyin.FlexString `json:"max_cursor"`
			HasMore   douyin.FlexInt64  `json:"has_more"`
		}
		if jsonErr := resp.JSON(&payload); jsonErr != nil {
			break
		}
		next := string(payload.MaxCursor)
		if payload.HasMore != 1 || next == "" || next == cursor {
			break
		}
		cursor = next
	}
}

func runWork(ctx context.Context, client *douyin.Client, recorder *Recorder, workURL string, timeout time.Duration) {
	start := time.Now()
	reqCtx, cancel := withTimeout(ctx, timeout)
	resp, err := client.GetWorkInfoRaw(reqCtx, workURL)
	cancel()
	printEntry(recorder.Record("work_info", workURL, "/aweme/v1/web/aweme/detail/", 0, start, responsePtr(resp), err, "WorkDetail"))
}

func runSearch(ctx context.Context, client *douyin.Client, recorder *Recorder, query, searchType string, timeout time.Duration) {
	start := time.Now()
	reqCtx, cancel := withTimeout(ctx, timeout)
	defer cancel()

	var (
		resp     douyin.Response
		err      error
		kind     string
		apiPath  string
		typedTyp string
	)
	switch searchType {
	case "general":
		kind, apiPath, typedTyp = "search_general", "/aweme/v1/web/general/search/single/", "SearchGeneralResult"
		resp, err = client.SearchGeneralRaw(reqCtx, query, douyin.SearchGeneralOptions{})
	case "user":
		kind, apiPath, typedTyp = "search_user", "/aweme/v1/web/discover/search/", "SearchUserResult"
		resp, err = client.SearchUserRaw(reqCtx, query, douyin.SearchUserOptions{})
	case "live":
		kind, apiPath, typedTyp = "search_live", "/aweme/v1/web/live/search/", "SearchLiveResult"
		resp, err = client.SearchLiveRaw(reqCtx, query, douyin.SearchLiveOptions{})
	default:
		fmt.Fprintf(os.Stderr, "unknown search type %q\n", searchType)
		return
	}
	printEntry(recorder.Record(kind, query, apiPath, 0, start, responsePtr(resp), err, typedTyp))
}

func printEntry(entry Entry) {
	status := ""
	if entry.StatusCode != 0 {
		status = fmt.Sprintf(" HTTP %d", entry.StatusCode)
	}
	errText := ""
	if entry.Error != "" {
		errText = " error=" + entry.Error
	}
	fmt.Printf("[%-10s] %s%s%s raw=%d typed=%s\n",
		entry.Kind, entry.Input, status, errText, entry.RawBytes, entry.TypedFile)
}

func resolveEnv(dir, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	for _, candidate := range []string{
		filepath.Join(dir, ".env"),
		filepath.Join(dir, "..", ".env"),
		filepath.Join(dir, "..", "..", ".env"),
	} {
		if fileExists(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("在 %s 及其父目录没有找到 .env；请用 -env 指定", dir)
}

func withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, timeout)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func boolValue(value *bool) bool {
	return value != nil && *value
}
