package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func TestLoadTargets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "targets.json")
	data := `{"user_urls":["u1","u1",""],"work_urls":["w1"],"check_my_identity":false}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	targets, err := loadTargets(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets.UserURLs) != 1 || targets.UserURLs[0] != "u1" {
		t.Fatalf("user urls = %v", targets.UserURLs)
	}
	if len(targets.WorkURLs) != 1 || targets.WorkURLs[0] != "w1" {
		t.Fatalf("work urls = %v", targets.WorkURLs)
	}
	if targets.CheckMyIdentity == nil || *targets.CheckMyIdentity {
		t.Fatal("check_my_identity should be false")
	}
}

func TestMakeSlug(t *testing.T) {
	slug := makeSlug("user_info", "https://www.douyin.com/user/MS4wLjABAAAA?from=1", 0)
	if strings.ContainsAny(slug, "/?&=") {
		t.Fatalf("unsafe slug: %q", slug)
	}
	if !strings.Contains(slug, "MS4wLjABAAAA") {
		t.Fatalf("slug lost readable id: %q", slug)
	}
	if slug != makeSlug("user_info", "https://www.douyin.com/user/MS4wLjABAAAA?from=1", 0) {
		t.Fatal("slug is not deterministic")
	}
	if !strings.HasSuffix(makeSlug("user_works", "https://www.douyin.com/user/MS4w", 3), "_p3") {
		t.Fatal("page suffix missing")
	}
}

func TestDecodeTyped(t *testing.T) {
	value, missing, err := decodeTyped("user_info", []byte(`{"user":{"nickname":"t"}}`))
	if err != nil || missing != "" {
		t.Fatalf("value=%v missing=%q err=%v", value, missing, err)
	}
	if _, ok := value.(*douyin.UserProfile); !ok {
		t.Fatalf("unexpected type %T", value)
	}

	value, missing, err = decodeTyped("work_info", []byte(`{"status_code":0}`))
	if err != nil || missing != "aweme_detail" {
		t.Fatalf("value=%v missing=%q err=%v", value, missing, err)
	}
}

func TestRawExt(t *testing.T) {
	if got := rawExt([]byte("  {\"a\":1}")); got != ".json" {
		t.Fatalf("json ext = %q", got)
	}
	if got := rawExt([]byte("<html>")); got != ".txt" {
		t.Fatalf("html ext = %q", got)
	}
}

func TestRecorder(t *testing.T) {
	dir := t.TempDir()
	rec, err := NewRecorder(dir, "test-run")
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"user":{"nickname":"tester"},"status_code":0}`)
	entry := rec.Record(
		"user_info",
		"https://www.douyin.com/user/MS4w",
		"/aweme/v1/web/user/profile/other/",
		0,
		time.Now(),
		&douyin.Response{StatusCode: 200, Header: map[string][]string{"X-Tt-Logid": {"log-1"}}, Raw: raw},
		nil,
		"UserProfile",
	)
	if entry.RawFile == "" || entry.TypedFile == "" || entry.HeadersFile == "" {
		t.Fatalf("missing files: %+v", entry)
	}
	if entry.LogID != "log-1" {
		t.Fatalf("log id = %q", entry.LogID)
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}

	for _, rel := range []string{entry.RawFile, entry.TypedFile, entry.HeadersFile, "index.jsonl", "summary.json"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
	if rec.Total() != 1 || rec.ErrorCount() != 0 {
		t.Fatalf("total=%d errors=%d", rec.Total(), rec.ErrorCount())
	}
}

func TestRecorderRisk(t *testing.T) {
	dir := t.TempDir()
	rec, err := NewRecorder(dir, "test-risk")
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()

	risk := &douyin.RiskError{Kind: "bdturing", Message: "verify", StatusCode: 200, LogID: "log-2"}
	entry := rec.Record("user_works", "https://www.douyin.com/user/MS4w", "/aweme/v1/web/aweme/post/", 1, time.Now(), nil, risk, "UserWorksPage")
	if entry.Risk == nil || entry.Risk.Kind != "bdturing" || entry.Risk.LogID != "log-2" {
		t.Fatalf("unexpected risk entry: %+v", entry)
	}
	if rec.ErrorCount() != 1 {
		t.Fatalf("error count = %d", rec.ErrorCount())
	}
}
