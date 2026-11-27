package render

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopRendererCLR2CSSAssertText(t *testing.T, got, want legacy.Text) {
	t.Helper()
	if (got == nil) != (want == nil) || !slices.Equal(got, want) {
		t.Fatalf("UTF16 got=%#v want=%#v", got, want)
	}
}

type linkDesktopRendererCLR2CSSFixture struct {
	w       *LinkDesktopHtmlTextWriter
	h       LinkDesktopHtmlTextWriterHost
	output  legacy.Text
	encoded legacy.Text
	trace   []string
}

func linkDesktopRendererCLR2CSSNew(t *testing.T) *linkDesktopRendererCLR2CSSFixture {
	t.Helper()
	f := &linkDesktopRendererCLR2CSSFixture{output: legacy.Text{}}
	f.h = LinkDesktopHtmlTextWriterCLR2CSSStringHost(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(inner any) (any, error) {
			if inner != "original-inner" {
				t.Fatal("constructor inner identity changed")
			}
			return nil, nil
		},
		Sink: func(inner any, method, signature string, arguments ...any) error {
			if inner != "css-inner" || method != "Write" || len(arguments) != 1 {
				t.Fatal("CSS sink identity/overload changed")
			}
			f.trace = append(f.trace, "sink:"+signature)
			switch value := arguments[0].(type) {
			case legacy.Text:
				if signature != "2001010E" {
					t.Fatal("string overload changed")
				}
				f.output = append(f.output, value...)
			case uint16:
				if signature != "20010103" {
					t.Fatal("char overload changed")
				}
				f.output = append(f.output, value)
			default:
				t.Fatal("unexpected sink argument")
			}
			return nil
		},
		UrlPathEncode: func(value legacy.Text) (legacy.Text, error) {
			f.trace = append(f.trace, "encode")
			f.encoded = append(legacy.Text{}, value...)
			return value, nil // Declared identity encoder fixture,not CLR URL proof.
		},
	})
	var err error
	f.w, err = NewLinkDesktopHtmlTextWriter(f.h, "original-inner", legacy.TextFromString("\t"), false)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLinkDesktopRendererCLR2TrimNullEmptyBoundary(t *testing.T) {
	got, err := LinkDesktopRendererCLR2Trim(nil)
	var e *LinkDesktopHtmlTextWriterException
	if got != nil || !errors.As(err, &e) || e.Kind != "NullReferenceException" {
		t.Fatal("null callvirt receiver did not fail")
	}
	got, err = LinkDesktopRendererCLR2Trim(legacy.Text{})
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, got, legacy.Text{})
}

func TestLinkDesktopRendererCLR2TrimBothSidesPreservesMiddle(t *testing.T) {
	input := legacy.Text{0x200b, ' ', 'x', ' ', 0xfeff, 'y', 0x3000, 0xfeff}
	got, err := LinkDesktopRendererCLR2Trim(input)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, got, legacy.Text{'x', ' ', 0xfeff, 'y'})
}

func TestLinkDesktopRendererCLR2TrimAll25WhitespaceUnits(t *testing.T) {
	for _, c := range linkDesktopRendererCLR2WhitespaceChars {
		got, err := LinkDesktopRendererCLR2Trim(legacy.Text{c, c})
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2CSSAssertText(t, got, legacy.Text{})
	}
	got, err := LinkDesktopRendererCLR2Trim(append(legacy.Text{}, linkDesktopRendererCLR2WhitespaceChars[:]...))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, got, legacy.Text{})
}

func TestLinkDesktopRendererCLR2TrimDoesNotUseCurrentUnicodeSet(t *testing.T) {
	for _, c := range []uint16{0, 0x180e, 0x202f, 0x205f, 0x2060, 0xd800, 0xdc00} {
		input := legacy.Text{c, ' ', c}
		got, err := LinkDesktopRendererCLR2Trim(input)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2CSSAssertText(t, got, input)
		if &got[0] != &input[0] {
			t.Fatal("unchanged branch copied or trimmed a nonmember")
		}
	}
}

func TestLinkDesktopRendererCLR2TrimFreshCopyForEitherSide(t *testing.T) {
	for _, input := range []legacy.Text{{' ', 0xd800, 0, 0xdc00}, {0xd800, 0, 0xdc00, ' '}} {
		original := append(legacy.Text{}, input...)
		got, err := LinkDesktopRendererCLR2Trim(input)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2CSSAssertText(t, got, legacy.Text{0xd800, 0, 0xdc00})
		got[0] = 'x'
		if !slices.Equal(input, original) {
			t.Fatal("trim substring shared source backing")
		}
	}
}

func TestLinkDesktopRendererCLR2CSSHostPreservesSuppliedCallbacks(t *testing.T) {
	var calls []string
	h := LinkDesktopHtmlTextWriterCLR2CSSStringHost(LinkDesktopHtmlTextWriterHost{
		CssStartsWith: func(legacy.Text, legacy.Text) (bool, error) { calls = append(calls, "start"); return true, nil },
		CssEndsWith:   func(legacy.Text, uint16) (bool, error) { calls = append(calls, "end"); return false, nil },
		Trim:          func(value legacy.Text) (legacy.Text, error) { calls = append(calls, "trim"); return value, nil },
		UrlPathEncode: func(value legacy.Text) (legacy.Text, error) { calls = append(calls, "encode"); return value, nil },
		Sink:          func(any, string, string, ...any) error { calls = append(calls, "sink"); return nil },
	})
	if _, err := h.CssStartsWith(nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.CssEndsWith(nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Trim(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.UrlPathEncode(nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Sink(nil, "fixture", "fixture"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []string{"start", "end", "trim", "encode", "sink"}) {
		t.Fatal("binder replaced an explicitly supplied host")
	}
}

func TestLinkDesktopRendererCLR2CSSHostDoesNotSupplyEncoderOrSink(t *testing.T) {
	h := LinkDesktopHtmlTextWriterCLR2CSSStringHost(LinkDesktopHtmlTextWriterHost{})
	if h.Trim == nil || h.CssStartsWith == nil || h.CssEndsWith == nil {
		t.Fatal("missing selected CSS string dependency")
	}
	if h.Sink != nil || h.UrlPathEncode != nil || h.AsHttpWriter != nil || h.HtmlEncodeTo != nil || h.LowerInvariant != nil {
		t.Fatal("binder invented unrelated runtime/encoding hosts")
	}
}

func TestLinkDesktopRendererCLR2CSSWrappedQuotesAndOriginalWhitespace(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	value := append(legacy.TextFromString("url( "), 0x200b)
	value = append(value, legacy.TextFromString("'x y'")...)
	value = append(value, 0xfeff, ' ', ')')
	if err := f.w.WriteCSSURL("css-inner", value); err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.encoded, legacy.TextFromString("'x y'"))
	linkDesktopRendererCLR2CSSAssertText(t, f.output, legacy.TextFromString("url('x y')"))
	if !slices.Equal(f.trace, []string{"sink:2001010E", "encode", "sink:2001010E", "sink:2001010E"}) {
		t.Fatal("encoding moved before emitted url prefix")
	}
}

func TestLinkDesktopRendererCLR2CSSUnwrappedValueIsNotTrimmed(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	input := legacy.Text{' ', 0x200b, 'x', 0xfeff, '\t'}
	if err := f.w.WriteCSSURL("css-inner", input); err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.encoded, input)
	want := append(legacy.TextFromString("url("), input...)
	want = append(want, ')')
	linkDesktopRendererCLR2CSSAssertText(t, f.output, want)
}

func TestLinkDesktopRendererCLR2CSSWrappedNonmemberWhitespaceRetained(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	input := legacy.Text{'u', 'r', 'l', '(', 0x202f, 'x', 0x205f, ')'}
	if err := f.w.WriteCSSURL("css-inner", input); err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.encoded, legacy.Text{0x202f, 'x', 0x205f})
	linkDesktopRendererCLR2CSSAssertText(t, f.output, input)
}

func TestLinkDesktopRendererCLR2CSSWrapperCaseMissingCloseAndEmpty(t *testing.T) {
	for _, vector := range []struct{ input, encoded, output string }{
		{"URL( x )", "URL( x )", "url(URL( x ))"},
		{"url( \tx ", "x", "url(x)"},
		{"url()", "", "url()"},
		{"url( x );", "x );", "url(x );)"},
	} {
		f := linkDesktopRendererCLR2CSSNew(t)
		if err := f.w.WriteCSSURL("css-inner", legacy.TextFromString(vector.input)); err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererCLR2CSSAssertText(t, f.encoded, legacy.TextFromString(vector.encoded))
		linkDesktopRendererCLR2CSSAssertText(t, f.output, legacy.TextFromString(vector.output))
	}
}

func TestLinkDesktopRendererCLR2CSSNullFailsBeforeOutput(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	err := f.w.WriteCSSURL("css-inner", nil)
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != "NullReferenceException" || len(f.output) != 0 || len(f.trace) != 0 {
		t.Fatal("null URL boundary changed")
	}
}

func TestLinkDesktopRendererCLR2CSSEncoderFailureKeepsURLPrefix(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	throw := errors.New("declared encoder failure")
	f.w.Host.UrlPathEncode = func(value legacy.Text) (legacy.Text, error) {
		linkDesktopRendererCLR2CSSAssertText(t, value, legacy.TextFromString("x"))
		f.trace = append(f.trace, "encode-fail")
		return nil, throw
	}
	err := f.w.WriteCSSURL("css-inner", legacy.TextFromString("url( x )"))
	if err != throw || !slices.Equal(f.trace, []string{"sink:2001010E", "encode-fail"}) {
		t.Fatal("encoder failure identity/frontier changed")
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.output, legacy.TextFromString("url("))
}

func TestLinkDesktopRendererCLR2CSSMissingEncoderRemainsPendingAfterPrefix(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	f.w.Host.UrlPathEncode = nil
	err := f.w.WriteCSSURL("css-inner", legacy.TextFromString("url( x )"))
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal("missing actual URL encoder was hidden")
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.output, legacy.TextFromString("url("))
}

func TestLinkDesktopRendererCLR2CSSAttributeUsesSameSinkAndStringHost(t *testing.T) {
	f := linkDesktopRendererCLR2CSSNew(t)
	// Declared isURL selector fixture,not general registry initialization proof.
	r := &LinkDesktopCssStyleRegistry{Names: []LinkDesktopCssAttributeInformation{{IsURL: true}}}
	err := WriteLinkDesktopCssAttribute(r, f.h, "css-inner", 0, legacy.TextFromString("background-image"), legacy.TextFromString("url( x )"))
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererCLR2CSSAssertText(t, f.encoded, legacy.TextFromString("x"))
	linkDesktopRendererCLR2CSSAssertText(t, f.output, legacy.TextFromString("background-image:url(x);"))
	if !slices.Equal(f.trace, []string{"sink:2001010E", "sink:20010103", "sink:2001010E", "encode", "sink:2001010E", "sink:2001010E", "sink:20010103"}) {
		t.Fatal("attribute sink/overload order changed")
	}
}
