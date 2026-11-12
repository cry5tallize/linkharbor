package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

// Entry is one line in index.jsonl.
type Entry struct {
	RunID        string      `json:"run_id"`
	Time         string      `json:"time"`
	Kind         string      `json:"kind"`
	Input        string      `json:"input"`
	APIPath      string      `json:"api_path"`
	Page         int         `json:"page,omitempty"`
	DurationMS   int64       `json:"duration_ms"`
	StatusCode   int         `json:"status_code,omitempty"`
	LogID        string      `json:"log_id,omitempty"`
	RawBytes     int         `json:"raw_bytes"`
	RawSHA256    string      `json:"raw_sha256,omitempty"`
	RawFile      string      `json:"raw_file,omitempty"`
	HeadersFile  string      `json:"headers_file,omitempty"`
	TypedType    string      `json:"typed_type,omitempty"`
	TypedFile    string      `json:"typed_file,omitempty"`
	TypedMissing string      `json:"typed_missing,omitempty"`
	TypedError   string      `json:"typed_error,omitempty"`
	Error        string      `json:"error,omitempty"`
	Risk         *RiskRecord `json:"risk,omitempty"`
	Value        any         `json:"value,omitempty"`
}

// RiskRecord is the structured form of douyin.RiskError.
type RiskRecord struct {
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	StatusCode int    `json:"status_code"`
	LogID      string `json:"log_id"`
}

type Summary struct {
	RunID      string         `json:"run_id"`
	StartedAt  string         `json:"started_at"`
	FinishedAt string         `json:"finished_at"`
	OutputDir  string         `json:"output_dir"`
	Total      int            `json:"total"`
	Errors     int            `json:"errors"`
	ByKind     map[string]int `json:"by_kind"`
	ByStatus   map[string]int `json:"by_status"`
}

// Recorder writes raw bodies, headers, typed decodes and an index.jsonl.
type Recorder struct {
	dir       string
	runID     string
	startedAt time.Time
	index     *os.File
	encoder   *json.Encoder

	mu       sync.Mutex
	total    int
	errors   int
	byKind   map[string]int
	byStatus map[string]int
}

func NewRecorder(dir, runID string) (*Recorder, error) {
	for _, sub := range []string{"raw", "headers", "typed"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	index, err := os.Create(filepath.Join(dir, "index.jsonl"))
	if err != nil {
		return nil, err
	}
	return &Recorder{
		dir:       dir,
		runID:     runID,
		startedAt: time.Now(),
		index:     index,
		encoder:   json.NewEncoder(index),
		byKind:    make(map[string]int),
		byStatus:  make(map[string]int),
	}, nil
}

func (r *Recorder) Dir() string { return r.dir }

func (r *Recorder) Total() int { return r.total }

func (r *Recorder) ErrorCount() int { return r.errors }

// Record captures an API response (which may be non-nil even when reqErr is a
// RiskError) plus the typed decode result.
func (r *Recorder) Record(kind, input, apiPath string, page int, started time.Time, resp *douyin.Response, reqErr error, typedType string) Entry {
	entry := Entry{
		RunID:      r.runID,
		Time:       started.UTC().Format(time.RFC3339Nano),
		Kind:       kind,
		Input:      input,
		APIPath:    apiPath,
		Page:       page,
		DurationMS: time.Since(started).Milliseconds(),
	}
	slug := makeSlug(kind, input, page)

	if resp != nil {
		entry.StatusCode = resp.StatusCode
		entry.LogID = resp.LogID()
		entry.RawBytes = len(resp.Raw)

		if len(resp.Raw) > 0 {
			rel := filepath.Join("raw", slug+rawExt(resp.Raw))
			if err := r.writeFile(rel, resp.Raw); err == nil {
				entry.RawFile = rel
			}
			sum := sha256.Sum256(resp.Raw)
			entry.RawSHA256 = hex.EncodeToString(sum[:])
		}

		rel := filepath.Join("headers", slug+".json")
		if err := r.writeJSON(rel, resp.Header); err == nil {
			entry.HeadersFile = rel
		}

		if typedType != "" && len(resp.Raw) > 0 {
			entry.TypedType = typedType
			typed, missing, err := decodeTyped(kind, resp.Raw)
			entry.TypedMissing = missing
			if err != nil {
				entry.TypedError = err.Error()
			} else if typed != nil {
				rel := filepath.Join("typed", slug+".json")
				if err := r.writeJSON(rel, typed); err == nil {
					entry.TypedFile = rel
				}
			}
		}
	}

	if reqErr != nil {
		entry.Error = reqErr.Error()
		var risk *douyin.RiskError
		if errors.As(reqErr, &risk) {
			entry.Risk = &RiskRecord{
				Kind:       risk.Kind,
				Message:    risk.Message,
				StatusCode: risk.StatusCode,
				LogID:      risk.LogID,
			}
		}
	}

	r.append(entry)
	return entry
}

// RecordValue captures a value-only helper such as GetMyUID, which does not
// expose a raw response.
func (r *Recorder) RecordValue(kind, input, apiPath string, started time.Time, value any, reqErr error) Entry {
	entry := Entry{
		RunID:      r.runID,
		Time:       started.UTC().Format(time.RFC3339Nano),
		Kind:       kind,
		Input:      input,
		APIPath:    apiPath,
		DurationMS: time.Since(started).Milliseconds(),
		TypedType:  kind,
		Value:      value,
	}
	if value != nil {
		rel := filepath.Join("typed", makeSlug(kind, input, 0)+".json")
		if err := r.writeJSON(rel, value); err == nil {
			entry.TypedFile = rel
		}
	}
	if reqErr != nil {
		entry.Error = reqErr.Error()
		var risk *douyin.RiskError
		if errors.As(reqErr, &risk) {
			entry.Risk = &RiskRecord{
				Kind:       risk.Kind,
				Message:    risk.Message,
				StatusCode: risk.StatusCode,
				LogID:      risk.LogID,
			}
		}
	}
	r.append(entry)
	return entry
}

func (r *Recorder) append(entry Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total++
	r.byKind[entry.Kind]++
	if entry.StatusCode != 0 {
		r.byStatus[fmt.Sprintf("%d", entry.StatusCode)]++
	}
	if entry.Error != "" {
		r.errors++
	}
	if err := r.encoder.Encode(entry); err != nil {
		fmt.Fprintf(os.Stderr, "write index: %v\n", err)
	}
}

func (r *Recorder) Close() error {
	summary := Summary{
		RunID:      r.runID,
		StartedAt:  r.startedAt.UTC().Format(time.RFC3339Nano),
		FinishedAt: time.Now().UTC().Format(time.RFC3339Nano),
		OutputDir:  r.dir,
		Total:      r.total,
		Errors:     r.errors,
		ByKind:     r.byKind,
		ByStatus:   r.byStatus,
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err == nil {
		data = append(data, '\n')
		_ = os.WriteFile(filepath.Join(r.dir, "summary.json"), data, 0o644)
	}
	return r.index.Close()
}

func (r *Recorder) writeFile(rel string, data []byte) error {
	full := filepath.Join(r.dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

func (r *Recorder) writeJSON(rel string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return r.writeFile(rel, data)
}

// Replay re-decodes every saved raw body with the current typed structs.  It
// does not perform network requests, so it is the fast loop for iterating on
// types.go after a probe run.
func Replay(dir string) error {
	indexPath := filepath.Join(dir, "index.jsonl")
	file, err := os.Open(indexPath)
	if err != nil {
		return err
	}
	defer file.Close()

	replayDir := filepath.Join(dir, "typed-replay")
	if err := os.MkdirAll(replayDir, 0o755); err != nil {
		return err
	}

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	total, missing, failures := 0, 0, 0
	for scanner.Scan() {
		var entry Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.RawFile == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(entry.RawFile)))
		if err != nil {
			failures++
			fmt.Fprintf(os.Stderr, "[%s] read %s: %v\n", entry.Kind, entry.RawFile, err)
			continue
		}
		typed, miss, decErr := decodeTyped(entry.Kind, raw)
		total++
		if miss != "" {
			missing++
		}
		if decErr != nil {
			failures++
			fmt.Printf("[%-10s] %s decode-error=%v\n", entry.Kind, entry.Input, decErr)
			continue
		}
		base := strings.TrimSuffix(filepath.Base(entry.RawFile), filepath.Ext(entry.RawFile))
		rel := filepath.Join("typed-replay", base+".json")
		if typed != nil {
			if err := writeJSONFile(filepath.Join(dir, rel), typed); err != nil {
				failures++
				fmt.Fprintf(os.Stderr, "[%s] write %s: %v\n", entry.Kind, rel, err)
				continue
			}
		}
		fmt.Printf("[%-10s] %s missing=%q %s\n", entry.Kind, entry.Input, miss, summarizeTyped(entry.Kind, typed))
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	fmt.Printf("\nreplay: %d raw files, %d missing fields, %d errors\noutput: %s\n", total, missing, failures, replayDir)
	return nil
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func summarizeTyped(kind string, typed any) string {
	switch v := typed.(type) {
	case *douyin.UserProfile:
		if v.User == nil {
			return "user=nil"
		}
		return fmt.Sprintf("nickname=%q followers=%d awemes=%d ip=%q",
			v.User.Nickname, v.User.FollowerCount.Int64(), v.User.AwemeCount.Int64(), v.User.IPLocation)
	case *douyin.UserWorksPage:
		if len(v.AwemeList) == 0 {
			return "aweme_list empty"
		}
		a := v.AwemeList[0]
		digg, recommend := int64(0), int64(0)
		if a.Statistics != nil {
			digg = a.Statistics.DiggCount.Int64()
			recommend = a.Statistics.RecommendCount.Int64()
		}
		play := ""
		if a.Video != nil && a.Video.PlayAddr != nil && len(a.Video.PlayAddr.URLList) > 0 {
			play = a.Video.PlayAddr.URLList[0]
		}
		return fmt.Sprintf("items=%d first_id=%s media_type=%d digg=%d recommend=%d play=%s",
			len(v.AwemeList), a.AwemeID, a.MediaType, digg, recommend, play)
	case *douyin.WorkDetail:
		if v.AwemeDetail == nil {
			return "aweme_detail=nil"
		}
		a := v.AwemeDetail
		digg, recommend := int64(0), int64(0)
		if a.Statistics != nil {
			digg = a.Statistics.DiggCount.Int64()
			recommend = a.Statistics.RecommendCount.Int64()
		}
		return fmt.Sprintf("id=%s author=%q digg=%d recommend=%d format=%q",
			a.AwemeID, authorName(a.Author), digg, recommend, videoFormat(a.Video))
	case *douyin.SearchGeneralResult:
		first, desc := "", ""
		firstType := int64(0)
		if len(v.Data) > 0 {
			item := v.Data[0]
			firstType = item.Type.Int64()
			switch {
			case item.AwemeInfo != nil:
				first = string(item.AwemeInfo.AwemeID)
				desc = item.AwemeInfo.Desc
			case len(item.UserList) > 0 && item.UserList[0].UserInfo != nil:
				first = "user:" + item.UserList[0].UserInfo.Nickname
			case item.Music != nil:
				first = "music:" + item.Music.Title
			case len(item.RelatedWordList) > 0:
				first = "related:" + item.RelatedWordList[0].RelatedWord
			}
		}
		return fmt.Sprintf("items=%d has_more=%d first_type=%d first=%s desc=%q",
			len(v.Data), v.HasMore.Int64(), firstType, first, desc)
	case *douyin.SearchUserResult:
		first := ""
		if len(v.UserList) > 0 && v.UserList[0].UserInfo != nil {
			first = v.UserList[0].UserInfo.Nickname
		}
		return fmt.Sprintf("users=%d has_more=%d first=%q", len(v.UserList), v.HasMore.Int64(), first)
	case *douyin.SearchLiveResult:
		firstType := int64(0)
		first := ""
		if len(v.Data) > 0 {
			firstType = v.Data[0].Type.Int64()
			if v.Data[0].Lives != nil {
				if room, err := v.Data[0].Lives.ParseLiveRoom(); err == nil {
					first = room.Title
				}
			}
		}
		return fmt.Sprintf("items=%d has_more=%d first_type=%d first_room=%q",
			len(v.Data), v.HasMore.Int64(), firstType, first)
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		s := string(data)
		if len(s) > 140 {
			s = s[:140]
		}
		return s
	}
}

func authorName(user *douyin.User) string {
	if user == nil {
		return ""
	}
	return user.Nickname
}

func videoFormat(video *douyin.Video) string {
	if video == nil {
		return ""
	}
	return video.Format
}

// hasResponse distinguishes a real HTTP response from the zero value returned
// on a transport error.
func hasResponse(resp douyin.Response) bool {
	return resp.StatusCode != 0 || resp.Header != nil || len(resp.Raw) > 0
}

func responsePtr(resp douyin.Response) *douyin.Response {
	if !hasResponse(resp) {
		return nil
	}
	return &resp
}

func decodeTyped(kind string, raw []byte) (any, string, error) {
	switch kind {
	case "user_info":
		var v douyin.UserProfile
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.User == nil {
			return &v, "user", nil
		}
		return &v, "", nil
	case "user_works":
		var v douyin.UserWorksPage
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.AwemeList == nil {
			return &v, "aweme_list", nil
		}
		return &v, "", nil
	case "work_info":
		var v douyin.WorkDetail
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.AwemeDetail == nil {
			return nil, "aweme_detail", nil
		}
		return &v, "", nil
	case "my_uid":
		var v struct {
			UserUID douyin.FlexString `json:"user_uid"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.UserUID == "" {
			return &v, "user_uid", nil
		}
		return &v, "", nil
	case "search_general":
		var v douyin.SearchGeneralResult
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.Data == nil {
			return &v, "data", nil
		}
		return &v, "", nil
	case "search_user":
		var v douyin.SearchUserResult
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.UserList == nil {
			return &v, "user_list", nil
		}
		return &v, "", nil
	case "search_live":
		var v douyin.SearchLiveResult
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, "", err
		}
		if v.Data == nil {
			return &v, "data", nil
		}
		return &v, "", nil
	default:
		return nil, "", nil
	}
}

func rawExt(raw []byte) string {
	for _, b := range raw {
		switch b {
		case ' ', '\t', '\r', '\n':
			continue
		case '{', '[':
			return ".json"
		default:
			return ".txt"
		}
	}
	return ".txt"
}

var unsafeSlug = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func makeSlug(kind, input string, page int) string {
	name := kind
	tail := targetTail(kind, input)
	if tail != "" {
		name += "_" + tail
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", kind, input, page)))
	name += "_" + hex.EncodeToString(sum[:4])
	if page > 0 {
		name += fmt.Sprintf("_p%d", page)
	}
	name = unsafeSlug.ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if len(name) > 100 {
		name = name[:100]
	}
	return name
}

func targetTail(kind, input string) string {
	switch kind {
	case "user_info", "user_works":
		if v := douyin.SecUserIDFromURL(input); v != "" {
			return v
		}
	case "work_info":
		if id, _, err := douyin.ParseAwemeID(input); err == nil {
			return id
		}
	case "search_general", "search_user", "search_live":
		return input
	}
	s := input
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, "?"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		s = "target"
	}
	return s
}
