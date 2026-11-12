package douyin

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	abogusSalt       = "dhzx"
	abogusSdkVersion = 1
	abogusSdkMinor   = 12
	fortnightEpoch   = int64(1721836800000)
	dumpClosureTime  = int64(1720000000000)
	rc4KeyByte       = 211
)

const (
	alphabetS3 = "ckdp1h4ZKsUB80/Mfvw36XIgR25+WQAlEi7NLboqYTOPuzmFjJnryx9HVGDaStCe"
	alphabetS4 = "Dkdpgh2ZmsQB80/MfvV36XI1R45-WUAlEixNLwoqYTOPuzKFjJnry79HbGcaStCe"
)

var a98Perm = []int{
	34, 44, 56, 61, 73, 29, 70, 45, 35, 49, 38, 66, 51, 68, 28, 48, 64, 47,
	30, 71, 26, 55, 31, 69, 59, 40, 62, 63, 27, 72, 41, 74, 57, 52, 42, 39,
	33, 67, 53, 43, 65, 46, 36, 24, 60, 32, 79, 80, 84, 85,
}

type abogusHostConfig struct {
	sdkVersion int
	sdkMinor   int
	l40        int
	l41        int
	l42        int
}

var hostABogusConfigs = map[string]abogusHostConfig{
	"www.douyin.com":   {sdkMinor: 8, l40: 132, l41: 1, l42: 1},
	"login.douyin.com": {sdkMinor: 14},
}

var hostAppIDs = map[string][2]int{
	"www.douyin.com":     {6383, 11881},
	"live.douyin.com":    {6383, 7571},
	"creator.douyin.com": {2906, 33638},
	"login.douyin.com":   {6383, 6241},
}

// ABogusSigner produces the a_bogus query signature.  It is safe for
// concurrent use.
type ABogusSigner struct {
	mu         sync.Mutex
	counter    int
	nowMillis  int64
	fixedNow   bool
	randSeq    []float64
	randIndex  int
	fixedRand  bool
	fixedValue float64
	ua         string
	geo        [8]int
	offsetName string
	fixed      bool
}

// ABogusOption customizes an ABogusSigner.  The options exist mainly for
// deterministic golden tests and for callers that need a different device
// profile.
type ABogusOption func(*ABogusSigner)

func WithABogusCounter(n int) ABogusOption {
	return func(s *ABogusSigner) { s.counter = n }
}

func WithABogusNowMillis(ms int64) ABogusOption {
	return func(s *ABogusSigner) { s.nowMillis, s.fixedNow = ms, true }
}

func WithABogusRandSeq(seq []float64) ABogusOption {
	return func(s *ABogusSigner) { s.randSeq = append([]float64(nil), seq...) }
}

func WithABogusFixedRand(v float64) ABogusOption {
	return func(s *ABogusSigner) { s.fixedRand, s.fixedValue = true, v }
}

func WithABogusUA(ua string) ABogusOption {
	return func(s *ABogusSigner) { s.ua = ua }
}

func WithABogusGeo(geo [8]int) ABogusOption {
	return func(s *ABogusSigner) { s.geo = geo }
}

func WithABogusFixed(fixed bool) ABogusOption {
	return func(s *ABogusSigner) { s.fixed = fixed }
}

// NewABogusSigner builds a signer.  Defaults mirror the Python implementation's
// online path (Chrome UA, current time, Math.random-equivalent values).
func NewABogusSigner(opts ...ABogusOption) *ABogusSigner {
	prof := DefaultFingerprint()
	s := &ABogusSigner{
		counter:    2,
		ua:         prof.UA,
		geo:        prof.Geo,
		offsetName: browserName(prof.UA),
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.ua == "" {
		s.ua = prof.UA
	}
	if s.offsetName == "" {
		s.offsetName = browserName(s.ua)
	}
	return s
}

// SignQuery signs a canonical query string (values percent-encoded) and an
// optional request body.  host selects the embedded (aid, page_id) pair.
func (s *ABogusSigner) SignQuery(query, body, host string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signLocked(query, body, host)
}

func (s *ABogusSigner) signLocked(query, body, host string) string {
	if host == "" {
		host = "www.douyin.com"
	}
	aid, pageID := appIDsFor(host)
	cfg, found := hostABogusConfigs[host]
	if !found {
		cfg = abogusHostConfig{}
	}
	if cfg.sdkVersion == 0 {
		cfg.sdkVersion = abogusSdkVersion
	}
	if cfg.sdkMinor == 0 {
		cfg.sdkMinor = abogusSdkMinor
	}

	s.randIndex = 0
	t := s.nowMillis
	if !s.fixedNow {
		t = time.Now().UnixMilli()
	}

	L := make(map[int]int, 96)
	arr := make(map[int][]int, 8)

	s.counter++
	L[12] = 3
	L[14] = int(t)

	v129 := cfg.sdkVersion
	v14 := cfg.sdkMinor
	h1 := sm3Hash(sm3HashBytes([]byte(query + abogusSalt)))
	h2 := sm3Hash(sm3HashBytes([]byte(body + abogusSalt)))

	uaKey := []int{v129 / 256, v129 % 256, v14 % 256}
	uaCipher := rc4Variant(uaKey, strToBytes(strings.TrimSpace(s.ua)))
	hUA := sm3Hash([]byte(b64Custom(uaCipher, alphabetS3)))

	ink := t - 1
	arr[23] = []int{3, 82}
	L[24] = 41
	arr[25] = []int{1, 0, 1, 0, 1}
	// The Python source uses "/" (float division) and truncates with int(),
	// not floor division, so this must match that behavior for pre-epoch
	// timestamps used by deterministic fixtures.
	L[26] = int(float64(t-fortnightEpoch) / 1000.0 / 60.0 / 60.0 / 24.0 / 14.0)
	L[27] = z149CounterBucket(s.counter)
	closureT := t
	if s.fixed {
		closureT = dumpClosureTime
	}
	if closureT > 0 {
		L[28] = int((t - closureT + 3) & 255)
	} else {
		L[28] = 2
	}
	copyInts(L, 29, leBytes(t, 6))
	v129Bytes := leBytes(int64(v129), 2)
	L[35], L[36] = v129Bytes[0], v129Bytes[1]
	flags := envFlagsByte(false, s.ua)
	arr[37] = []int{0, 0, 0, 0, flags}
	flagBytes := leBytes(int64(flags), 2)
	L[38], L[39] = flagBytes[0], flagBytes[1]
	L[40], L[41], L[42] = cfg.l40, cfg.l41, cfg.l42
	L[43] = 0
	copyInts(L, 44, leBytes(int64(v14), 4))
	L[48], L[49] = int(h1[9]), int(h1[18])
	L[51] = escapeDigest(h1[:], 3, 11, 12, flags&2 != 0)
	L[52], L[53] = int(h2[10]), int(h2[19])
	L[55] = escapeDigest(h2[:], 4, 8, 9, flags&4 != 0)
	L[56], L[57] = int(hUA[11]), int(hUA[21])
	L[59] = escapeDigest(hUA[:], 5, 12, 13, flags&8 != 0)
	copyInts(L, 60, leBytes(ink, 6))
	L[66] = L[12]
	copyInts(L, 67, leBytes(int64(pageID), 4))
	copyInts(L, 71, leBytes(int64(aid), 4))

	geoValues := make([]string, 0, len(s.geo)+1)
	for _, v := range s.geo {
		geoValues = append(geoValues, itoa(v))
	}
	geoStr := strings.Join(geoValues, "|") + "|Win32"
	arr[77] = strToBytes(geoStr)
	L[78] = len(arr[77])
	L[79], L[80] = leBytes(int64(L[78]), 2)[0], leBytes(int64(L[78]), 2)[1]
	l81 := itoa(int((t+3)&255)) + ","
	arr[82] = strToBytes(l81)
	L[83] = len(arr[82])
	L[84], L[85] = leBytes(int64(L[83]), 2)[0], leBytes(int64(L[83]), 2)[1]

	v6 := int(s.rand() * 65535)
	a8 := z146Blend(1, 0, v6&255, (v6>>8)&255)
	s.rand()
	a8 = append(a8, z146Blend(1, 0, z144Check(s.rand, flags), z145PermissionsBits(s.rand))...)
	arr[86] = a8

	chk := 0
	for _, b := range a8 {
		chk ^= b
	}
	for _, k := range []int{
		24, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 38, 39, 40, 41, 42, 43,
		44, 45, 46, 47, 48, 49, 51, 52, 53, 55, 56, 57, 59, 60, 61, 62, 63, 64,
		65, 66, 67, 68, 69, 70, 71, 72, 73, 74, 79, 80, 84, 85,
	} {
		chk ^= L[k]
	}
	L[87] = toInt32(chk)

	a98 := make([]int, 0, len(a98Perm)+len(arr[77])+len(arr[82])+1)
	for _, k := range a98Perm {
		a98 = append(a98, L[k])
	}
	a98 = append(a98, arr[77]...)
	a98 = append(a98, arr[82]...)
	a98 = append(a98, L[87])
	arr[88] = a98

	hr0 := int(s.rand()*65535) & 255
	arr[89] = z146Blend(3, 82, hr0, z143RandOffset(s.rand, s.offsetName))

	plain := append([]int(nil), a8...)
	plain = append(plain, z148Expand(a98, s.rand)...)
	masked := make([]int, len(plain))
	for i, v := range plain {
		masked[i] = v & 0xFFFF
	}
	cipher := rc4Variant([]int{rc4KeyByte}, masked)

	out := append([]int(nil), arr[89]...)
	for _, c := range cipher {
		out = append(out, c&255)
	}
	return b64Custom(out, alphabetS4)
}

func (s *ABogusSigner) rand() float64 {
	if s.fixedRand {
		return s.fixedValue
	}
	if s.randSeq != nil {
		if s.randIndex < len(s.randSeq) {
			v := s.randSeq[s.randIndex]
			s.randIndex++
			return v
		}
	}
	return rand.Float64()
}

func sm3HashBytes(b []byte) []byte {
	h := sm3Hash(b)
	return h[:]
}

func appIDsFor(host string) (int, int) {
	if ids, ok := hostAppIDs[host]; ok {
		return ids[0], ids[1]
	}
	ids := hostAppIDs["www.douyin.com"]
	return ids[0], ids[1]
}

func envFlagsByte(stackIsNode bool, ua string) int {
	flags := 1
	if stackIsNode {
		flags |= 1 << 2
	}
	if browserName(ua) == "Firefox" {
		flags |= 1 << 5
	}
	return flags
}

func browserName(ua string) string {
	// Go's regexp engine (RE2) has no lookahead, so this mirrors the Python
	// table with plain substring checks in the same priority order.
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "huawei"):
		return "Huawei"
	case strings.Contains(u, "chrome/") && !strings.Contains(u, "chromium"):
		return "Chrome"
	case strings.Contains(u, "edg/") || strings.Contains(u, "edge/"):
		return "Edge"
	case strings.Contains(u, "firefox/") || strings.Contains(u, "fxios/") ||
		strings.Contains(u, "focus/") || strings.Contains(u, "mobile vr; rv:"):
		return "Firefox"
	case strings.Contains(u, "msie ") || strings.Contains(u, "trident"):
		return "IE"
	case strings.Contains(u, "opera/") || strings.Contains(u, "opr/"):
		return "Opera"
	case strings.Contains(u, "safari/") && !strings.Contains(u, "chrome"):
		return "Safari"
	default:
		return "Other"
	}
}

var browserOffsets = map[string]int{"Chrome": 0, "Firefox": 40, "Safari": 81, "Edge": 125, "Huawei": 170}

func z143RandOffset(r func() float64, name string) int {
	offset, ok := browserOffsets[name]
	if !ok {
		offset = 210
	}
	return int(r()*40) + offset
}

func z144Check(r func() float64, flagsByte int) int {
	if flagsByte&64 != 0 {
		v := int(r() * 109)
		return v + 110 + (v % 2)
	}
	v := int(r() * 240)
	if v > 109 {
		return v + (v % 2) + 1
	}
	return v
}

func z145PermissionsBits(r func() float64) int {
	base := int(r()*255) & 77
	return base | 2 | 16 | 32 | 128
}

func z149CounterBucket(counter int) int {
	switch {
	case counter > 10745:
		return 3
	case counter > 1283:
		return 4
	case counter > 139:
		return 5
	default:
		return 6
	}
}

func z146Blend(c0, c1, r0, r1 int) []int {
	return []int{
		(r0 & 170) | (c0 & 85),
		(r0 & 85) | (c0 & 170),
		(r1 & 170) | (c1 & 85),
		(r1 & 85) | (c1 & 170),
	}
}

func z148Expand(arr []int, r func() float64) []int {
	out := make([]int, 0, len(arr)+len(arr)/2)
	i, n := 0, len(arr)
	for i < n {
		if i+2 < n {
			v := int(r()*1000) & 255
			b0 := (v & 145) | (arr[i] & 110)
			b1 := (v & 66) | (arr[i+1] & 189)
			b2 := (v & 44) | (arr[i+2] & 211)
			b3 := (arr[i] & 145) | (arr[i+1] & 66) | (arr[i+2] & 44)
			out = append(out, b0, b1, b2, b3)
		} else {
			out = append(out, arr[i])
			if i+1 < n && arr[i+1] != 0 {
				out = append(out, arr[i+1])
			}
		}
		i += 3
	}
	return out
}

func escapeDigest(digest []byte, idx, reserved, fallback int, force bool) int {
	v := fallback
	if idx < len(digest) {
		v = int(digest[idx])
	}
	for v == reserved {
		idx++
		if idx < len(digest) {
			v = int(digest[idx])
		} else {
			v = fallback
		}
	}
	if force {
		return reserved
	}
	return v
}

func strToBytes(s string) []int {
	out := make([]int, 0, len(s))
	for _, ch := range s {
		if ch&65280 != 0 {
			out = append(out, int(ch>>8), int(ch&255))
		} else {
			out = append(out, int(ch))
		}
	}
	return out
}

func leBytes(value int64, count int) []int {
	out := make([]int, count)
	for i := 0; i < count; i++ {
		out[i] = int((value >> (8 * i)) & 255)
	}
	return out
}

func toInt32(x int) int {
	x &= 0xFFFFFFFF
	if x >= 0x80000000 {
		return x - 0x100000000
	}
	return x
}

func copyInts(dst map[int]int, start int, values []int) {
	for i, v := range values {
		dst[start+i] = v
	}
}

func b64Custom(data []int, alphabet string) string {
	var b strings.Builder
	b.Grow((len(data) + 2) / 3 * 4)
	for i := 0; i < len(data); i += 3 {
		n := len(data) - i
		b0 := data[i]
		b1, b2 := 0, 0
		if n > 1 {
			b1 = data[i+1]
		}
		if n > 2 {
			b2 = data[i+2]
		}
		v := (b0 << 16) | (b1 << 8) | b2
		b.WriteByte(alphabet[(v>>18)&63])
		b.WriteByte(alphabet[(v>>12)&63])
		if n > 1 {
			b.WriteByte(alphabet[(v>>6)&63])
		} else {
			b.WriteByte('=')
		}
		if n > 2 {
			b.WriteByte(alphabet[v&63])
		} else {
			b.WriteByte('=')
		}
	}
	return b.String()
}

func rc4Variant(key, data []int) []int {
	var sbox [256]int
	for i := 0; i < 256; i++ {
		sbox[i] = 255 - i
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j*sbox[i] + j + key[i%len(key)]) % 256
		sbox[i], sbox[j] = sbox[j], sbox[i]
	}
	out := make([]int, len(data))
	i, j := 0, 0
	for n, b := range data {
		i = (i + 1) % 256
		j = (j + sbox[i]) % 256
		sbox[i], sbox[j] = sbox[j], sbox[i]
		out[n] = b ^ sbox[(sbox[i]+sbox[j])%256]
	}
	return out
}

func itoa(v int) string {
	return strconv.Itoa(v)
}
