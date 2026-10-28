// Package sign reimplements Kuaishou's web request signing in pure Go.
//
// The browser distributes a small obfuscated "falcon" engine that turns a
// request description into a signature token:
//
//	HUDR_<device blob>$HE_<45-byte container>
//
// The token is submitted as the __NS_hxfalcon query parameter together with
// caver=2. Every input to the engine is reproduced here with integer
// arithmetic only: a BLAKE2s variant, a three-way LFSR keystream, a
// non-standard ChaCha20 and a tiny container format. There is no JavaScript
// runtime, no cgo and no external process involved.
//
// The signer is stateful on purpose. A browser page keeps one engine instance
// whose startup timestamp and monotonic call counter both feed the signature,
// so a caller must hold one signer per logical page session instead of
// creating one per request. Sign is safe for concurrent use; the counter is
// advanced under a mutex so concurrent callers still produce a monotonic
// sequence, exactly like a busy page issuing several XHRs at once.
package sign

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Member is one key/value pair of a JS object.
type Member struct {
	Key   string
	Value any
}

// Object is a JS object literal with a preserved insertion order.
//
// A Go map cannot represent this: JavaScript's JSON.stringify walks own
// properties in a defined order (integer indices ascending first, then
// insertion order) and that order is part of the signed bytes. Using a map
// would make signatures fail intermittently, which is close to impossible to
// debug, so every signed object in this package is an Object.
type Object []Member

// NewObject builds an Object from alternating key/value arguments.
func NewObject(pairs ...any) Object {
	if len(pairs)%2 != 0 {
		panic("sign.NewObject: expected an even number of arguments")
	}
	object := make(Object, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			panic(fmt.Sprintf("sign.NewObject: key %d is not a string", i))
		}
		object = object.Set(key, pairs[i+1])
	}
	return object
}

// Get returns the value stored for key. The last duplicate wins, matching a
// JS object literal where a later assignment overwrites an earlier one.
func (o Object) Get(key string) (any, bool) {
	var value any
	found := false
	for _, m := range o {
		if m.Key == key {
			value, found = m.Value, true
		}
	}
	return value, found
}

// Set assigns key, keeping its original position when it already exists.
func (o Object) Set(key string, value any) Object {
	for i := range o {
		if o[i].Key == key {
			o[i].Value = value
			return o
		}
	}
	return append(o, Member{Key: key, Value: value})
}

// Has reports whether key is present, regardless of its value.
func (o Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Clone returns a shallow copy.
func (o Object) Clone() Object {
	if o == nil {
		return nil
	}
	out := make(Object, len(o))
	copy(out, o)
	return out
}

// NumberToString reproduces ECMAScript Number::toString for radix 10.
//
// This is not strconv.FormatFloat: JS prints 1.0 as "1", not "1.0", and puts
// the exponent switch at different magnitudes than Go's 'g' verb. Getting this
// wrong changes the signed bytes, so the thresholds below follow the
// specification rather than any Go formatting verb.
func NumberToString(value float64) string {
	if math.IsNaN(value) {
		return "NaN"
	}
	if value == 0 {
		return "0" // String(-0) is "0" in JS
	}
	if value < 0 {
		return "-" + NumberToString(-value)
	}
	if math.IsInf(value, 1) {
		return "Infinity"
	}

	// Shortest round-tripping digits, then apply the ECMAScript layout rules.
	s := strconv.FormatFloat(value, 'e', -1, 64) // e.g. "1.2345e+05"
	mantissa, exponent, _ := strings.Cut(s, "e")
	exp, err := strconv.Atoi(exponent)
	if err != nil {
		return s
	}
	intPart, fracPart, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(intPart+fracPart, "0")
	trimmed := strings.TrimRight(digits, "0")
	trailing := len(digits) - len(trimmed)
	if trimmed == "" {
		trimmed = "0"
	}
	k := len(trimmed)
	n := k + trailing + exp - len(fracPart)

	switch {
	case k <= n && n <= 21:
		return trimmed + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return trimmed[:n] + "." + trimmed[n:]
	case -6 < n && n <= 0:
		return "0." + strings.Repeat("0", -n) + trimmed
	}
	e := n - 1
	sign := "+"
	if e < 0 {
		sign = "-"
		e = -e
	}
	if k == 1 {
		return trimmed + "e" + sign + strconv.Itoa(e)
	}
	return trimmed[:1] + "." + trimmed[1:] + "e" + sign + strconv.Itoa(e)
}

// asFloat reports whether value is a JS number and returns its double value.
// Integers are routed through float64 on purpose: JS has a single number type,
// so values beyond 2^53 must lose precision here exactly as they do there.
func asFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	}
	return 0, false
}

// ToString reproduces ECMAScript ToString (what "" + value yields).
func ToString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return v
	case Object:
		return "[object Object]"
	case []any:
		// Array.prototype.join renders null and undefined as empty strings.
		parts := make([]string, len(v))
		for i, item := range v {
			if item == nil {
				continue
			}
			parts[i] = ToString(item)
		}
		return strings.Join(parts, ",")
	}
	if f, ok := asFloat(value); ok {
		return NumberToString(f)
	}
	return "[object Object]"
}

// JSONStringify reproduces JSON.stringify without indentation.
//
// Objects must be Object values. Passing map[string]any panics because Go maps
// have no insertion order and silently picking an order would emit a wrong but
// plausible signature.
func JSONStringify(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return quoteJS(v)
	case Object:
		keys := ownKeys(v)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			item, _ := v.Get(key)
			parts = append(parts, quoteJS(key)+":"+JSONStringify(item))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = JSONStringify(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		panic("sign.JSONStringify: map[string]any has no key order; use sign.Object")
	}
	if f, ok := asFloat(value); ok {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "null"
		}
		return NumberToString(f)
	}
	return quoteJS(ToString(value))
}

func quoteJS(text string) string {
	var b strings.Builder
	b.Grow(len(text) + 2)
	b.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// isArrayIndex matches JS's definition of an array-index property key: the
// canonical decimal form of an integer in [0, 2^32-2). "01", "-1" and "" are
// ordinary string keys, not indices.
func isArrayIndex(key string) bool {
	if key == "" || len(key) > 10 {
		return false
	}
	if len(key) > 1 && key[0] == '0' {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(key, 10, 64)
	return err == nil && n < 4294967295
}

// ownKeys returns JS own-property order: integer indices ascending, then the
// remaining keys in insertion order.
func ownKeys(o Object) []string {
	indices := make([]string, 0, len(o))
	rest := make([]string, 0, len(o))
	seen := make(map[string]struct{}, len(o))
	for _, m := range o {
		if _, dup := seen[m.Key]; dup {
			continue
		}
		seen[m.Key] = struct{}{}
		if isArrayIndex(m.Key) {
			indices = append(indices, m.Key)
			continue
		}
		rest = append(rest, m.Key)
	}
	if len(indices) > 1 {
		sort.Slice(indices, func(i, j int) bool {
			a, _ := strconv.ParseUint(indices[i], 10, 64)
			b, _ := strconv.ParseUint(indices[j], 10, 64)
			return a < b
		})
	}
	return append(indices, rest...)
}

// SortByCodeUnit sorts strings in JS Array.prototype.sort default order, which
// compares UTF-16 code units rather than code points or UTF-8 bytes. The two
// orders diverge for astral characters only, but those do appear in captions.
func SortByCodeUnit(items []string) {
	sort.SliceStable(items, func(i, j int) bool {
		return codeUnitLess(items[i], items[j])
	})
}

func codeUnitLess(a, b string) bool {
	left := utf16.Encode([]rune(a))
	right := utf16.Encode([]rune(b))
	limit := len(left)
	if len(right) < limit {
		limit = len(right)
	}
	for i := 0; i < limit; i++ {
		if left[i] != right[i] {
			return left[i] < right[i]
		}
	}
	return len(left) < len(right)
}
