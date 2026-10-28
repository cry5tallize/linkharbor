package kuaishou

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func normalizeCodec(codec string) string {
	switch codec = strings.ToLower(strings.TrimSpace(codec)); codec {
	case "h265":
		return "hevc"
	case "avc":
		return "h264"
	default:
		return codec
	}
}

func extractVariants(playURLs any, warnings []string) ([]Variant, []string) {
	var variants []Variant
	var readBranch func(any, string)
	readBranch = func(value any, codec string) {
		play, ok := value.(map[string]any)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("codec %q: malformed playback branch", codec))
			return
		}
		if codec == "" {
			codec, _ = play["codec"].(string)
		}
		codec = normalizeCodec(codec)
		adaptation, ok := play["adaptationSet"].(map[string]any)
		if !ok {
			warnings = append(warnings, fmt.Sprintf("codec %q: missing adaptationSet", codec))
			return
		}
		items, ok := adaptation["representation"].([]any)
		if !ok || len(items) == 0 {
			warnings = append(warnings, fmt.Sprintf("codec %q: empty or malformed representation list", codec))
			return
		}
		for i, item := range items {
			var raw struct {
				URL            string   `json:"url"`
				Bitrate        *float64 `json:"bitrate"`
				QualityType    string   `json:"qualityType"`
				Name           string   `json:"name"`
				ShortName      string   `json:"shortName"`
				Level          *int     `json:"level"`
				ID             *int     `json:"id"`
				Hidden         bool     `json:"hidden"`
				EnableAdaptive bool     `json:"enableAdaptive"`
				DefaultSelect  bool     `json:"defaultSelect"`
			}
			data, err := json.Marshal(item)
			if err == nil {
				err = json.Unmarshal(data, &raw)
			}
			variant := Variant{URL: raw.URL, Bitrate: raw.Bitrate, Codec: codec, QualityType: raw.QualityType,
				Quality: qualityFromType(raw.QualityType),
				Name:    raw.Name, ShortName: raw.ShortName, Level: raw.Level, ID: raw.ID,
				Hidden: raw.Hidden, EnableAdaptive: raw.EnableAdaptive, DefaultSelect: raw.DefaultSelect}
			if err == nil {
				err = validateVariants([]Variant{variant})
			}
			if err != nil {
				// Do not echo untrusted raw values or signed URLs in diagnostics.
				warnings = append(warnings, fmt.Sprintf("codec %q: invalid representation %d ignored", codec, i))
				continue
			}
			variants = append(variants, variant)
		}
	}
	switch play := playURLs.(type) {
	case map[string]any:
		keys := make([]string, 0, len(play))
		for key := range play {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, codec := range keys {
			readBranch(play[codec], codec)
		}
	case []any:
		for _, branch := range play {
			readBranch(branch, "")
		}
	default:
		warnings = append(warnings, "missing or malformed playUrls")
	}
	return variants, warnings
}
