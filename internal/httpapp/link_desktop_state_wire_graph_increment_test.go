package httpapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func readLinkDesktopStateGraphFixture(t *testing.T, directory, name string, target any) {
	t.Helper()
	if directory == "" {
		t.Fatal("Explicit frozen state graph fixture directory required")
	}
	data, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopStateGraphIncrementSealedPagePayloads(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_SEALED_DIR")
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		for _, stage := range []string{"01-get", "02-post-unchanged", "03-post-edited"} {
			for _, field := range []string{"__VIEWSTATE", "__EVENTVALIDATION"} {
				var fixture struct {
					Input string `json:"input_base64"`
					Used  int    `json:"consumed"`
					Again string `json:"reserialized_base64"`
				}
				name := profile + "-" + stage + "-" + field + ".json"
				readLinkDesktopStateGraphFixture(t, directory, name, &fixture)
				data, err := base64.StdEncoding.DecodeString(fixture.Input)
				if err != nil {
					t.Fatal(err)
				}
				node, used, err := decodeLinkDesktopStateWire(data)
				if err != nil || used != fixture.Used || len(data)-used != 20 {
					t.Fatalf("%s: used=%d want=%d error=%v", name, used, fixture.Used, err)
				}
				encoded, err := encodeLinkDesktopStateWire(node)
				if err != nil || !bytes.Equal(encoded, data[:used]) || base64.StdEncoding.EncodeToString(encoded) != fixture.Again {
					t.Fatalf("%s wire payload differs: %v", name, err)
				}
				// This validates framing only. No MAC or native object restoration is asserted.
				if field == "__VIEWSTATE" && (node.Token != 15 || node.Children[1].Token != 24) {
					t.Fatalf("%s original Page Pair/control-state dictionary missing", name)
				}
			}
		}
	}
}

func TestLinkDesktopStateGraphIncrementSyntheticWireGrammar(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR")
	var native struct {
		Known []string `json:"known_types"`
		Cases []struct {
			Name string `json:"name"`
		} `json:"vectors"`
	}
	readLinkDesktopStateGraphFixture(t, directory, "native.json", &native)
	known := linkDesktopStateKnownTypes()
	for i, name := range native.Known {
		if i >= len(known) || known[i].Name.String() != name {
			t.Fatal("Original four-type prelude differs")
		}
	}
	if len(native.Known) != 4 || len(native.Cases) != 42 {
		t.Fatal("Original new wire vector membership differs")
	}
	decoded := 0
	for _, entry := range native.Cases {
		var fixture struct {
			Serialized bool   `json:"serialized"`
			Decoded    bool   `json:"decoded"`
			Base64     string `json:"base64"`
			Used       int    `json:"consumed"`
		}
		readLinkDesktopStateGraphFixture(t, directory, entry.Name+".vector.json", &fixture)
		if !fixture.Serialized || !fixture.Decoded {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(fixture.Base64)
		if err != nil {
			t.Fatal(err)
		}
		node, used, err := decodeLinkDesktopStateWire(data)
		if err != nil || used != fixture.Used || used != len(data) {
			t.Fatalf("%s wire decode: %d %v", entry.Name, used, err)
		}
		again, err := encodeLinkDesktopStateWire(node)
		if err != nil || !bytes.Equal(again, data) {
			t.Fatalf("%s wire encode differs: %v", entry.Name, err)
		}
		decoded++
	}
	if decoded != 39 {
		t.Fatalf("Expected 39 successfully parsed native wire payloads, got %d", decoded)
	}
	// Opaque converter/NRBF nodes above remain wire data, NOT actual CLR objects.
}

func TestLinkDesktopStateGraphIncrementEncodedIntegerBoundaries(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR")
	for _, name := range []string{"encoded-zero", "encoded-128", "encoded-negative", "encoded-fifth-high", "encoded-sixth", "encoded-truncated"} {
		var fixture struct {
			Base64 string `json:"base64"`
			Value  *int32 `json:"value"`
			Used   int    `json:"consumed"`
			Error  *struct {
				Type string `json:"type"`
			} `json:"exception"`
		}
		readLinkDesktopStateGraphFixture(t, directory, name+".encoded-int.json", &fixture)
		data, err := base64.StdEncoding.DecodeString(fixture.Base64)
		if err != nil {
			t.Fatal(err)
		}
		reader := &linkDesktopStateWireReader{data: data}
		value, err := reader.encodedInt()
		if reader.pos != fixture.Used {
			t.Fatalf("%s consumed %d want%d", name, reader.pos, fixture.Used)
		}
		if fixture.Error == nil {
			if err != nil || fixture.Value == nil || value != *fixture.Value {
				t.Fatalf("%s integer differs: %d %v", name, value, err)
			}
		} else {
			var failure *linkDesktopStateWireError
			if !errors.As(err, &failure) || failure.FrameworkType != fixture.Error.Type {
				t.Fatalf("%s primitive exception type differs: %v", name, err)
			}
		}
	}
}

func TestLinkDesktopStateGraphIncrementStrictUTF16AndChar(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR")
	for _, name := range []string{"utf16-string", "char-high-surrogate"} {
		var fixture struct {
			Input struct {
				Kind  string          `json:"kind"`
				Value json.RawMessage `json:"value"`
			} `json:"input_tree"`
			Exception struct {
				Inner struct {
					Type string `json:"type"`
				} `json:"inner"`
			} `json:"serialize_exception"`
		}
		readLinkDesktopStateGraphFixture(t, directory, name+".vector.json", &fixture)
		node := &linkDesktopStateWireNode{}
		if fixture.Input.Kind == "char" {
			node.Token = 4
			if err := json.Unmarshal(fixture.Input.Value, &node.Bits); err != nil {
				t.Fatal(err)
			}
		} else {
			var text struct {
				Units legacy.Text `json:"utf16"`
			}
			if err := json.Unmarshal(fixture.Input.Value, &text); err != nil {
				t.Fatal(err)
			}
			node.Token, node.Text = 5, text.Units
		}
		_, err := encodeLinkDesktopStateWire(node)
		var failure *linkDesktopStateWireError
		if !errors.As(err, &failure) || failure.FrameworkType != fixture.Exception.Inner.Type {
			t.Fatalf("%s native primitive failure type differs: %v", name, err)
		}
	}
	// Raw UTF16 identity must not collide with the printable replacement glyph.
	root := &linkDesktopStateWireNode{Token: 22, Size: 2, Children: []*linkDesktopStateWireNode{
		{Token: 30, Text: legacy.Text{0xfffd}}, {Token: 30, Text: legacy.Text{0xd800}},
	}}
	if _, err := encodeLinkDesktopStateWire(root); err == nil {
		t.Fatal("Invalid indexed text incorrectly hit a replacement-string cache entry")
	}
}

func TestLinkDesktopStateGraphIncrementTypeAndStringTables(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR")
	var fixture struct {
		Base64 string `json:"base64"`
	}
	readLinkDesktopStateGraphFixture(t, directory, "indexed-table-wrap.vector.json", &fixture)
	data, err := base64.StdEncoding.DecodeString(fixture.Base64)
	if err != nil {
		t.Fatal(err)
	}
	node, _, err := decodeLinkDesktopStateWire(data)
	if err != nil || node.Token != 22 || len(node.Children) != 263 {
		t.Fatalf("Original string ring vector differs: %v", err)
	}
	for offset, want := range []string{"key-259", "key-0", "key-5"} {
		if node.Children[260+offset].Text.String() != want {
			t.Fatalf("Ring tail %d differs", offset)
		}
	}
	if node.Children[260].Token != 31 || node.Children[261].Token != 30 || node.Children[262].Token != 30 {
		t.Fatal("Original string ring eviction/re-add path differs")
	}
	if !slices.Equal(linkDesktopStateKnownTypes()[0].Name, legacy.TextFromString("System.Object, "+linkDesktopStateCoreAssembly)) {
		t.Fatal("Object type reference index0 differs")
	}
}

func TestLinkDesktopStateGraphIncrementSparseAndOpaqueBoundaries(t *testing.T) {
	directory := os.Getenv("KELIN_TEST_LINK_STATE_WIRE_DIR")
	for _, vector := range []struct {
		Name  string
		Token byte
	}{{"sparse-object-array", 60}, {"font-unit-larger", 40}, {"binary-version", 50}} {
		var fixture struct {
			Base64 string `json:"base64"`
		}
		readLinkDesktopStateGraphFixture(t, directory, vector.Name+".vector.json", &fixture)
		data, err := base64.StdEncoding.DecodeString(fixture.Base64)
		if err != nil {
			t.Fatal(err)
		}
		node, _, err := decodeLinkDesktopStateWire(data)
		if err != nil || node.Token != vector.Token {
			t.Fatalf("%s grammar differs: %v", vector.Name, err)
		}
		if vector.Token == 60 && (node.Size != 20 || !slices.Equal(node.Indices, []int32{1, 19})) {
			t.Fatal("Original sparse shape differs")
		}
		if vector.Token == 50 && len(node.Blob) == 0 {
			t.Fatal("NRBF payload missing; not interpreted as a restored Version")
		}
	}
	var rank struct {
		Base64 string `json:"base64"`
	}
	readLinkDesktopStateGraphFixture(t, directory, "rank-two-array.vector.json", &rank)
	data, _ := base64.StdEncoding.DecodeString(rank.Base64)
	if !bytes.Equal(data, []byte{255, 1}) {
		t.Fatal("Original rank2 emits only header, not BinaryFormatter")
	}
	if _, _, err := decodeLinkDesktopStateWire(data); err == nil {
		t.Fatal("Missing root was accepted")
	}
}
