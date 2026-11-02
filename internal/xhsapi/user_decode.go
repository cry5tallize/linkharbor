package xhsapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type UserProfile struct {
	ID          string `json:"id"`
	Nickname    string `json:"nickname"`
	AvatarURL   string `json:"avatar_url"`
	Description string `json:"description"`
}
type UserNotesPage struct {
	Items    []SearchEntry
	Cursor   string
	HasMore  bool
	Total    *int64
	Warnings []string
}

func (r *Response) DecodeUserProfile(id string) (UserProfile, error) {
	var data struct {
		Basic *struct {
			Nickname string `json:"nickname"`
			Images   string `json:"images"`
			ImageB   string `json:"imageb"`
			Desc     string `json:"desc"`
		} `json:"basic_info"`
	}
	if err := r.DecodeData(&data); err != nil || data.Basic == nil {
		return UserProfile{}, errors.New("用户资料格式不完整")
	}
	avatar := data.Basic.Images
	if avatar == "" {
		avatar = data.Basic.ImageB
	}
	return UserProfile{ID: id, Nickname: data.Basic.Nickname, AvatarURL: avatar, Description: data.Basic.Desc}, nil
}

// DecodeUserNotes keeps usable entries and reports malformed ones as warnings.
func (r *Response) DecodeUserNotes() (UserNotesPage, error) {
	return r.decodeUserNotes(false)
}

// DecodeUserNotesStrict rejects malformed entries instead of silently omitting
// them from a persistent parse job. Envelope and pagination validation are the
// same as DecodeUserNotes; optional total-count warnings are not fatal.
func (r *Response) DecodeUserNotesStrict() (UserNotesPage, error) {
	return r.decodeUserNotes(true)
}

func (r *Response) decodeUserNotes(rejectInvalid bool) (UserNotesPage, error) {
	out := UserNotesPage{Items: []SearchEntry{}, Warnings: []string{}}
	if r == nil || len(r.Data) > 16*1024*1024 {
		return out, errors.New("用户列表响应不存在或过大")
	}
	var data struct {
		Notes      json.RawMessage `json:"notes"`
		HasMore    *bool           `json:"has_more"`
		Total      json.RawMessage `json:"total"`
		TotalCount json.RawMessage `json:"total_count"`
		Private    bool            `json:"is_private"`
	}
	if err := r.DecodeData(&data); err != nil {
		return out, errors.New("用户列表格式错误")
	}
	if data.Private {
		return out, errors.New("用户列表未公开或当前账号无权访问")
	}
	if data.HasMore == nil || len(data.Notes) == 0 || string(data.Notes) == "null" {
		return out, errors.New("用户列表缺少分页字段")
	}
	p, err := r.Page("notes")
	if err != nil || len(p.Items) > 200 {
		return out, errors.New("用户列表分页格式错误")
	}
	out.Cursor, out.HasMore = p.Cursor, p.HasMore
	if out.HasMore && (out.Cursor == "" || len(p.Items) == 0) {
		return out, errors.New("用户列表声称有下一页但缺少游标或笔记")
	}
	// Only explicit list totals count. Profile interaction totals are unrelated.
	for _, raw := range []json.RawMessage{data.Total, data.TotalCount} {
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		var text string
		if json.Unmarshal(raw, &text) != nil {
			text = string(raw)
		}
		value, e := strconv.ParseInt(text, 10, 64)
		if e == nil && value >= int64(len(p.Items)) {
			out.Total = &value
			break
		}
		out.Warnings = append(out.Warnings, "列表总数字段异常，未作为总数展示")
	}
	for index, raw := range p.Items {
		var row struct {
			ID       string          `json:"note_id"`
			AltID    string          `json:"id"`
			Title    string          `json:"display_title"`
			AltTitle string          `json:"title"`
			Kind     string          `json:"type"`
			Token    string          `json:"xsec_token"`
			Source   string          `json:"xsec_source"`
			Time     json.RawMessage `json:"time"`
			User     struct {
				ID       string `json:"user_id"`
				Nickname string `json:"nickname"`
				Avatar   string `json:"avatar"`
			} `json:"user"`
			Cover struct {
				URL     string `json:"url_default"`
				Alt     string `json:"url"`
				Preview string `json:"url_pre"`
				Infos   []struct {
					URL string `json:"url"`
				} `json:"info_list"`
			} `json:"cover"`
			Interact struct {
				Likes json.RawMessage `json:"liked_count"`
			} `json:"interact_info"`
		}
		if json.Unmarshal(raw, &row) != nil {
			message := fmt.Sprintf("第%d条笔记格式异常", index+1)
			if rejectInvalid {
				return out, errors.New(message)
			}
			out.Warnings = append(out.Warnings, message)
			continue
		}
		if row.ID == "" {
			row.ID = row.AltID
		}
		row.ID = strings.ToLower(row.ID)
		if !objectID.MatchString(row.ID) || len(row.Token) > 4096 || len(row.Source) > 128 {
			message := fmt.Sprintf("第%d条笔记缺少有效访问参数", index+1)
			if rejectInvalid {
				return out, errors.New(message)
			}
			out.Warnings = append(out.Warnings, message)
			continue
		}
		var publishedAtMS *int64
		if len(row.Time) > 0 && json.Unmarshal(row.Time, &publishedAtMS) != nil {
			if rejectInvalid {
				return out, fmt.Errorf("第%d条笔记发布时间格式异常", index+1)
			}
			// Browsing did not consume this field before it was shared with
			// parsing; a malformed optional time must not hide a usable card.
			publishedAtMS = nil
		}
		if row.Title == "" {
			row.Title = row.AltTitle
		}
		cover := row.Cover.URL
		if cover == "" {
			cover = row.Cover.Alt
		}
		if cover == "" {
			cover = row.Cover.Preview
		}
		if cover == "" {
			for _, image := range row.Cover.Infos {
				if image.URL != "" {
					cover = image.URL
					break
				}
			}
		}
		likes := ""
		if len(row.Interact.Likes) > 0 && string(row.Interact.Likes) != "null" {
			if json.Unmarshal(row.Interact.Likes, &likes) != nil {
				if _, e := strconv.ParseInt(string(row.Interact.Likes), 10, 64); e == nil {
					likes = string(row.Interact.Likes)
				}
			}
		}
		if row.Source == "" {
			row.Source = "pc_user"
		}
		out.Items = append(out.Items, SearchEntry{Card: SearchCard{ID: row.ID, Title: row.Title, Kind: row.Kind, CoverURL: cover, AuthorID: row.User.ID, AuthorName: row.User.Nickname, AuthorAvatar: row.User.Avatar, Likes: likes}, Ref: NoteRef{ID: row.ID, Token: row.Token, Source: row.Source}, PublishedAtMS: publishedAtMS})
	}
	return out, nil
}
