package parsing

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
	"net/url"
	"strings"
)

type ReparseInput struct {
	RequestID string   `json:"request_id"`
	NoteIDs   []string `json:"note_ids"`
	AccountID string   `json:"account_id"`
}
type ReparseOutcome struct {
	NoteID string `json:"note_id"`
	JobID  string `json:"job_id"`
	Error  string `json:"error"`
}
type ReparseResult struct {
	Items []ReparseOutcome `json:"items"`
}

func (s *Service) Reparse(ctx context.Context, input ReparseInput) (ReparseResult, error) {
	out := ReparseResult{Items: []ReparseOutcome{}}
	if input.RequestID == "" || len(input.RequestID) > 80 || len(input.NoteIDs) == 0 || len(input.NoteIDs) > 200 {
		return out, errors.New("重解析请求无效")
	}
	repo, ok := s.repository.(interface {
		ReparseRef(context.Context, string) (Item, error)
	})
	if !ok {
		return out, errors.New("重解析不可用")
	}
	type group struct {
		account    string
		links, ids []string
	}
	groups := map[string]*group{}
	seen := map[string]bool{}
	for _, id := range input.NoteIDs {
		if !objectID.MatchString(id) {
			return out, errors.New("笔记ID无效")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ref := xhsapi.NoteRef{ID: id}
		account := input.AccountID
		item, err := repo.ReparseRef(ctx, id)
		if err == nil && (account == "" || account == item.AccountID) && s.checkAccount(ctx, item.AccountID, item.CredentialVersion) == nil {
			plain, e := s.secrets.Unprotect(item.RefBlob, refScope(item.JobID, id, item.AccountID, item.CredentialVersion))
			if e == nil {
				_ = json.Unmarshal(plain, &ref)
				clear(plain)
				account = item.AccountID
			}
		}
		if _, ok := groups[account]; !ok {
			groups[account] = &group{account: account}
		}
		g := groups[account]
		g.ids = append(g.ids, id)
		g.links = append(g.links, "https://www.xiaohongshu.com/explore/"+id+"?"+url.Values{"xsec_token": {ref.Token}, "xsec_source": {ref.Source}}.Encode())
	}
	for account, g := range groups {
		cfg := Defaults()
		cfg.CacheMode = ForceRefresh
		job, err := s.Start(ctx, Start{RequestID: input.RequestID + ":" + account, AccountID: account, Mode: ModeNotes, Text: strings.Join(g.links, "\n"), Config: cfg})
		for _, id := range g.ids {
			v := ReparseOutcome{NoteID: id, JobID: job.ID}
			if err != nil {
				v.Error = err.Error()
			}
			out.Items = append(out.Items, v)
		}
	}
	return out, nil
}
