package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These registry, casing and URL operations are synthetic trace adapters.
type desktopCssWriterIncrementBox struct{ value int32 }
type desktopCssWriterIncrementTable struct{ values map[string]any }
type desktopCssWriterIncrementCall struct {
	inner       any
	method, sig string
	args        []any
}
type desktopCssWriterIncrementFixture struct {
	r      *LinkDesktopCssStyleRegistry
	h      LinkDesktopCssTextWriterHost
	w      *LinkDesktopCssTextWriter
	events []string
	calls  []desktopCssWriterIncrementCall
	output legacy.Text
	hook   func(string) error
	fail   error
}

func desktopCssWriterIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopCssWriterIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopCssWriterIncrementNew(t *testing.T) *desktopCssWriterIncrementFixture {
	t.Helper()
	f := &desktopCssWriterIncrementFixture{fail: errors.New("synthetic CSS failure"), r: &LinkDesktopCssStyleRegistry{}}
	f.r.Host = LinkDesktopCssStyleRegistryHost{
		NewHashtable: func(capacity int32) (any, error) {
			if capacity != 43 {
				t.Fatal(capacity)
			}
			if err := f.step("new-table"); err != nil {
				return nil, err
			}
			return &desktopCssWriterIncrementTable{values: map[string]any{}}, nil
		},
		InvariantCulture: func() (any, error) { return "invariant", f.step("culture") },
		LowerWithCulture: func(v legacy.Text, p any) (legacy.Text, error) {
			if p != "invariant" {
				t.Fatal(p)
			}
			if err := f.step("lower"); err != nil {
				return nil, err
			}
			if v == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return desktopCssWriterIncrementText(strings.ToLower(v.String())), nil
		},
		BoxStyle: func(v int32) (any, error) {
			return desktopCssWriterIncrementBox{v}, f.step("box:" + strconv.FormatInt(int64(v), 10))
		},
		HashtableAdd: func(table, key, value any) error {
			if err := f.step("add"); err != nil {
				return err
			}
			if table == nil {
				return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			if key == nil {
				return errors.New("synthetic null key")
			}
			dict := table.(*desktopCssWriterIncrementTable).values
			k := key.(legacy.Text).String()
			if _, ok := dict[k]; ok {
				return errors.New("synthetic duplicate key")
			}
			dict[k] = value
			return nil
		},
		HashtableItem: func(table, key any) (any, error) {
			if err := f.step("item"); err != nil {
				return nil, err
			}
			if table == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return table.(*desktopCssWriterIncrementTable).values[key.(legacy.Text).String()], nil
		},
		UnboxStyle: func(value any) (int32, error) {
			if err := f.step("unbox"); err != nil {
				return 0, err
			}
			box, ok := value.(desktopCssWriterIncrementBox)
			if !ok {
				return 0, errors.New("synthetic wrong box")
			}
			return box.value, nil
		},
	}
	f.h = LinkDesktopCssTextWriterHost{
		TextWriterConstruct: func() error { return f.step("base-ctor") },
		Encoding:            func(inner any) (any, error) { return inner, f.step("encoding") },
		NewLine: func(inner any) (legacy.Text, error) {
			return desktopCssWriterIncrementText("NL:" + inner.(string)), f.step("newline")
		},
		Output: LinkDesktopHtmlTextWriterHost{
			Sink: func(inner any, method, sig string, args ...any) error {
				f.calls = append(f.calls, desktopCssWriterIncrementCall{inner, method, sig, args})
				if err := f.step("sink:" + method + ":" + sig); err != nil {
					return err
				}
				if inner == nil {
					return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
				}
				if len(args) == 1 && (method == "Write" || method == "WriteLine") {
					switch value := args[0].(type) {
					case legacy.Text:
						f.output = append(f.output, value...)
					case uint16:
						f.output = append(f.output, value)
					}
				}
				if method == "WriteLine" {
					f.output = append(f.output, desktopCssWriterIncrementText("<NL>")...)
				}
				return nil
			},
			CssStartsWith: func(v, prefix legacy.Text) (bool, error) {
				if err := f.step("starts"); err != nil {
					return false, err
				}
				return strings.HasPrefix(v.String(), prefix.String()), nil
			},
			CssEndsWith: func(v legacy.Text, suffix uint16) (bool, error) {
				if err := f.step("ends"); err != nil {
					return false, err
				}
				return len(v) > 0 && v[len(v)-1] == suffix, nil
			},
			Trim: func(v legacy.Text) (legacy.Text, error) {
				if err := f.step("trim"); err != nil {
					return nil, err
				}
				return desktopCssWriterIncrementText(strings.TrimSpace(v.String())), nil
			},
			UrlPathEncode: func(v legacy.Text) (legacy.Text, error) {
				if err := f.step("url-encode"); err != nil {
					return nil, err
				}
				if v == nil {
					return nil, nil
				}
				return desktopCssWriterIncrementText(strings.ReplaceAll(v.String(), " ", "%20")), nil
			},
		},
	}
	return f
}
func desktopCssWriterIncrementInitialized(t *testing.T) *desktopCssWriterIncrementFixture {
	t.Helper()
	f := desktopCssWriterIncrementNew(t)
	if err := InitializeLinkDesktopCssStyleRegistry(f.r); err != nil {
		t.Fatal(err)
	}
	w, err := NewLinkDesktopCssTextWriter(f.h, f.r, "old")
	if err != nil {
		t.Fatal(err)
	}
	f.w = w
	f.events = nil
	return f
}
func desktopCssWriterIncrementOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopCssWriterIncrementException(t *testing.T, err error, kind string) {
	t.Helper()
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != kind {
		t.Fatal(err, "want", kind)
	}
}
func desktopCssWriterIncrementHas(events []string, want string) bool {
	for _, s := range events {
		if s == want {
			return true
		}
	}
	return false
}
func TestDesktopCssWriterIncrementStatic43RegistryMatchesWriterTable(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	if len(f.r.Names) != 43 || len(f.r.Table.(*desktopCssWriterIncrementTable).values) != 43 {
		t.Fatal("table size")
	}
	for key, expected := range linkDesktopHtmlWriterStyles {
		info := f.r.Names[key]
		if info.Name.String() != expected.name || info.Encode != expected.encode || info.IsURL != expected.isURL {
			t.Fatal(key, info, expected)
		}
		actual, err := f.r.GetStyleKey(desktopCssWriterIncrementText(strings.ToUpper(expected.name)))
		if err != nil || actual != int32(key) {
			t.Fatal(actual, err, key)
		}
	}
}
func TestDesktopCssWriterIncrementInitFailureKeepsAssignedTables(t *testing.T) {
	f := desktopCssWriterIncrementNew(t)
	f.hook = func(s string) error {
		if s == "box:3" {
			return f.fail
		}
		return nil
	}
	if err := InitializeLinkDesktopCssStyleRegistry(f.r); err != f.fail {
		t.Fatal(err)
	}
	if f.r.Table == nil || len(f.r.Names) != 43 || len(f.r.Table.(*desktopCssWriterIncrementTable).values) != 3 || f.r.Names[3].Name != nil {
		t.Fatal("partial cctor state")
	}
}
func TestDesktopCssWriterIncrementInitNewTableFailureDoesNotAssign(t *testing.T) {
	f := desktopCssWriterIncrementNew(t)
	old := &desktopCssWriterIncrementTable{}
	f.r.Table = old
	f.hook = func(s string) error {
		if s == "new-table" {
			return f.fail
		}
		return nil
	}
	if err := InitializeLinkDesktopCssStyleRegistry(f.r); err != f.fail || f.r.Table != old || f.r.Names != nil {
		t.Fatal(err, f.r)
	}
}
func TestDesktopCssWriterIncrementRegisterPlainEncodedDefaults(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.r.RegisterPlain(desktopCssWriterIncrementText("X-plain"), 0))
	desktopCssWriterIncrementOK(t, f.r.RegisterEncoded(desktopCssWriterIncrementText("X-encoded"), 1, true))
	if f.r.Names[0].Encode || f.r.Names[0].IsURL || !f.r.Names[1].Encode || f.r.Names[1].IsURL {
		t.Fatal(f.r.Names[:2])
	}
}
func TestDesktopCssWriterIncrementRegisterDuplicateDoesNotOverwriteArray(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	before := f.r.Names[6]
	if err := f.r.Register(desktopCssWriterIncrementText("COLOR"), 6, true, true); err == nil {
		t.Fatal("duplicate accepted")
	}
	if !reflect.DeepEqual(f.r.Names[6], before) {
		t.Fatal("array changed before Add")
	}
}
func TestDesktopCssWriterIncrementNegativeRegistrationFailsAfterHashAdd(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementException(t, f.r.RegisterPlain(desktopCssWriterIncrementText("negative"), -2), "IndexOutOfRangeException")
	key, err := f.r.GetStyleKey(desktopCssWriterIncrementText("negative"))
	if err != nil || key != -2 {
		t.Fatal("Add rolled back", key, err)
	}
}
func TestDesktopCssWriterIncrementHighRegistrationStoresOnlyHash(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.r.RegisterPlain(desktopCssWriterIncrementText("high"), 43))
	key, err := f.r.GetStyleKey(desktopCssWriterIncrementText("HIGH"))
	if err != nil || key != 43 || len(f.r.Names) != 43 {
		t.Fatal(key, err)
	}
}
func TestDesktopCssWriterIncrementRegisterCapturesTableAfterLowerBeforeBox(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	lowerTable := &desktopCssWriterIncrementTable{values: map[string]any{}}
	boxTable := &desktopCssWriterIncrementTable{values: map[string]any{}}
	f.hook = func(s string) error {
		if s == "lower" {
			f.r.Table = lowerTable
		}
		if s == "box:6" {
			f.r.Table = boxTable
		}
		return nil
	}
	desktopCssWriterIncrementOK(t, f.r.RegisterPlain(desktopCssWriterIncrementText("custom"), 6))
	if len(lowerTable.values) != 1 || len(boxTable.values) != 0 {
		t.Fatal("wrong cached Add receiver")
	}
}
func TestDesktopCssWriterIncrementKeyLookupCapturesTableBeforeLower(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	f.hook = func(s string) error {
		if s == "culture" {
			f.r.Table = &desktopCssWriterIncrementTable{values: map[string]any{}}
		}
		return nil
	}
	key, err := f.r.GetStyleKey(desktopCssWriterIncrementText("COLOR"))
	if err != nil || key != 6 {
		t.Fatal(key, err)
	}
}
func TestDesktopCssWriterIncrementNullEmptyKeyDoesNotLower(t *testing.T) {
	r := &LinkDesktopCssStyleRegistry{}
	for _, name := range []legacy.Text{nil, {}} {
		key, err := r.GetStyleKey(name)
		if err != nil || key != -1 {
			t.Fatal(key, err)
		}
	}
}
func TestDesktopCssWriterIncrementRegisterNullStillFetchesCulture(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementException(t, f.r.RegisterPlain(nil, 0), "NullReferenceException")
	if !reflect.DeepEqual(f.events, []string{"culture", "lower"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopCssWriterIncrementKeyUnboxIsExactAndOnlyForNonNull(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	f.r.Table.(*desktopCssWriterIncrementTable).values["bad"] = int32(6)
	if _, err := f.r.GetStyleKey(desktopCssWriterIncrementText("bad")); err == nil {
		t.Fatal("wrong box accepted")
	}
	f.events = nil
	key, err := f.r.GetStyleKey(desktopCssWriterIncrementText("absent"))
	if err != nil || key != -1 || desktopCssWriterIncrementHas(f.events, "unbox") {
		t.Fatal(key, err, f.events)
	}
}
func TestDesktopCssWriterIncrementNameAndEncodedInvalidBounds(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	for _, key := range []int32{-2, -1, 43, 2147483647} {
		name, err := f.r.GetStyleName(key)
		desktopCssWriterIncrementOK(t, err)
		encoded, err := f.r.IsStyleEncoded(key)
		desktopCssWriterIncrementOK(t, err)
		if name == nil || len(name) != 0 || !encoded {
			t.Fatal(key, name, encoded)
		}
	}
	r := &LinkDesktopCssStyleRegistry{}
	if _, err := r.GetStyleName(-1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetStyleName(0); err == nil {
		t.Fatal("null array normalized")
	}
	if _, err := r.IsStyleEncoded(0); err == nil {
		t.Fatal("null array normalized")
	}
}
func TestDesktopCssWriterIncrementConstructorBaseFirstAndNullInnerAllowed(t *testing.T) {
	f := desktopCssWriterIncrementNew(t)
	w, err := NewLinkDesktopCssTextWriter(f.h, nil, nil)
	if err != nil || w == nil || w.writer != nil || !reflect.DeepEqual(f.events, []string{"base-ctor"}) {
		t.Fatal(w, err, f.events)
	}
	desktopCssWriterIncrementException(t, w.Forward("Write", "2001010E", legacy.Text{}), "NullReferenceException")
}
func TestDesktopCssWriterIncrementConstructorFailureReturnsNoWriter(t *testing.T) {
	f := desktopCssWriterIncrementNew(t)
	f.hook = func(string) error { return f.fail }
	if w, err := NewLinkDesktopCssTextWriter(f.h, nil, "inner"); w != nil || err != f.fail {
		t.Fatal(w, err)
	}
}
func TestDesktopCssWriterIncrementForwardAll28OverloadsUnchanged(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	object := &struct{ v int }{1}
	array := []uint16{'x'}
	arguments := map[string][]any{
		"200001":         nil,
		"2001010E":       {legacy.Text{'f'}},
		"20010102":       {true},
		"20010103":       {uint16('x')},
		"2001011D03":     {array},
		"2003011D030808": {array, int32(0), int32(1)},
		"2001010D":       {float64(1.25)},
		"2001010C":       {float32(1.25)},
		"20010108":       {int32(-1)},
		"2001010A":       {int64(-1)},
		"2001011C":       {object},
		"2002010E1C":     {legacy.Text{'f'}, object},
		"2003010E1C1C":   {legacy.Text{'f'}, object, object},
		"2002010E1D1C":   {legacy.Text{'f'}, []any{object}},
		"20010109":       {uint32(1)},
	}
	for call := range linkDesktopCssTextWriterForwards {
		parts := strings.Split(call, ":")
		args, exists := arguments[parts[1]]
		if !exists {
			t.Fatal("missing typed overload fixture", parts[1])
		}
		desktopCssWriterIncrementOK(t, f.w.Forward(parts[0], parts[1], args...))
		got := f.calls[len(f.calls)-1]
		if got.inner != "old" || got.method != parts[0] || got.sig != parts[1] || !reflect.DeepEqual(got.args, args) {
			t.Fatal(got)
		}
	}
	if len(f.calls) != 28 {
		t.Fatal(len(f.calls))
	}
}
func TestDesktopCssWriterIncrementForwardUnknownDoesNotCallSink(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	if err := f.w.Forward("Write", "20010109", uint32(1)); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.calls) != 0 {
		t.Fatal(err)
	}
}
func TestDesktopCssWriterIncrementGettersSettersCloseFlushUseCurrentInner(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	f.w.writer = "fresh"
	encoding, err := f.w.GetEncoding()
	desktopCssWriterIncrementOK(t, err)
	newline, err := f.w.GetNewLine()
	desktopCssWriterIncrementOK(t, err)
	if encoding != "fresh" || newline.String() != "NL:fresh" {
		t.Fatal(encoding, newline)
	}
	desktopCssWriterIncrementOK(t, f.w.SetNewLine(nil))
	desktopCssWriterIncrementOK(t, f.w.Close())
	desktopCssWriterIncrementOK(t, f.w.Flush())
	if len(f.calls) != 3 || f.calls[0].sig != "2001010E" || f.calls[0].method != "set_NewLine" || f.calls[0].args[0].(legacy.Text) != nil || f.calls[1].method != "Close" || f.calls[2].method != "Flush" {
		t.Fatal(f.calls)
	}
}
func TestDesktopCssWriterIncrementPlainAttributeDoesNotHtmlEncode(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.w.WriteAttribute(7, desktopCssWriterIncrementText("\"<&")))
	if f.output.String() != "font-family:\"<&;" || len(f.calls) != 4 || f.calls[1].sig != "20010103" {
		t.Fatal(f.output.String(), f.calls)
	}
}
func TestDesktopCssWriterIncrementNamedAttributePreservesCaseAndUnknownKey(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.w.WriteNamedAttribute(desktopCssWriterIncrementText("CoLoR"), desktopCssWriterIncrementText("red")))
	desktopCssWriterIncrementOK(t, f.w.WriteNamedAttribute(desktopCssWriterIncrementText("custom"), nil))
	if f.output.String() != "CoLoR:red;custom:;" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopCssWriterIncrementNamedLookupCapturesWriterBeforeLower(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	f.hook = func(s string) error {
		if s == "lower" {
			f.w.writer = "new"
		}
		return nil
	}
	desktopCssWriterIncrementOK(t, f.w.WriteNamedAttribute(desktopCssWriterIncrementText("color"), desktopCssWriterIncrementText("red")))
	for _, call := range f.calls {
		if call.inner != "old" {
			t.Fatal("changed captured writer", call)
		}
	}
}
func TestDesktopCssWriterIncrementInvalidEnumWritesPrefixBeforeIndexError(t *testing.T) {
	for _, key := range []int32{-2, 43} {
		f := desktopCssWriterIncrementInitialized(t)
		desktopCssWriterIncrementException(t, f.w.WriteAttribute(key, desktopCssWriterIncrementText("value")), "IndexOutOfRangeException")
		if f.output.String() != ":" || len(f.calls) != 2 {
			t.Fatal(key, f.output.String(), f.calls)
		}
	}
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.w.WriteAttribute(-1, desktopCssWriterIncrementText("value")))
	if f.output.String() != ":value;" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopCssWriterIncrementUrlWrapperAndEncodingOrder(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.w.WriteAttribute(1, desktopCssWriterIncrementText("url( a b )")))
	if f.output.String() != "background-image:url(a%20b);" {
		t.Fatal(f.output.String())
	}
	expected := []string{"sink:Write:2001010E", "sink:Write:20010103", "starts", "ends", "trim", "sink:Write:2001010E", "url-encode", "sink:Write:2001010E", "sink:Write:2001010E", "sink:Write:20010103"}
	if !reflect.DeepEqual(f.events, expected) {
		t.Fatal(f.events)
	}
}
func TestDesktopCssWriterIncrementUrlWithoutWrapperDoesNotTrim(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	desktopCssWriterIncrementOK(t, f.w.WriteAttribute(14, desktopCssWriterIncrementText(" a b ")))
	if f.output.String() != "list-style-image:url(%20a%20b%20);" || desktopCssWriterIncrementHas(f.events, "trim") || desktopCssWriterIncrementHas(f.events, "ends") {
		t.Fatal(f.output.String(), f.events)
	}
}
func TestDesktopCssWriterIncrementUrlEncodeFailureKeepsPrefixAndNoSemicolon(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	f.hook = func(s string) error {
		if s == "url-encode" {
			return f.fail
		}
		return nil
	}
	if err := f.w.WriteAttribute(1, desktopCssWriterIncrementText("file")); err != f.fail {
		t.Fatal(err)
	}
	if f.output.String() != "background-image:url(" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopCssWriterIncrementBeginRuleUsesFreshInnerSecondCall(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	calls := 0
	f.hook = func(s string) error {
		if strings.HasPrefix(s, "sink:") {
			calls++
			if calls == 1 {
				f.w.writer = "new"
			}
		}
		return nil
	}
	desktopCssWriterIncrementOK(t, f.w.WriteBeginCssRule(desktopCssWriterIncrementText(".x")))
	desktopCssWriterIncrementOK(t, f.w.WriteEndCssRule())
	if f.output.String() != ".x {  }<NL>" || f.calls[0].inner != "old" || f.calls[1].inner != "new" || f.calls[2].method != "WriteLine" || f.calls[2].args[0].(legacy.Text).String() != " }" {
		t.Fatal(f.output.String(), f.calls)
	}
}
func TestDesktopCssWriterIncrementWriteAttributesZeroCountDoesNotReadNullArray(t *testing.T) {
	for _, count := range []int32{0, -1} {
		if err := WriteLinkDesktopCssAttributes(nil, LinkDesktopHtmlTextWriterHost{}, nil, nil, count); err != nil {
			t.Fatal(err)
		}
	}
}
func TestDesktopCssWriterIncrementWriteAttributesLiveFutureItemAndCopiedCurrent(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	styles := []LinkDesktopCssRenderStyle{{Key: 6, Name: desktopCssWriterIncrementText("first"), Value: desktopCssWriterIncrementText("one")}, {Key: 6, Name: desktopCssWriterIncrementText("second"), Value: desktopCssWriterIncrementText("two")}}
	first := true
	f.hook = func(s string) error {
		if first && strings.HasPrefix(s, "sink:") {
			first = false
			styles[0].Value = desktopCssWriterIncrementText("changed")
			styles[1].Value = desktopCssWriterIncrementText("live")
		}
		return nil
	}
	desktopCssWriterIncrementOK(t, WriteLinkDesktopCssAttributes(f.r, f.h.Output, "old", styles, 2))
	if f.output.String() != "first:one;second:live;" {
		t.Fatal(f.output.String())
	}
}
func TestDesktopCssWriterIncrementWriteAttributesBoundsAfterEarlierOutput(t *testing.T) {
	f := desktopCssWriterIncrementInitialized(t)
	styles := []LinkDesktopCssRenderStyle{{Key: 6, Name: desktopCssWriterIncrementText("color"), Value: desktopCssWriterIncrementText("red")}}
	desktopCssWriterIncrementException(t, WriteLinkDesktopCssAttributes(f.r, f.h.Output, "old", styles, 2), "IndexOutOfRangeException")
	if f.output.String() != "color:red;" {
		t.Fatal(f.output.String())
	}
	desktopCssWriterIncrementException(t, WriteLinkDesktopCssAttributes(f.r, f.h.Output, "old", nil, 1), "NullReferenceException")
}
func TestDesktopCssWriterIncrementMissingHostOperationsStayPending(t *testing.T) {
	if _, err := NewLinkDesktopCssTextWriter(LinkDesktopCssTextWriterHost{}, nil, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	r := &LinkDesktopCssStyleRegistry{}
	if err := InitializeLinkDesktopCssStyleRegistry(r); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	w := &LinkDesktopCssTextWriter{}
	if err := w.Flush(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := w.GetEncoding(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := w.GetNewLine(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopCssWriterIncrementActualCollectionBuildStringSourceContract(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	css := desktopCssWriterIncrementInitialized(t)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("custom", "one"))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	host := css.h
	host.Output.Sink = func(inner any, method, sig string, args ...any) error {
		out := inner.(*desktopStyleIncrementStringWriter)
		if len(args) == 1 {
			switch v := args[0].(type) {
			case legacy.Text:
				out.output = append(out.output, v...)
			case uint16:
				out.output = append(out.output, v)
			}
		}
		return nil
	}
	f.c.Host = LinkDesktopCssStyleCollectionWriterHost(f.c.Host, host, css.r)
	got, err := f.c.GetValue()
	desktopCssWriterIncrementOK(t, err)
	if got.String() != "custom:one;color:red;" || desktopStyleIncrementCount(f.events, "dispose:names") != 1 || desktopStyleIncrementCount(f.events, "dispose:ints") != 1 {
		t.Fatal(got.String(), f.events)
	}
}

func TestDesktopCssWriterIncrementCollectionBindingPreservesHostAndRejectsWrongWriter(t *testing.T) {
	marker := &struct{ value int }{1}
	p := LinkDesktopCssStyleCollectionHost{Regex: marker, NewStringWriter: func() (any, error) { return marker, nil }}
	bound := LinkDesktopCssStyleCollectionWriterHost(p, LinkDesktopCssTextWriterHost{}, nil)
	if bound.Regex != marker || p.NewCssTextWriter != nil {
		t.Fatal("binding changed caller's host or Regex owner")
	}
	inner, err := bound.NewStringWriter()
	if err != nil || inner != marker {
		t.Fatal(inner, err)
	}
	if err := bound.CssWriteNamedAttribute("wrong", nil, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := bound.CssWriteStyleAttribute((*LinkDesktopCssTextWriter)(nil), 6, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
