package parsing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

// sourceSpec is a source before account assignment and encryption. Text and
// resolved references share the same job creation and persistence rules.
type sourceSpec struct {
	Platform site.Platform
	Input    SourceInput
}

func resolvedSource(platform site.Platform, ref content.NoteRef) (sourceSpec, error) {
	if !platform.Valid() {
		return sourceSpec{}, errors.New("不支持的平台")
	}
	if !site.ValidNoteIDFor(platform, ref.ID) {
		return sourceSpec{}, errors.New("作品 ID 无效")
	}
	switch platform {
	case site.XHS:
		if len(ref.Token) > 4096 || len(ref.Source) > 128 {
			return sourceSpec{}, errors.New("搜索笔记访问参数无效")
		}
		ref.ID = strings.ToLower(ref.ID)
		ref.EID = ""
		if ref.Source == "" {
			ref.Source = "pc_search"
		}
	case site.Douyin:
		ref.Token, ref.Source, ref.EID = "", "", ""
	case site.Kuaishou:
		if len(ref.EID) > 128 || strings.IndexFunc(ref.EID, func(r rune) bool {
			return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-')
		}) >= 0 {
			return sourceSpec{}, errors.New("快手作者 ID 无效")
		}
		ref.Token, ref.Source = "", ""
	}
	return sourceSpec{Platform: platform, Input: SourceInput{Ref: &ref}}, nil
}

func startFingerprint(input Start, inputs []sourceSpec) string {
	var value any = input
	prefix := ""
	if input.Text == "" {
		value = struct {
			Start
			Sources []sourceSpec
		}{input, inputs}
		prefix = "refs-v1:"
	}
	encoded, _ := json.Marshal(value)
	sum := sha256.Sum256(encoded)
	return prefix + hex.EncodeToString(sum[:])
}

// matchesLegacyRefs recognizes retries of the old URL-backed StartRefs and
// Reparse requests. Reconstruct the old fingerprint from stored URLs, not by
// teaching the job module how to format platform links. Resolution is local;
// new requests never take this compatibility path or expand links.
func (s *Service) matchesLegacyRefs(ctx context.Context, input Start, inputs []sourceSpec, old Job, fingerprint string) (bool, error) {
	if input.Text != "" || old.Mode != ModeNotes || strings.HasPrefix(fingerprint, "refs-v1:") || s.resolver == nil {
		return false, nil
	}
	sources, err := s.repository.ParseGroupSources(ctx, old.ID)
	if err != nil {
		return false, err
	}
	if len(sources) != len(inputs) {
		return false, nil
	}
	urls := make([]string, 0, len(sources))
	for index, source := range sources {
		stored, err := s.sourceInput(source)
		if err != nil {
			return false, err
		}
		if stored.Ref != nil || stored.URL == "" || inputs[index].Input.Ref == nil {
			return false, nil
		}
		platform, ref, err := s.resolver.ResolveNote(stored.URL)
		if err != nil || platform != source.Platform || platform != inputs[index].Platform {
			return false, nil
		}
		normalized, err := resolvedSource(platform, ref)
		if err != nil || *normalized.Input.Ref != *inputs[index].Input.Ref {
			return false, nil
		}
		urls = append(urls, stored.URL)
	}
	input.Text = strings.Join(urls, "\n")
	return startFingerprint(input, nil) == fingerprint, nil
}
