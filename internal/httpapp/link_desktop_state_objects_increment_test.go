package httpapp

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopObjectTestType(name string) *linkDesktopStateObjectType {
	return linkDesktopStateObjectTypes[linkDesktopStateTextKey(legacy.TextFromString(name+", "+linkDesktopStateCoreAssembly))]
}

func linkDesktopObjectTestSnapshot(t *testing.T, value any) map[string]any {
	t.Helper()
	result := map[string]any{}
	snapshot := func(value any) map[string]any { return linkDesktopObjectTestSnapshot(t, value) }
	number := func(name, value string) { result["kind"], result["type"], result["value"] = "number", name, value }
	switch value := value.(type) {
	case nil:
		result["kind"] = "null"
	case legacy.Text:
		result["kind"], result["value"] = "string", map[string]any{"utf16": value}
	case int16:
		number("System.Int16", strconv.FormatInt(int64(value), 10))
	case int32:
		number("System.Int32", strconv.FormatInt(int64(value), 10))
	case byte:
		number("System.Byte", strconv.Itoa(int(value)))
	case linkDesktopStateChar:
		result["kind"], result["value"] = "char", uint16(value)
	case bool:
		result["kind"], result["value"] = "boolean", value
	case linkDesktopStateDoubleBits:
		var raw [8]byte
		binary.LittleEndian.PutUint64(raw[:], uint64(value))
		result["kind"], result["type"], result["bits"] = "floating", "System.Double", base64.StdEncoding.EncodeToString(raw[:])
		if math.IsNaN(math.Float64frombits(uint64(value))) {
			result["value"] = "NaN"
		} else if value == 1<<63 {
			result["value"] = "0"
		} else {
			t.Fatal("Floating snapshot requires explicit CLR formatting fixture")
		}
	case linkDesktopStateSingleBits:
		var raw [4]byte
		binary.LittleEndian.PutUint32(raw[:], uint32(value))
		result["kind"], result["type"], result["bits"], result["value"] = "floating", "System.Single", base64.StdEncoding.EncodeToString(raw[:]), "Infinity"
	case *linkDesktopStateIndexedString:
		result["kind"], result["value"] = "indexed_string", map[string]any{"utf16": value.Text}
	case *linkDesktopStateEnum:
		result["kind"], result["type"], result["underlying_type"], result["value"] = "enum", value.Type.Name+", "+value.Type.Assembly, "System.Int32", strconv.FormatInt(int64(value.Value), 10)
	case *linkDesktopStateObjectType:
		result["kind"], result["value"] = "type", value.Name+", "+value.Assembly
	case *linkDesktopStatePair:
		result["kind"], result["first"], result["second"] = "pair", snapshot(value.First), snapshot(value.Second)
	case *linkDesktopStateTriplet:
		result["kind"], result["first"], result["second"], result["third"] = "triplet", snapshot(value.First), snapshot(value.Second), snapshot(value.Third)
	case *linkDesktopStateList:
		items := make([]any, 0, len(value.Items))
		for _, item := range value.Items {
			items = append(items, snapshot(item))
		}
		result["kind"], result["type"], result["items"] = "list", "System.Collections.ArrayList, "+linkDesktopStateCoreAssembly, items
	case *linkDesktopStateArray:
		items := make([]any, 0, value.Length)
		for i := int32(0); i < value.Length; i++ {
			items = append(items, snapshot(value.at(i)))
		}
		result["kind"], result["type"], result["items"] = "list", value.Element.Name+"[], "+value.Element.Assembly, items
	case *linkDesktopStateDictionary:
		name := "System.Collections.Hashtable, " + linkDesktopStateCoreAssembly
		if value.Hybrid {
			name = "System.Collections.Specialized.HybridDictionary, System, Version=192.0.2.10, Culture=neutral, PublicKeyToken=b77a5c561934e089"
		}
		entries := make([]any, 0, len(value.Entries))
		for _, entry := range value.Entries {
			entries = append(entries, map[string]any{"key": snapshot(entry.Key), "value": snapshot(entry.Value)})
		}
		result["kind"], result["type"], result["entries"] = "dictionary", name, entries
	default:
		t.Fatalf("Unknown object %T", value)
	}
	return result
}

func assertLinkDesktopObjectSnapshot(t *testing.T, value any, expected json.RawMessage) {
	t.Helper()
	actual, err := json.Marshal(linkDesktopObjectTestSnapshot(t, value))
	if err != nil {
		t.Fatal(err)
	}
	var left, right any
	if err := json.Unmarshal(actual, &left); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &right); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("Native object tree differs:\n%s\nwant:\n%s", actual, expected)
	}
}

type linkDesktopObjectTestFixture struct {
	Input string          `json:"input_base64"`
	Used  int             `json:"consumed"`
	Tree  json.RawMessage `json:"tree"`
}

func linkDesktopObjectPageFixture(t *testing.T, profile, stage, field string) (any, []byte) {
	t.Helper()
	var fixture linkDesktopObjectTestFixture
	readLinkDesktopStateGraphFixture(t, os.Getenv("KELIN_TEST_LINK_STATE_SEALED_DIR"), profile+"-"+stage+"-"+field+".json", &fixture)
	data, err := base64.StdEncoding.DecodeString(fixture.Input)
	if err != nil {
		t.Fatal(err)
	}
	object, used, err := decodeLinkDesktopStateObject(data)
	if err != nil || used != fixture.Used {
		t.Fatalf("Page object load: consumed%d want%d error%v", used, fixture.Used, err)
	}
	assertLinkDesktopObjectSnapshot(t, object, fixture.Tree)
	return object, data[:used]
}

func TestLinkDesktopStateObjectsIncrementNativePageObjects(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		for _, stage := range []string{"01-get", "02-post-unchanged", "03-post-edited"} {
			for _, field := range []string{"__VIEWSTATE", "__EVENTVALIDATION"} {
				object, payload := linkDesktopObjectPageFixture(t, profile, stage, field)
				encoded, err := encodeLinkDesktopStateObject(object)
				if err != nil || !bytes.Equal(encoded, payload) {
					t.Fatalf("%s/%s/%s semantic serialization differs: %v", profile, stage, field, err)
				}
			}
		}
	}
}

func linkDesktopObjectNativeVectors(t *testing.T, names []string) {
	t.Helper()
	for _, name := range names {
		var fixture struct {
			Base64 string          `json:"base64"`
			Tree   json.RawMessage `json:"decoded_tree"`
		}
		readLinkDesktopStateGraphFixture(t, os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR"), name+".vector.json", &fixture)
		payload, err := base64.StdEncoding.DecodeString(fixture.Base64)
		if err != nil {
			t.Fatal(err)
		}
		object, used, err := decodeLinkDesktopStateObject(payload)
		if err != nil || used != len(payload) {
			t.Fatalf("%s object load: %d %v", name, used, err)
		}
		assertLinkDesktopObjectSnapshot(t, object, fixture.Tree)
		encoded, err := encodeLinkDesktopStateObject(object)
		if err != nil || !bytes.Equal(encoded, payload) {
			t.Fatalf("%s semantic serialization differs: %v", name, err)
		}
	}
}

func TestLinkDesktopStateObjectsIncrementNativeScalarObjects(t *testing.T) {
	linkDesktopObjectNativeVectors(t, []string{"null", "int32-zero", "int32-min", "int32-max", "int32-negative", "int16-negative", "byte-255", "char-cjk", "empty-string", "double-negative-zero", "double-nan-payload", "single-positive-infinity", "enum-border-style", "type-object", "type-int-array", "pair", "triplet", "arraylist-empty"})
}

func TestLinkDesktopStateObjectsIncrementNativeArrayObjects(t *testing.T) {
	linkDesktopObjectNativeVectors(t, []string{"object-array", "int-array", "string-array", "string-array-with-null", "sparse-object-array", "indexed-table-wrap"})
}

func linkDesktopObjectFTBState(t *testing.T, object any) *linkDesktopStateList {
	t.Helper()
	page := object.(*linkDesktopStatePair)
	pageView := page.First.(*linkDesktopStatePair).Second.(*linkDesktopStatePair)
	formView := pageView.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
	editorView := formView.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
	editorSlots := editorView.First.(*linkDesktopStateArray)
	return editorSlots.at(0).(*linkDesktopStateList)
}

func TestLinkDesktopStateObjectsIncrementNativePageMutation(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		original, _ := linkDesktopObjectPageFixture(t, profile, "01-get", "__VIEWSTATE")
		edited, expected := linkDesktopObjectPageFixture(t, profile, "03-post-edited", "__VIEWSTATE")
		before := linkDesktopObjectFTBState(t, original)
		after := linkDesktopObjectFTBState(t, edited)
		if len(before.Items) != 4 || before.Items[0].(*linkDesktopStateIndexedString).Text.String() != "Text" || before.Items[2].(*linkDesktopStateIndexedString).Text.String() != "DownlevelMode" {
			t.Fatal("Original StateBag fields differ")
		}
		before.Items[1] = slicesCloneLinkDesktopObjectTestText(after.Items[1].(legacy.Text))
		encoded, err := encodeLinkDesktopStateObject(original)
		if err != nil || !bytes.Equal(encoded, expected) {
			t.Fatalf("%s modified object did not produce native edited state: %v", profile, err)
		}
		mode := before.Items[3].(*linkDesktopStateEnum)
		if mode.Type.Name != "FreeTextBoxControls.DownlevelMode" || mode.Value != 3 {
			t.Fatal("Native enum identity/value was lost")
		}
	}
}

func slicesCloneLinkDesktopObjectTestText(value legacy.Text) legacy.Text {
	return append(legacy.Text{}, value...)
}

func TestLinkDesktopStateObjectsIncrementCanonicalChoices(t *testing.T) {
	for _, test := range []struct{ input, expected []byte }{
		{[]byte{255, 1, 2, 0}, []byte{255, 1, 102}},
		{[]byte{255, 1, 5, 0}, []byte{255, 1, 101}},
		{[]byte{255, 1, 21, 1, 0}, []byte{255, 1, 21, 1, 0}},
		{[]byte{255, 1, 20, 43, 0, 4, 100, 100, 100, 100}, []byte{255, 1, 60, 43, 0, 4, 0}},
	} {
		object, _, err := decodeLinkDesktopStateObject(test.input)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := encodeLinkDesktopStateObject(object)
		if err != nil || !bytes.Equal(encoded, test.expected) {
			t.Fatalf("Canonical object serialization got%x want%x error%v", encoded, test.expected, err)
		}
	}
	// Sparse duplicate assignment is last-write-wins, and canonical save drops
	// overwritten/null children rather than blindly repeating the wire grammar.
	object, _, err := decodeLinkDesktopStateObject([]byte{255, 1, 60, 43, 0, 8, 2, 3, 2, 7, 3, 100})
	if err != nil || object.(*linkDesktopStateArray).at(3) != nil {
		t.Fatalf("Sparse overwrite differs: %v", err)
	}
	encoded, err := encodeLinkDesktopStateObject(object)
	if err != nil || !bytes.Equal(encoded, []byte{255, 1, 60, 43, 0, 8, 0}) {
		t.Fatalf("Canonical sparse overwrite differs: %x %v", encoded, err)
	}
}

func TestLinkDesktopStateObjectsIncrementTypeIdentity(t *testing.T) {
	local := linkDesktopStateWireType{Local: true, Name: legacy.TextFromString("System.Web.UI.WebControls.BorderStyle")}
	remote := linkDesktopStateWireType{Name: legacy.TextFromString(local.Name.String() + ", " + linkDesktopStateWebAssembly)}
	one, err := resolveLinkDesktopStateObjectType(local)
	if err != nil {
		t.Fatal(err)
	}
	two, err := resolveLinkDesktopStateObjectType(remote)
	if err != nil || one != two || !one.Enum {
		t.Fatal("Exact local/remote type identity differs")
	}
	if _, err := resolveLinkDesktopStateObjectType(linkDesktopStateWireType{Name: legacy.TextFromString("System.Int32, mscorlib")}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unproven CLR alias silently resolved")
	}
	if _, err := materializeLinkDesktopStateObject(&linkDesktopStateWireNode{Token: 11, Type: linkDesktopStateKnownTypes()[1]}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Non-enum type accepted for Enum.ToObject")
	}
}

func TestLinkDesktopStateObjectsIncrementArrayDefaultsAndCoercionBoundary(t *testing.T) {
	for _, test := range []struct {
		typeIndex    byte
		defaultValue any
	}{{1, int32(0)}, {3, false}} {
		object, _, err := decodeLinkDesktopStateObject([]byte{255, 1, 60, 43, test.typeIndex, 4, 1, 2, 100})
		if err != nil {
			t.Fatal(err)
		}
		array := object.(*linkDesktopStateArray)
		for i := int32(0); i < 4; i++ {
			if array.at(i) != test.defaultValue {
				t.Fatal("CLR value-type default slot differs")
			}
		}
		wire, err := linkDesktopStateObjectWire(array)
		if err != nil || wire.Token != 20 || len(wire.Children) != 4 {
			t.Fatal("Value-type zero slots incorrectly saved as null sparse slots")
		}
	}
	array := &linkDesktopStateArray{Element: linkDesktopObjectTestType("System.Int32"), Length: 1, Values: make(map[int32]any)}
	if err := array.set(0, int16(7)); !errors.Is(err, errLinkDesktopStateObjectPending) || array.at(0) != int32(0) {
		t.Fatal("Unimplemented numeric widening was approximated or committed")
	}
	objectArray := &linkDesktopStateArray{Element: linkDesktopObjectTestType("System.Object"), Length: 1, Values: make(map[int32]any)}
	indexed := &linkDesktopStateIndexedString{Text: legacy.TextFromString("Text")}
	if err := objectArray.set(0, indexed); err != nil || objectArray.at(0) != indexed {
		t.Fatal("Object[] slot lost reference identity")
	}
}

func TestLinkDesktopStateObjectsIncrementOpaqueAndDictionaryBoundaries(t *testing.T) {
	for _, token := range []byte{6, 9, 10, 12, 27, 28, 40, 50} {
		parent := &linkDesktopStateWireNode{Token: 15, Children: []*linkDesktopStateWireNode{{Token: 100}, {Token: token}}}
		object, err := materializeLinkDesktopStateObject(parent)
		if object != nil || !errors.Is(err, errLinkDesktopStateObjectPending) {
			t.Fatalf("Nested opaque token%d escaped as an object: %v", token, err)
		}
	}
	if _, err := materializeLinkDesktopStateObject(&linkDesktopStateWireNode{Token: 24, Size: 2}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unproven native dictionary order was guessed")
	}
	dict := &linkDesktopStateDictionary{Hybrid: true, Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("key"), Value: nil}}}
	encoded, err := encodeLinkDesktopStateObject(dict)
	if err != nil {
		t.Fatal(err)
	}
	object, _, err := decodeLinkDesktopStateObject(encoded)
	if err != nil || object.(*linkDesktopStateDictionary).Entries[0].Value != nil {
		t.Fatal("Single dictionary null value differs")
	}
	invalid := &linkDesktopStateWireNode{Token: 24, Size: 1, Children: []*linkDesktopStateWireNode{{Token: 100}, {Token: 40}}}
	if _, err := materializeLinkDesktopStateObject(invalid); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Dictionary Add happened before value deserialization")
	}
}
