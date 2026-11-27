package legacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

func TestReferenceHTMLDecodeNativeVectors(t *testing.T) {
	data, err := os.ReadFile("../auth/testdata/reference_normalize_back_20261109.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "DB9FEEA442AD687151A557C4BFE84D307ACEC0707FF811C0AB02968960DA50C6" {
		t.Fatal("native decode evidence changed", err)
	}
	var cases []struct{ Input, Output Text }
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &cases); err != nil || len(cases) != 1166 {
		t.Fatal("native decode vectors incomplete", err)
	}
	for i, c := range cases {
		got, err := ReferenceHTMLDecode(c.Input)
		if err != nil || (got == nil) != (c.Output == nil) || !slices.Equal(got, c.Output) {
			t.Fatalf("vector %d input %x: got %x / %v, want %x", i, c.Input, got, err, c.Output)
		}
	}
}

func TestReferenceHTMLDecodeNativeEntities(t *testing.T) {
	data, err := os.ReadFile("testdata/reference_html_entities_20261109.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "F855A854DA279E9CC44FBF3540B98AF3494BE47AB916F117756287551C204296" {
		t.Fatal("native entity evidence changed", err)
	}
	var cases []struct {
		Name  string
		Value uint16
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &cases); err != nil || len(cases) != 253 || len(referenceHTMLEntities) != 253 {
		t.Fatal("native entities incomplete", err)
	}
	for _, c := range cases {
		got, err := ReferenceHTMLDecode(TextFromString("&" + c.Name + ";"))
		if err != nil || !slices.Equal(got, Text{c.Value}) {
			t.Fatalf("entity %s: %x / %v", c.Name, got, err)
		}
	}
}
