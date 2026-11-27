package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic writer/encoding/number adapters only, not native CLR receipts.
type desktopHttpEncodingIncrementCall struct {
	method, sig string
	target      any
	args        []any
}
type desktopHttpEncodingIncrementFixture struct {
	h         LinkDesktopHttpUtilityEncodingHost
	events    []string
	calls     []desktopHttpEncodingIncrementCall
	output    legacy.Text
	fail      error
	hook      func(string) error
	allocated [][]byte
}

func desktopHttpEncodingIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopHttpEncodingIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopHttpEncodingIncrementNew(t *testing.T) *desktopHttpEncodingIncrementFixture {
	t.Helper()
	f := &desktopHttpEncodingIncrementFixture{fail: errors.New("synthetic encoding failure")}
	f.h = LinkDesktopHttpUtilityEncodingHost{
		TextWriterSink: func(target any, method, sig string, args ...any) error {
			f.calls = append(f.calls, desktopHttpEncodingIncrementCall{method, sig, target, args})
			if err := f.step("write:" + sig); err != nil {
				return err
			}
			if len(args) == 1 {
				switch v := args[0].(type) {
				case legacy.Text:
					f.output = append(f.output, v...)
				case uint16:
					f.output = append(f.output, v)
				}
			}
			return nil
		},
		HttpWriterWriteString: func(target any, value legacy.Text, start, count int32) error {
			f.calls = append(f.calls, desktopHttpEncodingIncrementCall{"WriteString", "2003010E0808", target, []any{value, start, count}})
			if err := f.step("segment"); err != nil {
				return err
			}
			f.output = append(f.output, value[start:start+count]...)
			return nil
		},
		InvariantNumberFormat: func() (any, error) { return "invariant-info", f.step("number-info") },
		Int32ToString: func(value int32, provider any) (legacy.Text, error) {
			if provider != "invariant-info" {
				t.Fatal(provider)
			}
			if err := f.step("number:" + strconv.FormatInt(int64(value), 10)); err != nil {
				return nil, err
			}
			return desktopHttpEncodingIncrementText(strconv.FormatInt(int64(value), 10)), nil
		},
		UTF8:  func() (any, error) { return "utf8", f.step("utf8") },
		ASCII: func() (any, error) { return "ascii", f.step("ascii") },
		EncodingGetBytes: func(encoding any, value legacy.Text) ([]byte, error) {
			if encoding != "utf8" && encoding != "custom" {
				t.Fatal(encoding)
			}
			if err := f.step("get-bytes"); err != nil {
				return nil, err
			}
			return []byte(value.String()), nil
		},
		EncodingGetString: func(encoding any, value []byte) (legacy.Text, error) {
			if encoding != "ascii" {
				t.Fatal(encoding)
			}
			if err := f.step("get-string"); err != nil {
				return nil, err
			}
			result := make(legacy.Text, 0, len(value))
			for _, b := range value {
				result = append(result, uint16(b))
			}
			return result, nil
		},
		AllocateBytes: func(length int32) ([]byte, error) {
			if err := f.step("allocate:" + strconv.FormatInt(int64(length), 10)); err != nil {
				return nil, err
			}
			if length < 0 {
				return nil, f.fail
			}
			value := make([]byte, length)
			f.allocated = append(f.allocated, value)
			return value, nil
		},
	}
	return f
}
func desktopHttpEncodingIncrementOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopHttpEncodingIncrementResult(t *testing.T, value legacy.Text, err error, want string) {
	t.Helper()
	if err != nil || value == nil || value.String() != want {
		t.Fatal(value, err, "want", want)
	}
}
func desktopHttpEncodingIncrementException(t *testing.T, err error, kind string) {
	t.Helper()
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != kind {
		t.Fatal(err, "want", kind)
	}
}
func TestDesktopHttpEncodingIncrementAttributeOnlyThreeEscapes(t *testing.T) {
	value := legacy.Text{34, 38, 60, 39, 62, 160, 255, 256, 0xD800}
	got, err := EncodeLinkDesktopHttpAttribute(value)
	desktopHttpEncodingIncrementOK(t, err)
	expected := append(desktopHttpEncodingIncrementText("&quot;&amp;&lt;"), value[3:]...)
	if !reflect.DeepEqual(got, expected) {
		t.Fatal(got, expected)
	}
}
func TestDesktopHttpEncodingIncrementAttributeNullEmptyAndNoEscapeIdentity(t *testing.T) {
	got, err := EncodeLinkDesktopHttpAttribute(nil)
	if got != nil || err != nil {
		t.Fatal(got, err)
	}
	input := legacy.Text{}
	got, err = EncodeLinkDesktopHttpAttribute(input)
	if got == nil || err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	input = legacy.Text{39, 62, 0xD800}
	got, err = EncodeLinkDesktopHttpAttribute(input)
	if err != nil || &got[0] != &input[0] {
		t.Fatal("no-op identity changed")
	}
}
func TestDesktopHttpEncodingIncrementAttributeEncodingDoesNotMutateInput(t *testing.T) {
	input := desktopHttpEncodingIncrementText("x&y<z\"")
	before := append(legacy.Text{}, input...)
	got, err := EncodeLinkDesktopHttpAttribute(input)
	desktopHttpEncodingIncrementResult(t, got, err, "x&amp;y&lt;z&quot;")
	if !reflect.DeepEqual(input, before) {
		t.Fatal(input)
	}
}
func TestDesktopHttpEncodingIncrementHtmlEscapesAndLatin1Decimal(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	got, err := EncodeLinkDesktopHttpHtml(legacy.Text{39, 34, 38, 60, 62, 159, 160, 255, 256}, f.h)
	want := append(desktopHttpEncodingIncrementText("'&quot;&amp;&lt;&gt;"), 159)
	want = append(want, desktopHttpEncodingIncrementText("&#160;&#255;")...)
	want = append(want, 256)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err, want)
	}
	if !reflect.DeepEqual(f.events, []string{"number-info", "number:160", "number-info", "number:255"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementHtmlPreservesUTF16OutsideLatin1(t *testing.T) {
	input := legacy.Text{0, 127, 159, 256, 0xD800, 0xDC00, 0xDFFF, 0xFFFF}
	got, err := EncodeLinkDesktopHttpHtml(input, LinkDesktopHttpUtilityEncodingHost{})
	if err != nil || &got[0] != &input[0] || !reflect.DeepEqual(got, input) {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementHtmlNullEmptyDoesNotFetchNumberInfo(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	got, err := EncodeLinkDesktopHttpHtml(nil, f.h)
	if got != nil || err != nil {
		t.Fatal(got, err)
	}
	got, err = EncodeLinkDesktopHttpHtml(legacy.Text{}, f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "")
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementHtmlStringNumberFailureIsOriginalError(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.hook = func(s string) error {
		if s == "number:160" {
			return f.fail
		}
		return nil
	}
	got, err := EncodeLinkDesktopHttpHtml(legacy.Text{'&', 160}, f.h)
	if got != nil || err != f.fail {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementHtmlNullNumberTextUsesAppendNull(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.h.Int32ToString = func(int32, any) (legacy.Text, error) { return nil, nil }
	got, err := EncodeLinkDesktopHttpHtml(legacy.Text{160}, f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "&#;")
}
func TestDesktopHttpEncodingIncrementPublicNullWriterNoValueGuardValidation(t *testing.T) {
	h := LinkDesktopHttpUtilityEncodingHost{}
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpAttributeTo(nil, nil, h))
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpHtmlTo(nil, nil, h))
	desktopHttpEncodingIncrementException(t, EncodeLinkDesktopHttpAttributeTo(legacy.Text{}, nil, h), "NullReferenceException")
	desktopHttpEncodingIncrementException(t, EncodeLinkDesktopHttpHtmlTo(legacy.Text{}, nil, h), "NullReferenceException")
}
func TestDesktopHttpEncodingIncrementPublicNoEscapeWritesOneOriginalString(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := legacy.Text{'a', 39, 0xD800}
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpAttributeTo(input, "writer", f.h))
	if len(f.calls) != 1 || f.calls[0].sig != "2001010E" || &f.calls[0].args[0].(legacy.Text)[0] != &input[0] {
		t.Fatal(f.calls)
	}
}
func TestDesktopHttpEncodingIncrementPublicEscapesWritePrefixAndSuffixPerChar(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpAttributeTo(desktopHttpEncodingIncrementText("ab&c>"), "writer", f.h))
	if f.output.String() != "ab&amp;c>" {
		t.Fatal(f.output.String())
	}
	signatures := []string{}
	for _, call := range f.calls {
		signatures = append(signatures, call.sig)
	}
	if !reflect.DeepEqual(signatures, []string{"20010103", "20010103", "2001010E", "20010103", "20010103"}) {
		t.Fatal(signatures)
	}
}
func TestDesktopHttpEncodingIncrementPublicHtmlNumberCallsAfterPrefixWrite(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpHtmlTo(legacy.Text{'x', 160, 'y'}, "writer", f.h))
	if f.output.String() != "x&#160;y" {
		t.Fatal(f.output.String())
	}
	expected := []string{"write:20010103", "write:2001010E", "number-info", "number:160", "write:2001010E", "write:20010103", "write:20010103"}
	if !reflect.DeepEqual(f.events, expected) {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementPublicNumberErrorPreservesWrittenPrefix(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.hook = func(s string) error {
		if s == "number-info" {
			return f.fail
		}
		return nil
	}
	if err := EncodeLinkDesktopHttpHtmlTo(legacy.Text{'x', 160, 'y'}, "writer", f.h); err != f.fail {
		t.Fatal(err)
	}
	if f.output.String() != "x&#" || len(f.calls) != 2 {
		t.Fatal(f.output.String(), f.calls)
	}
}
func TestDesktopHttpEncodingIncrementSinkFailureStopsLaterCharacters(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.hook = func(s string) error {
		if s == "write:2001010E" {
			return f.fail
		}
		return nil
	}
	if err := EncodeLinkDesktopHttpAttributeTo(desktopHttpEncodingIncrementText("a&z"), "writer", f.h); err != f.fail {
		t.Fatal(err)
	}
	if f.output.String() != "a" || len(f.calls) != 2 {
		t.Fatal(f.output.String(), f.calls)
	}
}
func TestDesktopHttpEncodingIncrementInternalNullFailsBeforeWriter(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	desktopHttpEncodingIncrementException(t, EncodeLinkDesktopHttpAttributeInternal(nil, "writer", f.h), "NullReferenceException")
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}
func TestDesktopHttpEncodingIncrementInternalSegmentsUseOriginalStringAndOffsets(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := desktopHttpEncodingIncrementText("ab&cd<ef")
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpAttributeInternal(input, "httpwriter", f.h))
	if f.output.String() != "ab&amp;cd&lt;ef" || len(f.calls) != 5 {
		t.Fatal(f.output.String(), f.calls)
	}
	for i, index := range []int{0, 2, 4} {
		call := f.calls[index]
		if call.method != "WriteString" || call.sig != "2003010E0808" || &call.args[0].(legacy.Text)[0] != &input[0] || call.args[1].(int32) != []int32{0, 3, 6}[i] || call.args[2].(int32) != 2 {
			t.Fatal(call)
		}
	}
}
func TestDesktopHttpEncodingIncrementInternalNoEscapeUsesTextWriterWrite(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpAttributeInternal(desktopHttpEncodingIncrementText("safe"), "writer", f.h))
	if len(f.calls) != 1 || f.calls[0].method != "Write" || f.calls[0].sig != "2001010E" {
		t.Fatal(f.calls)
	}
}
func TestDesktopHttpEncodingIncrementInternalSegmentFailureKeepsEarlierEntity(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.hook = func(s string) error {
		if s == "segment" {
			return f.fail
		}
		return nil
	}
	if err := EncodeLinkDesktopHttpAttributeInternal(desktopHttpEncodingIncrementText("&tail"), "writer", f.h); err != f.fail {
		t.Fatal(err)
	}
	if f.output.String() != "&amp;" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopHttpEncodingIncrementPrefixSuffixAreRawCaseSensitiveUTF16(t *testing.T) {
	for _, c := range []struct {
		value, other legacy.Text
		start, end   bool
	}{
		{legacy.Text{'A', 0xD800}, legacy.Text{'A'}, true, false},
		{legacy.Text{'A', 0xD800}, legacy.Text{0xD800}, false, true},
		{legacy.Text{'A'}, legacy.Text{'a'}, false, false},
		{legacy.Text{}, legacy.Text{}, true, true},
		{legacy.Text{'x'}, legacy.Text{'x', 'x'}, false, false},
	} {
		start, err := LinkDesktopHttpStringStartsWith(c.value, c.other)
		desktopHttpEncodingIncrementOK(t, err)
		end, err := LinkDesktopHttpStringEndsWith(c.value, c.other)
		desktopHttpEncodingIncrementOK(t, err)
		if start != c.start || end != c.end {
			t.Fatal(c, start, end)
		}
	}
}
func TestDesktopHttpEncodingIncrementPrefixSuffixNullAreNotFalse(t *testing.T) {
	for _, pair := range [][2]legacy.Text{{nil, {}}, {{}, nil}, {nil, nil}} {
		_, err := LinkDesktopHttpStringStartsWith(pair[0], pair[1])
		desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
		_, err = LinkDesktopHttpStringEndsWith(pair[0], pair[1])
		desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
	}
	_, err := LinkDesktopHttpStringStartsWithChar(nil, 'x')
	desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
	_, err = LinkDesktopHttpStringEndsWithChar(nil, 'x')
	desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
}
func TestDesktopHttpEncodingIncrementCharPrefixSuffixEmptyAndSingle(t *testing.T) {
	for _, value := range []legacy.Text{{}, {'x'}, {'x', 'y'}} {
		start, err := LinkDesktopHttpStringStartsWithChar(value, 'x')
		desktopHttpEncodingIncrementOK(t, err)
		end, err := LinkDesktopHttpStringEndsWithChar(value, 'x')
		desktopHttpEncodingIncrementOK(t, err)
		if start != (len(value) > 0) || end != (len(value) == 1) {
			t.Fatal(value, start, end)
		}
	}
}
func TestDesktopHttpEncodingIncrementNonAsciiPredicateAll256Bytes(t *testing.T) {
	for n := 0; n < 256; n++ {
		got := LinkDesktopHttpIsNonAsciiByte(byte(n))
		want := n < 32 || n >= 127
		if got != want {
			t.Fatal(n, got, want)
		}
	}
}
func TestDesktopHttpEncodingIncrementHexDigitsAndRawNoRangeValidation(t *testing.T) {
	for n, c := range legacy.TextFromString("0000000000000000") {
		if LinkDesktopHttpIntToHex(int32(n)) != c {
			t.Fatal(n, c)
		}
	}
	if LinkDesktopHttpIntToHex(-1) != 47 || LinkDesktopHttpIntToHex(16) != 'g' {
		t.Fatal("added range normalization")
	}
}
func TestDesktopHttpEncodingIncrementByteEscapeControlDelAndNonAscii(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := []byte{0, 9, 31, 32, 126, 127, 128, 255}
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, 0, int32(len(input)), false, f.h)
	if err != nil || string(got) != "%00%09%1f ~%7f%80%ff" || !reflect.DeepEqual(input, []byte{0, 9, 31, 32, 126, 127, 128, 255}) {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementNoEscapesReturnsWholeByteArray(t *testing.T) {
	input := []byte("xABCz")
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, 1, 3, false, LinkDesktopHttpUtilityEncodingHost{})
	if err != nil || len(got) != 5 || &got[0] != &input[0] {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementAlwaysCreateCopiesOnlyRequestedSegment(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := []byte("xABCz")
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, 1, 3, true, f.h)
	if err != nil || string(got) != "ABC" || &got[0] == &input[1] || !reflect.DeepEqual(f.events, []string{"allocate:3"}) {
		t.Fatal(got, err, f.events)
	}
}
func TestDesktopHttpEncodingIncrementByteBoundsCheckedBeforeAllocation(t *testing.T) {
	for _, c := range []struct {
		input         []byte
		offset, count int32
		kind          string
	}{{nil, 0, 1, "NullReferenceException"}, {[]byte{1}, -1, 1, "IndexOutOfRangeException"}, {[]byte{1}, 0, 2, "IndexOutOfRangeException"}} {
		f := desktopHttpEncodingIncrementNew(t)
		_, err := EncodeLinkDesktopHttpNonAsciiBytes(c.input, c.offset, c.count, true, f.h)
		desktopHttpEncodingIncrementException(t, err, c.kind)
		if len(f.events) != 0 {
			t.Fatal("allocation before first scan", f.events)
		}
	}
}
func TestDesktopHttpEncodingIncrementByteZeroNegativeCountsDoNotValidateOffset(t *testing.T) {
	input := []byte("ABC")
	for _, count := range []int32{0, -1} {
		got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, -100, count, false, LinkDesktopHttpUtilityEncodingHost{})
		if err != nil || &got[0] != &input[0] {
			t.Fatal(got, err)
		}
	}
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(nil, -100, 0, false, LinkDesktopHttpUtilityEncodingHost{})
	if got != nil || err != nil {
		t.Fatal(got, err)
	}
	f := desktopHttpEncodingIncrementNew(t)
	got, err = EncodeLinkDesktopHttpNonAsciiBytes(nil, -100, 0, true, f.h)
	if got == nil || len(got) != 0 || err != nil {
		t.Fatal(got, err)
	}
	if _, err = EncodeLinkDesktopHttpNonAsciiBytes(nil, -100, -1, true, f.h); err != f.fail {
		t.Fatal(err)
	}
}
func TestDesktopHttpEncodingIncrementByteSecondScanReadsLiveInput(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := []byte{127}
	original := f.h.AllocateBytes
	f.h.AllocateBytes = func(n int32) ([]byte, error) { input[0] = 'A'; return original(n) }
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, 0, 1, false, f.h)
	if err != nil || !reflect.DeepEqual(got, []byte{'A', 0, 0}) {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementByteSecondScanFailureKeepsAllocatedPartialWrites(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := []byte("AA")
	original := f.h.AllocateBytes
	f.h.AllocateBytes = func(n int32) ([]byte, error) { input[1] = 127; return original(n) }
	got, err := EncodeLinkDesktopHttpNonAsciiBytes(input, 0, 2, true, f.h)
	if got != nil {
		t.Fatal(got)
	}
	desktopHttpEncodingIncrementException(t, err, "IndexOutOfRangeException")
	if len(f.allocated) != 1 || !reflect.DeepEqual(f.allocated[0], []byte{'A', '%'}) {
		t.Fatal(f.allocated)
	}
}
func TestDesktopHttpEncodingIncrementUrlSpacesOnlyASCIIAndNoOpIdentity(t *testing.T) {
	input := legacy.Text{'a', 160, 0xD800}
	got := EncodeLinkDesktopHttpUrlSpaces(input)
	if &got[0] != &input[0] {
		t.Fatal("no-op identity")
	}
	got = EncodeLinkDesktopHttpUrlSpaces(legacy.Text{' ', 160, '+'})
	if !reflect.DeepEqual(got, legacy.Text{'%', '2', '0', 160, '+'}) || EncodeLinkDesktopHttpUrlSpaces(nil) != nil {
		t.Fatal(got)
	}
}
func TestDesktopHttpEncodingIncrementUrlPathKeepsReservedCharsAndLowerHex(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	got, err := EncodeLinkDesktopHttpUrlPath(legacy.Text{'/', 'a', ' ', '+', '%', '#', 127, 0x4E2D}, f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "/a%20+%#%7f%e4%b8%ad")
	if !reflect.DeepEqual(f.events, []string{"utf8", "get-bytes", "allocate:18", "ascii", "get-string"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementUrlPathLeavesQueryRawUTF16(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := append(desktopHttpEncodingIncrementText("a b? "), 0xD800)
	got, err := EncodeLinkDesktopHttpUrlPath(input, f.h)
	expected := append(desktopHttpEncodingIncrementText("a%20b? "), 0xD800)
	if err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementUrlPathEmptyStillGetsUTF8(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	got, err := EncodeLinkDesktopHttpUrlPath(legacy.Text{}, f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "")
	if !reflect.DeepEqual(f.events, []string{"utf8"}) {
		t.Fatal(f.events)
	}
	f.events = nil
	got, err = EncodeLinkDesktopHttpUrlPath(nil, f.h)
	if got != nil || err != nil || len(f.events) != 0 {
		t.Fatal(got, err, f.events)
	}
}
func TestDesktopHttpEncodingIncrementQueryAtStartOnlyFetchesUTF8ForEmptyPrefix(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	got, err := EncodeLinkDesktopHttpUrlPath(desktopHttpEncodingIncrementText("? a b"), f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "? a b")
	if !reflect.DeepEqual(f.events, []string{"utf8"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementUrlNonAsciiCustomAndNullEncodingOrder(t *testing.T) {
	for _, encoding := range []any{nil, "custom"} {
		f := desktopHttpEncodingIncrementNew(t)
		got, err := EncodeLinkDesktopHttpUrlNonAscii(desktopHttpEncodingIncrementText("ABC"), encoding, f.h)
		desktopHttpEncodingIncrementResult(t, got, err, "ABC")
		expected := []string{"get-bytes", "ascii", "get-string"}
		if encoding == nil {
			expected = append([]string{"utf8"}, expected...)
		}
		if !reflect.DeepEqual(f.events, expected) {
			t.Fatal(f.events)
		}
	}
}
func TestDesktopHttpEncodingIncrementUrlNonAsciiNullEmptyHasNoEncodingOperations(t *testing.T) {
	for _, input := range []legacy.Text{nil, {}} {
		f := desktopHttpEncodingIncrementNew(t)
		got, err := EncodeLinkDesktopHttpUrlNonAscii(input, nil, f.h)
		if err != nil || !reflect.DeepEqual(got, input) || len(f.events) != 0 {
			t.Fatal(got, err, f.events)
		}
	}
}
func TestDesktopHttpEncodingIncrementUrlSurrogateRemainsRawUntilEncodingAdapter(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	input := legacy.Text{0xD800}
	f.h.EncodingGetBytes = func(encoding any, value legacy.Text) ([]byte, error) {
		if encoding != "utf8" || !reflect.DeepEqual(value, input) {
			t.Fatal(encoding, value)
		}
		return []byte{0xFE}, nil // synthetic sentinel, NOT a CLR surrogate fallback
	}
	got, err := EncodeLinkDesktopHttpUrlPath(input, f.h)
	desktopHttpEncodingIncrementResult(t, got, err, "%fe")
}
func TestDesktopHttpEncodingIncrementEncodingFailuresStopBeforeLaterOperations(t *testing.T) {
	for _, stage := range []string{"utf8", "get-bytes", "allocate:3", "ascii", "get-string"} {
		f := desktopHttpEncodingIncrementNew(t)
		f.h.EncodingGetBytes = func(any, legacy.Text) ([]byte, error) {
			if err := f.step("get-bytes"); err != nil {
				return nil, err
			}
			return []byte{127}, nil
		}
		f.hook = func(s string) error {
			if s == stage {
				return f.fail
			}
			return nil
		}
		got, err := EncodeLinkDesktopHttpUrlPath(desktopHttpEncodingIncrementText("x"), f.h)
		if got != nil || err != f.fail || f.events[len(f.events)-1] != stage {
			t.Fatal(stage, got, err, f.events)
		}
	}
}
func TestDesktopHttpEncodingIncrementNullByteArrayFailsBeforeASCII(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.h.EncodingGetBytes = func(any, legacy.Text) ([]byte, error) { return nil, nil }
	_, err := EncodeLinkDesktopHttpUrlPath(desktopHttpEncodingIncrementText("x"), f.h)
	desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
	if !reflect.DeepEqual(f.events, []string{"utf8"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementNullEncodingReceiverCannotCallAdapter(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	f.h.UTF8 = func() (any, error) { return nil, f.step("utf8") }
	_, err := EncodeLinkDesktopHttpUrlNonAscii(desktopHttpEncodingIncrementText("x"), nil, f.h)
	desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
	if !reflect.DeepEqual(f.events, []string{"utf8"}) {
		t.Fatal(f.events)
	}
	f = desktopHttpEncodingIncrementNew(t)
	f.h.ASCII = func() (any, error) { return nil, f.step("ascii") }
	_, err = EncodeLinkDesktopHttpUrlPath(desktopHttpEncodingIncrementText("x"), f.h)
	desktopHttpEncodingIncrementException(t, err, "NullReferenceException")
	if f.events[len(f.events)-1] != "ascii" {
		t.Fatal(f.events)
	}
}
func TestDesktopHttpEncodingIncrementMissingReachedAdaptersArePending(t *testing.T) {
	h := LinkDesktopHttpUtilityEncodingHost{}
	if _, err := EncodeLinkDesktopHttpHtml(legacy.Text{160}, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := EncodeLinkDesktopHttpUrlPath(desktopHttpEncodingIncrementText("x"), h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := EncodeLinkDesktopHttpNonAsciiBytes([]byte{127}, 0, 1, false, h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := EncodeLinkDesktopHttpAttributeInternal(desktopHttpEncodingIncrementText("prefix&"), "writer", h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := EncodeLinkDesktopHttpAttributeTo(desktopHttpEncodingIncrementText("x"), "writer", h); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopHttpEncodingIncrementConcreteWriterAttributeAndNBSPSourceContract(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	base := LinkDesktopHtmlTextWriterHost{AsHttpWriter: func(any) (any, error) { return nil, nil }, Sink: f.h.TextWriterSink}
	host := LinkDesktopHttpUtilityHtmlWriterHost(base, f.h)
	w, err := NewLinkDesktopHtmlTextWriter(host, "inner", legacy.Text{9}, false)
	desktopHttpEncodingIncrementOK(t, err)
	desktopHttpEncodingIncrementOK(t, w.WriteEncodedAttribute(desktopHttpEncodingIncrementText("title"), legacy.Text{39, 62, 38, 60, 34}, true))
	if f.output.String() != " title=\"'>&amp;&lt;&quot;\"" {
		t.Fatal(f.output.String())
	}
	f.output = nil
	f.calls = nil
	desktopHttpEncodingIncrementOK(t, w.WriteEncodedText(legacy.Text{160, '&', 233, '>'}))
	if f.output.String() != "&nbsp;&amp;&#233;&gt;" {
		t.Fatal(f.output.String())
	}
	f.output = nil
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpHtmlTo(legacy.Text{160}, w, f.h))
	if f.output.String() != "&#160;" {
		t.Fatal("confused HttpUtility with NBSP splitter", f.output.String())
	}
}
func TestDesktopHttpEncodingIncrementConcreteCSSNullURLKeepsAttributePrefix(t *testing.T) {
	f := desktopHttpEncodingIncrementNew(t)
	host := LinkDesktopHttpUtilityHtmlWriterHost(LinkDesktopHtmlTextWriterHost{Sink: f.h.TextWriterSink}, f.h)
	helper := &LinkDesktopHtmlTextWriter{Host: host}
	desktopHttpEncodingIncrementException(t, helper.WriteCSSAttribute("inner", 1, desktopHttpEncodingIncrementText("background-image"), nil), "NullReferenceException")
	if f.output.String() != "background-image:" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopHttpEncodingIncrementWriterBindingPreservesOtherCallbacks(t *testing.T) {
	marker := &struct{ v int }{1}
	base := LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return marker, nil },
		Trim:         func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}
	host := LinkDesktopHttpUtilityHtmlWriterHost(base, LinkDesktopHttpUtilityEncodingHost{})
	if base.HtmlAttributeEncode != nil {
		t.Fatal("changed caller's host")
	}
	got, err := host.AsHttpWriter(nil)
	if err != nil || got != marker || host.Trim == nil || host.Sink != nil {
		t.Fatal(got, err)
	}
}
func TestDesktopHttpEncodingIncrementHtmlToConcreteCssWriterUsesVirtualForward(t *testing.T) {
	css := desktopCssWriterIncrementInitialized(t)
	f := desktopHttpEncodingIncrementNew(t)
	desktopHttpEncodingIncrementOK(t, EncodeLinkDesktopHttpHtmlTo(legacy.Text{'x', '&'}, css.w, f.h))
	if css.output.String() != "x&amp;" || len(f.calls) != 0 || len(css.calls) != 2 || css.calls[0].sig != "20010103" || css.calls[1].sig != "2001010E" {
		t.Fatal(css.output.String(), css.calls, f.calls)
	}
}
