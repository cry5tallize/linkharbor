package douyin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// The mssdk strData plaintext is encrypted before transmission, so the exact
// JSON byte order, separators and number spelling are part of the protocol.
// encoding/json sorts map keys, which would change those bytes; this small
// ordered JSON tree preserves insertion order instead.

type jsonKind uint8

const (
	jsonNull jsonKind = iota
	jsonBool
	jsonNumber
	jsonString
	jsonArray
	jsonObject
)

type jsonNode struct {
	kind jsonKind
	b    bool
	s    string // string value or raw number literal
	arr  []*jsonNode
	obj  []jsonMember
}

type jsonMember struct {
	key   string
	value *jsonNode
}

func decodeOrderedJSON(data []byte) (*jsonNode, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	node, err := decodeOrderedValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("douyin: trailing JSON data")
		}
		return nil, err
	}
	return node, nil
}

func decodeOrderedValue(dec *json.Decoder) (*jsonNode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			node := &jsonNode{kind: jsonObject}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, fmt.Errorf("douyin: JSON object key is not a string")
				}
				value, err := decodeOrderedValue(dec)
				if err != nil {
					return nil, err
				}
				node.obj = append(node.obj, jsonMember{key: key, value: value})
			}
			if _, err := dec.Token(); err != nil { // consume '}'
				return nil, err
			}
			return node, nil
		case '[':
			node := &jsonNode{kind: jsonArray}
			for dec.More() {
				value, err := decodeOrderedValue(dec)
				if err != nil {
					return nil, err
				}
				node.arr = append(node.arr, value)
			}
			if _, err := dec.Token(); err != nil { // consume ']'
				return nil, err
			}
			return node, nil
		default:
			return nil, fmt.Errorf("douyin: unexpected JSON delimiter %q", t)
		}
	case string:
		return &jsonNode{kind: jsonString, s: t}, nil
	case json.Number:
		return &jsonNode{kind: jsonNumber, s: t.String()}, nil
	case bool:
		return &jsonNode{kind: jsonBool, b: t}, nil
	case nil:
		return &jsonNode{kind: jsonNull}, nil
	default:
		return nil, fmt.Errorf("douyin: unexpected JSON token %T", tok)
	}
}

func (n *jsonNode) clone() *jsonNode {
	if n == nil {
		return nil
	}
	out := &jsonNode{kind: n.kind, b: n.b, s: n.s}
	if n.kind == jsonArray {
		out.arr = make([]*jsonNode, len(n.arr))
		for i, v := range n.arr {
			out.arr[i] = v.clone()
		}
	}
	if n.kind == jsonObject {
		out.obj = make([]jsonMember, len(n.obj))
		for i, m := range n.obj {
			out.obj[i] = jsonMember{key: m.key, value: m.value.clone()}
		}
	}
	return out
}

func (n *jsonNode) get(key string) *jsonNode {
	if n == nil || n.kind != jsonObject {
		return nil
	}
	for _, m := range n.obj {
		if m.key == key {
			return m.value
		}
	}
	return nil
}

func (n *jsonNode) set(key string, value *jsonNode) {
	if n.kind != jsonObject {
		return
	}
	for i, m := range n.obj {
		if m.key == key {
			n.obj[i].value = value
			return
		}
	}
	n.obj = append(n.obj, jsonMember{key: key, value: value})
}

func (n *jsonNode) delete(key string) {
	if n == nil || n.kind != jsonObject {
		return
	}
	for i, m := range n.obj {
		if m.key == key {
			n.obj = append(n.obj[:i], n.obj[i+1:]...)
			return
		}
	}
}

// ensureObject returns an existing object member or creates and installs one.
func (n *jsonNode) ensureObject(key string) *jsonNode {
	if child := n.get(key); child != nil && child.kind == jsonObject {
		return child
	}
	child := &jsonNode{kind: jsonObject}
	n.set(key, child)
	return child
}

func (n *jsonNode) setString(key, value string) {
	n.set(key, &jsonNode{kind: jsonString, s: value})
}

func (n *jsonNode) setInt(key string, value int64) {
	n.set(key, &jsonNode{kind: jsonNumber, s: fmt.Sprintf("%d", value)})
}

func (n *jsonNode) setRawNumber(key, raw string) {
	n.set(key, &jsonNode{kind: jsonNumber, s: raw})
}

func (n *jsonNode) marshal() []byte {
	var buf bytes.Buffer
	n.marshalTo(&buf)
	return buf.Bytes()
}

func (n *jsonNode) marshalTo(buf *bytes.Buffer) {
	switch n.kind {
	case jsonNull:
		buf.WriteString("null")
	case jsonBool:
		if n.b {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case jsonNumber:
		buf.WriteString(n.s)
	case jsonString:
		appendJSONString(buf, n.s)
	case jsonArray:
		buf.WriteByte('[')
		for i, v := range n.arr {
			if i > 0 {
				buf.WriteByte(',')
			}
			v.marshalTo(buf)
		}
		buf.WriteByte(']')
	case jsonObject:
		buf.WriteByte('{')
		for i, m := range n.obj {
			if i > 0 {
				buf.WriteByte(',')
			}
			appendJSONString(buf, m.key)
			buf.WriteByte(':')
			m.value.marshalTo(buf)
		}
		buf.WriteByte('}')
	}
}

// appendJSONString matches Python json.dumps(..., ensure_ascii=False,
// separators=(",", ":")).  In particular it does not escape '<', '>', '&'
// or non-ASCII characters.
func appendJSONString(buf *bytes.Buffer, s string) {
	buf.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, r)
			} else {
				buf.WriteRune(r)
			}
		}
	}
	buf.WriteByte('"')
}
