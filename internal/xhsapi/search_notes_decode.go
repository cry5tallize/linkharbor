package xhsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Search cards are summaries, not feed details or downloadable media snapshots.
type SearchCard struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	CoverURL     string `json:"cover_url"`
	AuthorID     string `json:"author_id"`
	AuthorName   string `json:"author_name"`
	AuthorAvatar string `json:"author_avatar"`
	Likes        string `json:"likes"`
}
type SearchEntry struct {
	Card SearchCard
	Ref  NoteRef
	// PublishedAtMS is retained when a list reports it. SearchCard remains the
	// public summary; parsing uses this metadata without refetching the list.
	PublishedAtMS *int64
}
type SearchNotesPage struct {
	Items    []SearchEntry
	HasMore  bool
	Warnings []string
}

func (r *Response) DecodeSearchNotes() (SearchNotesPage, error) {
	out := SearchNotesPage{Items: []SearchEntry{}, Warnings: []string{}}
	if r == nil || len(r.Data) > 16*1024*1024 {
		return out, errors.New("搜索响应不存在或过大")
	}
	var data struct {
		Items   json.RawMessage `json:"items"`
		HasMore *bool           `json:"has_more"`
	}
	if err := r.DecodeData(&data); err != nil {
		return out, fmt.Errorf("搜索响应格式错误: %w", err)
	}
	if data.HasMore == nil || len(data.Items) == 0 {
		return out, errors.New("搜索响应缺少结果或分页字段")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(data.Items, &rows); err != nil {
		return out, errors.New("搜索结果不是数组")
	}
	if len(rows) > 200 {
		return out, errors.New("搜索单页结果过多")
	}
	out.HasMore = *data.HasMore
	for index, raw := range rows {
		var item struct {
			ID     string `json:"id"`
			Token  string `json:"xsec_token"`
			Source string `json:"xsec_source"`
			Model  string `json:"model_type"`
			Card   struct {
				ID       string `json:"note_id"`
				Title    string `json:"display_title"`
				AltTitle string `json:"title"`
				Kind     string `json:"type"`
				Token    string `json:"xsec_token"`
				User     struct {
					ID     string `json:"user_id"`
					Name   string `json:"nickname"`
					Avatar string `json:"avatar"`
				} `json:"user"`
				Cover struct {
					URL     string `json:"url_default"`
					AltURL  string `json:"url"`
					Preview string `json:"url_pre"`
					Infos   []struct {
						URL string `json:"url"`
					} `json:"info_list"`
				} `json:"cover"`
				Interact struct {
					Likes json.RawMessage `json:"liked_count"`
				} `json:"interact_info"`
			} `json:"note_card"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("第%d项格式异常，已跳过", index+1))
			continue
		}
		if item.Model != "" && item.Model != "note" {
			continue
		}
		id := item.ID
		if item.Card.ID != "" {
			id = item.Card.ID
		}
		id = strings.ToLower(id)
		if !objectID.MatchString(id) || (item.Card.Kind == "" && item.Card.Title == "" && item.Card.AltTitle == "") {
			out.Warnings = append(out.Warnings, fmt.Sprintf("第%d项缺少可用笔记信息，已跳过", index+1))
			continue
		}
		if len(item.Token) > 4096 || len(item.Card.Token) > 4096 || len(item.Source) > 128 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("第%d项访问参数异常，已跳过", index+1))
			continue
		}
		title := item.Card.Title
		if title == "" {
			title = item.Card.AltTitle
		}
		cover := item.Card.Cover.URL
		if cover == "" {
			cover = item.Card.Cover.AltURL
		}
		if cover == "" {
			cover = item.Card.Cover.Preview
		}
		if cover == "" {
			for _, info := range item.Card.Cover.Infos {
				if info.URL != "" {
					cover = info.URL
					break
				}
			}
		}
		likes := ""
		if len(item.Card.Interact.Likes) > 0 && string(item.Card.Interact.Likes) != "null" {
			if json.Unmarshal(item.Card.Interact.Likes, &likes) != nil {
				var n json.Number
				if json.Unmarshal(item.Card.Interact.Likes, &n) == nil {
					if _, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
						likes = n.String()
					}
				}
			}
		}
		token := item.Token
		if token == "" {
			token = item.Card.Token
		}
		source := item.Source
		if source == "" {
			source = "pc_search"
		}
		out.Items = append(out.Items, SearchEntry{Card: SearchCard{ID: id, Title: title, Kind: item.Card.Kind, CoverURL: cover, AuthorID: item.Card.User.ID, AuthorName: item.Card.User.Name, AuthorAvatar: item.Card.User.Avatar, Likes: likes}, Ref: NoteRef{ID: id, Token: token, Source: source}})
	}
	return out, nil
}
