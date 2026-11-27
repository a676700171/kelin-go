package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic host helpers test call routing/state, NOT Framework encodings.
type desktopHtmlWriterIncrementCall struct {
	inner             any
	method, signature string
	args              []any
}
type desktopHtmlWriterIncrementFixture struct {
	w        *LinkDesktopHtmlTextWriter
	calls    []desktopHtmlWriterIncrementCall
	events   []string
	output   legacy.Text
	sinkHook func(desktopHtmlWriterIncrementCall) error
}

func desktopHtmlWriterIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func desktopHtmlWriterIncrementNew(t *testing.T, descendant bool) *desktopHtmlWriterIncrementFixture {
	t.Helper()
	f := &desktopHtmlWriterIncrementFixture{output: legacy.Text{}}
	host := LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(inner any) (any, error) {
			f.events = append(f.events, "classify")
			if inner == "http" {
				return "cached-http", nil
			}
			return nil, nil
		},
		Sink: func(inner any, method, signature string, arguments ...any) error {
			call := desktopHtmlWriterIncrementCall{inner: inner, method: method, signature: signature, args: append([]any(nil), arguments...)}
			f.calls = append(f.calls, call)
			f.events = append(f.events, method+":"+signature)
			if f.sinkHook != nil {
				if err := f.sinkHook(call); err != nil {
					return err
				}
			}
			if len(arguments) == 1 {
				switch v := arguments[0].(type) {
				case legacy.Text:
					f.output = append(f.output, v...)
				case uint16:
					f.output = append(f.output, v)
				}
			}
			if method == "WriteLine" {
				f.output = append(f.output, '\r', '\n')
			}
			return nil
		},
		LowerInvariant: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lower")
			result := append(legacy.Text{}, value...)
			for i, v := range result {
				if v >= 'A' && v <= 'Z' {
					result[i] = v + 32
				}
			}
			return result, nil
		},
		HtmlAttributeEncode: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "encode-value")
			return value, nil
		},
		HtmlAttributeEncodeTo: func(value legacy.Text, inner any, internal bool) error {
			if internal {
				f.events = append(f.events, "encode-internal")
			} else {
				f.events = append(f.events, "encode-writer")
			}
			return f.w.Host.Sink(inner, "Write", "2001010E", value)
		},
		HtmlEncodeTo: func(value legacy.Text, writer *LinkDesktopHtmlTextWriter) error {
			if writer != f.w {
				t.Fatal("encoding target is not this writer")
			}
			f.events = append(f.events, "html-encode")
			return writer.WriteText(value)
		},
		IsUncSharePath: func(value legacy.Text) (bool, error) { f.events = append(f.events, "unc"); return false, nil },
		UrlPathEncode:  func(value legacy.Text) (legacy.Text, error) { f.events = append(f.events, "url"); return value, nil },
		CssStartsWith: func(value, prefix legacy.Text) (bool, error) {
			f.events = append(f.events, "css-start")
			return linkDesktopHtmlWriterStartsOrdinal(value, prefix), nil
		},
		CssEndsWith: func(value legacy.Text, suffix uint16) (bool, error) {
			f.events = append(f.events, "css-end")
			return len(value) > 0 && value[len(value)-1] == suffix, nil
		},
		Trim: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "trim")
			return desktopHtmlWriterIncrementText(strings.Trim(value.String(), " ")), nil
		},
		InvariantCharToString: func(value uint16) (legacy.Text, error) {
			f.events = append(f.events, "char-invariant")
			return legacy.Text{value}, nil
		},
		Resource: func(key string) (legacy.Text, error) {
			f.events = append(f.events, "resource:"+key)
			return desktopHtmlWriterIncrementText("localized"), nil
		},
	}
	var err error
	f.w, err = NewLinkDesktopHtmlTextWriter(host, "inner", desktopHtmlWriterIncrementText("\t"), descendant)
	if err != nil {
		t.Fatal(err)
	}
	f.events = nil
	return f
}
func desktopHtmlWriterIncrementOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopHtmlWriterIncrementOutput(t *testing.T, f *desktopHtmlWriterIncrementFixture, want string) {
	t.Helper()
	if f.output.String() != want {
		t.Fatalf("output=%q want=%q", f.output.String(), want)
	}
}
func desktopHtmlWriterIncrementException(t *testing.T, err error, kind, parameter string) {
	t.Helper()
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != kind || e.Parameter != parameter {
		t.Fatalf("exception=%#v want=%s/%s", err, kind, parameter)
	}
}
func desktopHtmlWriterIncrementCount(events []string, name string) int {
	n := 0
	for _, event := range events {
		if event == name {
			n++
		}
	}
	return n
}

func TestDesktopHtmlWriterIncrementConstructorState(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	w := f.w
	if w.inner != "inner" || w.httpWriter != nil || !w.isDescendant || w.tabsPending || w.Indent() != 0 || w.TagName() != nil || w.TagKey() != 0 || w.tagIndex != 0 || w.attrList != nil || w.styleList != nil || w.endTags != nil {
		t.Fatalf("ctor state=%#v", w)
	}
	w.SetIndent(-7)
	if w.Indent() != 0 {
		t.Fatal("negative indent not clamped")
	}
	w.SetIndent(4)
	if w.Indent() != 4 {
		t.Fatal("positive indent lost")
	}
}
func TestDesktopHtmlWriterIncrementConstructorPendingNotPlainWriter(t *testing.T) {
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{}, "unknown", nil, false)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || w.InnerWriter() != "unknown" {
		t.Fatalf("constructor=%#v/%v", w, err)
	}
}
func TestDesktopHtmlWriterIncrementInnerWriterCache(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.SetInnerWriter("http"))
	f.w.Host.AsHttpWriter = func(any) (any, error) { t.Fatal("encoding reclassified cached writer"); return nil, nil }
	desktopHtmlWriterIncrementOK(t, f.w.WriteEncodedAttribute(desktopHtmlWriterIncrementText("x"), desktopHtmlWriterIncrementText("v"), true))
	if f.calls[len(f.calls)-2].inner != "cached-http" || desktopHtmlWriterIncrementCount(f.events, "encode-internal") != 1 {
		t.Fatalf("cache not used: %#v", f.calls)
	}
	fail := errors.New("classification adapter")
	f.w.Host.AsHttpWriter = func(any) (any, error) { return nil, fail }
	if !errors.Is(f.w.SetInnerWriter("other"), fail) || f.w.inner != "other" || f.w.httpWriter != "cached-http" {
		t.Fatal("failed prerequisite rolled back inner or silently cleared cache")
	}
	f.w.Host.AsHttpWriter = func(any) (any, error) { return nil, nil }
	desktopHtmlWriterIncrementOK(t, f.w.SetInnerWriter("plain"))
	if f.w.httpWriter != nil {
		t.Fatal("plain setter retained stale cache")
	}
}
func TestDesktopHtmlWriterIncrementLiteralTables(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	if len(linkDesktopHtmlWriterTags) != 97 || len(linkDesktopHtmlWriterAttributes) != 54 || len(linkDesktopHtmlWriterStyles) != 43 {
		t.Fatal("table sizes")
	}
	for _, pair := range []struct {
		key, kind int32
		name      string
	}{{0, 2, ""}, {13, 2, "br"}, {53, 0, "li"}, {65, 0, "p"}, {66, 2, "param"}, {84, 0, "td"}, {85, 0, "textarea"}, {95, 1, "wbr"}} {
		if got := linkDesktopHtmlWriterTags[pair.key]; got.name != pair.name || got.kind != pair.kind {
			t.Fatalf("original tag%d=%#v", pair.key, got)
		}
	}
	for _, key := range []int32{3, 16, 30, 48} {
		if !linkDesktopHtmlWriterAttributes[key].isURL || !linkDesktopHtmlWriterAttributes[key].encode {
			t.Fatalf("URL attr%d", key)
		}
	}
	if f.w.GetAttributeName(45).String() != "_designerRegion" || linkDesktopHtmlWriterAttributes[31].encode || linkDesktopHtmlWriterStyles[7].encode != true {
		t.Fatal("literal flags/names")
	}
	for i, item := range linkDesktopHtmlWriterTags {
		key, err := f.w.GetTagKey(desktopHtmlWriterIncrementText(strings.ToUpper(item.name)))
		desktopHtmlWriterIncrementOK(t, err)
		if key != int32(i) {
			t.Fatalf("tag lookup%d=%d", i, key)
		}
	}
	for i, item := range linkDesktopHtmlWriterAttributes {
		key, err := f.w.GetAttributeKey(desktopHtmlWriterIncrementText(strings.ToUpper(item.name)))
		desktopHtmlWriterIncrementOK(t, err)
		if key != int32(i) {
			t.Fatalf("attribute lookup%d=%d", i, key)
		}
	}
	for i, item := range linkDesktopHtmlWriterStyles {
		key, err := f.w.GetStyleKey(desktopHtmlWriterIncrementText(strings.ToUpper(item.name)))
		desktopHtmlWriterIncrementOK(t, err)
		if key != int32(i) {
			t.Fatalf("style lookup%d=%d", i, key)
		}
	}
}
func TestDesktopHtmlWriterIncrementLookupNullEmptyAndInvalid(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Host.LowerInvariant = nil
	for _, name := range []legacy.Text{nil, {}} {
		key, err := f.w.GetTagKey(name)
		desktopHtmlWriterIncrementOK(t, err)
		if key != 0 {
			t.Fatal(key)
		}
		key, err = f.w.GetAttributeKey(name)
		desktopHtmlWriterIncrementOK(t, err)
		if key != -1 {
			t.Fatal(key)
		}
		key, err = f.w.GetStyleKey(name)
		desktopHtmlWriterIncrementOK(t, err)
		if key != -1 {
			t.Fatal(key)
		}
	}
	if _, err := f.w.GetTagKey(desktopHtmlWriterIncrementText("x")); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	for _, key := range []int32{-1, 999} {
		for _, name := range []legacy.Text{f.w.GetTagName(key), f.w.GetAttributeName(key), f.w.GetStyleName(key)} {
			if name == nil || len(name) != 0 {
				t.Fatalf("invalid name must be empty not null: %#v", name)
			}
		}
	}
}
func TestDesktopHtmlWriterIncrementSetTagKeyPartialCommit(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.SetTagKey(1))
	desktopHtmlWriterIncrementException(t, f.w.SetTagKey(97), "ArgumentOutOfRangeException", "value")
	if f.w.tagIndex != 97 || f.w.tagKey != 1 || f.w.tagName.String() != "a" {
		t.Fatal("invalid setter rolled back index or advanced other fields")
	}
	desktopHtmlWriterIncrementOK(t, f.w.SetTagKey(0))
	if f.w.tagIndex != 0 || f.w.tagKey != 0 || f.w.tagName.String() != "a" {
		t.Fatal("unknown key erased previous name")
	}
}
func TestDesktopHtmlWriterIncrementSetTagNameVirtualFailureAndInvalidKey(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.SetTagKey(1))
	fail := errors.New("tag lookup")
	f.w.Overrides.GetTagKey = func(w *LinkDesktopHtmlTextWriter, value legacy.Text) (int32, error) {
		if w.TagName().String() != "new" || value.String() != "new" {
			t.Fatal("name not committed before virtual lookup")
		}
		return 0, fail
	}
	if !errors.Is(f.w.SetTagName(desktopHtmlWriterIncrementText("new")), fail) || f.w.tagIndex != 1 || f.w.tagKey != 1 || f.w.tagName.String() != "new" {
		t.Fatal("setter failure state")
	}
	f.w.Overrides.GetTagKey = func(*LinkDesktopHtmlTextWriter, legacy.Text) (int32, error) { return -99, nil }
	desktopHtmlWriterIncrementOK(t, f.w.SetTagName(nil))
	if f.w.tagIndex != -99 || f.w.tagKey != -99 || f.w.tagName != nil {
		t.Fatal("virtual key normalized unexpectedly")
	}
}
func TestDesktopHtmlWriterIncrementNamedAttributeDispatch(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Overrides.EncodeAttributeValue = func(w *LinkDesktopHtmlTextWriter, key int32, value legacy.Text) (legacy.Text, error) {
		f.events = append(f.events, "virtual-encode")
		if key != 16 {
			t.Fatal(key)
		}
		return desktopHtmlWriterIncrementText("encoded"), nil
	}
	f.w.Overrides.AddAttribute = func(w *LinkDesktopHtmlTextWriter, name, value legacy.Text, key int32) error {
		f.events = append(f.events, "virtual-add")
		return w.BaseAddNamedAttribute(name, value, key)
	}
	desktopHtmlWriterIncrementOK(t, f.w.AddNamedAttribute(desktopHtmlWriterIncrementText("HREF"), desktopHtmlWriterIncrementText("raw")))
	if !reflect.DeepEqual(f.events, []string{"lower", "virtual-encode", "virtual-add"}) {
		t.Fatal(f.events)
	}
	slot := f.w.attrList[0]
	if slot.name.String() != "HREF" || slot.value.String() != "encoded" || slot.encode || slot.isURL || slot.key != 16 {
		t.Fatalf("named flags=%#v", slot)
	}
	f.events = nil
	desktopHtmlWriterIncrementOK(t, f.w.AddNamedEncodedAttribute(desktopHtmlWriterIncrementText("href"), desktopHtmlWriterIncrementText("v"), true))
	if !reflect.DeepEqual(f.events, []string{"encode-value", "lower", "virtual-add"}) {
		t.Fatal("explicit path unexpectedly virtual encoded", f.events)
	}
}
func TestDesktopHtmlWriterIncrementAttributeEncodeBranches(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Host.HtmlAttributeEncode = nil
	value := desktopHtmlWriterIncrementText("v")
	if got, err := f.w.EncodeAttributeValue(nil, true); got != nil || err != nil {
		t.Fatal(got, err)
	}
	if got, err := f.w.BaseEncodeAttributeValue(17, value); !reflect.DeepEqual(got, value) || err != nil {
		t.Fatal(got, err)
	}
	if _, err := f.w.BaseEncodeAttributeValue(-1, value); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopHtmlWriterIncrementEnumAttributeSkipsVirtualAndInvalid(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Overrides.AddAttribute = func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) error {
		t.Fatal("enum queue called virtual named add")
		return nil
	}
	f.w.Overrides.EncodeAttributeValue = func(*LinkDesktopHtmlTextWriter, int32, legacy.Text) (legacy.Text, error) {
		t.Fatal("enum queued value preencoded")
		return nil, nil
	}
	for _, key := range []int32{-1, 54} {
		desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(key, nil))
		desktopHtmlWriterIncrementOK(t, f.w.AddEncodedAttribute(key, nil, true))
	}
	if f.w.attrList != nil || len(f.events) != 0 {
		t.Fatal("invalid enum side effect")
	}
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(16, nil))
	desktopHtmlWriterIncrementOK(t, f.w.AddEncodedAttribute(16, legacy.Text{}, false))
	if f.w.attrCount != 2 || !f.w.attrList[0].encode || !f.w.attrList[0].isURL || f.w.attrList[1].encode || !f.w.attrList[1].isURL {
		t.Fatal("enum flags")
	}
}
func TestDesktopHtmlWriterIncrementAttributeQueueGrowthAndDuplicates(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	for i := 0; i < 41; i++ {
		desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, desktopHtmlWriterIncrementText("same")))
	}
	if f.w.attrCount != 41 || len(f.w.attrList) != 80 {
		t.Fatal(f.w.attrCount, len(f.w.attrList))
	}
	for i := 0; i < 41; i++ {
		if f.w.attrList[i].name.String() != "id" {
			t.Fatal("queue deduplicated")
		}
	}
}
func TestDesktopHtmlWriterIncrementStyleTwentiethBoundaryOriginalError(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	for i := 0; i < 20; i++ {
		desktopHtmlWriterIncrementOK(t, f.w.AddStyleAttribute(7, desktopHtmlWriterIncrementText("font")))
	}
	f.events = nil
	desktopHtmlWriterIncrementException(t, f.w.AddStyleAttribute(7, desktopHtmlWriterIncrementText("21st")), "IndexOutOfRangeException", "")
	if f.w.styleCount != 20 || len(f.w.styleList) != 20 || !reflect.DeepEqual(f.events, []string{"encode-value"}) {
		t.Fatal("style boundary grew or skipped encoding", f.events)
	}
}
func TestDesktopHtmlWriterIncrementStyleFailureAllocatesBeforeEncode(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	fail := errors.New("encode")
	f.w.Host.HtmlAttributeEncode = func(value legacy.Text) (legacy.Text, error) {
		if value != nil {
			t.Fatal("null style bypassed raw helper")
		}
		return nil, fail
	}
	if !errors.Is(f.w.AddStyleAttribute(999, nil), fail) || f.w.styleList == nil || len(f.w.styleList) != 20 || f.w.styleCount != 0 {
		t.Fatal("style allocation/failure state")
	}
}
func TestDesktopHtmlWriterIncrementStyleDispatchAndInvalidName(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Overrides.AddStyleAttribute = func(w *LinkDesktopHtmlTextWriter, name, value legacy.Text, key int32) error {
		if key != 999 || name == nil || len(name) != 0 {
			t.Fatal("invalid style not forwarded as empty")
		}
		return w.BaseAddStyleAttribute(name, value, key)
	}
	desktopHtmlWriterIncrementOK(t, f.w.AddStyleAttribute(999, desktopHtmlWriterIncrementText("v")))
	if f.w.styleList[0].key != 999 || desktopHtmlWriterIncrementCount(f.events, "encode-value") != 1 {
		t.Fatal("unknown style not encoded")
	}
}
func TestDesktopHtmlWriterIncrementAllExactWriterOverloads(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	object := &struct{ value int }{4}
	array := []any{object}
	cases := []struct {
		sig  string
		args []any
	}{
		{"2001010E", []any{legacy.Text{0xd800, 0}}}, {"20010102", []any{true}}, {"20010103", []any{uint16(0xdc00)}},
		{"2001011D03", []any{[]uint16{1, 2}}}, {"2003011D030808", []any{[]uint16{1, 2}, int32(1), int32(1)}},
		{"2001010D", []any{float64(1)}}, {"2001010C", []any{float32(1)}}, {"20010108", []any{int32(1)}}, {"2001010A", []any{int64(1)}},
		{"2001011C", []any{object}}, {"2002010E1C", []any{legacy.Text{}, object}},
		{"2003010E1C1C", []any{legacy.Text{}, object, object}}, {"2002010E1D1C", []any{legacy.Text{}, array}},
	}
	for _, method := range []string{"Write", "WriteLine"} {
		for _, c := range cases {
			f.w.tabsPending = false
			desktopHtmlWriterIncrementOK(t, f.w.WriteOverload(method, c.sig, c.args...))
			got := f.calls[len(f.calls)-1]
			if got.method != method || got.signature != c.sig || !reflect.DeepEqual(got.args, c.args) || f.w.tabsPending != (method == "WriteLine") {
				t.Fatalf("overload=%#v", got)
			}
		}
	}
	desktopHtmlWriterIncrementOK(t, f.w.WriteOverload("WriteLine", "20010109", uint32(42)))
	if f.calls[len(f.calls)-1].signature != "20010109" {
		t.Fatal("uint line overload lost")
	}
}
func TestDesktopHtmlWriterIncrementOutputTabsFailureAndFreshFields(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.SetIndent(3)
	f.w.tabsPending = true
	fail := errors.New("second tab")
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if len(f.calls) == 2 {
			return fail
		}
		return nil
	}
	if !errors.Is(f.w.BaseOutputTabs(), fail) || !f.w.tabsPending {
		t.Fatal("tab failure cleared pending")
	}
	desktopHtmlWriterIncrementOutput(t, f, "\t")
	f.calls = nil
	f.output = legacy.Text{}
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if len(f.calls) == 1 {
			f.w.SetIndent(2)
			f.w.tabString = desktopHtmlWriterIncrementText("X")
			f.w.inner = "fresh"
		}
		return nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.BaseOutputTabs())
	desktopHtmlWriterIncrementOutput(t, f, "\tX")
	if f.calls[1].inner != "fresh" || f.w.tabsPending {
		t.Fatal("tabs snapshot or pending not cleared")
	}
}
func TestDesktopHtmlWriterIncrementWriteLineNoArgsDoesNotIndent(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.SetIndent(2)
	f.w.tabsPending = true
	f.w.Overrides.OutputTabs = func(*LinkDesktopHtmlTextWriter) error { t.Fatal("parameterless WriteLine emitted tabs"); return nil }
	desktopHtmlWriterIncrementOK(t, f.w.WriteLine())
	desktopHtmlWriterIncrementOutput(t, f, "\r\n")
	if !f.w.tabsPending || len(f.calls) != 1 || f.calls[0].signature != "200001" {
		t.Fatal("line semantics")
	}
}
func TestDesktopHtmlWriterIncrementWriteLineFailureDoesNotCommitPending(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	fail := errors.New("line")
	f.sinkHook = func(desktopHtmlWriterIncrementCall) error { return fail }
	if !errors.Is(f.w.WriteLineText(nil), fail) || f.w.tabsPending {
		t.Fatal("failed line set pending")
	}
	f.w.tabsPending = true
	f.w.SetIndent(1)
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if call.method == "WriteLine" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.w.WriteLineText(nil), fail) || f.w.tabsPending {
		t.Fatal("successful tabs should remain cleared on failed line")
	}
	desktopHtmlWriterIncrementOutput(t, f, "\t")
}
func TestDesktopHtmlWriterIncrementWriteAndOutputTabsVirtualDispatch(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.tabsPending = true
	f.w.Overrides.OutputTabs = func(w *LinkDesktopHtmlTextWriter) error {
		f.events = append(f.events, "virtual-tabs")
		w.inner = "changed"
		return nil
	}
	f.w.Overrides.Write = func(w *LinkDesktopHtmlTextWriter, method, sig string, args ...any) error {
		f.events = append(f.events, "virtual-write")
		return w.BaseWriteOverload(method, sig, args...)
	}
	desktopHtmlWriterIncrementOK(t, f.w.WriteText(desktopHtmlWriterIncrementText("x")))
	if !reflect.DeepEqual(f.events, []string{"virtual-write", "virtual-tabs", "Write:2001010E"}) || f.calls[0].inner != "changed" || !f.w.tabsPending {
		t.Fatal(f.events)
	}
}
func TestDesktopHtmlWriterIncrementBeginEndTagExactPrefix(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.tabsPending = true
	f.w.SetIndent(1)
	desktopHtmlWriterIncrementOK(t, f.w.WriteBeginTag(desktopHtmlWriterIncrementText("x")))
	desktopHtmlWriterIncrementOK(t, f.w.WriteEndTag(desktopHtmlWriterIncrementText("y")))
	desktopHtmlWriterIncrementOutput(t, f, "\t<x</y>")
	want := []string{"2001010E", "20010103", "2001010E", "20010103", "20010103", "2001010E", "20010103"}
	got := []string{}
	for _, call := range f.calls {
		got = append(got, call.signature)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}
func TestDesktopHtmlWriterIncrementAttributeNullEmptyDefaultRaw(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.tabsPending = true
	f.w.SetIndent(2)
	f.w.Host.HtmlAttributeEncodeTo = nil
	desktopHtmlWriterIncrementOK(t, f.w.WriteAttribute(desktopHtmlWriterIncrementText("flag"), nil))
	desktopHtmlWriterIncrementOK(t, f.w.WriteAttribute(desktopHtmlWriterIncrementText("empty"), legacy.Text{}))
	desktopHtmlWriterIncrementOK(t, f.w.WriteAttribute(desktopHtmlWriterIncrementText("raw"), desktopHtmlWriterIncrementText("\"&")))
	desktopHtmlWriterIncrementOutput(t, f, " flag empty=\"\" raw=\"\"&\"")
	if !f.w.tabsPending || f.w.attrList != nil {
		t.Fatal("WriteAttribute indented or queued")
	}
}
func TestDesktopHtmlWriterIncrementAttributeEncoderFailureKeepsPrefix(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	fail := errors.New("encoder")
	f.w.Host.HtmlAttributeEncodeTo = func(legacy.Text, any, bool) error { return fail }
	if !errors.Is(f.w.WriteEncodedAttribute(desktopHtmlWriterIncrementText("x"), desktopHtmlWriterIncrementText("v"), true), fail) {
		t.Fatal("encoder error lost")
	}
	desktopHtmlWriterIncrementOutput(t, f, " x=\"")
}
func TestDesktopHtmlWriterIncrementEncodedTextUTF16AndNBSP(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	parts := []legacy.Text{}
	f.w.Host.HtmlEncodeTo = func(value legacy.Text, w *LinkDesktopHtmlTextWriter) error {
		parts = append(parts, append(legacy.Text{}, value...))
		return w.WriteText(value)
	}
	text := legacy.Text{160, 'A', 0xd800, 160, 160, 0xdc00}
	desktopHtmlWriterIncrementOK(t, f.w.WriteEncodedText(text))
	if !reflect.DeepEqual(parts, []legacy.Text{{'A', 0xd800}, {0xdc00}}) {
		t.Fatalf("segments=%#v", parts)
	}
	want := append(desktopHtmlWriterIncrementText("&nbsp;A"), 0xd800)
	want = append(want, desktopHtmlWriterIncrementText("&nbsp;&nbsp;")...)
	want = append(want, 0xdc00)
	if !reflect.DeepEqual(f.output, want) {
		t.Fatalf("UTF16 output=%#v", f.output)
	}
}
func TestDesktopHtmlWriterIncrementEncodedTextNullEmptyAndNBSPOnly(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Host.HtmlEncodeTo = nil
	desktopHtmlWriterIncrementException(t, f.w.WriteEncodedText(nil), "ArgumentNullException", "text")
	desktopHtmlWriterIncrementOK(t, f.w.WriteEncodedText(legacy.Text{}))
	desktopHtmlWriterIncrementOK(t, f.w.WriteEncodedText(legacy.Text{160}))
	desktopHtmlWriterIncrementOutput(t, f, "&nbsp;")
}
func TestDesktopHtmlWriterIncrementFilterOrderAndFailureCompression(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	for _, name := range []string{"drop", "keep", "fail"} {
		desktopHtmlWriterIncrementOK(t, f.w.AddNamedStyleAttribute(desktopHtmlWriterIncrementText(name), nil))
	}
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, nil))
	fail := errors.New("style filter")
	seen := []string{}
	f.w.Overrides.OnStyleAttributeRender = func(w *LinkDesktopHtmlTextWriter, name, value legacy.Text, key int32) (bool, error) {
		seen = append(seen, name.String())
		if name.String() == "fail" {
			return false, fail
		}
		return name.String() == "keep", nil
	}
	f.w.Overrides.OnAttributeRender = func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) (bool, error) {
		t.Fatal("attributes filtered after failing styles")
		return true, nil
	}
	if !errors.Is(f.w.BaseFilterAttributes(), fail) || f.w.styleCount != 3 || f.w.styleList[0].name.String() != "keep" || f.w.attrCount != 1 || !reflect.DeepEqual(seen, []string{"drop", "keep", "fail"}) {
		t.Fatal("partial compression state", seen)
	}
}
func TestDesktopHtmlWriterIncrementFilterFreshCounts(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, nil))
	seen := []int32{}
	f.w.Overrides.OnAttributeRender = func(w *LinkDesktopHtmlTextWriter, name, value legacy.Text, key int32) (bool, error) {
		seen = append(seen, key)
		if len(seen) == 1 {
			desktopHtmlWriterIncrementOK(t, w.AddAttribute(34, nil))
			return false, nil
		}
		return true, nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.BaseFilterAttributes())
	if !reflect.DeepEqual(seen, []int32{17, 34}) || f.w.attrCount != 1 || f.w.attrList[0].key != 34 {
		t.Fatal("filter snapshotted count", seen)
	}
}
func TestDesktopHtmlWriterIncrementRenderTagKindsOriginal(t *testing.T) {
	for _, c := range []struct {
		key            int32
		want           string
		indent, inline int32
	}{{1, "<a></a>", 0, 0}, {13, "<br>\r\n\r\n</br>", 0, 0}, {47, "<input />", 0, 0}, {65, "<p></p>", 0, 0}, {66, "<param>\r\n\r\n</param>", 0, 0}, {85, "<textarea></textarea>", 0, 0}} {
		f := desktopHtmlWriterIncrementNew(t, false)
		desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(c.key))
		desktopHtmlWriterIncrementOK(t, f.w.RenderEndTag())
		desktopHtmlWriterIncrementOutput(t, f, c.want)
		if f.w.Indent() != c.indent || f.w.inlineCount != c.inline || f.w.endTagCount != 0 {
			t.Fatal("end state")
		}
	}
}
func TestDesktopHtmlWriterIncrementRenderUnknownKeepsCaseAndVirtualKey(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	var key int32
	f.w.Overrides.RenderBeginTag = func(w *LinkDesktopHtmlTextWriter, value int32) error { key = value; return w.BaseRenderBeginTag(value) }
	desktopHtmlWriterIncrementOK(t, f.w.RenderNamedBeginTag(desktopHtmlWriterIncrementText("CUSTOM")))
	desktopHtmlWriterIncrementOK(t, f.w.RenderEndTag())
	desktopHtmlWriterIncrementOutput(t, f, "<CUSTOM>\r\n\r\n</CUSTOM>")
	if key != 0 || desktopHtmlWriterIncrementCount(f.events, "char-invariant") != 1 {
		t.Fatal("unknown closing not built")
	}
}
func TestDesktopHtmlWriterIncrementRenderDuplicatesAndStyleLastWins(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, desktopHtmlWriterIncrementText("a")))
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, nil))
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(31, desktopHtmlWriterIncrementText("first;")))
	desktopHtmlWriterIncrementOK(t, f.w.AddStyleAttribute(6, desktopHtmlWriterIncrementText("red")))
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(31, desktopHtmlWriterIncrementText("last;")))
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(76))
	desktopHtmlWriterIncrementOutput(t, f, "<span id=\"a\" id style=\"color:red;last;\">")
	if f.w.attrCount != 0 || f.w.styleCount != 0 || f.w.endTagCount != 1 || f.w.attrList[0].value.String() != "a" {
		t.Fatal("queue count reset/slots retained")
	}
}
func TestDesktopHtmlWriterIncrementRenderStyleLastNullErasesEarlier(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(31, desktopHtmlWriterIncrementText("x")))
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(31, nil))
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(47))
	desktopHtmlWriterIncrementOutput(t, f, "<input />")
	g := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, g.w.AddAttribute(31, legacy.Text{}))
	desktopHtmlWriterIncrementOK(t, g.w.RenderBeginTag(47))
	desktopHtmlWriterIncrementOutput(t, g, "<input style=\"\" />")
}
func TestDesktopHtmlWriterIncrementRenderURLOrdinalAndNamedFlags(t *testing.T) {
	cases := []struct {
		key   int32
		value string
		urls  int
	}{{16, "javascript:go()", 0}, {16, "Javascript:go()", 1}, {30, "javascript:go()", 1}, {16, " javascript:go()", 1}}
	for _, c := range cases {
		f := desktopHtmlWriterIncrementNew(t, false)
		desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(c.key, desktopHtmlWriterIncrementText(c.value)))
		desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(1))
		if desktopHtmlWriterIncrementCount(f.events, "url") != c.urls || desktopHtmlWriterIncrementCount(f.events, "encode-writer") != 1 {
			t.Fatal(c, f.events)
		}
	}
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.AddNamedAttribute(desktopHtmlWriterIncrementText("href"), desktopHtmlWriterIncrementText("x y")))
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(1))
	if desktopHtmlWriterIncrementCount(f.events, "encode-value") != 1 || desktopHtmlWriterIncrementCount(f.events, "url") != 0 || desktopHtmlWriterIncrementCount(f.events, "encode-writer") != 0 {
		t.Fatal("named URL double processed", f.events)
	}
}
func TestDesktopHtmlWriterIncrementEncodeURLUncShortCircuit(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	value := legacy.Text{92, 92, 0xd800}
	f.w.Host.IsUncSharePath = func(got legacy.Text) (bool, error) {
		if !reflect.DeepEqual(got, value) {
			t.Fatal(got)
		}
		return true, nil
	}
	f.w.Host.UrlPathEncode = nil
	got, err := f.w.EncodeURL(value)
	desktopHtmlWriterIncrementOK(t, err)
	if !reflect.DeepEqual(got, value) {
		t.Fatal("UNC changed")
	}
}
func TestDesktopHtmlWriterIncrementRenderSuppressedStillCallsAllHooks(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	order := []string{}
	f.w.Overrides.OnTagRender = func(*LinkDesktopHtmlTextWriter, legacy.Text, int32) (bool, error) {
		order = append(order, "tag")
		return false, nil
	}
	f.w.Overrides.FilterAttributes = func(*LinkDesktopHtmlTextWriter) error { order = append(order, "filter"); return nil }
	f.w.Overrides.RenderBeforeTag = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		order = append(order, "before-tag")
		return legacy.Text{}, nil
	}
	f.w.Overrides.RenderBeforeContent = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		order = append(order, "before-content")
		return desktopHtmlWriterIncrementText("B"), nil
	}
	f.w.Overrides.RenderAfterTag = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		order = append(order, "after-tag")
		return desktopHtmlWriterIncrementText("T"), nil
	}
	f.w.Overrides.RenderAfterContent = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		order = append(order, "after-content")
		return desktopHtmlWriterIncrementText("C"), nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(1))
	if !reflect.DeepEqual(order, []string{"tag", "filter", "before-tag", "before-content", "after-tag", "after-content"}) || f.w.inlineCount != 0 || f.w.endTags[0].text.String() != "CT" {
		t.Fatal(order)
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderEndTag())
	desktopHtmlWriterIncrementOutput(t, f, "BCT")
	if f.w.inlineCount != -1 || f.calls[0].args[0].(legacy.Text) == nil || len(f.calls[0].args[0].(legacy.Text)) != 0 {
		t.Fatal("nonnull empty before tag not written")
	}
}
func TestDesktopHtmlWriterIncrementBaseStillCallsBeforeContent(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Overrides.OnTagRender = func(*LinkDesktopHtmlTextWriter, legacy.Text, int32) (bool, error) {
		t.Fatal("base invoked descendant tag filter")
		return false, nil
	}
	f.w.Overrides.RenderAfterTag = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		t.Fatal("base invoked after tag")
		return nil, nil
	}
	f.w.Overrides.RenderBeforeContent = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) { return desktopHtmlWriterIncrementText("B"), nil }
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(47))
	desktopHtmlWriterIncrementOutput(t, f, "<input />B")
}
func TestDesktopHtmlWriterIncrementRenderFreshTagInfoCachedKind(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	f.w.Overrides.RenderBeforeTag = func(w *LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		desktopHtmlWriterIncrementOK(t, w.SetTagKey(47))
		return nil, nil
	}
	f.w.Overrides.RenderBeforeContent = func(w *LinkDesktopHtmlTextWriter) (legacy.Text, error) {
		desktopHtmlWriterIncrementOK(t, w.SetTagKey(25))
		return nil, nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(1))
	desktopHtmlWriterIncrementOutput(t, f, "<input />")
	if f.w.endTags[0].key != 25 || f.w.endTags[0].text != nil || f.w.indentLevel != 0 {
		t.Fatal("tag info not cached or stack key not fresh")
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderEndTag())
}
func TestDesktopHtmlWriterIncrementRenderFailureRetainsQueuesAndPrefix(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(34, desktopHtmlWriterIncrementText("value")))
	fail := errors.New("encoder")
	f.w.Host.HtmlAttributeEncodeTo = func(legacy.Text, any, bool) error { return fail }
	if !errors.Is(f.w.RenderBeginTag(76), fail) || f.w.attrCount != 1 || f.w.endTagCount != 0 || f.w.inlineCount != 0 {
		t.Fatal("render failure cleaned up")
	}
	desktopHtmlWriterIncrementOutput(t, f, "<span title=\"")
}
func TestDesktopHtmlWriterIncrementRenderLateFailureKeepsIndent(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, nil))
	fail := errors.New("after")
	f.w.Overrides.RenderAfterContent = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) { return nil, fail }
	if !errors.Is(f.w.RenderBeginTag(25), fail) || f.w.indentLevel != 1 || !f.w.tabsPending || f.w.endTagCount != 0 || f.w.attrCount != 1 {
		t.Fatal("late render failure rollback")
	}
	desktopHtmlWriterIncrementOutput(t, f, "<div id>\r\n")
}
func TestDesktopHtmlWriterIncrementUnknownClosingNameCapturedBeforeCulture(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Host.InvariantCharToString = func(uint16) (legacy.Text, error) {
		f.w.tagName = desktopHtmlWriterIncrementText("changed")
		return desktopHtmlWriterIncrementText(">"), nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderNamedBeginTag(desktopHtmlWriterIncrementText("unknown")))
	if f.w.endTags[0].text.String() != "</unknown>" {
		t.Fatal("closing name read after char provider")
	}
}
func TestDesktopHtmlWriterIncrementAfterEmptySelfClosingNeedsEndOutput(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, true)
	f.w.Overrides.RenderAfterTag = func(*LinkDesktopHtmlTextWriter) (legacy.Text, error) { return legacy.Text{}, nil }
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(47))
	if f.w.endTags[0].text == nil {
		t.Fatal("empty after text became null")
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderEndTag())
	desktopHtmlWriterIncrementOutput(t, f, "<input />\r\n")
	if len(f.calls) != 5 || f.calls[4].signature != "2001010E" {
		t.Fatal("empty end text not written", f.calls)
	}
}
func TestDesktopHtmlWriterIncrementStackGrowthAndUnbalancedResource(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	for i := 0; i < 33; i++ {
		desktopHtmlWriterIncrementOK(t, f.w.SetTagKey(1))
		desktopHtmlWriterIncrementOK(t, f.w.PushEndTag(nil))
	}
	if f.w.endTagCount != 33 || len(f.w.endTags) != 64 {
		t.Fatal("stack growth")
	}
	for i := 0; i < 33; i++ {
		value, err := f.w.PopEndTag()
		desktopHtmlWriterIncrementOK(t, err)
		if value != nil {
			t.Fatal(value)
		}
	}
	_, err := f.w.PopEndTag()
	desktopHtmlWriterIncrementException(t, err, "InvalidOperationException", "")
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Message.String() != "localized" || e.Resource != "HTMLTextWriterUnbalancedPop" {
		t.Fatal("resource identity lost")
	}
	f.w.Host.Resource = nil
	if _, err := f.w.PopEndTag(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal("missing SR invented CLR error", err)
	}
}
func TestDesktopHtmlWriterIncrementPopFailureConsumesFrame(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.SetTagKey(1))
	desktopHtmlWriterIncrementOK(t, f.w.PushEndTag(desktopHtmlWriterIncrementText("end")))
	f.w.endTags[0].key = 99
	_, err := f.w.PopEndTag()
	desktopHtmlWriterIncrementException(t, err, "ArgumentOutOfRangeException", "value")
	if f.w.endTagCount != 0 || f.w.tagIndex != 99 || f.w.tagKey != 1 || f.w.endTags[0].text.String() != "end" {
		t.Fatal("pop rollback or frame clear")
	}
}
func TestDesktopHtmlWriterIncrementEndTagFailureConsumesAndMutates(t *testing.T) {
	for _, inline := range []bool{true, false} {
		f := desktopHtmlWriterIncrementNew(t, false)
		key := int32(25)
		if inline {
			key = 1
		}
		desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(key))
		beforeIndent := f.w.indentLevel
		fail := errors.New("end sink")
		f.sinkHook = func(desktopHtmlWriterIncrementCall) error { return fail }
		if !errors.Is(f.w.RenderEndTag(), fail) || f.w.endTagCount != 0 {
			t.Fatal("end frame rollback")
		}
		if inline {
			if f.w.inlineCount != 0 {
				t.Fatal("inline decrement rollback")
			}
		} else if f.w.indentLevel != beforeIndent {
			t.Fatal("failed WriteLine decremented indent")
		}
	}
}
func TestDesktopHtmlWriterIncrementCSSInvalidKeyPrefix(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementException(t, f.w.WriteCSSAttribute("css", 999, desktopHtmlWriterIncrementText("unknown"), nil), "IndexOutOfRangeException", "")
	desktopHtmlWriterIncrementOutput(t, f, "unknown:")
}
func TestDesktopHtmlWriterIncrementCSSURLWrapTrimDoesNotStripQuotes(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.WriteCSSURL("css", desktopHtmlWriterIncrementText("url( 'x y' )")))
	desktopHtmlWriterIncrementOutput(t, f, "url('x y')")
	if !reflect.DeepEqual(f.events, []string{"css-start", "css-end", "trim", "Write:2001010E", "url", "Write:2001010E", "Write:2001010E"}) {
		t.Fatal(f.events)
	}
	for _, call := range f.calls {
		if call.inner != "css" {
			t.Fatal("CSS writer not cached")
		}
	}
}
func TestDesktopHtmlWriterIncrementCSSURLFailurePreservesPrefix(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	fail := errors.New("path encode")
	f.w.Host.UrlPathEncode = func(legacy.Text) (legacy.Text, error) { return nil, fail }
	if !errors.Is(f.w.WriteCSSURL("css", nil), fail) {
		t.Fatal("url error")
	}
	desktopHtmlWriterIncrementOutput(t, f, "url(")
}
func TestDesktopHtmlWriterIncrementCSSStaticArgumentsCaptured(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	list := []linkDesktopHtmlWriterStyle{{name: desktopHtmlWriterIncrementText("one"), value: desktopHtmlWriterIncrementText("1"), key: -1}, {name: desktopHtmlWriterIncrementText("two"), value: desktopHtmlWriterIncrementText("2"), key: -1}}
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if len(f.calls) == 1 {
			f.w.inner = "new"
			f.w.styleCount = 99
			list[1].value = desktopHtmlWriterIncrementText("edited")
		}
		return nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.WriteCSSAttributes("captured", list, 2))
	desktopHtmlWriterIncrementOutput(t, f, "one:1;two:edited;")
	for _, call := range f.calls {
		if call.inner != "captured" {
			t.Fatal("CSS inner field refreshed inside static call")
		}
	}
}

func TestDesktopHtmlWriterIncrementStyleAboveLengthBranch(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.styleList = make([]linkDesktopHtmlWriterStyle, 20)
	f.w.styleList[0] = linkDesktopHtmlWriterStyle{name: desktopHtmlWriterIncrementText("retained"), key: -1}
	f.w.styleCount = 21
	desktopHtmlWriterIncrementOK(t, f.w.AddStyleAttribute(6, desktopHtmlWriterIncrementText("red")))
	if len(f.w.styleList) != 40 || f.w.styleCount != 22 || f.w.styleList[0].name.String() != "retained" || f.w.styleList[21].value.String() != "red" {
		t.Fatal("original greater-than expansion branch")
	}
}

func TestDesktopHtmlWriterIncrementRenderAttributeFreshLoopLocalCopy(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(17, desktopHtmlWriterIncrementText("old")))
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if len(call.args) == 1 {
			if name, ok := call.args[0].(legacy.Text); ok && name.String() == "id" {
				f.w.attrList[0].value = desktopHtmlWriterIncrementText("changed")
				desktopHtmlWriterIncrementOK(t, f.w.AddAttribute(34, desktopHtmlWriterIncrementText("new")))
			}
		}
		return nil
	}
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(76))
	desktopHtmlWriterIncrementOutput(t, f, "<span id=\"old\" title=\"new\">")
	if f.w.attrList[0].value.String() != "changed" || f.w.attrCount != 0 {
		t.Fatal("local attribute copy or fresh loop count lost")
	}
}

func TestDesktopHtmlWriterIncrementCSSUnknownNullRawWriterCall(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.Host.UrlPathEncode = nil
	desktopHtmlWriterIncrementOK(t, f.w.WriteCSSAttribute("css", -1, desktopHtmlWriterIncrementText("custom"), nil))
	desktopHtmlWriterIncrementOutput(t, f, "custom:;")
	if len(f.calls) != 4 || f.calls[2].signature != "2001010E" || f.calls[2].args[0].(legacy.Text) != nil {
		t.Fatal("unknown CSS null value suppressed or URL processed")
	}
}

func TestDesktopHtmlWriterIncrementEndTextFailureAfterIndentCommit(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	desktopHtmlWriterIncrementOK(t, f.w.RenderBeginTag(25))
	fail := errors.New("closing text sink")
	f.sinkHook = func(call desktopHtmlWriterIncrementCall) error {
		if len(call.args) == 1 {
			if value, ok := call.args[0].(legacy.Text); ok && value.String() == "</div>" {
				return fail
			}
		}
		return nil
	}
	if !errors.Is(f.w.RenderEndTag(), fail) || f.w.endTagCount != 0 || f.w.Indent() != 0 || f.w.tabsPending {
		t.Fatal("closing failure rolled back frame/indent or successful OutputTabs")
	}
	desktopHtmlWriterIncrementOutput(t, f, "<div>\r\n\r\n")
}

func TestDesktopHtmlWriterIncrementStandardControlOutputConcreteBinding(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	p := LinkDesktopHtmlTextWriterStandardOutput()
	desktopHtmlWriterIncrementOK(t, p.AddAttribute(f.w, 17, desktopHtmlWriterIncrementText("queued")))
	desktopHtmlWriterIncrementOK(t, p.AddNamedAttribute(f.w, desktopHtmlWriterIncrementText("custom"), nil, false))
	if f.w.attrCount != 2 {
		t.Fatal("concrete control queue missing")
	}
	desktopHtmlWriterIncrementOK(t, p.WriteBeginTag(f.w, desktopHtmlWriterIncrementText("x")))
	desktopHtmlWriterIncrementOK(t, p.WriteAttribute(f.w, desktopHtmlWriterIncrementText("flag"), nil))
	desktopHtmlWriterIncrementOK(t, p.WriteEncodedAttribute(f.w, desktopHtmlWriterIncrementText("v"), legacy.Text{}, true))
	desktopHtmlWriterIncrementOK(t, p.WriteChar(f.w, '>'))
	desktopHtmlWriterIncrementOK(t, p.HtmlEncode(legacy.Text{160}, f.w))
	desktopHtmlWriterIncrementOK(t, p.WriteEndTag(f.w, desktopHtmlWriterIncrementText("x")))
	desktopHtmlWriterIncrementOK(t, p.WriteLine(f.w))
	want := append(desktopHtmlWriterIncrementText("<x flag v=\"\">"), 160)
	want = append(want, desktopHtmlWriterIncrementText("</x>\r\n")...)
	if !reflect.DeepEqual(f.output, want) || desktopHtmlWriterIncrementCount(f.events, "html-encode") != 1 {
		t.Fatal("standard HtmlEncode was changed to NBSP splitting", f.output)
	}
}

func TestDesktopHtmlWriterIncrementStandardControlOutputRejectsUnboundTarget(t *testing.T) {
	p := LinkDesktopHtmlTextWriterStandardOutput()
	for _, writer := range []any{nil, "other", (*LinkDesktopHtmlTextWriter)(nil)} {
		if err := p.WriteLine(writer); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal("unbound target silently accepted", err)
		}
		if err := p.AddAttribute(writer, 17, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
	}
}

func TestDesktopHtmlWriterIncrementUnobservedOverloadRemainsPending(t *testing.T) {
	f := desktopHtmlWriterIncrementNew(t, false)
	f.w.tabsPending = true
	f.w.SetIndent(1)
	for _, pair := range [][2]string{{"Write", "20010109"}, {"Write", "200001"}, {"Flush", "200001"}, {"WriteLine", "decimal-unobserved"}} {
		if err := f.w.BaseWriteOverload(pair[0], pair[1]); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 0 || !f.w.tabsPending {
		t.Fatal("unobserved overload changed writer state")
	}
}
