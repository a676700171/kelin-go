package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic owners/arrays/resources, not CLR collection or exception oracles.
type desktopDropdownRenderIncrementItem struct{ selected bool }
type desktopDropdownRenderIncrementItems struct {
	name   string
	values []*desktopDropdownRenderIncrementItem
}
type desktopDropdownRenderIncrementFixture struct {
	p               LinkDesktopDropDownListSelectionSteps
	items           *desktopDropdownRenderIncrementItems
	trace           []string
	hook            func(string) error
	failure, thrown error
	message         legacy.Text
	array           *[]any
}

func (f *desktopDropdownRenderIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopDropdownRenderIncrementNew() *desktopDropdownRenderIncrementFixture {
	f := &desktopDropdownRenderIncrementFixture{
		items:   &desktopDropdownRenderIncrementItems{name: "a"},
		failure: errors.New("synthetic dropdown failure"), thrown: errors.New("synthetic localized HttpException"),
		message: legacy.Text{'C', 0xD800},
	}
	f.p = LinkDesktopDropDownListSelectionSteps{
		Control: "control",
		Items: func(control any) (any, error) {
			if control != "control" {
				panic("dropdown owner")
			}
			value := f.items
			return value, f.step("items")
		},
		Count: func(items any) (int32, error) {
			i := items.(*desktopDropdownRenderIncrementItems)
			return int32(len(i.values)), f.step("count:" + i.name)
		},
		Item: func(items any, index int32) (any, error) {
			i := items.(*desktopDropdownRenderIncrementItems)
			if index < 0 || index >= int32(len(i.values)) {
				return nil, f.failure
			}
			return i.values[index], f.step("item:" + i.name + ":" + strconv.Itoa(int(index)))
		},
		ItemSelected: func(item any) (bool, error) {
			if item == nil {
				return false, f.failure
			}
			return item.(*desktopDropdownRenderIncrementItem).selected, f.step("selected")
		},
		SetItemSelected: func(item any, value bool) error {
			if item == nil {
				return f.failure
			}
			item.(*desktopDropdownRenderIncrementItem).selected = value
			return f.step("set-selected")
		},
		NewObjectArray: func(length int32) (any, error) {
			if length != 1 {
				panic("Object[1]")
			}
			if err := f.step("new-array"); err != nil {
				return nil, err
			}
			a := make([]any, length)
			f.array = &a
			return &a, nil
		},
		ObjectArraySet: func(array any, index int32, value any) error {
			if array != f.array || index != 0 || value.(legacy.Text).String() != "DropDownList" {
				panic("array args")
			}
			if err := f.step("array-set"); err != nil {
				return err
			}
			(*array.(*[]any))[index] = value
			return nil
		},
		ResourceString: func(key legacy.Text, arguments any) (legacy.Text, error) {
			if key.String() != "Cant_Multiselect" || arguments != f.array || len(*f.array) != 1 || (*f.array)[0].(legacy.Text).String() != "DropDownList" {
				panic("SR arguments")
			}
			return f.message, f.step("resource")
		},
		NewHttpException: func(message legacy.Text) (error, error) {
			if !reflect.DeepEqual(message, f.message) {
				panic("exception raw message")
			}
			return f.thrown, f.step("exception-ctor")
		},
	}
	return f
}
func desktopDropdownRenderIncrementTrace(t *testing.T, f *desktopDropdownRenderIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatal(f.trace, "want", want)
	}
}

func TestDesktopDropdownRenderIncrementBaseEmptyReturnsMinusOne(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	if index, err := ReadLinkDesktopListControlSelectedIndex(f.p); err != nil || index != -1 {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a")
}
func TestDesktopDropdownRenderIncrementBaseFirstSelectedWithoutRepair(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.items.values = []*desktopDropdownRenderIncrementItem{{}, {selected: true}, {selected: true}}
	if index, err := ReadLinkDesktopListControlSelectedIndex(f.p); err != nil || index != 1 || !f.items.values[2].selected {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a", "items", "item:a:0", "selected", "items", "count:a", "items", "item:a:1", "selected")
}
func TestDesktopDropdownRenderIncrementBaseCountAndItemUseFreshItems(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.items.values = []*desktopDropdownRenderIncrementItem{{}}
	b := &desktopDropdownRenderIncrementItems{name: "b", values: []*desktopDropdownRenderIncrementItem{{selected: true}}}
	f.hook = func(stage string) error {
		if stage == "count:a" {
			f.items = b
		}
		return nil
	}
	if index, err := ReadLinkDesktopListControlSelectedIndex(f.p); err != nil || index != 0 {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a", "items", "item:b:0", "selected")
}
func TestDesktopDropdownRenderIncrementBaseLoopCountIsLive(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.items.values = []*desktopDropdownRenderIncrementItem{{}}
	f.hook = func(stage string) error {
		if stage == "selected" && len(f.items.values) == 1 {
			f.items.values = append(f.items.values, &desktopDropdownRenderIncrementItem{selected: true})
		}
		return nil
	}
	if index, err := ReadLinkDesktopListControlSelectedIndex(f.p); err != nil || index != 1 {
		t.Fatal(index, err)
	}
}
func TestDesktopDropdownRenderIncrementBaseGetterDoesNotCallDerivedAdapter(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.p.BaseSelectedIndex = func(any) (int32, error) { t.Fatal("base scan dispatched override"); return 99, nil }
	if index, err := ReadLinkDesktopListControlSelectedIndex(f.p); err != nil || index != -1 {
		t.Fatal(index, err)
	}
}
func TestDesktopDropdownRenderIncrementDerivedNonnegativeDoesNotReadItems(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.p.BaseSelectedIndex = func(control any) (int32, error) { return 123, f.step("nonvirtual-base") }
	f.p.Items = nil
	if index, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != nil || index != 123 {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "nonvirtual-base")
}
func TestDesktopDropdownRenderIncrementDerivedBaseErrorStopsBeforeGate(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.p.BaseSelectedIndex = func(any) (int32, error) { return -1, f.failure }
	f.p.Items = nil
	if _, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != f.failure {
		t.Fatal(err)
	}
}
func TestDesktopDropdownRenderIncrementDerivedAllNegativeValuesSelectFirst(t *testing.T) {
	for _, negative := range []int32{-1, -7, -2147483648} {
		f := desktopDropdownRenderIncrementNew()
		f.items.values = []*desktopDropdownRenderIncrementItem{{}, {selected: true}}
		f.p.BaseSelectedIndex = func(any) (int32, error) { return negative, nil }
		if index, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != nil || index != 0 || !f.items.values[0].selected || !f.items.values[1].selected {
			t.Fatal(index, err)
		}
		desktopDropdownRenderIncrementTrace(t, f, "items", "count:a", "items", "item:a:0", "set-selected")
	}
}
func TestDesktopDropdownRenderIncrementDerivedEmptyRetainsBaseNegative(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.p.BaseSelectedIndex = func(any) (int32, error) { return -7, nil }
	if index, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != nil || index != -7 {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a")
}
func TestDesktopDropdownRenderIncrementDerivedRereadsItemsForSetter(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	a := f.items
	a.values = []*desktopDropdownRenderIncrementItem{{}}
	b := &desktopDropdownRenderIncrementItems{name: "b", values: []*desktopDropdownRenderIncrementItem{{}}}
	f.p.BaseSelectedIndex = func(any) (int32, error) { return -1, nil }
	f.hook = func(stage string) error {
		if stage == "count:a" {
			f.items = b
		}
		return nil
	}
	if index, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != nil || index != 0 || a.values[0].selected || !b.values[0].selected {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a", "items", "item:b:0", "set-selected")
}
func TestDesktopDropdownRenderIncrementDerivedSetterErrorDoesNotRollback(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.items.values = []*desktopDropdownRenderIncrementItem{{}}
	f.p.BaseSelectedIndex = func(any) (int32, error) { return -1, nil }
	f.hook = func(stage string) error {
		if stage == "set-selected" {
			return f.failure
		}
		return nil
	}
	if _, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != f.failure || !f.items.values[0].selected {
		t.Fatal(err)
	}
}
func TestDesktopDropdownRenderIncrementDerivedUsesBaseScanThenFreshGate(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.items.values = []*desktopDropdownRenderIncrementItem{{}}
	if index, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != nil || index != 0 || !f.items.values[0].selected {
		t.Fatal(index, err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "items", "count:a", "items", "item:a:0", "selected", "items", "count:a", "items", "count:a", "items", "item:a:0", "set-selected")
}
func TestDesktopDropdownRenderIncrementSelectedFailureKeepsOriginalPrefix(t *testing.T) {
	makeFixture := func() *desktopDropdownRenderIncrementFixture {
		f := desktopDropdownRenderIncrementNew()
		f.items.values = []*desktopDropdownRenderIncrementItem{{}, {}}
		return f
	}
	b := makeFixture()
	if _, err := ReadLinkDesktopDropDownListSelectedIndex(b.p); err != nil {
		t.Fatal(err)
	}
	for index := range b.trace {
		f := makeFixture()
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if _, err := ReadLinkDesktopDropDownListSelectedIndex(f.p); err != f.failure {
			t.Fatal(index, err)
		}
		desktopDropdownRenderIncrementTrace(t, f, b.trace[:index+1]...)
	}
}
func TestDesktopDropdownRenderIncrementInheritedConstants(t *testing.T) {
	if ReadLinkDesktopListControlTagKey() != 74 || ReadLinkDesktopListControlIsMultiSelectInternal() {
		t.Fatal("original inherited getters")
	}
}
func TestDesktopDropdownRenderIncrementVerifyLocalizedArrayThenConstructor(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	if err := VerifyLinkDesktopDropDownListMultiSelect(f.p); err != f.thrown {
		t.Fatal(err)
	}
	desktopDropdownRenderIncrementTrace(t, f, "new-array", "array-set", "resource", "exception-ctor")
}
func TestDesktopDropdownRenderIncrementVerifyFailuresDoNotBecomeThrow(t *testing.T) {
	want := []string{"new-array", "array-set", "resource", "exception-ctor"}
	for index := range want {
		f := desktopDropdownRenderIncrementNew()
		f.hook = func(string) error {
			if len(f.trace) == index+1 {
				return f.failure
			}
			return nil
		}
		if err := VerifyLinkDesktopDropDownListMultiSelect(f.p); err != f.failure {
			t.Fatal(index, err)
		}
		desktopDropdownRenderIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopDropdownRenderIncrementVerifyMissingExceptionRemainsPending(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	f.p.NewHttpException = func(legacy.Text) (error, error) { return nil, nil }
	if err := VerifyLinkDesktopDropDownListMultiSelect(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopDropdownRenderIncrementSelectionBindingRetainsMutationAdapter(t *testing.T) {
	f := desktopDropdownRenderIncrementNew()
	l := desktopStandardListIncrementFixtureNew()
	l.items[0].selected = true
	p := LinkDesktopDropDownListSelectionListSteps(f.p, l.p)
	if index, err := ReadLinkDesktopDropDownListSelectedIndex(p); err != nil || index != 0 || len(f.trace) != 0 {
		t.Fatal(index, err, f.trace)
	}
	if p.SetItemSelected == nil || p.NewObjectArray == nil {
		t.Fatal("unrelated callbacks lost")
	}
}

// Production WebControl/ListControl/HtmlTextWriter/encoder compose below.
// Control fields, Page/eventvalidation and resources remain synthetic owners.
func desktopDropdownRenderIncrementActual(t *testing.T) (*desktopStandardListIncrementFixture, *desktopWebControlIncrementFixture, *desktopDropdownRenderIncrementFixture, *LinkDesktopHtmlTextWriter, *legacy.Text) {
	t.Helper()
	l, wf, s := desktopStandardListIncrementFixtureNew(), desktopWebControlIncrementFixtureNew(), desktopDropdownRenderIncrementNew()
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	wf.texts["ID"], wf.texts["ClientID"] = legacy.TextFromString("ddl_type"), legacy.TextFromString("ddl_type")
	wf.p.TagKey = nil
	wf.p.AddAttributesToRender, wf.p.RenderBeginTag, wf.p.RenderContents, wf.p.RenderEndTag = nil, nil, nil, nil
	wf.p = LinkDesktopDropDownListHtmlWriterSteps(wf.p)
	l.p.BaseAddAttributesToRender, l.p.VerifyMultiSelect = nil, nil
	l.p.Output = LinkDesktopHtmlTextWriterStandardOutput()
	return l, wf, s, w, output
}
func TestDesktopDropdownRenderIncrementActualWholeSelectRegistersBeforeText(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	l.items[0].text = legacy.TextFromString("label&<")
	err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w)
	want := "<select name=\"ddl_type\" id=\"ddl_type\">\r\n\t<option value=\"value1\">label&amp;&lt;</option>\r\n\r\n</select>"
	if err != nil || output.String() != want || len(l.registered) != 1 || l.registered[0].String() != "value2" || w.endTagCount != 0 || w.Indent() != 0 {
		t.Fatal(err, output.String(), l.registered)
	}
}
func TestDesktopDropdownRenderIncrementActualRenderDoesNotAutoSelect(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	s.p.BaseSelectedIndex = func(any) (int32, error) { t.Fatal("renderer called selection getter"); return 0, nil }
	s.p.SetItemSelected = func(any, bool) error { t.Fatal("renderer mutated selection"); return nil }
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != nil || l.items[0].selected {
		t.Fatal(err, output.String())
	}
}
func TestDesktopDropdownRenderIncrementActualSecondSelectedLeavesOpenPrefix(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	l.items = []*desktopStandardListIncrementItem{{enabled: true, selected: true, text: legacy.TextFromString("first")}, {enabled: true, selected: true, text: legacy.TextFromString("second")}}
	want := "<select name=\"ddl_type\" id=\"ddl_type\">\r\n\t<option selected=\"selected\" value=\"value1\">first</option>\r\n\t<option"
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != s.thrown || output.String() != want || len(l.registered) != 1 || w.endTagCount != 1 || w.Indent() != 1 {
		t.Fatal(err, output.String(), l.registered)
	}
	desktopDropdownRenderIncrementTrace(t, s, "new-array", "array-set", "resource", "exception-ctor")
}
func TestDesktopDropdownRenderIncrementActualDisabledSelectedIsSkipped(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	l.items = []*desktopStandardListIncrementItem{{selected: true, text: legacy.TextFromString("disabled")}, {enabled: true, selected: true, text: legacy.TextFromString("live")}}
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != nil || len(l.registered) != 1 || len(s.trace) != 0 {
		t.Fatal(err, output.String(), s.trace)
	}
}
func TestDesktopDropdownRenderIncrementActualEmptyCollectionStillSelectWrapper(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	l.items = nil
	want := "<select name=\"ddl_type\" id=\"ddl_type\">\r\n\r\n</select>"
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != nil || output.String() != want || len(l.registered) != 0 {
		t.Fatal(err, output.String())
	}
}
func TestDesktopDropdownRenderIncrementExplicitVirtualSlotsArePreserved(t *testing.T) {
	s := desktopDropdownRenderIncrementNew()
	trace := []string{}
	web := LinkDesktopWebControlRenderSteps{
		RenderBeginTag: func(c, w any) error {
			if c != "new-control" || w != "new-writer" {
				t.Fatal(c, w)
			}
			trace = append(trace, "begin")
			return nil
		},
		RenderContents: func(c, w any) error { trace = append(trace, "contents"); return nil },
		RenderEndTag:   func(c, w any) error { trace = append(trace, "end"); return nil },
	}
	if err := LinkDesktopDropDownListRenderer(LinkDesktopStandardListRenderSteps{}, web, s.p)("new-control", "new-writer"); err != nil || !reflect.DeepEqual(trace, []string{"begin", "contents", "end"}) || len(s.trace) != 0 {
		t.Fatal(err, trace)
	}
}
func TestDesktopDropdownRenderIncrementContentsErrorDoesNotCallEnd(t *testing.T) {
	failure := errors.New("derived contents failure")
	trace := []string{}
	web := LinkDesktopWebControlRenderSteps{
		RenderBeginTag: func(any, any) error { trace = append(trace, "begin"); return nil },
		RenderContents: func(any, any) error { trace = append(trace, "contents"); return failure },
		RenderEndTag:   func(any, any) error { t.Fatal("end after failure"); return nil },
	}
	if err := LinkDesktopDropDownListRenderer(LinkDesktopStandardListRenderSteps{}, web, LinkDesktopDropDownListSelectionSteps{})(nil, nil); err != failure || !reflect.DeepEqual(trace, []string{"begin", "contents"}) {
		t.Fatal(err, trace)
	}
}
func TestDesktopDropdownRenderIncrementExplicitAttributeAndTagOverrideStayFresh(t *testing.T) {
	l, wf, s, w, output := desktopDropdownRenderIncrementActual(t)
	key := int32(74)
	wf.p.AddAttributesToRender = func(c, writer any) error { key = 76; return nil }
	wf.p.TagKey = func(any) (int32, error) { return key, nil }
	wf.p.RenderContents = func(c, writer any) error {
		return writer.(*LinkDesktopHtmlTextWriter).WriteText(legacy.TextFromString("raw<"))
	}
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != nil || output.String() != "<span>raw<</span>" || len(l.registered) != 0 {
		t.Fatal(err, output.String())
	}
}
func TestDesktopDropdownRenderIncrementActualFactoryDoesNotMutateTemplates(t *testing.T) {
	l, wf, s, w, _ := desktopDropdownRenderIncrementActual(t)
	if err := LinkDesktopDropDownListRenderer(l.p, wf.p, s.p)("control", w); err != nil {
		t.Fatal(err)
	}
	if wf.p.TagKey != nil || wf.p.AddAttributesToRender != nil || l.p.BaseAddAttributesToRender != nil || l.p.VerifyMultiSelect != nil || l.p.Writer != "writer" {
		t.Fatal("factory rewrote input template")
	}
}
func TestDesktopDropdownRenderIncrementMissingHostsStayPending(t *testing.T) {
	if _, err := ReadLinkDesktopDropDownListSelectedIndex(LinkDesktopDropDownListSelectionSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := VerifyLinkDesktopDropDownListMultiSelect(LinkDesktopDropDownListSelectionSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := LinkDesktopDropDownListRenderer(LinkDesktopStandardListRenderSteps{}, LinkDesktopWebControlRenderSteps{}, LinkDesktopDropDownListSelectionSteps{})(nil, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
