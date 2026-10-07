package xhsapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSearchCardsKeepSummaryAndSkipNonNotes(t *testing.T) {
	response := &Response{Data: json.RawMessage(`{"has_more":true,"items":[
 {"model_type":"hot_query","id":"topic"},
 {"id":"aaaaaaaaaaaaaaaaaaaaaaaa","model_type":"note","xsec_token":"private-token","note_card":{"type":"video","display_title":"测试标题","user":{"user_id":"author","nickname":"作者","avatar":"avatar-url"},"cover":{"url_default":"cover-url"},"interact_info":{"liked_count":"1.2万"}}},
 {"id":"bbbbbbbbbbbbbbbbbbbbbbbb","note_card":{"type":"normal","title":"fallback","xsec_token":"card-token","cover":{"info_list":[{"url":"fallback-cover"}]},"interact_info":{"liked_count":0}}},
 {"id":"broken","note_card":{"type":"normal"}}
 ]}`)}
	page, err := response.DecodeSearchNotes()
	if err != nil || len(page.Items) != 2 || !page.HasMore || len(page.Warnings) != 1 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if page.Items[0].Card.Likes != "1.2万" || page.Items[0].Card.CoverURL != "cover-url" || page.Items[0].Ref.Token != "private-token" || page.Items[0].Ref.Source != "pc_search" {
		t.Fatal(page.Items[0])
	}
	if page.Items[1].Card.Likes != "0" || page.Items[1].Card.CoverURL != "fallback-cover" || page.Items[1].Ref.Token != "card-token" {
		t.Fatal(page.Items[1])
	}
	public, _ := json.Marshal(page.Items[0].Card)
	if strings.Contains(string(public), "private-token") || strings.Contains(string(public), "xsec") {
		t.Fatal("summary exposed access reference")
	}
}
func TestSearchCardsRequirePagingContract(t *testing.T) {
	for _, raw := range []string{`{}`, `{"items":[]}`, `{"has_more":true}`, `{"items":{},"has_more":true}`, `[]`} {
		if _, err := (&Response{Data: json.RawMessage(raw)}).DecodeSearchNotes(); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	page, err := (&Response{Data: json.RawMessage(`{"items":[],"has_more":false}`)}).DecodeSearchNotes()
	if err != nil || len(page.Items) != 0 || page.HasMore {
		t.Fatal(page, err)
	}
}
