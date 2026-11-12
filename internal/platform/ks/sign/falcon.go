package sign

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Algorithm constants shared with the browser bundle.
const (
	// Caver is the engine version echoed in the query string next to
	// __NS_hxfalcon.
	Caver = "2"

	// SDKVersionWW is the engine build inside the www and cp bundles.
	SDKVersionWW uint16 = 43468
	// SDKVersionLive is the engine build inside live.kuaishou.com. It is a
	// different number on purpose: a live signature produced with the www
	// build is rejected.
	SDKVersionLive uint16 = 43469

	// DefaultScriptsLen is document.scripts.length on a loaded page.
	DefaultScriptsLen = 24

	// DefaultSecsStack is the tail of Error.stack captured by the engine.
	DefaultSecsStack = "spatchRequest (https://p23-plat.wskwai.com/" +
		"kos/nlav111422/ks-web/assets/index-bZyTA7JL.js:32:235479)"
)

const (
	geh        = "e0000000000000"
	countMask  = 3131873467
	nowMask    = 3360347992
	rand48Span = 1<<48 - 1
)

var (
	xorDigest = [4]byte{45, 211, 69, 192}
	xorEnv    = [4]byte{123, 86, 62, 218}
)

// Params describes one request the way the browser's signer sees it.
type Params struct {
	// Path is the request pathname, for example /rest/v/profile/get.
	Path string
	// Method is informational only; the engine signs path, query and body.
	Method string
	// Query is the ordered query string without __NS_hxfalcon and caver.
	// caver is prepended automatically.
	Query Object
	// Body is nil or an Object holding the JSON request body. It must be an
	// Object because body key order is part of the signed bytes.
	Body any
	// ContentType decides whether Body is treated as a form or a JSON body.
	// It defaults to "application/json" when empty.
	ContentType string
	// ProjectInfo is only used by the creator (cp) side.
	ProjectInfo Object
	// OmitEmptyBody drops form/requestBody entirely when they would be empty.
	// The www endpoints require this; the live and login endpoints do not.
	OmitEmptyBody bool
}

// BuildInput assembles the ordered object handed to the engine.
//
// The key order matters: url, query, form, requestBody, projectInfo. The
// engine walks those keys in that order, so an Object is used instead of a map.
func BuildInput(p Params) (Object, error) {
	if p.Path == "" {
		return nil, errors.New("sign: Params.Path is required")
	}
	contentType := strings.ToLower(strings.TrimSpace(p.ContentType))
	if contentType == "" {
		contentType = "application/json"
	}
	isForm := strings.Contains(contentType, "application/x-www-form-urlencoded")
	isJSON := strings.Contains(contentType, "application/json")

	var body Object
	switch value := p.Body.(type) {
	case nil:
	case Object:
		body = value
	default:
		return nil, fmt.Errorf("sign: Params.Body must be nil or sign.Object, got %T", p.Body)
	}

	query := Object{{Key: "caver", Value: Caver}}
	for _, member := range p.Query {
		query = query.Set(member.Key, member.Value)
	}

	input := Object{
		{Key: "url", Value: p.Path},
		{Key: "query", Value: query},
	}

	formValue := Object{}
	if isForm {
		formValue = body
	}
	bodyValue := Object{}
	if isJSON {
		bodyValue = body
	}
	if !(p.OmitEmptyBody && len(formValue) == 0) {
		input = input.Set("form", formValue)
	}
	if !(p.OmitEmptyBody && len(bodyValue) == 0) {
		input = input.Set("requestBody", bodyValue)
	}
	if len(p.ProjectInfo) > 0 {
		input = input.Set("projectInfo", p.ProjectInfo)
	}
	return input, nil
}

// serialize flattens the sign input into the exact string the engine digests.
//
// Query and form entries become key=value pairs sorted by UTF-16 code unit
// order, so their original order does not matter. The JSON body is appended
// unsigned and unsorted, so its key order does matter.
func serialize(input Object) string {
	rawURL, _ := input.Get("url")
	path := ToString(rawURL)
	if scheme := strings.Index(path, "://"); scheme >= 0 {
		rest := path[scheme+3:]
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			path = rest[slash:]
		} else {
			path = ""
		}
	}
	if query := strings.IndexByte(path, '?'); query >= 0 {
		path = path[:query]
	}

	merged := Object{}
	for _, key := range []string{"query", "form"} {
		value, ok := input.Get(key)
		if !ok {
			continue
		}
		source, ok := value.(Object)
		if !ok {
			continue
		}
		for _, member := range source {
			merged = merged.Set(member.Key, member.Value)
		}
	}

	items := make([]string, 0, len(merged))
	for _, member := range merged {
		if strings.Contains(member.Key, "__NS") {
			continue
		}
		// A null query value renders as a bare "key=", not "key=null".
		if member.Value == nil {
			items = append(items, member.Key+"=")
			continue
		}
		items = append(items, member.Key+"="+ToString(member.Value))
	}
	SortByCodeUnit(items)

	out := path + strings.Join(items, "")
	if body, ok := input.Get("requestBody"); ok && body != nil {
		out += JSONStringify(body)
	}
	return out
}

// FalconSigner produces __NS_hxfalcon values.
//
// It is stateful by design. Every signature carries a monotonic call counter and
// the timestamp at which the engine was created, so one signer models one
// browser page session. Sign is safe for concurrent use.
type FalconSigner struct {
	mu sync.Mutex

	startupRandom uint64
	count         uint32
	guardCount    uint32
	scriptsLen    int
	secsStack     string
	sdkVersion    uint16
}

// FalconOption customises a signer.
type FalconOption func(*FalconSigner)

// WithSDKVersion selects the engine build. Use SDKVersionLive for
// live.kuaishou.com and SDKVersionWW for everything else.
func WithSDKVersion(version uint16) FalconOption {
	return func(f *FalconSigner) { f.sdkVersion = version }
}

// WithStartupRandom pins the engine creation timestamp, in milliseconds.
func WithStartupRandom(value uint64) FalconOption {
	return func(f *FalconSigner) { f.startupRandom = value }
}

// WithCounters pins the initial call counters. Both start at 100 in a fresh
// page.
func WithCounters(count, guardCount uint32) FalconOption {
	return func(f *FalconSigner) {
		f.count, f.guardCount = count, guardCount
	}
}

// WithScriptsLen pins document.scripts.length for the modelled page.
func WithScriptsLen(length int) FalconOption {
	return func(f *FalconSigner) {
		if length >= 0 {
			f.scriptsLen = length
		}
	}
}

// WithSecsStack pins the Error.stack tail carried by the device blob.
func WithSecsStack(stack string) FalconOption {
	return func(f *FalconSigner) { f.secsStack = stack }
}

// NewFalconSigner returns a signer representing a freshly loaded page.
func NewFalconSigner(options ...FalconOption) *FalconSigner {
	f := &FalconSigner{
		startupRandom: uint64(time.Now().UnixMilli()),
		count:         100,
		guardCount:    100,
		scriptsLen:    DefaultScriptsLen,
		secsStack:     DefaultSecsStack,
		sdkVersion:    SDKVersionWW,
	}
	for _, option := range options {
		option(f)
	}
	return f
}

// Sign builds the sign input from p and returns the __NS_hxfalcon value.
func (f *FalconSigner) Sign(p Params) (string, error) {
	input, err := BuildInput(p)
	if err != nil {
		return "", err
	}
	return f.SignInput(input), nil
}

// SignInput signs an already built input using the current time.
func (f *FalconSigner) SignInput(input Object) string {
	return f.SignInputAt(input, uint64(time.Now().UnixMilli()), random48())
}

// SignInputAt signs deterministically. It exists so tests can pin the clock and
// the random field; production callers should use Sign.
func (f *FalconSigner) SignInputAt(input Object, nowMS, rand uint64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.encode(input, nowMS, rand)
}

func (f *FalconSigner) encode(input Object, nowMS, random uint64) string {
	prefix := devicePrefix(f.scriptsLen, f.guardCount, f.secsStack, f.count)
	f.guardCount++

	stream := newCTS().apply([]byte(blakeHex(serialize(input) + prefix)))
	digest := hex.EncodeToString([]byte{
		stream[0] ^ xorDigest[0],
		stream[1] ^ xorDigest[1],
		stream[2] ^ xorDigest[2],
		stream[3] ^ xorDigest[3],
	})

	var body strings.Builder
	body.WriteString("4b54")
	body.WriteString(leHex(uint64(f.sdkVersion), 2))
	body.WriteString("ab")
	body.WriteString(leHex(f.startupRandom, 6))
	body.WriteString(leHex(random, 6))
	body.WriteString("0100000001")
	body.WriteString(leHex(uint64(f.count)^countMask, 4))
	body.WriteString(digest)
	body.WriteString(leHex(nowMS^nowMask, 6))

	// The environment string is a fixed literal that the engine XORs with a
	// constant before embedding. It is not a device fingerprint.
	envRaw, err := hex.DecodeString(geh)
	if err != nil {
		panic("sign: corrupt environment constant: " + err.Error())
	}
	env := make([]byte, len(envRaw))
	for i := range envRaw {
		env[i] = envRaw[i] ^ xorEnv[i%len(xorEnv)]
	}
	envHex := hex.EncodeToString(env)
	body.WriteString(envHex)
	body.WriteString(hexChecksum(envHex))

	f.count++
	return prefix + "$HE_" + container(body.String())
}

func random48() uint64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return uint64(time.Now().UnixNano()) & rand48Span
	}
	return binary.LittleEndian.Uint64(buf[:]) & rand48Span
}
