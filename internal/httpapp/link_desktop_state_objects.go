package httpapp

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

var errLinkDesktopStateObjectPending = errors.New("CLR state object operation is not implemented")

func linkDesktopStateObjectPending(operation string) error {
	return fmt.Errorf("%w: %s", errLinkDesktopStateObjectPending, operation)
}

// Only exact, observed assembly-qualified identities are resolved here. This
// registry is not a general replacement for CLR binding or TypeConverter.
type linkDesktopStateObjectType struct {
	Name     string
	Assembly string
	Element  *linkDesktopStateObjectType
	Enum     bool
}

const linkDesktopStateFTBAssembly = "FreeTextBox, Version=1.6.3.26073, Culture=neutral, PublicKeyToken=null"

var linkDesktopStateObjectTypes = func() map[string]*linkDesktopStateObjectType {
	types := make(map[string]*linkDesktopStateObjectType)
	add := func(name, assembly string, enum bool) *linkDesktopStateObjectType {
		typ := &linkDesktopStateObjectType{Name: name, Assembly: assembly, Enum: enum}
		types[linkDesktopStateTextKey(legacy.TextFromString(name+", "+assembly))] = typ
		return typ
	}
	for _, name := range []string{"System.Object", "System.Int32", "System.String", "System.Boolean"} {
		typ := add(name, linkDesktopStateCoreAssembly, false)
		array := add(name+"[]", linkDesktopStateCoreAssembly, false)
		array.Element = typ
	}
	add("System.Web.UI.WebControls.BorderStyle", linkDesktopStateWebAssembly, true)
	add("FreeTextBoxControls.DownlevelMode", linkDesktopStateFTBAssembly, true)
	return types
}()

func resolveLinkDesktopStateObjectType(wire linkDesktopStateWireType) (*linkDesktopStateObjectType, error) {
	if typ := linkDesktopStateObjectTypes[wire.identity()]; typ != nil {
		return typ, nil
	}
	return nil, linkDesktopStateObjectPending("Type resolution: " + wire.Name.String())
}

func (t *linkDesktopStateObjectType) wire() linkDesktopStateWireType {
	if t.Assembly == linkDesktopStateWebAssembly {
		return linkDesktopStateWireType{Name: legacy.TextFromString(t.Name), Local: true}
	}
	return linkDesktopStateWireType{Name: legacy.TextFromString(t.Name + ", " + t.Assembly)}
}

type linkDesktopStateChar uint16
type linkDesktopStateDoubleBits uint64
type linkDesktopStateSingleBits uint32
type linkDesktopStateIndexedString struct{ Text legacy.Text }
type linkDesktopStateEnum struct {
	Type  *linkDesktopStateObjectType
	Value int32
}
type linkDesktopStatePair struct{ First, Second any }
type linkDesktopStateTriplet struct{ First, Second, Third any }
type linkDesktopStateList struct{ Items []any }
type linkDesktopStateDictionaryEntry struct{ Key, Value any }
type linkDesktopStateDictionary struct {
	Hybrid  bool
	Entries []linkDesktopStateDictionaryEntry
}

// Length/default slots are real array semantics; a sparse wire record is not
// exposed as a list of encoded children. Repeated sparse indices overwrite.
type linkDesktopStateArray struct {
	Element *linkDesktopStateObjectType
	Length  int32
	Values  map[int32]any
}

func (a *linkDesktopStateArray) at(index int32) any {
	if value, exists := a.Values[index]; exists {
		return value
	}
	switch a.Element.Name {
	case "System.Int32":
		return int32(0)
	case "System.Boolean":
		return false
	default:
		return nil
	}
}

func (a *linkDesktopStateArray) validate(index int32, value any) error {
	if index < 0 || index >= a.Length {
		return errLinkDesktopStateWire
	}
	if value != nil {
		compatible := a.Element.Name == "System.Object"
		switch a.Element.Name {
		case "System.String":
			_, compatible = value.(legacy.Text)
		case "System.Int32":
			_, compatible = value.(int32)
		case "System.Boolean":
			_, compatible = value.(bool)
		}
		if !compatible {
			return linkDesktopStateObjectPending("Array.SetValue coercion to " + a.Element.Name)
		}
	}
	return nil
}

func (a *linkDesktopStateArray) set(index int32, value any) error {
	if err := a.validate(index, value); err != nil {
		return err
	}
	if value != nil {
		a.Values[index] = value
	} else {
		delete(a.Values, index)
	}
	return nil
}

// No opaque value can escape this boundary as an object. Unsupported nodes
// fail explicitly, including when nested in otherwise supported Page state.
func materializeLinkDesktopStateObject(n *linkDesktopStateWireNode) (any, error) {
	if n == nil {
		return nil, errLinkDesktopStateWire
	}
	switch n.Token {
	case 100:
		return nil, nil
	case 101:
		return legacy.Text{}, nil
	case 102:
		return int32(0), nil
	case 103, 104:
		return n.Token == 103, nil
	case 1:
		return int16(n.Bits), nil
	case 2:
		return int32(n.Bits), nil
	case 3:
		return byte(n.Bits), nil
	case 4:
		return linkDesktopStateChar(n.Bits), nil
	case 5:
		if n.Text == nil {
			return nil, errLinkDesktopStateWire
		}
		return slices.Clone(n.Text), nil
	case 7:
		return linkDesktopStateDoubleBits(n.Bits), nil
	case 8:
		return linkDesktopStateSingleBits(n.Bits), nil
	case 30, 31:
		return &linkDesktopStateIndexedString{Text: slices.Clone(n.Text)}, nil
	case 11, 25:
		typ, err := resolveLinkDesktopStateObjectType(n.Type)
		if err != nil {
			return nil, err
		}
		if n.Token == 25 {
			return typ, nil
		}
		if !typ.Enum {
			return nil, linkDesktopStateObjectPending("Enum.ToObject non-enum type")
		}
		return &linkDesktopStateEnum{Type: typ, Value: int32(n.Bits)}, nil
	case 15, 16, 22:
		items := make([]any, len(n.Children))
		for i, child := range n.Children {
			var err error
			items[i], err = materializeLinkDesktopStateObject(child)
			if err != nil {
				return nil, err
			}
		}
		switch n.Token {
		case 15:
			if len(items) != 2 {
				return nil, errLinkDesktopStateWire
			}
			return &linkDesktopStatePair{First: items[0], Second: items[1]}, nil
		case 16:
			if len(items) != 3 {
				return nil, errLinkDesktopStateWire
			}
			return &linkDesktopStateTriplet{First: items[0], Second: items[1], Third: items[2]}, nil
		default:
			return &linkDesktopStateList{Items: items}, nil
		}
	case 20, 21, 60:
		typ := n.Type
		if n.Token == 21 {
			typ = linkDesktopStateKnownTypes()[2]
		}
		element, err := resolveLinkDesktopStateObjectType(typ)
		if err != nil {
			return nil, err
		}
		if element.Element != nil || element.Enum {
			return nil, linkDesktopStateObjectPending("Array.CreateInstance element " + element.Name)
		}
		array := &linkDesktopStateArray{Element: element, Length: n.Size, Values: make(map[int32]any)}
		if n.Size < 0 || (n.Token != 60 && len(n.Children) != int(n.Size)) || (n.Token == 60 && len(n.Indices) != len(n.Children)) {
			return nil, errLinkDesktopStateWire
		}
		for i, child := range n.Children {
			value, err := materializeLinkDesktopStateObject(child)
			if err != nil {
				return nil, err
			}
			index := int32(i)
			if n.Token == 60 {
				index = n.Indices[i]
			}
			if err := array.set(index, value); err != nil {
				return nil, err
			}
		}
		return array, nil
	case 23, 24:
		// The observed Page dictionary has one string key. Empty/single-entry
		// enumeration needs no unimplemented CLR Hashtable hash ordering.
		if n.Size > 1 {
			return nil, linkDesktopStateObjectPending("multi-entry dictionary hashing/equality/enumeration")
		}
		if n.Size < 0 || len(n.Children) != int(n.Size)*2 {
			return nil, errLinkDesktopStateWire
		}
		dict := &linkDesktopStateDictionary{Hybrid: n.Token == 24}
		if n.Size == 1 {
			key, err := materializeLinkDesktopStateObject(n.Children[0])
			if err != nil {
				return nil, err
			}
			value, err := materializeLinkDesktopStateObject(n.Children[1])
			if err != nil {
				return nil, err
			}
			if key == nil {
				return nil, &linkDesktopStateWireError{Operation: "IDictionary.Add key", FrameworkType: "System.ArgumentNullException"}
			}
			dict.Entries = append(dict.Entries, linkDesktopStateDictionaryEntry{Key: key, Value: value})
		}
		return dict, nil
	default:
		return nil, linkDesktopStateObjectPending(fmt.Sprintf("materialize token %d (DateTime/Color/Unit/Converter/NRBF)", n.Token))
	}
}

func decodeLinkDesktopStateObject(data []byte) (any, int, error) {
	node, used, err := decodeLinkDesktopStateWire(data)
	if err != nil {
		return nil, used, err
	}
	value, err := materializeLinkDesktopStateObject(node)
	return value, used, err
}

// Select canonical tokens from object types and values, not original wire tags.
// This supported subset still does not authenticate state or activate Page.
func linkDesktopStateObjectWire(value any) (*linkDesktopStateWireNode, error) {
	node := &linkDesktopStateWireNode{}
	var children []any
	switch value := value.(type) {
	case nil:
		node.Token = 100
	case int16:
		node.Token, node.Bits = 1, uint64(uint16(value))
	case int32:
		node.Token, node.Bits = 2, uint64(uint32(value))
		if value == 0 {
			node.Token = 102
		}
	case byte:
		node.Token, node.Bits = 3, uint64(value)
	case linkDesktopStateChar:
		node.Token, node.Bits = 4, uint64(value)
	case legacy.Text:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		node.Token, node.Text = 5, slices.Clone(value)
		if len(value) == 0 {
			node.Token = 101
		}
	case bool:
		node.Token = 104
		if value {
			node.Token = 103
		}
	case linkDesktopStateDoubleBits:
		node.Token, node.Bits = 7, uint64(value)
	case linkDesktopStateSingleBits:
		node.Token, node.Bits = 8, uint64(value)
	case *linkDesktopStateIndexedString:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		node.Token, node.Text = 30, slices.Clone(value.Text)
	case *linkDesktopStateEnum:
		if value == nil || value.Type == nil || !value.Type.Enum {
			return nil, errLinkDesktopStateWire
		}
		if registered, err := resolveLinkDesktopStateObjectType(value.Type.wire()); err != nil || registered != value.Type {
			return nil, linkDesktopStateObjectPending("serialize unregistered enum Type")
		}
		node.Token, node.Type, node.Bits = 11, value.Type.wire(), uint64(uint32(value.Value))
	case *linkDesktopStateObjectType:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		if registered, err := resolveLinkDesktopStateObjectType(value.wire()); err != nil || registered != value {
			return nil, linkDesktopStateObjectPending("serialize unregistered Type")
		}
		node.Token, node.Type = 25, value.wire()
	case *linkDesktopStatePair:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		node.Token, children = 15, []any{value.First, value.Second}
	case *linkDesktopStateTriplet:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		node.Token, children = 16, []any{value.First, value.Second, value.Third}
	case *linkDesktopStateList:
		if value == nil || len(value.Items) > math.MaxInt32 {
			return nil, errLinkDesktopStateWire
		}
		node.Token, node.Size, children = 22, int32(len(value.Items)), value.Items
	case *linkDesktopStateArray:
		if value == nil || value.Element == nil || value.Length < 0 {
			return nil, errLinkDesktopStateWire
		}
		if registered, err := resolveLinkDesktopStateObjectType(value.Element.wire()); err != nil || registered != value.Element || value.Element.Element != nil || value.Element.Enum {
			return nil, linkDesktopStateObjectPending("serialize unsupported array element Type")
		}
		for index, item := range value.Values {
			if err := value.validate(index, item); err != nil {
				return nil, err
			}
		}
		node.Token, node.Type, node.Size = 20, value.Element.wire(), value.Length
		allStrings := value.Element.Name == "System.String"
		nonnull := int32(0)
		for i := int32(0); i < value.Length; i++ {
			item := value.at(i)
			if item == nil {
				allStrings = false
			} else {
				nonnull++
			}
		}
		if allStrings {
			node.Token = 21
		} else if value.Length > 3 && nonnull < value.Length/4+1 {
			node.Token = 60
		}
		for i := int32(0); i < value.Length; i++ {
			item := value.at(i)
			if node.Token == 60 {
				if item == nil {
					continue
				}
				node.Indices = append(node.Indices, i)
			}
			children = append(children, item)
		}
	case *linkDesktopStateDictionary:
		if value == nil {
			return nil, errLinkDesktopStateWire
		}
		if len(value.Entries) > 1 {
			return nil, linkDesktopStateObjectPending("multi-entry dictionary enumeration")
		}
		node.Token, node.Size = 23, int32(len(value.Entries))
		if value.Hybrid {
			node.Token = 24
		}
		for _, entry := range value.Entries {
			if entry.Key == nil {
				return nil, errLinkDesktopStateWire
			}
			children = append(children, entry.Key, entry.Value)
		}
	default:
		return nil, linkDesktopStateObjectPending(fmt.Sprintf("serialize object %T", value))
	}
	for _, child := range children {
		encoded, err := linkDesktopStateObjectWire(child)
		if err != nil {
			return nil, err
		}
		if node.Token == 21 {
			if encoded.Token != 5 && encoded.Token != 101 {
				return nil, errLinkDesktopStateWire
			}
			// StringArray elements are raw BinaryWriter strings, even empty ones.
			encoded.Token = 5
		}
		node.Children = append(node.Children, encoded)
	}
	return node, nil
}

func encodeLinkDesktopStateObject(value any) ([]byte, error) {
	node, err := linkDesktopStateObjectWire(value)
	if err != nil {
		return nil, err
	}
	return encodeLinkDesktopStateWire(node)
}
