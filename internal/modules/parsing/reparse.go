package parsing

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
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
		inputs []sourceSpec
		ids    []string
	}
	groups := map[string]*group{}
	seen := map[string]bool{}
	for _, id := range input.NoteIDs {
		if !site.ValidNoteID(id) {
			return out, errors.New("笔记ID无效")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		platform := site.Detect(id)
		ref := content.NoteRef{ID: id}
		account := input.AccountID
		item, err := repo.ReparseRef(ctx, id)
		if err == nil && (account == "" || account == item.AccountID) && s.checkAccount(ctx, item.AccountID, item.CredentialVersion) == nil {
			plain, e := s.secrets.Unprotect(item.RefBlob, refScope(item.JobID, id, item.AccountID, item.CredentialVersion))
			if e == nil {
				var stored content.NoteRef
				if json.Unmarshal(plain, &stored) == nil && stored.ID == id {
					ref = stored
					if item.Platform.Valid() {
						platform = item.Platform
					}
					account = item.AccountID
				}
				clear(plain)
			}
		}
		spec, err := resolvedSource(platform, ref)
		if err != nil {
			return out, err
		}
		if _, ok := groups[account]; !ok {
			groups[account] = &group{}
		}
		g := groups[account]
		g.ids = append(g.ids, id)
		g.inputs = append(g.inputs, spec)
	}
	for account, g := range groups {
		cfg := Defaults()
		cfg.CacheMode = ForceRefresh
		job, err := s.start(ctx, Start{RequestID: input.RequestID + ":" + account, AccountID: account, Mode: ModeNotes, Config: cfg}, g.inputs, 0)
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
