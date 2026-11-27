package render

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopRendererCLR2AssertText(t *testing.T, got, want legacy.Text) {
	t.Helper()
	if (got == nil) != (want == nil) || !slices.Equal(got, want) {
		t.Fatalf("UTF16 got=%#v want=%#v", got, want)
	}
}

func linkDesktopRendererCLR2AssertException(t *testing.T, err error, kind, parameter, resource string) {
	t.Helper()
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != kind || e.Parameter != parameter || e.Resource != resource {
		t.Fatalf("exception=%#v want=%s/%s/%s", err, kind, parameter, resource)
	}
}

func TestLinkDesktopRendererCLR2WhitespaceMatchesSavedRVA50(t *testing.T) {
	bytes, err := hex.DecodeString("09000A000B000C000D0020008500A000801600200120022003200420052006200720082009200A200B20282029200030FFFE")
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes) != 50 || len(linkDesktopRendererCLR2WhitespaceChars) != 25 {
		t.Fatal("wrong static whitespace layout")
	}
	for i, c := range linkDesktopRendererCLR2WhitespaceChars {
		if binary.LittleEndian.Uint16(bytes[2*i:]) != c {
			t.Fatalf("whitespace unit%d differs", i)
		}
	}
}

func TestLinkDesktopRendererCLR2TrimStartNullReceiverBeforeChars(t *testing.T) {
	for _, chars := range []legacy.Text{nil, {}, {'x'}} {
		got, err := LinkDesktopRendererCLR2TrimStart(nil, chars)
		if got != nil {
			t.Fatal("null receiver became empty")
		}
		linkDesktopRendererCLR2AssertException(t, err, "NullReferenceException", "", "")
	}
}

func TestLinkDesktopRendererCLR2TrimStartEmptyReceiverPreserved(t *testing.T) {
	for _, chars := range []legacy.Text{nil, {}, {'x'}} {
		got, err := LinkDesktopRendererCLR2TrimStart(legacy.Text{}, chars)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2AssertText(t, got, legacy.Text{})
	}
}

func TestLinkDesktopRendererCLR2TrimStartDefaultNullEmptyChars(t *testing.T) {
	value := legacy.Text{0x200b, 0xfeff, 0x0009, 'x', 0x0020, 0xfeff}
	want := legacy.Text{'x', 0x0020, 0xfeff}
	for _, chars := range []legacy.Text{nil, {}} {
		got, err := LinkDesktopRendererCLR2TrimStart(value, chars)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2AssertText(t, got, want)
		if &got[0] == &value[3] {
			t.Fatal("substring reused backing storage")
		}
	}
}

func TestLinkDesktopRendererCLR2TrimStartAll25DefaultUnits(t *testing.T) {
	for _, c := range linkDesktopRendererCLR2WhitespaceChars {
		got, err := LinkDesktopRendererCLR2TrimStart(legacy.Text{c, c}, nil)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2AssertText(t, got, legacy.Text{})
	}
	value := append(legacy.Text{}, linkDesktopRendererCLR2WhitespaceChars[:]...)
	got, err := LinkDesktopRendererCLR2TrimStart(value, legacy.Text{})
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.Text{})
}

func TestLinkDesktopRendererCLR2TrimStartNotCurrentUnicodeTable(t *testing.T) {
	for _, c := range []uint16{0x0000, 0x180e, 0x202f, 0x205f, 0x2060, 0xd800, 0xdc00} {
		value := legacy.Text{c, 0x0020, 'x'}
		got, err := LinkDesktopRendererCLR2TrimStart(value, nil)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2AssertText(t, got, value)
		if &got[0] != &value[0] {
			t.Fatalf("non-whitespace%04x copied or trimmed", c)
		}
	}
}

func TestLinkDesktopRendererCLR2TrimStartCustomCharsByRawUnit(t *testing.T) {
	value := legacy.Text{0, 0xd800, ';', 0xdc00, 'x', 0}
	chars := legacy.Text{0xd800, ';', 0, 0xd800}
	got, err := LinkDesktopRendererCLR2TrimStart(value, chars)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.Text{0xdc00, 'x', 0})
	if !slices.Equal(value, legacy.Text{0, 0xd800, ';', 0xdc00, 'x', 0}) || !slices.Equal(chars, legacy.Text{0xd800, ';', 0, 0xd800}) {
		t.Fatal("mutated input or custom Char[]")
	}
	got, err = LinkDesktopRendererCLR2TrimStart(legacy.Text{' ', 'x'}, legacy.Text{'x'})
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.Text{' ', 'x'})
}

func TestLinkDesktopRendererCLR2TrimStartOnlyLeadingAndFreshSubstring(t *testing.T) {
	value := legacy.Text{' ', 'x', ' ', '\t'}
	got, err := LinkDesktopRendererCLR2TrimStart(value, nil)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.Text{'x', ' ', '\t'})
	got[0] = 'y'
	if value[1] != 'x' {
		t.Fatal("substring mutation changed source")
	}
}

func TestLinkDesktopRendererCLR2OrdinalStartsWithNullReceiverFirst(t *testing.T) {
	got, err := LinkDesktopRendererCLR2OrdinalStartsWith(nil, nil, -1)
	if got {
		t.Fatal("null receiver succeeded")
	}
	linkDesktopRendererCLR2AssertException(t, err, "NullReferenceException", "", "")
}

func TestLinkDesktopRendererCLR2OrdinalStartsWithNullPrefixBeforeComparison(t *testing.T) {
	got, err := LinkDesktopRendererCLR2OrdinalStartsWith(legacy.TextFromString("x"), nil, -1)
	if got {
		t.Fatal("null prefix succeeded")
	}
	linkDesktopRendererCLR2AssertException(t, err, "ArgumentNullException", "value", "")
}

func TestLinkDesktopRendererCLR2OrdinalStartsWithInvalidBeforeEmptyPrefix(t *testing.T) {
	for _, comparison := range []int32{-1, 6, 2147483647} {
		got, err := LinkDesktopRendererCLR2OrdinalStartsWith(legacy.Text{}, legacy.Text{}, comparison)
		if got {
			t.Fatal("invalid comparison accepted for empty prefix")
		}
		linkDesktopRendererCLR2AssertException(t, err, "ArgumentException", "comparisonType", "NotSupported_StringComparison")
	}
}

func TestLinkDesktopRendererCLR2OrdinalStartsWithRawCaseLengthNUL(t *testing.T) {
	for _, vector := range []struct {
		value, prefix legacy.Text
		want          bool
	}{
		{legacy.TextFromString("javascript:next()"), legacy.TextFromString("javascript:"), true},
		{legacy.TextFromString("JAVASCRIPT:next()"), legacy.TextFromString("javascript:"), false},
		{legacy.Text{'x'}, legacy.Text{'x', 'y'}, false},
		{legacy.Text{0xd800, 0, 0xdc00}, legacy.Text{0xd800, 0}, true},
		{legacy.Text{0xd800, 0, 0xdc00}, legacy.Text{0xd800, 1}, false},
		{legacy.Text{}, legacy.Text{}, true},
	} {
		got, err := LinkDesktopRendererCLR2OrdinalStartsWith(vector.value, vector.prefix, 4)
		if err != nil || got != vector.want {
			t.Fatalf("got=%v err=%v want=%v", got, err, vector.want)
		}
	}
}

func TestLinkDesktopRendererCLR2OrdinalStartsWithCultureModesRemainPending(t *testing.T) {
	for _, comparison := range []int32{0, 1, 2, 3, 5} {
		got, err := LinkDesktopRendererCLR2OrdinalStartsWith(legacy.TextFromString("x"), legacy.TextFromString("x"), comparison)
		if got || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal("ordinal-only adapter silently qualified culture/ignore-case mode")
		}
		got, err = LinkDesktopRendererCLR2OrdinalStartsWith(legacy.TextFromString("x"), legacy.Text{}, comparison)
		if err != nil || !got {
			t.Fatal("original empty-prefix common branch changed")
		}
	}
}

func TestLinkDesktopRendererCLR2ScriptMergeUsesOriginalWhitespaceSet(t *testing.T) {
	merge := LinkDesktopRendererScriptMergeBinding(LinkDesktopRendererCLR2ScriptMergeSteps())
	for _, vector := range []struct{ second, want legacy.Text }{
		{append(legacy.Text{0x200b, 0xfeff}, legacy.TextFromString("javascript:next()")...), append(legacy.Text{0x200b, 0xfeff}, legacy.TextFromString("javascript:next()")...)},
		{append(legacy.Text{0x202f}, legacy.TextFromString("javascript:next()")...), append(legacy.TextFromString("javascript:"), append(legacy.Text{0x202f}, legacy.TextFromString("javascript:next()")...)...)},
		{legacy.TextFromString(" \tJAVASCRIPT:next()"), legacy.TextFromString("javascript: \tJAVASCRIPT:next()")},
		{legacy.TextFromString(" \tnext()"), legacy.TextFromString("javascript: \tnext()")},
	} {
		got, err := merge(nil, vector.second)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2AssertText(t, got, vector.want)
	}
}

func TestLinkDesktopRendererCLR2ScriptMergeNullAndEmptySecondBoundary(t *testing.T) {
	merge := LinkDesktopRendererScriptMergeBinding(LinkDesktopRendererCLR2ScriptMergeSteps())
	got, err := merge(nil, nil)
	if got != nil {
		t.Fatal("null second became output")
	}
	linkDesktopRendererCLR2AssertException(t, err, "NullReferenceException", "", "")
	got, err = merge(legacy.TextFromString("first()"), nil)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.TextFromString("first()"))
	got, err = merge(nil, legacy.Text{})
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2AssertText(t, got, legacy.TextFromString("javascript:"))
}
