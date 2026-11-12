package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// ============================================================================
// 在这里直接配置目标（也可以改用 targets.json，见 README）
// ============================================================================

// UserURLs 是作者主页链接，例如：
//
//	https://www.douyin.com/user/MS4wLjABAAAA...
var UserURLs = []string{
	// "https://www.douyin.com/user/MS4wLjABAAAA...",
	"https://www.douyin.com/user/MS4wLjABAAAAf37P6AEUuikYkhefiXZtIOUvOuVfC3ep5LJ9eCsemCDLI34307V8e4bIqmXi75Eh?from_tab_name=main&vid=7703892508383661366",
}

// WorkURLs 是作品链接，支持 /video/<id>、/note/<id>、/slides/<id> 和 modal_id。
var WorkURLs = []string{
	// "https://www.douyin.com/video/7433523124836060416",
	"https://www.douyin.com/user/MS4wLjABAAAAf37P6AEUuikYkhefiXZtIOUvOuVfC3ep5LJ9eCsemCDLI34307V8e4bIqmXi75Eh?from_tab_name=main&modal_id=7705764669360737587&vid=7703892508383661366",
	"https://www.douyin.com/user/MS4wLjABAAAAf37P6AEUuikYkhefiXZtIOUvOuVfC3ep5LJ9eCsemCDLI34307V8e4bIqmXi75Eh/search/%E7%9F%AD%E5%89%A7?aid=39d39714-06ff-49f3-99fb-5ddc6b06cabc&modal_id=7702615371089546505&type=general",
	"https://www.douyin.com/user/MS4wLjABAAAAf37P6AEUuikYkhefiXZtIOUvOuVfC3ep5LJ9eCsemCDLI34307V8e4bIqmXi75Eh/search/4k?aid=de858fb5-2a28-4020-a699-182432b1f5cc&modal_id=7563102486479883556&type=general",
	"https://www.douyin.com/user/MS4wLjABAAAAskkrsETcRpDKY5GCqD2uoSgztbm3-8NCpqwDDgvpoVYz5KQxs2dLRku1VDmt9mcA?from_tab_name=main&modal_id=7706034439830161338&vid=7706034439830161338",
}

// SearchQueries 是搜索关键词；每个词会依次请求 general / user / live。
var SearchQueries = []string{
	"街头音要",
	"音乐",
}

// SearchTypes 可设为 general / user / live 的子集。
var SearchTypes = []string{"general", "user", "live"}

// CheckMyIdentity 控制是否顺带请求当前账号的 uid / sec_uid。
var CheckMyIdentity = true

// ============================================================================

// Targets is the optional JSON override format.  A targets.json file can be
// placed next to .env (or passed with -targets).
type Targets struct {
	UserURLs        []string `json:"user_urls"`
	WorkURLs        []string `json:"work_urls"`
	SearchQueries   []string `json:"search_queries"`
	SearchTypes     []string `json:"search_types"`
	CheckMyIdentity *bool    `json:"check_my_identity"`
}

func defaultTargets() Targets {
	check := CheckMyIdentity
	return Targets{
		UserURLs:        cleanURLs(UserURLs),
		WorkURLs:        cleanURLs(WorkURLs),
		SearchQueries:   cleanURLs(SearchQueries),
		SearchTypes:     cleanURLs(SearchTypes),
		CheckMyIdentity: &check,
	}
}

func loadTargets(path string) (Targets, error) {
	targets := defaultTargets()
	if path == "" {
		return targets, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return targets, fmt.Errorf("read targets %s: %w", path, err)
	}
	var override Targets
	if err := json.Unmarshal(data, &override); err != nil {
		return targets, fmt.Errorf("parse targets %s: %w", path, err)
	}
	if override.UserURLs != nil {
		targets.UserURLs = cleanURLs(override.UserURLs)
	}
	if override.WorkURLs != nil {
		targets.WorkURLs = cleanURLs(override.WorkURLs)
	}
	if override.SearchQueries != nil {
		targets.SearchQueries = cleanURLs(override.SearchQueries)
	}
	if override.SearchTypes != nil {
		targets.SearchTypes = cleanURLs(override.SearchTypes)
	}
	if override.CheckMyIdentity != nil {
		targets.CheckMyIdentity = override.CheckMyIdentity
	}
	return targets, nil
}

func cleanURLs(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
