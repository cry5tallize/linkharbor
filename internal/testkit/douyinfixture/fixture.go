// Package douyinfixture contains synthetic public metadata, never credentials
// or captured account data. It exercises the actual Douyin converter offline.
package douyinfixture

import (
	_ "embed"
	"encoding/json"

	dyadapter "github.com/cry5tallize/linkharbor/internal/adapters/douyin"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

const UserID = "MS4wLjABAAAA_OFFLINE"

//go:embed works.json
var Works []byte

func Payloads() ([]notes.Payload, error) {
	var works []json.RawMessage
	if err := json.Unmarshal(Works, &works); err != nil {
		return nil, err
	}
	out := []notes.Payload{}
	for _, raw := range works {
		var a dysdk.Aweme
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		n, warnings, err := dyadapter.Note(&a, raw)
		if err != nil {
			return nil, err
		}
		response, _ := json.Marshal(map[string]any{"status_code": 0, "aweme_detail": raw})
		out = append(out, notes.Payload{Platform: site.Douyin, Note: n, Warnings: warnings, Raw: response})
	}
	return out, nil
}
