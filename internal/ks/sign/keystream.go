package sign

import (
	"encoding/hex"
	"fmt"
	"math/bits"
	"strings"
	"unicode/utf8"
)

// Primitives of the falcon engine. Every constant here comes from the bundle's
// compiled engine and is intentionally unusual: a BLAKE2s with a private IV, a
// three-way LFSR keystream, and a ChaCha20 whose constants and key are fixed
// rather than derived from a caller-supplied key.
const (
	m32 = 0xFFFFFFFF

	// blakeParam is folded into the initial state ($s[0] ^= 0x01010120).
	blakeParam = 16842784

	// blobXOR is applied to the device-info TLV before ChaCha20 encrypts it.
	blobXOR = 35
)

var blakeIV = [8]uint32{
	2837534710, 2845986804, 2436420605, 706843635,
	719254516, 2557931286, 2596197199, 2432949778,
}

// sigma is the BLAKE2s message schedule with the engine's own permutation.
var sigma = [10][16]int{
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
	{14, 10, 4, 8, 9, 15, 13, 6, 1, 12, 0, 2, 11, 7, 5, 3},
	{11, 8, 12, 0, 5, 2, 15, 13, 10, 14, 3, 6, 7, 1, 9, 4},
	{7, 9, 3, 1, 13, 12, 11, 14, 2, 6, 5, 10, 4, 0, 15, 8},
	{9, 0, 5, 7, 2, 4, 10, 15, 14, 1, 11, 12, 6, 8, 3, 13},
	{2, 12, 6, 10, 0, 11, 8, 3, 4, 13, 7, 5, 15, 14, 1, 9},
	{12, 5, 1, 15, 14, 13, 4, 10, 0, 7, 6, 3, 9, 2, 8, 11},
	{13, 11, 7, 14, 12, 1, 3, 9, 5, 0, 15, 4, 8, 6, 2, 10},
	{6, 15, 14, 9, 11, 3, 0, 8, 12, 2, 13, 7, 1, 4, 10, 5},
	{10, 2, 8, 4, 7, 6, 1, 5, 15, 11, 9, 14, 3, 12, 13, 0},
}

// eo is the 48-byte constant block that seeds the LFSR registers and their
// feedback/mask/shift words.
var eo = [48]byte{
	98, 0, 0, 128, 49, 117, 185, 253, 224, 172, 104, 36, 223, 155, 87, 19,
	32, 0, 0, 64, 2, 0, 0, 16, 255, 255, 255, 127, 255, 255, 255, 63,
	0, 0, 0, 240, 0, 0, 0, 192, 0, 0, 0, 128, 255, 255, 255, 15,
}

const ctsKey = "Vuz4fCHxn1CO"

// cts is the engine's three-way LFSR keystream generator.
//
// The reference implementation returns a signed byte and adds 3 in the XOR
// loop; adding 3 to the unsigned bit accumulator produces the same low byte,
// so this version keeps the accumulator unsigned and folds the offset into
// nextByte.
type cts struct {
	r0, r1, r2 uint32
	p0, f1, f2 uint32
	m0, m1, m2 uint32
	h0, h1, h2 uint32
}

func newCTS() *cts {
	word := func(lo int) uint32 {
		return uint32(eo[lo]) | uint32(eo[lo+1])<<8 |
			uint32(eo[lo+2])<<16 | uint32(eo[lo+3])<<24
	}
	c := &cts{
		r0: word(12), r1: word(8), r2: word(4),
		p0: word(0), f1: word(16), f2: word(20),
		m0: word(24), m1: word(28), m2: word(44),
		h0: word(40), h1: word(36), h2: word(32),
	}
	for i := 0; i < 4; i++ {
		b := uint32(ctsKey[i+4])
		c.r0 = c.r0<<8 | b
		c.r1 = c.r1<<8 | b
		c.r2 = c.r2<<8 | b
	}
	if c.r0 == 0 {
		c.r0 = 324508639
	}
	if c.r1 == 0 {
		c.r1 = 610839776
	}
	if c.r2 == 0 {
		c.r2 = 4256789809
	}
	return c
}

func (c *cts) nextByte() byte {
	var out uint32
	b0, b1 := c.r1&1, c.r2&1
	for i := 0; i < 8; i++ {
		if c.r0&1 != 0 {
			c.r0 = (c.r0 ^ (c.p0 >> 1)) | c.h0
			if c.r1&1 != 0 {
				c.r1 = (c.r1 ^ (c.f1 >> 1)) | c.h1
				b0 = 1
			} else {
				c.r1 = (c.r1 >> 1) & c.m1
				b0 = 0
			}
		} else {
			c.r0 = (c.r0 >> 1) & c.m0
			if c.r2&1 != 0 {
				c.r2 = (c.r2 ^ (c.f2 >> 1)) | c.h2
				b1 = 1
			} else {
				c.r2 = (c.r2 >> 1) & c.m2
				b1 = 0
			}
		}
		out = out<<1 | (b0 ^ b1)
	}
	return byte(out + 3)
}

func (c *cts) apply(data []byte) []byte {
	out := make([]byte, len(data))
	for i, b := range data {
		out[i] = b ^ c.nextByte()
	}
	return out
}

var (
	chachaConst = [4]uint32{394484062, 2378328696, 630790222, 1922531795}
	chachaKey   = [8]uint32{
		4183807412, 394484062, 1106561997, 2378328696,
		630790222, 2546784104, 2891127470, 1922531795,
	}
	chachaNonce = [3]uint32{2215853858, 1643070585, 1849059804}
)

func chachaBlock(state *[16]uint32) [16]uint32 {
	w := *state
	round := func(a, b, c, d int) {
		w[a] += w[b]
		w[d] = bits.RotateLeft32(w[d]^w[a], 16)
		w[c] += w[d]
		w[b] = bits.RotateLeft32(w[b]^w[c], 12)
		w[a] += w[b]
		w[d] = bits.RotateLeft32(w[d]^w[a], 8)
		w[c] += w[d]
		w[b] = bits.RotateLeft32(w[b]^w[c], 7)
	}
	for i := 0; i < 10; i++ {
		round(0, 4, 8, 12)
		round(1, 5, 9, 13)
		round(2, 6, 10, 14)
		round(3, 7, 11, 15)
		round(0, 5, 10, 15)
		round(1, 6, 11, 12)
		round(2, 7, 8, 13)
		round(3, 4, 9, 14)
	}
	var out [16]uint32
	for i := 0; i < 16; i++ {
		out[i] = w[i] + state[i]
	}
	return out
}

// chacha encrypts the device blob with the engine's fixed key material. The
// counter starts at 1 because the nonce occupies three words.
func chacha(data []byte) []byte {
	var state [16]uint32
	copy(state[0:4], chachaConst[:])
	copy(state[4:12], chachaKey[:])
	state[12] = 1
	copy(state[13:16], chachaNonce[:])

	block := chachaBlock(&state)
	out := make([]byte, 0, len(data))
	offset := 0
	for _, b := range data {
		if offset == 64 {
			state[12]++
			block = chachaBlock(&state)
			offset = 0
		}
		out = append(out, b^byte(block[offset>>2]>>(8*(offset&3))))
		offset++
	}
	return out
}

func blakeG(v *[16]uint32, a, b, c, d int, x, y uint32) {
	v[a] += v[b] + x
	v[d] = bits.RotateLeft32(v[d]^v[a], -16)
	v[c] += v[d]
	v[b] = bits.RotateLeft32(v[b]^v[c], -12)
	v[a] += v[b] + y
	v[d] = bits.RotateLeft32(v[d]^v[a], -8)
	v[c] += v[d]
	v[b] = bits.RotateLeft32(v[b]^v[c], -7)
}

func blakeCompress(h *[8]uint32, words []uint32, off, length, counter int, final bool) {
	var v [16]uint32
	copy(v[:8], h[:])
	copy(v[8:], blakeIV[:])
	v[12] ^= uint32(counter)
	if final {
		v[14] ^= m32
	}
	var m [16]uint32
	for i := 0; i < length; i++ {
		m[i%16] ^= words[off+i]
	}
	for _, s := range sigma {
		blakeG(&v, 0, 4, 8, 12, m[s[0]], m[s[1]])
		blakeG(&v, 1, 5, 9, 13, m[s[2]], m[s[3]])
		blakeG(&v, 2, 6, 10, 14, m[s[4]], m[s[5]])
		blakeG(&v, 3, 7, 11, 15, m[s[6]], m[s[7]])
		blakeG(&v, 0, 5, 10, 15, m[s[8]], m[s[9]])
		blakeG(&v, 1, 6, 11, 12, m[s[10]], m[s[11]])
		blakeG(&v, 2, 7, 8, 13, m[s[12]], m[s[13]])
		blakeG(&v, 3, 4, 9, 14, m[s[14]], m[s[15]])
	}
	for i := 0; i < 8; i++ {
		h[i] ^= v[i] ^ v[i+8]
	}
}

// blakeHex is the engine's digest over the serialized request. It differs from
// standard BLAKE2s in its initial value, its 4-byte-aligned word loading and
// its 64-word block size.
func blakeHex(text string) string {
	raw := []byte(text)
	if pad := len(raw) % 4; pad != 0 {
		raw = append(raw, make([]byte, 4-pad)...)
	}
	words := make([]uint32, len(raw)/4)
	for i := range words {
		words[i] = uint32(raw[i*4]) | uint32(raw[i*4+1])<<8 |
			uint32(raw[i*4+2])<<16 | uint32(raw[i*4+3])<<24
	}

	h := blakeIV
	h[0] ^= blakeParam
	remain, off, counter := len(words), 0, 0
	for remain > 64 {
		counter += 64
		remain -= 64
		blakeCompress(&h, words, off, 64, counter, false)
		off += 64
	}
	counter += remain
	blakeCompress(&h, words, off, remain, counter, true)

	var b strings.Builder
	for _, w := range h {
		fmt.Fprintf(&b, "%08x", w)
	}
	return b.String()
}

const b64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// b64URL is the engine's base64 with the URL-safe tail substitution
// "+/=" -> "-_.".
func b64URL(data []byte) string {
	var b strings.Builder
	b.Grow(len(data)/3*4 + 4)
	full := len(data) - len(data)%3
	for i := 0; i < full; i += 3 {
		n := uint32(data[i])<<16 | uint32(data[i+1])<<8 | uint32(data[i+2])
		b.WriteByte(b64Alphabet[n>>18&63])
		b.WriteByte(b64Alphabet[n>>12&63])
		b.WriteByte(b64Alphabet[n>>6&63])
		b.WriteByte(b64Alphabet[n&63])
	}
	switch len(data) % 3 {
	case 1:
		n := uint32(data[len(data)-1])
		b.WriteByte(b64Alphabet[n>>2])
		b.WriteByte(b64Alphabet[n<<4&63])
		b.WriteString("==")
	case 2:
		n := uint32(data[len(data)-2])<<8 | uint32(data[len(data)-1])
		b.WriteByte(b64Alphabet[n>>10])
		b.WriteByte(b64Alphabet[n>>4&63])
		b.WriteByte(b64Alphabet[n<<2&63])
		b.WriteByte('=')
	}
	return strings.NewReplacer("+", "-", "/", "_", "=", ".").Replace(b.String())
}

// leList mirrors the engine's TLV integer writer. A value that does not fit in
// 32 bits and is written into a field of four bytes or more collapses to all
// ones, which is a JS signed-int32 artifact rather than an overflow guard.
func leList(value uint64, n int) []byte {
	if n >= 4 && value >= 1<<32 {
		return []byte{255, 255, 255, 255}
	}
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = byte(value >> (8 * i))
	}
	return out
}

// leHex is the container field writer. Unlike leList it has no all-ones branch.
func leHex(value uint64, n int) string {
	var b strings.Builder
	b.Grow(n * 2)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%02x", byte(value>>(8*i)))
	}
	return b.String()
}

// hexChecksum is the engine's additive checksum: a byte sum, negated when it
// does not fit in one byte.
func hexChecksum(hexString string) string {
	raw, err := hex.DecodeString(hexString)
	if err != nil {
		panic("sign: hexChecksum on non-hex input: " + err.Error())
	}
	total := 0
	for _, b := range raw {
		total += int(b)
	}
	value := total & 0xFF
	if total > 255 {
		value = (-total) & 0xFF
	}
	return fmt.Sprintf("%02x", value)
}

// container wraps a hex payload: the trailing checksum byte becomes the XOR key
// for the whole block. Unlike the sig3 container this one does not mix in an
// index.
func container(hexString string) string {
	withChecksum := hexString + hexChecksum(hexString)
	raw, err := hex.DecodeString(withChecksum)
	if err != nil {
		panic("sign: container on non-hex input: " + err.Error())
	}
	key := raw[len(raw)-1]
	out := make([]byte, len(raw))
	for i := 0; i < len(raw)-1; i++ {
		out[i] = raw[i] ^ key
	}
	out[len(out)-1] = key
	return hex.EncodeToString(out)
}

// devicePrefix is the HUDR_ segment: a TLV blob of page facts, XORed and then
// ChaCha20 encrypted.
func devicePrefix(scriptsLen int, guardCount uint32, secsStack string, secsCount uint32) string {
	blob := []byte{45, 61, 0, 2}

	blob = append(blob, 68, 0)
	blob = append(blob, leList(uint64(scriptsLen), 4)...)

	blob = append(blob, 112, 0)
	blob = append(blob, leList(uint64(guardCount), 4)...)

	// The reference stores the stack as one code point per byte, truncating
	// each to eight bits; it is not UTF-8 encoded there.
	blob = append(blob, 114, 1)
	blob = append(blob, leList(uint64(utf8.RuneCountInString(secsStack)), 2)...)
	for _, r := range secsStack {
		blob = append(blob, byte(r))
	}

	blob = append(blob, 115, 0)
	blob = append(blob, leList(uint64(secsCount), 4)...)

	for i := range blob {
		blob[i] ^= blobXOR
	}
	return "HUDR_" + b64URL(chacha(blob))
}
