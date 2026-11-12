package douyin

import "strings"

type paramPair struct {
	key   string
	value string
}

// Params is an ordered query builder.  Order is preserved because the a_bogus
// input is position-sensitive, and some browsers send empty values that must
// not be dropped.
type Params struct {
	pairs []paramPair
	index map[string]int
	fp    Fingerprint
}

func NewParams(fp Fingerprint) *Params {
	fp = mergeFingerprint(DefaultFingerprint(), fp)
	return &Params{index: make(map[string]int), fp: fp}
}

// Set inserts or updates a parameter.  Updating preserves the original
// position, matching Python dict.update semantics.
func (p *Params) Set(key, value string) *Params {
	if p.index == nil {
		p.index = make(map[string]int)
	}
	if i, ok := p.index[key]; ok {
		p.pairs[i].value = value
		return p
	}
	p.index[key] = len(p.pairs)
	p.pairs = append(p.pairs, paramPair{key: key, value: value})
	return p
}

// Add is an alias for Set.
func (p *Params) Add(key, value string) *Params { return p.Set(key, value) }

func (p *Params) Get(key string) string {
	if p == nil || p.index == nil {
		return ""
	}
	if i, ok := p.index[key]; ok {
		return p.pairs[i].value
	}
	return ""
}

// String returns a raw k=v join.  This is the secsdk signing input.
func (p *Params) String() string {
	parts := make([]string, len(p.pairs))
	for i, pair := range p.pairs {
		parts[i] = pair.key + "=" + pair.value
	}
	return strings.Join(parts, "&")
}

// EncodedString percent-encodes values with the same safe set as Python's
// urllib.parse.quote(value, safe="").  This is the a_bogus signing input.
func (p *Params) EncodedString() string {
	parts := make([]string, len(p.pairs))
	for i, pair := range p.pairs {
		parts[i] = pair.key + "=" + quoteSafe(pair.value)
	}
	return strings.Join(parts, "&")
}

// WithPlatform appends the www.douyin.com common query group.  Existing keys
// keep their position and are updated in place.
func (p *Params) WithPlatform(roundTripTime, versionCode, versionName string) *Params {
	if roundTripTime == "" {
		roundTripTime = "0"
	}
	if versionCode == "" {
		versionCode = "170400"
	}
	if versionName == "" {
		versionName = "17.4.0"
	}
	group := [][2]string{
		{"device_platform", "webapp"},
		{"aid", "6383"},
		{"channel", "channel_pc_web"},
		{"update_version_code", "170400"},
		{"pc_client_type", "1"},
		{"pc_libra_divert", "Windows"},
		{"support_h265", "1"},
		{"support_dash", "1"},
		{"cpu_core_num", p.fp.CPUCoreNum},
		{"version_code", versionCode},
		{"version_name", versionName},
		{"cookie_enabled", "true"},
		{"screen_width", p.fp.ScreenWidth},
		{"screen_height", p.fp.ScreenHeight},
		{"browser_language", "zh-CN"},
		{"browser_platform", p.fp.Platform},
		{"browser_name", p.fp.BrowserName},
		{"browser_version", p.fp.BrowserVersion},
		{"browser_online", "true"},
		{"engine_name", "Blink"},
		{"engine_version", p.fp.EngineVersion},
		{"os_name", p.fp.OSName},
		{"os_version", p.fp.OSVersion},
		{"device_memory", p.fp.DeviceMemory},
		{"platform", "PC"},
		{"downlink", "10"},
		{"effective_type", "4g"},
		{"round_trip_time", roundTripTime},
	}
	for _, kv := range group {
		p.Set(kv[0], kv[1])
	}
	return p
}

func (p *Params) WithUIFID(uifid string) *Params {
	if uifid != "" {
		p.Set("uifid", uifid)
	}
	return p
}

func (p *Params) WithVerifyFP(fp string) *Params {
	if fp != "" {
		p.Set("verifyFp", fp)
		p.Set("fp", fp)
	}
	return p
}

func (p *Params) WithWebID(webid string) *Params {
	if webid != "" {
		p.Set("webid", webid)
	}
	return p
}

func (p *Params) WithMSToken(token string) *Params {
	if token != "" {
		p.Set("msToken", token)
	}
	return p
}

// WithABogus signs the current encoded query and appends the signature.
func (p *Params) WithABogus(signer *ABogusSigner, host string) *Params {
	if signer == nil {
		return p
	}
	p.Set("a_bogus", signer.SignQuery(p.EncodedString(), "", host))
	return p
}

// quoteSafe mirrors Python's urllib.parse.quote(value, safe="").
func quoteSafe(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if isUnreserved(ch) {
			b.WriteByte(ch)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[ch>>4])
		b.WriteByte(upperHex[ch&0x0f])
	}
	return b.String()
}
