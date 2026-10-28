package kuaishou

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Quality is a stable selection enum, independent of platform IDs and list order.
type Quality int

const (
	QualityAuto     Quality = 0 // Highest bitrate in the preferred codec; metadata fallback if incomplete.
	QualityStandard Quality = 1 // STANDARD
	QualityHigh     Quality = 2 // HIGH
	QualitySuper    Quality = 3 // SUPER
	QualityBlueRay  Quality = 4 // BLUE_RAY
	QualityUHD4K    Quality = 5 // UHD_4K
)

var qualityTypes = [...]string{"", "STANDARD", "HIGH", "SUPER", "BLUE_RAY", "UHD_4K"}

func qualityFromType(value string) *Quality {
	value = strings.ToUpper(strings.TrimSpace(value))
	for quality := QualityStandard; quality <= QualityUHD4K; quality++ {
		if value == qualityTypes[quality] {
			return &quality
		}
	}
	return nil
}

// Variant preserves a platform FLV candidate and its optional metadata.
type Variant struct {
	URL            string   `json:"url"`
	Quality        *Quality `json:"quality,omitempty"` // Recognized platform tier; nil if absent or unknown.
	Bitrate        *float64 `json:"bitrate,omitempty"`
	Codec          string   `json:"codec,omitempty"`
	QualityType    string   `json:"quality_type,omitempty"`
	Name           string   `json:"name,omitempty"`
	ShortName      string   `json:"short_name,omitempty"`
	Level          *int     `json:"level,omitempty"`
	ID             *int     `json:"id,omitempty"`
	Hidden         bool     `json:"hidden"`
	EnableAdaptive bool     `json:"enable_adaptive"`
	DefaultSelect  bool     `json:"default_select"`
}

// LiveInfo contains all discovered streams. A nil IsLive means the status is unknown.
type LiveInfo struct {
	AnchorName string      `json:"anchor_name"`
	IsLive     *bool       `json:"is_live"`
	LiveURL    string      `json:"live_url"`
	Poster     string      `json:"poster,omitempty"`
	M3U8URL    string      `json:"m3u8_url,omitempty"`
	FLVURLList []Variant   `json:"flv_url_list,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
	Responses  []*Response `json:"-"`
}

// StreamData describes one selection, not the complete list of available streams.
type StreamData struct {
	RequestedCodec string   `json:"requested_codec"`
	Fallback       bool     `json:"fallback"`
	FallbackReason string   `json:"fallback_reason,omitempty"`
	Platform       string   `json:"platform"`
	AnchorName     string   `json:"anchor_name"`
	IsLive         bool     `json:"is_live"`
	LiveURL        string   `json:"live_url"`
	Quality        *Quality `json:"quality,omitempty"`        // Requested enum, not an inferred actual tier.
	SelectionMode  string   `json:"selection_mode,omitempty"` // platform or legacy
	QualityType    string   `json:"quality_type,omitempty"`
	FLVURL         string   `json:"flv_url,omitempty"`
	RecordURL      string   `json:"record_url,omitempty"`
	Poster         string   `json:"poster,omitempty"`
	Codec          string   `json:"codec,omitempty"`
	Format         string   `json:"format,omitempty"`
	M3U8URL        string   `json:"m3u8_url,omitempty"`
	SelectedStream *Variant `json:"selected_stream,omitempty"`
}

// SelectionOptions defaults to highest quality, auto codec and FLV format.
// Explicit qualities match platform labels; unlabeled legacy data uses bitrate fallback.
type SelectionOptions struct {
	Quality Quality
	Codec   string
	Format  string
}

// UserInfo contains a user's name and live status; nil IsLive means unknown.
// Response is retained for diagnostics, including HTTP and business errors.
type UserInfo struct {
	Name     string    `json:"name"`
	IsLive   *bool     `json:"is_live"`
	Response *Response `json:"-"`
}

func parseUserInfo(body []byte) (*UserInfo, error) {
	var envelope struct {
		Data struct {
			Result   *int `json:"result"`
			UserInfo struct {
				Name   string          `json:"name"`
				Living json.RawMessage `json:"living"`
			} `json:"userInfo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode user info: %w", err)
	}
	user := &UserInfo{Name: envelope.Data.UserInfo.Name}
	if envelope.Data.Result == nil {
		return user, fmt.Errorf("user info is missing data.result; live status unknown")
	}
	if *envelope.Data.Result != 1 {
		return user, fmt.Errorf("user info returned data.result=%d; live status unknown", *envelope.Data.Result)
	}
	var living bool
	switch string(bytes.TrimSpace(envelope.Data.UserInfo.Living)) {
	case "true", "1":
		living = true
	case "false", "0":
		living = false
	default:
		return user, fmt.Errorf("user info is missing a recognized userInfo.living boolean or 0/1; live status unknown")
	}
	user.IsLive = &living
	return user, nil
}

var initialState = regexp.MustCompile(`window\.__INITIAL_STATE__\s*=\s*`)

// The site's JSON-shaped state contains bare JS undefined values. Normalize only
// value tokens, respecting quoted strings and escapes; other JS stays invalid.
func normalizeUndefinedValues(source []byte) []byte {
	var result bytes.Buffer
	inString, escaped := false, false
	var previous byte
	for i := 0; i < len(source); i++ {
		c := source[i]
		if inString {
			result.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
				previous = c
			}
			continue
		}
		if c == '"' {
			inString = true
		}
		if c == 'u' && (previous == ':' || previous == '[' || previous == ',') && bytes.HasPrefix(source[i:], []byte("undefined")) {
			end := i + len("undefined")
			next := end
			for next < len(source) && strings.ContainsRune(" \t\r\n", rune(source[next])) {
				next++
			}
			if next < len(source) && strings.ContainsRune(",]}", rune(source[next])) {
				result.WriteString("null")
				i = end - 1
				previous = 'l'
				continue
			}
		}
		result.WriteByte(c)
		if !strings.ContainsRune(" \t\r\n", rune(c)) {
			previous = c
		}
	}
	return result.Bytes()
}

// ParseLive reads HTML or an extracted initial-state JSON object/array without networking.
// It accepts a UTF-8 BOM and bare undefined values, but never executes JavaScript.
// Like FetchLive, it returns partial data on error and requires a canonical room URL.
func ParseLive(body []byte, roomURL string) (*LiveInfo, error) {
	info := &LiveInfo{LiveURL: roomURL}
	if len(body) > maxResponseBytes {
		return info, fmt.Errorf("input exceeds 32 MiB limit")
	}
	body = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(body), []byte{0xef, 0xbb, 0xbf}))
	if len(body) > 0 && (body[0] == '{' || body[0] == '[') {
		return parseInitialState(body, roomURL)
	}
	location := initialState.FindIndex(body)
	if location == nil {
		return info, fmt.Errorf("window.__INITIAL_STATE__ not found; live status unknown")
	}
	source := body[location[1]:]
	if end := bytes.Index(source, []byte("</script>")); end >= 0 {
		source = source[:end]
	}
	decoder := json.NewDecoder(bytes.NewReader(normalizeUndefinedValues(source)))
	var state json.RawMessage
	if err := decoder.Decode(&state); err != nil {
		return info, fmt.Errorf("decode initial state: %w", err)
	}
	return parseInitialState(state, roomURL)
}

func parseInitialState(source []byte, roomURL string) (*LiveInfo, error) {
	info := &LiveInfo{LiveURL: roomURL}
	normalized, uid, err := normalizeRoomURL(roomURL)
	if err != nil {
		return info, err
	}
	info.LiveURL = normalized
	var state any
	decoder := json.NewDecoder(bytes.NewReader(normalizeUndefinedValues(source)))
	decoder.UseNumber()
	if err := decoder.Decode(&state); err != nil {
		return info, fmt.Errorf("decode initial state: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return info, fmt.Errorf("unexpected trailing data after initial state")
	}
	// Prefer the actual room store over unrelated recommendation or user stores.
	root := state
	if object, ok := state.(map[string]any); ok {
		if liveroom, ok := object["liveroom"].(map[string]any); ok {
			if playlist, exists := liveroom["playList"]; exists {
				root = playlist
			}
		}
	}
	var rooms []map[string]any
	var visit func(any)
	visit = func(value any) {
		switch value := value.(type) {
		case map[string]any:
			before := len(rooms)
			for _, child := range value {
				visit(child)
			}
			// Prefer nested rooms; an explicitly offline room may omit liveStream.
			_, hasStream := value["liveStream"]
			if (hasStream || value["isLiving"] == false) && len(rooms) == before {
				rooms = append(rooms, value)
			}
		case []any:
			for _, child := range value {
				visit(child)
			}
		}
	}
	visit(root)
	if len(rooms) > 1 {
		var matches []map[string]any
		for _, candidate := range rooms {
			author, _ := candidate["author"].(map[string]any)
			if author["id"] == uid {
				matches = append(matches, candidate)
			}
		}
		if len(matches) == 1 {
			rooms = matches
		}
	}
	if len(rooms) != 1 {
		return info, fmt.Errorf("expected one liveStream object, found %d; live status unknown", len(rooms))
	}
	room := rooms[0]
	if value, ok := room["errorType"]; ok && value != nil {
		if detail, ok := value.(map[string]any); ok {
			if title, ok := detail["title"].(string); ok && strings.TrimSpace(title) != "" {
				return info, fmt.Errorf("page contains errorType: %q; live status unknown", title)
			}
		}
		return info, fmt.Errorf("page contains errorType; inspect raw response for details")
	}
	if author, ok := room["author"].(map[string]any); ok {
		if id, ok := author["id"].(string); ok && id != "" && id != uid {
			return info, fmt.Errorf("room author ID differs from requested URL; refusing to label another room's streams")
		}
		info.AnchorName, _ = author["name"].(string)
	}
	live, ok := room["liveStream"].(map[string]any)
	info.Poster, _ = live["poster"].(string)
	// The room flag is authoritative here; author.living can be stale even while
	// isLiving is true. An explicit offline room must not expose stale play URLs.
	if value, exists := room["isLiving"]; exists && value != nil {
		living, valid := value.(bool)
		if !valid {
			return info, fmt.Errorf("unrecognized room isLiving value; live status unknown")
		}
		if !living {
			info.IsLive = &living
			return info, nil
		}
	}
	if !ok || len(live) == 0 {
		return info, fmt.Errorf("liveStream is empty or malformed; live status unknown (not proof of an IP ban)")
	}
	if hls, ok := live["hlsPlayUrl"].(string); ok && hls != "" {
		if err := validateVariants([]Variant{{URL: hls}}); err == nil {
			info.M3U8URL = hls
		} else {
			info.Warnings = append(info.Warnings, "invalid hlsPlayUrl ignored")
		}
	}
	info.FLVURLList, info.Warnings = extractVariants(live["playUrls"], info.Warnings)
	if len(info.FLVURLList) == 0 && info.M3U8URL == "" {
		return info, fmt.Errorf("no usable FLV or HLS streams; live status unknown (see warnings)")
	}
	living := true
	info.IsLive = &living
	return info, nil
}

func validateVariants(variants []Variant) error {
	if len(variants) == 0 {
		return fmt.Errorf("empty representation list; live status unknown")
	}
	for i, variant := range variants {
		u, err := url.Parse(variant.URL)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			return fmt.Errorf("representation %d has no valid HTTP(S) stream URL", i)
		}
		if variant.Bitrate != nil && (math.IsNaN(*variant.Bitrate) || math.IsInf(*variant.Bitrate, 0) || *variant.Bitrate < 0) {
			return fmt.Errorf("representation %d has an invalid bitrate", i)
		}
	}
	return nil
}

// SelectStream chooses one FLV or HLS URL locally without changing candidate order.
// Zero options prefer HEVC, then H.264, and select the highest bitrate.
// Incomplete bitrate metadata falls back to complete levels or known tier labels.
// Unavailable specifications try the same tier across codecs, then the default best stream.
// It rejects unknown live status and does not validate CDN playback.
func SelectStream(info *LiveInfo, options SelectionOptions) (*StreamData, error) {
	requestedCodec := normalizeCodec(options.Codec)
	if requestedCodec == "" {
		requestedCodec = "auto"
	}
	result, err := selectStream(info, options)
	fallbackReason := ""
	if errors.Is(err, errUnavailableStream) {
		fallbackReason = fmt.Sprintf("requested codec %q and quality %d unavailable; selected an available alternative", requestedCodec, options.Quality)
		if requestedCodec != "auto" {
			alternative := options
			alternative.Codec = "auto"
			result, err = selectStream(info, alternative)
		}
		if errors.Is(err, errUnavailableStream) && options.Quality != QualityAuto {
			result, err = selectStream(info, SelectionOptions{Codec: "auto", Format: options.Format})
		}
	}
	if err != nil {
		return nil, err
	}
	result.RequestedCodec = requestedCodec
	if result.SelectedStream != nil {
		quality := options.Quality
		result.Quality = &quality
		result.Fallback = fallbackReason != ""
		result.FallbackReason = fallbackReason
	}
	return result, nil
}

var errUnavailableStream = errors.New("requested stream unavailable")

func selectStream(info *LiveInfo, options SelectionOptions) (*StreamData, error) {
	quality := options.Quality
	if quality < QualityAuto || quality > QualityUHD4K {
		return nil, fmt.Errorf("unsupported quality %d; use enum 0-5", quality)
	}
	codec := normalizeCodec(options.Codec)
	format := strings.ToLower(strings.TrimSpace(options.Format))
	if format == "" {
		format = "flv"
	}
	if format != "flv" && format != "hls" {
		return nil, fmt.Errorf("unsupported format; use flv or hls")
	}
	if format == "hls" && ((codec != "" && codec != "auto") || quality != QualityAuto) {
		return nil, fmt.Errorf("hlsPlayUrl has no codec or quality metadata; use auto codec and quality 0")
	}
	if info == nil || info.IsLive == nil {
		return nil, fmt.Errorf("cannot select a stream while live status is unknown")
	}
	result := &StreamData{
		Platform: "\u5feb\u624b\u76f4\u64ad", AnchorName: info.AnchorName, IsLive: *info.IsLive, LiveURL: info.LiveURL,
		Poster: info.Poster,
	}
	if !*info.IsLive {
		return result, nil
	}
	if format == "hls" {
		if err := validateVariants([]Variant{{URL: info.M3U8URL}}); err != nil {
			return nil, fmt.Errorf("no usable hlsPlayUrl")
		}
		result.Format, result.M3U8URL, result.RecordURL = format, info.M3U8URL, info.M3U8URL
		return result, nil
	}
	var variants []Variant
	autoCodec := codec == "" || codec == "auto"
	hasLabels := false
	for _, variant := range info.FLVURLList {
		if autoCodec || normalizeCodec(variant.Codec) == codec {
			variants = append(variants, variant)
			hasLabels = hasLabels || strings.TrimSpace(variant.QualityType) != ""
		}
	}
	if hasLabels {
		// Never treat an unavailable or unknown label as permission to guess a tier.
		filtered := variants[:0]
		for _, variant := range variants {
			label := strings.ToUpper(strings.TrimSpace(variant.QualityType))
			if (quality == QualityAuto && label != "") || (quality != QualityAuto && label == qualityTypes[quality]) {
				filtered = append(filtered, variant)
			}
		}
		variants = filtered
	}
	if len(variants) == 0 {
		return nil, fmt.Errorf("%w: no FLV variant matches codec %q and quality %d (%s)", errUnavailableStream, codec, quality, qualityTypes[quality])
	}
	if autoCodec {
		available := make(map[string]bool)
		for _, variant := range variants {
			available[normalizeCodec(variant.Codec)] = true
		}
		codec = ""
		if available["hevc"] {
			codec = "hevc"
		} else if available["h264"] {
			codec = "h264"
		} else if !available[""] {
			var keys []string
			for key := range available {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			if len(keys) > 0 {
				codec = keys[0]
			}
		}
	}
	filtered := variants[:0]
	for _, variant := range variants {
		if normalizeCodec(variant.Codec) == codec {
			filtered = append(filtered, variant)
		}
	}
	variants = filtered
	if err := validateVariants(variants); err != nil {
		return nil, err
	}
	selected := variants[0]
	result.SelectionMode = "platform"
	if !hasLabels {
		var err error
		selected, err = selectLegacyVariant(variants, quality)
		if err != nil {
			return nil, err
		}
		result.SelectionMode = "legacy"
	} else if quality == QualityAuto {
		allLevel, allBitrate, allKnown := true, true, true
		for _, variant := range variants {
			allLevel = allLevel && variant.Level != nil
			allBitrate = allBitrate && variant.Bitrate != nil
			allKnown = allKnown && qualityFromType(variant.QualityType) != nil
		}
		if !allLevel && !allBitrate && !allKnown {
			return nil, fmt.Errorf("cannot rank platform tiers without complete level, bitrate or known qualityType metadata")
		}
		for _, variant := range variants[1:] {
			better := false
			switch {
			case allBitrate:
				better = *variant.Bitrate > *selected.Bitrate
			case allLevel:
				better = *variant.Level > *selected.Level
			case allKnown:
				better = *qualityFromType(variant.QualityType) > *qualityFromType(selected.QualityType)
			}
			if better {
				selected = variant
			}
		}
	}
	selected.Quality = qualityFromType(selected.QualityType)
	result.Quality = &quality
	result.Codec, result.Format, result.QualityType = codec, format, selected.QualityType
	result.SelectedStream = &selected
	result.FLVURL = selected.URL
	result.RecordURL = selected.URL
	return result, nil
}

// Only call this for candidates with no platform quality labels.
func selectLegacyVariant(variants []Variant, quality Quality) (Variant, error) {
	threshold, index := math.Inf(1), 0 // OD for Auto/BlueRay.
	switch quality {
	case QualityStandard:
		threshold, index = 1000, 2 // HD
	case QualityHigh:
		threshold, index = 2000, 1 // UHD
	case QualitySuper:
		threshold = 4000 // BD
	case QualityUHD4K:
		return Variant{}, fmt.Errorf("%w: cannot select UHD_4K without platform qualityType metadata", errUnavailableStream)
	}
	hasBitrate := variants[0].Bitrate != nil
	for _, variant := range variants {
		if (variant.Bitrate != nil) != hasBitrate {
			return Variant{}, fmt.Errorf("inconsistent bitrate fields in representation list")
		}
	}
	var selected Variant
	if hasBitrate {
		sort.SliceStable(variants, func(i, j int) bool { return *variants[i].Bitrate > *variants[j].Bitrate })
		selected = variants[0]
		for _, variant := range variants {
			if *variant.Bitrate <= threshold {
				selected = variant
				break
			}
			if *variant.Bitrate < *selected.Bitrate {
				selected = variant
			}
		}
	} else {
		anyLevel := false
		for _, variant := range variants {
			anyLevel = anyLevel || variant.Level != nil
		}
		if anyLevel {
			if quality != QualityAuto && quality != QualityBlueRay {
				return Variant{}, fmt.Errorf("bitrate absent; legacy level only supports highest selection (quality 0 or 4)")
			}
			for _, variant := range variants {
				if variant.Level == nil {
					return Variant{}, fmt.Errorf("inconsistent level fields in legacy candidates")
				}
			}
			sort.SliceStable(variants, func(i, j int) bool { return *variants[i].Level > *variants[j].Level })
			selected = variants[0]
		} else {
			index = len(variants) - 1 - index
			if index < 0 {
				index = 0
			}
			selected = variants[index]
		}
	}
	return selected, nil
}
