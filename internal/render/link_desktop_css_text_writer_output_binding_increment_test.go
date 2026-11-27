package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Existing fixture helpers supply synthetic registry/URL/sink providers only.
func desktopCssOutputBindingIncrementActual(t *testing.T) (*desktopCssWriterIncrementFixture, *LinkDesktopHtmlTextWriter, *LinkDesktopCssTextWriter, *legacy.Text) {
	t.Helper()
	f := desktopCssWriterIncrementInitialized(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	h := LinkDesktopCssTextWriterOutputHost(f.h, LinkDesktopHttpUtilityEncodingHost{})
	css, err := NewLinkDesktopCssTextWriter(h, f.r, w)
	if err != nil {
		t.Fatal(err)
	}
	return f, w, css, output
}

func TestDesktopCssOutputBindingIncrementActualRuleUsesHtmlIndent(t *testing.T) {
	_, w, css, output := desktopCssOutputBindingIncrementActual(t)
	w.SetIndent(2)
	if err := w.WriteLine(); err != nil {
		t.Fatal(err)
	}
	if err := css.WriteBeginCssRule(legacy.TextFromString(".c")); err != nil {
		t.Fatal(err)
	}
	if err := css.WriteAttribute(5, legacy.TextFromString("red")); err != nil {
		t.Fatal(err)
	}
	if err := css.WriteEndCssRule(); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteText(legacy.TextFromString("next")); err != nil {
		t.Fatal(err)
	}
	if want := "\r\n\t\t.c { color:red; }\r\n\t\tnext"; output.String() != want {
		t.Fatal(output.String(), want)
	}
}

func TestDesktopCssOutputBindingIncrementPreservesActualVirtualWrite(t *testing.T) {
	f, w, css, output := desktopCssOutputBindingIncrementActual(t)
	var calls []desktopCssWriterIncrementCall
	w.Overrides.Write = func(actual *LinkDesktopHtmlTextWriter, method, sig string, args ...any) error {
		if actual != w {
			t.Fatal(actual)
		}
		calls = append(calls, desktopCssWriterIncrementCall{actual, method, sig, args})
		return f.fail
	}
	value := legacy.Text{'<', '&', 0xD800}
	if err := css.Forward("Write", "2001010E", value); err != f.fail || len(*output) != 0 || len(calls) != 1 || !reflect.DeepEqual(calls[0].args, []any{value}) {
		t.Fatal(err, *output, calls)
	}
}

func TestDesktopCssOutputBindingIncrementAll28SignaturesAndBoxedArguments(t *testing.T) {
	_, w, css, _ := desktopCssOutputBindingIncrementActual(t)
	object := &struct{ tag string }{"actual-object"}
	chars := []uint16{'x', 0xD800}
	args := []any{object, chars, int32(-2)}
	var methodSeen, sigSeen string
	var received []any
	w.Overrides.Write = func(_ *LinkDesktopHtmlTextWriter, method, sig string, a ...any) error {
		methodSeen, sigSeen, received = method, sig, a
		return nil
	}
	count := 0
	for key := range linkDesktopCssTextWriterForwards {
		parts := strings.SplitN(key, ":", 2)
		if err := css.Forward(parts[0], parts[1], args...); err != nil || methodSeen != parts[0] || sigSeen != parts[1] || !reflect.DeepEqual(received, args) {
			t.Fatal(key, err, methodSeen, sigSeen, received)
		}
		if &received[0] != &args[0] {
			t.Fatal("variadic argument view replaced")
		}
		count++
	}
	if count != 28 {
		t.Fatal(count)
	}
}

func TestDesktopCssOutputBindingIncrementDoesNotEnableUnknownCssOverload(t *testing.T) {
	_, w, css, _ := desktopCssOutputBindingIncrementActual(t)
	w.Overrides.Write = func(*LinkDesktopHtmlTextWriter, string, string, ...any) error {
		t.Fatal("unknown CSS overload reached writer")
		return nil
	}
	if err := css.Forward("Write", "unobserved", int32(1)); err == nil {
		t.Fatal("unknown signature accepted")
	}
}

func TestDesktopCssOutputBindingIncrementRawUtf16NotHtmlEncoded(t *testing.T) {
	_, _, css, output := desktopCssOutputBindingIncrementActual(t)
	name := legacy.Text{'x', '<', 0xD800}
	value := legacy.Text{'&', '"', 0xDC00}
	if err := css.WriteNamedAttribute(name, value); err != nil {
		t.Fatal(err)
	}
	want := append(append(append(legacy.Text{}, name...), ':'), value...)
	want = append(want, ';')
	if !reflect.DeepEqual(*output, want) {
		t.Fatal(*output, want)
	}
}

func TestDesktopCssOutputBindingIncrementUrlUsesCssHelpersNotHtmlHost(t *testing.T) {
	f, w, css, output := desktopCssOutputBindingIncrementActual(t)
	w.Host.UrlPathEncode = func(legacy.Text) (legacy.Text, error) {
		t.Fatal("URL helper substituted from wrapped HTML writer")
		return nil, nil
	}
	if err := css.WriteAttribute(1, legacy.TextFromString("url( a b )")); err != nil || output.String() != "background-image:url(a%20b);" {
		t.Fatal(err, output.String(), f.events)
	}
}

func TestDesktopCssOutputBindingIncrementUrlFailureKeepsCommittedPrefix(t *testing.T) {
	f, _, css, output := desktopCssOutputBindingIncrementActual(t)
	f.hook = func(stage string) error {
		if stage == "url-encode" {
			return f.fail
		}
		return nil
	}
	if err := css.WriteAttribute(1, legacy.TextFromString("a b")); err != f.fail || output.String() != "background-image:url(" {
		t.Fatal(err, output.String())
	}
}

func TestDesktopCssOutputBindingIncrementUsesFreshHtmlInner(t *testing.T) {
	_, w, css, _ := desktopCssOutputBindingIncrementActual(t)
	var owners []any
	w.Host.Sink = func(owner any, _ string, _ string, _ ...any) error {
		owners = append(owners, owner)
		return nil
	}
	if err := css.Forward("Write", "2001010E", legacy.TextFromString("a")); err != nil {
		t.Fatal(err)
	}
	if err := w.SetInnerWriter("replacement"); err != nil {
		t.Fatal(err)
	}
	if err := css.Forward("Write", "2001010E", legacy.TextFromString("b")); err != nil || !reflect.DeepEqual(owners, []any{"inner", "replacement"}) {
		t.Fatal(err, owners)
	}
}

func TestDesktopCssOutputBindingIncrementBodyErrorDoesNotCloseRule(t *testing.T) {
	f, w, css, output := desktopCssOutputBindingIncrementActual(t)
	w.Overrides.Write = func(actual *LinkDesktopHtmlTextWriter, method, sig string, args ...any) error {
		if sig == "20010103" && args[0] == uint16(':') {
			return f.fail
		}
		return actual.BaseWriteOverload(method, sig, args...)
	}
	if err := css.WriteBeginCssRule(legacy.TextFromString("c")); err != nil {
		t.Fatal(err)
	}
	if err := css.WriteAttribute(5, legacy.TextFromString("red")); err != f.fail || output.String() != "c { color" {
		t.Fatal(err, output.String())
	}
}

func TestDesktopCssOutputBindingIncrementNonlocalUsesOriginalFallback(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	h := LinkDesktopCssTextWriterOutputHost(f.h, LinkDesktopHttpUtilityEncodingHost{})
	owner := &struct{ id int }{7}
	object := &struct{ id int }{8}
	if err := h.Output.Sink(owner, "Write", "2001011C", object); err != nil || len(f.calls) != 1 || f.calls[0].inner != owner || f.calls[0].args[0] != object {
		t.Fatal(err, f.calls)
	}
}

func TestDesktopCssOutputBindingIncrementExplicitFallbackHasPriority(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	called := 0
	owner := &struct{}{}
	h := LinkDesktopCssTextWriterOutputHost(f.h, LinkDesktopHttpUtilityEncodingHost{
		TextWriterSink: func(actual any, method, sig string, args ...any) error {
			called++
			if actual != owner || method != "WriteLine" || sig != "2001010E" || len(args) != 1 || args[0] != nil {
				t.Fatal(actual, method, sig, args)
			}
			return f.fail
		},
	})
	if err := h.Output.Sink(owner, "WriteLine", "2001010E", nil); err != f.fail || called != 1 || len(f.calls) != 0 {
		t.Fatal(err, called, f.calls)
	}
}

func TestDesktopCssOutputBindingIncrementNilAndTypedNilWriteRejectBeforeFallback(t *testing.T) {
	var html *LinkDesktopHtmlTextWriter
	var css *LinkDesktopCssTextWriter
	h := LinkDesktopCssTextWriterOutputHost(LinkDesktopCssTextWriterHost{}, LinkDesktopHttpUtilityEncodingHost{
		TextWriterSink: func(any, string, string, ...any) error {
			t.Fatal("null writer reached fallback")
			return nil
		},
	})
	for _, owner := range []any{nil, html, css} {
		err := h.Output.Sink(owner, "Write", "2001010E", legacy.Text{})
		var clr *LinkDesktopHtmlTextWriterException
		if !errors.As(err, &clr) || clr.Kind != "NullReferenceException" {
			t.Fatal(owner, err)
		}
	}
}

func TestDesktopCssOutputBindingIncrementUnboundNonlocalRemainsPending(t *testing.T) {
	h := LinkDesktopCssTextWriterOutputHost(LinkDesktopCssTextWriterHost{}, LinkDesktopHttpUtilityEncodingHost{})
	if err := h.Output.Sink("external", "Write", "2001010E", legacy.Text{}); err == nil {
		t.Fatal("unbound host fabricated")
	}
	if err := h.Output.Sink("external", "Flush", "200001"); err == nil {
		t.Fatal("unbound lifetime fabricated")
	}
}

func TestDesktopCssOutputBindingIncrementLifetimeTargetsWrapperNotInner(t *testing.T) {
	_, w, css, output := desktopCssOutputBindingIncrementActual(t)
	var calls []desktopCssWriterIncrementCall
	css.Host = LinkDesktopCssTextWriterOutputHost(css.Host, LinkDesktopHttpUtilityEncodingHost{
		TextWriterSink: func(owner any, method, sig string, args ...any) error {
			calls = append(calls, desktopCssWriterIncrementCall{owner, method, sig, args})
			return nil
		},
	})
	newline := legacy.Text{'\n', 0xD800}
	if err := css.SetNewLine(newline); err != nil {
		t.Fatal(err)
	}
	if err := css.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := css.Close(); err != nil {
		t.Fatal(err)
	}
	want := []desktopCssWriterIncrementCall{{w, "set_NewLine", "2001010E", []any{newline}}, {w, "Flush", "200001", nil}, {w, "Close", "200001", nil}}
	if !reflect.DeepEqual(calls, want) || len(*output) != 0 {
		t.Fatal(calls, want, *output)
	}
}

func TestDesktopCssOutputBindingIncrementLocalLifetimeNeedsHostNotWriteSlot(t *testing.T) {
	_, w, _, _ := desktopCssOutputBindingIncrementActual(t)
	w.Overrides.Write = func(*LinkDesktopHtmlTextWriter, string, string, ...any) error {
		t.Fatal("lifetime sent to Write slot")
		return nil
	}
	h := LinkDesktopCssTextWriterOutputHost(LinkDesktopCssTextWriterHost{}, LinkDesktopHttpUtilityEncodingHost{})
	if err := h.Output.Sink(w, "Flush", "200001"); err == nil {
		t.Fatal("local writer was mistaken for a lifetime host")
	}
}

func TestDesktopCssOutputBindingIncrementFactoryKeepsPropertiesAndConstructor(t *testing.T) {
	owner := &struct{}{}
	marker := &struct{ tag int }{9}
	constructorCalls := 0
	p := LinkDesktopCssTextWriterHost{
		TextWriterConstruct: func() error { constructorCalls++; return nil },
		Encoding: func(actual any) (any, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return marker, nil
		},
		NewLine: func(actual any) (legacy.Text, error) {
			if actual != owner {
				t.Fatal(actual)
			}
			return legacy.Text{'\r', '\n'}, nil
		},
	}
	h := LinkDesktopCssTextWriterOutputHost(p, LinkDesktopHttpUtilityEncodingHost{})
	if constructorCalls != 0 || p.Output.Sink != nil {
		t.Fatal("factory executed constructor or mutated template")
	}
	css, err := NewLinkDesktopCssTextWriter(h, nil, owner)
	if err != nil || constructorCalls != 1 {
		t.Fatal(err, constructorCalls)
	}
	encoding, err := css.GetEncoding()
	if err != nil || encoding != marker {
		t.Fatal(err, encoding)
	}
	line, err := css.GetNewLine()
	if err != nil || !reflect.DeepEqual(line, legacy.Text{'\r', '\n'}) {
		t.Fatal(err, line)
	}
}

func TestDesktopCssOutputBindingIncrementNestedCssWriterUsesEachWrapper(t *testing.T) {
	_, _, css, output := desktopCssOutputBindingIncrementActual(t)
	outer, err := NewLinkDesktopCssTextWriter(css.Host, css.Registry, css)
	if err != nil {
		t.Fatal(err)
	}
	if err := outer.Forward("WriteLine", "2001010E", legacy.Text{'x', 0xD800}); err != nil || !reflect.DeepEqual(*output, legacy.Text{'x', 0xD800, '\r', '\n'}) {
		t.Fatal(err, *output)
	}
}

func TestDesktopCssOutputBindingIncrementHeadProductionCompositionUsesBinding(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	cssFixture, w, css, output := desktopCssOutputBindingIncrementActual(t)
	collection := desktopStyleIncrementCssNew(t, nil)
	collectionHost := LinkDesktopCssStyleCollectionWriterHost(collection.host, css.Host, cssFixture.r)
	f.p = LinkDesktopHtmlHeadStylesheetWriterSteps(f.p, css.Host, cssFixture.r)
	f.p = LinkDesktopHtmlHeadStylesheetStyleSteps(f.p, LinkDesktopStyleRenderSteps{
		RegisteredCssClass: f.p.RegisteredCssClassField,
		CollectionHost:     collectionHost,
		FillStyleAttributes: func(style any, c *LinkDesktopCssStyleCollection, resolver any) error {
			if style == nil || resolver != "resolver" {
				t.Fatal(style, resolver)
			}
			return c.AddNamed(legacy.TextFromString("color"), legacy.TextFromString("red"))
		},
	})
	f.p.Writer = w
	f.sheet.styles = f.a
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("c")}
	f.sheet.css = legacy.TextFromString("tail<")
	want := "<style type=\"text/css\">\r\n\t.c { color:red; }\r\n\ttail<\r\n</style>"
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || output.String() != want || w.endTagCount != 0 || w.Indent() != 0 {
		t.Fatal(err, output.String(), w.endTagCount, w.Indent())
	}
}
