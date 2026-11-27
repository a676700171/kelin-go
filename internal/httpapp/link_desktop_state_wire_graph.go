package httpapp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

// This is a wire graph, NOT a restored CLR object or a MAC validation result.
// Converter/NRBF/type resolution, array coercion and dictionary enumeration
// remain separate materialization operations before any Page can consume it.
type linkDesktopStateWireNode struct {
	Token    byte
	Bits     uint64
	Text     legacy.Text
	Type     linkDesktopStateWireType
	Children []*linkDesktopStateWireNode
	Size     int32
	Indices  []int32
	Blob     []byte
}

type linkDesktopStateWireType struct {
	Name  legacy.Text
	Local bool
}

var errLinkDesktopStateWire = errors.New("invalid ObjectStateFormatter wire graph")

// FrameworkType identifies only the observed primitive boundary failure;
// this error is not the original localized formatter/Page response.
type linkDesktopStateWireError struct {
	Operation     string
	FrameworkType string
}

func (e *linkDesktopStateWireError) Error() string {
	return fmt.Sprintf("%s: %s", e.Operation, e.FrameworkType)
}

const linkDesktopStateWebAssembly = "System.Web, Version=192.0.2.10, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a"
const linkDesktopStateCoreAssembly = "mscorlib, Version=192.0.2.10, Culture=neutral, PublicKeyToken=b77a5c561934e089"

func linkDesktopStateKnownTypes() []linkDesktopStateWireType {
	types := make([]linkDesktopStateWireType, 0, 4)
	for _, name := range []string{"System.Object", "System.Int32", "System.String", "System.Boolean"} {
		types = append(types, linkDesktopStateWireType{Name: legacy.TextFromString(name + ", " + linkDesktopStateCoreAssembly)})
	}
	return types
}

func (t linkDesktopStateWireType) identity() string {
	name := t.Name
	if t.Local {
		name = append(append(legacy.Text{}, name...), legacy.TextFromString(", "+linkDesktopStateWebAssembly)...)
	}
	return linkDesktopStateTextKey(name)
}

func linkDesktopStateTextKey(text legacy.Text) string {
	bytes := make([]byte, len(text)*2)
	for i, unit := range text {
		binary.LittleEndian.PutUint16(bytes[i*2:], unit)
	}
	return string(bytes)
}

type linkDesktopStateWireReader struct {
	data    []byte
	pos     int
	types   []linkDesktopStateWireType
	strings [255]legacy.Text
	next    int
}

func (r *linkDesktopStateWireReader) take(size int) ([]byte, error) {
	if size < 0 || size > len(r.data)-r.pos {
		r.pos = len(r.data)
		return nil, &linkDesktopStateWireError{Operation: "BinaryReader.Read", FrameworkType: "System.IO.EndOfStreamException"}
	}
	value := r.data[r.pos : r.pos+size]
	r.pos += size
	return value, nil
}

func (r *linkDesktopStateWireReader) octet() (byte, error) {
	value, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return value[0], nil
}

func (r *linkDesktopStateWireReader) encodedInt() (int32, error) {
	var value uint32
	for shift := uint(0); shift < 35; shift += 7 {
		part, err := r.octet()
		if err != nil {
			return 0, err
		}
		// CLR2 accepts all seven bits of the fifth byte, truncating to Int32.
		value |= uint32(part&0x7f) << shift
		if part&0x80 == 0 {
			return int32(value), nil
		}
	}
	return 0, &linkDesktopStateWireError{Operation: "Read7BitEncodedInt", FrameworkType: "System.FormatException"}
}

func (r *linkDesktopStateWireReader) count() (int32, error) {
	value, err := r.encodedInt()
	if err == nil && value < 0 {
		err = errLinkDesktopStateWire
	}
	return value, err
}

func (r *linkDesktopStateWireReader) text() (legacy.Text, error) {
	size, err := r.count()
	if err != nil {
		return nil, err
	}
	value, err := r.take(int(size))
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(value) {
		return nil, &linkDesktopStateWireError{Operation: "BinaryReader UTF8", FrameworkType: "System.Text.DecoderFallbackException"}
	}
	return legacy.TextFromString(string(value)), nil
}

func (r *linkDesktopStateWireReader) wireType() (linkDesktopStateWireType, error) {
	token, err := r.octet()
	if err != nil {
		return linkDesktopStateWireType{}, err
	}
	if token == 43 {
		index, err := r.encodedInt()
		if err != nil {
			return linkDesktopStateWireType{}, err
		}
		if index < 0 || int(index) >= len(r.types) {
			return linkDesktopStateWireType{}, errLinkDesktopStateWire
		}
		return r.types[index], nil
	}
	name, err := r.text()
	if err != nil {
		return linkDesktopStateWireType{}, err
	}
	// Native DeserializeType treats every non-43/non-42 tag as remote.
	typ := linkDesktopStateWireType{Name: name, Local: token == 42}
	r.types = append(r.types, typ)
	return typ, nil
}

func (r *linkDesktopStateWireReader) children(count int64) ([]*linkDesktopStateWireNode, error) {
	var children []*linkDesktopStateWireNode
	for i := int64(0); i < count; i++ {
		value, err := r.value()
		if err != nil {
			return nil, err
		}
		children = append(children, value)
	}
	return children, nil
}

func (r *linkDesktopStateWireReader) value() (*linkDesktopStateWireNode, error) {
	token, err := r.octet()
	if err != nil {
		return nil, err
	}
	n := &linkDesktopStateWireNode{Token: token}
	switch token {
	case 100, 101, 102, 103, 104, 12, 28:
		return n, nil
	case 2, 10:
		value, err := r.encodedInt()
		n.Bits = uint64(uint32(value))
		return n, err
	case 1, 3, 6, 7, 8, 9:
		size := map[byte]int{1: 2, 3: 1, 6: 8, 7: 8, 8: 4, 9: 4}[token]
		value, err := r.take(size)
		if err != nil {
			return nil, err
		}
		for i, part := range value {
			n.Bits |= uint64(part) << (uint(i) * 8)
		}
		return n, nil
	case 4:
		start := r.pos
		for size := 1; size <= utf8.UTFMax; size++ {
			if _, err := r.octet(); err != nil {
				return nil, err
			}
			bytes := r.data[start:r.pos]
			if !utf8.FullRune(bytes) {
				continue
			}
			value, consumed := utf8.DecodeRune(bytes)
			if !utf8.Valid(bytes) || consumed != len(bytes) {
				return nil, &linkDesktopStateWireError{Operation: "BinaryReader.ReadChar", FrameworkType: "System.Text.DecoderFallbackException"}
			}
			if value > 0xffff {
				return nil, errLinkDesktopStateWire
			}
			n.Bits = uint64(value)
			return n, nil
		}
		return nil, errLinkDesktopStateWire
	case 5, 30:
		n.Text, err = r.text()
		if err == nil && token == 30 {
			if r.next == len(r.strings) {
				r.next = 0
			}
			r.strings[r.next] = n.Text
			r.next++
		}
		return n, err
	case 31:
		index, err := r.octet()
		if err != nil {
			return nil, err
		}
		if int(index) >= len(r.strings) || r.strings[index] == nil {
			return nil, errLinkDesktopStateWire
		}
		n.Text = append(legacy.Text{}, r.strings[index]...)
		return n, nil
	case 15, 16:
		count := int32(2)
		if token == 16 {
			count = 3
		}
		n.Children, err = r.children(int64(count))
		return n, err
	case 11, 25, 40:
		n.Type, err = r.wireType()
		if err != nil {
			return nil, err
		}
		if token == 11 {
			value, err := r.encodedInt()
			n.Bits = uint64(uint32(value))
			return n, err
		}
		if token == 40 {
			n.Text, err = r.text()
		}
		return n, err
	case 20, 21, 22, 23, 24, 60:
		if token == 20 || token == 60 {
			n.Type, err = r.wireType()
			if err != nil {
				return nil, err
			}
		}
		n.Size, err = r.count()
		if err != nil {
			return nil, err
		}
		if token == 21 {
			for i := int32(0); i < n.Size; i++ {
				text, err := r.text()
				if err != nil {
					return nil, err
				}
				n.Children = append(n.Children, &linkDesktopStateWireNode{Token: 5, Text: text})
			}
			return n, nil
		}
		if token == 60 {
			count, err := r.count()
			if err != nil || count > n.Size {
				if err == nil {
					err = errLinkDesktopStateWire
				}
				return nil, err
			}
			for i := int32(0); i < count; i++ {
				index, err := r.encodedInt()
				if err != nil || index < 0 || index >= n.Size {
					if err == nil {
						err = errLinkDesktopStateWire
					}
					return nil, err
				}
				value, err := r.value()
				if err != nil {
					return nil, err
				}
				n.Indices = append(n.Indices, index)
				n.Children = append(n.Children, value)
			}
			return n, nil
		}
		count := int64(n.Size)
		if token == 23 || token == 24 {
			count *= 2
		}
		n.Children, err = r.children(count)
		return n, err
	case 27:
		value, err := r.take(12)
		if err != nil {
			return nil, err
		}
		n.Bits = binary.LittleEndian.Uint64(value)
		n.Size = int32(binary.LittleEndian.Uint32(value[8:]))
		return n, nil
	case 50:
		size, err := r.count()
		if err != nil {
			return nil, err
		}
		value, err := r.take(int(size))
		n.Blob = append([]byte{}, value...)
		return n, err
	default:
		return nil, errLinkDesktopStateWire
	}
}

func decodeLinkDesktopStateWire(data []byte) (*linkDesktopStateWireNode, int, error) {
	r := &linkDesktopStateWireReader{data: data, types: linkDesktopStateKnownTypes()}
	header, err := r.take(2)
	if err != nil {
		return nil, r.pos, err
	}
	if header[0] != 255 || header[1] != 1 {
		return nil, r.pos, errLinkDesktopStateWire
	}
	value, err := r.value()
	// The remaining bytes are not authenticated or interpreted as a Page MAC here.
	return value, r.pos, err
}

type linkDesktopStateWireWriter struct {
	data    []byte
	types   map[string]int32
	strings map[string]byte
	slots   [255]legacy.Text
	next    int
}

func (w *linkDesktopStateWireWriter) encodedInt(value int32) {
	remaining := uint32(value)
	for remaining >= 128 {
		w.data = append(w.data, byte(remaining)|0x80)
		remaining >>= 7
	}
	w.data = append(w.data, byte(remaining))
}

func strictLinkDesktopStateUTF8(value legacy.Text) ([]byte, error) {
	if value == nil {
		return nil, &linkDesktopStateWireError{Operation: "BinaryWriter.Write string", FrameworkType: "System.ArgumentNullException"}
	}
	var result []byte
	for i := 0; i < len(value); i++ {
		unit := value[i]
		r := rune(unit)
		if unit >= 0xd800 && unit <= 0xdbff && i+1 < len(value) && value[i+1] >= 0xdc00 && value[i+1] <= 0xdfff {
			r = utf16.DecodeRune(r, rune(value[i+1]))
			i++
		} else if unit >= 0xd800 && unit <= 0xdfff {
			return nil, &linkDesktopStateWireError{Operation: "BinaryWriter UTF8", FrameworkType: "System.Text.EncoderFallbackException"}
		}
		result = utf8.AppendRune(result, r)
	}
	return result, nil
}

func (w *linkDesktopStateWireWriter) text(value legacy.Text) error {
	bytes, err := strictLinkDesktopStateUTF8(value)
	if err != nil {
		return err
	}
	if len(bytes) > math.MaxInt32 {
		return errLinkDesktopStateWire
	}
	w.encodedInt(int32(len(bytes)))
	w.data = append(w.data, bytes...)
	return nil
}

func (w *linkDesktopStateWireWriter) wireType(typ linkDesktopStateWireType) error {
	key := typ.identity()
	if index, exists := w.types[key]; exists {
		w.data = append(w.data, 43)
		w.encodedInt(index)
		return nil
	}
	if typ.Name == nil || len(w.types) > math.MaxInt32 {
		return errLinkDesktopStateWire
	}
	w.types[key] = int32(len(w.types))
	token := byte(41)
	if typ.Local {
		token = 42
	}
	w.data = append(w.data, token)
	return w.text(typ.Name)
}

func (w *linkDesktopStateWireWriter) indexed(text legacy.Text) error {
	if text == nil {
		return errLinkDesktopStateWire
	}
	key := linkDesktopStateTextKey(text)
	if index, exists := w.strings[key]; exists {
		w.data = append(w.data, 31, index)
		return nil
	}
	if w.next == len(w.slots) {
		w.next = 0
	}
	if old := w.slots[w.next]; old != nil {
		delete(w.strings, linkDesktopStateTextKey(old))
	}
	w.strings[key] = byte(w.next)
	w.slots[w.next] = append(legacy.Text{}, text...)
	w.next++
	w.data = append(w.data, 30)
	return w.text(text)
}

// Children of dictionary wire nodes are already in encoded order. This does
// NOT stand in for the native Hashtable/HybridDictionary enumeration order.
func (w *linkDesktopStateWireWriter) value(root *linkDesktopStateWireNode) error {
	type item struct {
		node  *linkDesktopStateWireNode
		index *int32
	}
	stack := []item{{node: root}}
	for len(stack) != 0 {
		entry := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if entry.index != nil {
			w.encodedInt(*entry.index)
		}
		n := entry.node
		if n == nil {
			return errLinkDesktopStateWire
		}
		if n.Token == 30 || n.Token == 31 {
			if err := w.indexed(n.Text); err != nil {
				return err
			}
			continue
		}
		w.data = append(w.data, n.Token)
		switch n.Token {
		case 100, 101, 102, 103, 104, 12, 28:
		case 2, 10:
			w.encodedInt(int32(n.Bits))
		case 1, 3, 6, 7, 8, 9:
			size := map[byte]int{1: 2, 3: 1, 6: 8, 7: 8, 8: 4, 9: 4}[n.Token]
			for i := 0; i < size; i++ {
				w.data = append(w.data, byte(n.Bits>>(uint(i)*8)))
			}
		case 4:
			if n.Bits > 0xffff {
				return errLinkDesktopStateWire
			}
			if n.Bits >= 0xd800 && n.Bits <= 0xdfff {
				return &linkDesktopStateWireError{Operation: "BinaryWriter.Write Char", FrameworkType: "System.ArgumentException"}
			}
			bytes, err := strictLinkDesktopStateUTF8(legacy.Text{uint16(n.Bits)})
			if err != nil {
				return err
			}
			w.data = append(w.data, bytes...)
		case 5:
			if err := w.text(n.Text); err != nil {
				return err
			}
		case 11, 25, 40:
			if err := w.wireType(n.Type); err != nil {
				return err
			}
			if n.Token == 11 {
				w.encodedInt(int32(n.Bits))
			} else if n.Token == 40 {
				if err := w.text(n.Text); err != nil {
					return err
				}
			}
		case 15, 16:
			count := 2
			if n.Token == 16 {
				count = 3
			}
			if len(n.Children) != count {
				return errLinkDesktopStateWire
			}
			for i := count - 1; i >= 0; i-- {
				stack = append(stack, item{node: n.Children[i]})
			}
		case 20, 21, 22, 23, 24, 60:
			if n.Size < 0 {
				return errLinkDesktopStateWire
			}
			if n.Token == 20 || n.Token == 60 {
				if err := w.wireType(n.Type); err != nil {
					return err
				}
			}
			w.encodedInt(n.Size)
			if n.Token == 60 {
				if len(n.Children) != len(n.Indices) || len(n.Children) > int(n.Size) {
					return errLinkDesktopStateWire
				}
				w.encodedInt(int32(len(n.Children)))
				for i := len(n.Children) - 1; i >= 0; i-- {
					if n.Indices[i] < 0 || n.Indices[i] >= n.Size {
						return errLinkDesktopStateWire
					}
					stack = append(stack, item{node: n.Children[i], index: &n.Indices[i]})
				}
				continue
			}
			count := int64(n.Size)
			if n.Token == 23 || n.Token == 24 {
				count *= 2
			}
			if int64(len(n.Children)) != count {
				return errLinkDesktopStateWire
			}
			if n.Token == 21 {
				for _, child := range n.Children {
					if child == nil || child.Token != 5 {
						return errLinkDesktopStateWire
					}
					if err := w.text(child.Text); err != nil {
						return err
					}
				}
				continue
			}
			for i := len(n.Children) - 1; i >= 0; i-- {
				stack = append(stack, item{node: n.Children[i]})
			}
		case 27:
			var bytes [12]byte
			binary.LittleEndian.PutUint64(bytes[:], n.Bits)
			binary.LittleEndian.PutUint32(bytes[8:], uint32(n.Size))
			w.data = append(w.data, bytes[:]...)
		case 50:
			if len(n.Blob) > math.MaxInt32 {
				return errLinkDesktopStateWire
			}
			w.encodedInt(int32(len(n.Blob)))
			w.data = append(w.data, n.Blob...)
		default:
			return errLinkDesktopStateWire
		}
	}
	return nil
}

func encodeLinkDesktopStateWire(node *linkDesktopStateWireNode) ([]byte, error) {
	w := &linkDesktopStateWireWriter{data: []byte{255, 1}, types: make(map[string]int32), strings: make(map[string]byte)}
	for i, typ := range linkDesktopStateKnownTypes() {
		w.types[typ.identity()] = int32(i)
	}
	if err := w.value(node); err != nil {
		return nil, err
	}
	return w.data, nil
}
