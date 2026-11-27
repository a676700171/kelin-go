package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic lists/info/resources only; not CLR ArrayList, Style or Page oracles.
type desktopHeadStylesheetIncrementStyle struct{ class legacy.Text }
type desktopHeadStylesheetIncrementInfo struct {
	style    any
	resolver any
}
type desktopHeadStylesheetIncrementSelectorInfo struct {
	selector        legacy.Text
	style, resolver any
}
type desktopHeadStylesheetIncrementList struct {
	name   string
	values []any
}
type desktopHeadStylesheetIncrementSheet struct {
	styles, selectors *desktopHeadStylesheetIncrementList
	css               legacy.Text
}
type desktopHeadStylesheetIncrementRule struct {
	selector        legacy.Text
	style, resolver any
}
type desktopHeadStylesheetIncrementFixture struct {
	p        LinkDesktopHtmlHeadStylesheetRenderSteps
	sheet    *desktopHeadStylesheetIncrementSheet
	a, b     *desktopHeadStylesheetIncrementList
	events   []string
	hook     func(string) error
	rules    []desktopHeadStylesheetIncrementRule
	selector legacy.Text
	writes   []legacy.Text
	output   legacy.Text
	failure  error
}

func (f *desktopHeadStylesheetIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopHeadStylesheetIncrementNew(t *testing.T) *desktopHeadStylesheetIncrementFixture {
	t.Helper()
	f := &desktopHeadStylesheetIncrementFixture{
		a: &desktopHeadStylesheetIncrementList{name: "a"}, b: &desktopHeadStylesheetIncrementList{name: "b"},
		sheet: &desktopHeadStylesheetIncrementSheet{}, output: legacy.Text{}, failure: errors.New("synthetic head stylesheet failure"),
	}
	field := func(sheet any, selectors bool) (any, error) {
		s := sheet.(*desktopHeadStylesheetIncrementSheet)
		list := s.styles
		stage := "styles"
		if selectors {
			list = s.selectors
			stage = "selectors"
		}
		var value any
		if list != nil {
			value = list
		}
		return value, f.step(stage)
	}
	f.p = LinkDesktopHtmlHeadStylesheetRenderSteps{
		StyleSheet: f.sheet, Writer: "writer",
		StylesField:         func(sheet any) (any, error) { return field(sheet, false) },
		SelectorStylesField: func(sheet any) (any, error) { return field(sheet, true) },
		CSSStyleStringField: func(sheet any) (legacy.Text, error) {
			value := sheet.(*desktopHeadStylesheetIncrementSheet).css
			return value, f.step("css")
		},
		ArrayListCount: func(list any) (int32, error) {
			if list == nil {
				return 0, f.failure
			}
			l := list.(*desktopHeadStylesheetIncrementList)
			value := int32(len(l.values))
			return value, f.step("count:" + l.name)
		},
		ArrayListItem: func(list any, index int32) (any, error) {
			if list == nil {
				return nil, f.failure
			}
			l := list.(*desktopHeadStylesheetIncrementList)
			if index < 0 || index >= int32(len(l.values)) {
				return nil, f.failure
			}
			value := l.values[index]
			return value, f.step("item:" + l.name + ":" + strconv.Itoa(int(index)))
		},
		CastStyleInfo: func(value any) (any, error) {
			if err := f.step("cast-style"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*desktopHeadStylesheetIncrementInfo); !ok {
				return nil, f.failure
			}
			return value, nil
		},
		CastSelectorStyleInfo: func(value any) (any, error) {
			if err := f.step("cast-selector"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*desktopHeadStylesheetIncrementSelectorInfo); !ok {
				return nil, f.failure
			}
			return value, nil
		},
		StyleInfoStyle: func(info any) (any, error) {
			if info == nil {
				return nil, f.failure
			}
			value := info.(*desktopHeadStylesheetIncrementInfo).style
			return value, f.step("info-style")
		},
		StyleInfoResolver: func(info any) (any, error) {
			if info == nil {
				return nil, f.failure
			}
			value := info.(*desktopHeadStylesheetIncrementInfo).resolver
			return value, f.step("info-resolver")
		},
		SelectorInfoSelector: func(info any) (legacy.Text, error) {
			if info == nil {
				return nil, f.failure
			}
			value := info.(*desktopHeadStylesheetIncrementSelectorInfo).selector
			return value, f.step("selector-name")
		},
		SelectorInfoStyle: func(info any) (any, error) {
			if info == nil {
				return nil, f.failure
			}
			value := info.(*desktopHeadStylesheetIncrementSelectorInfo).style
			return value, f.step("selector-style")
		},
		SelectorInfoResolver: func(info any) (any, error) {
			if info == nil {
				return nil, f.failure
			}
			value := info.(*desktopHeadStylesheetIncrementSelectorInfo).resolver
			return value, f.step("selector-resolver")
		},
		RegisteredCssClassField: func(style any) (legacy.Text, error) {
			if style == nil {
				return nil, f.failure
			}
			value := style.(*desktopHeadStylesheetIncrementStyle).class
			return value, f.step("class")
		},
		StringLength: func(value legacy.Text) (int32, error) {
			if value == nil {
				return 0, f.failure
			}
			return int32(len(value)), f.step("length")
		},
		StringConcat: func(left, right legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, left...), right...), f.step("concat")
		},
		AddAttribute: func(writer any, key int32, value legacy.Text) error {
			if key != 35 || value.String() != "text/css" {
				t.Fatal(key, value)
			}
			return f.step("add-type")
		},
		BeginEnumTag: func(writer any, tag int32) error {
			if tag != 79 {
				t.Fatal(tag)
			}
			f.output = append(f.output, legacy.TextFromString("<style>")...)
			return f.step("begin-style")
		},
		EndTag: func(writer any) error {
			f.output = append(f.output, legacy.TextFromString("</style>")...)
			return f.step("end-style")
		},
		WriteText: func(writer any, value legacy.Text) error {
			f.writes = append(f.writes, value)
			f.output = append(f.output, value...)
			return f.step("write-css")
		},
		NewCssWriter: func(writer any) (any, error) {
			if writer != "writer" {
				t.Fatal("must wrap the writer itself", writer)
			}
			return "css-writer", f.step("css-ctor")
		},
		CssBeginRule: func(writer any, selector legacy.Text) error {
			f.selector = selector
			f.output = append(f.output, selector...)
			f.output = append(f.output, legacy.TextFromString(" { ")...)
			return f.step("begin-rule")
		},
		GetStyleAttributes: func(style, resolver any) (any, error) {
			f.rules = append(f.rules, desktopHeadStylesheetIncrementRule{f.selector, style, resolver})
			return style, f.step("get-attributes")
		},
		RenderStyleAttributes: func(attributes, writer any) error { return f.step("render-attributes") },
		CssEndRule: func(writer any) error {
			f.output = append(f.output, legacy.TextFromString(" }")...)
			return f.step("end-rule")
		},
	}
	return f
}
func desktopHeadStylesheetIncrementTrace(t *testing.T, f *desktopHeadStylesheetIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func desktopHeadStylesheetIncrementClassInfo(name string) *desktopHeadStylesheetIncrementInfo {
	return &desktopHeadStylesheetIncrementInfo{style: &desktopHeadStylesheetIncrementStyle{class: legacy.TextFromString(name)}, resolver: "resolver"}
}
func TestDesktopHeadStylesheetIncrementAllNullDoesNotUseWriter(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.p.AddAttribute, f.p.BeginEnumTag = nil, nil
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.output) != 0 {
		t.Fatal(err, f.output)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "styles", "selectors", "css")
}
func TestDesktopHeadStylesheetIncrementNonNullEmptyListStillWrapper(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || f.output.String() != "<style></style>" {
		t.Fatal(err, f.output)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "styles", "add-type", "begin-style", "css-ctor", "styles", "styles", "count:a", "selectors", "css", "end-style")
}
func TestDesktopHeadStylesheetIncrementEmptyCssStringStillWrapperAndWrite(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.css = legacy.Text{}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.writes) != 1 || f.writes[0] == nil {
		t.Fatal(err, f.writes)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "styles", "selectors", "css", "add-type", "begin-style", "css-ctor", "styles", "selectors", "css", "css", "write-css", "end-style")
}
func TestDesktopHeadStylesheetIncrementLateCssFieldFreshNullIsWritten(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.sheet.css = legacy.TextFromString("old")
	f.hook = func(stage string) error {
		if stage == "css" {
			f.sheet.css = nil
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.writes) != 1 || f.writes[0] != nil {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopHeadStylesheetIncrementCssGetterReadsOneField(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.css = legacy.TextFromString("raw")
	value, err := ReadLinkDesktopHtmlHeadCSSStyleString(f.p)
	if err != nil || value.String() != "raw" {
		t.Fatal(value, err)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "css")
}
func TestDesktopHeadStylesheetIncrementClassGetterNullDefaultsAndNonNullRereads(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	style := &desktopHeadStylesheetIncrementStyle{}
	value, err := ReadLinkDesktopHtmlHeadRegisteredCssClass(f.p, style)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "class")
	f.events = nil
	style.class = legacy.Text{}
	f.hook = func(stage string) error { style.class = nil; return nil }
	value, err = ReadLinkDesktopHtmlHeadRegisteredCssClass(f.p, style)
	if err != nil || value != nil {
		t.Fatal(value, err)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "class", "class")
}
func TestDesktopHeadStylesheetIncrementEmptyClassSkipsResolverAndRule(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.a.values = []any{&desktopHeadStylesheetIncrementInfo{style: &desktopHeadStylesheetIncrementStyle{}}}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 0 {
		t.Fatal(err, f.rules)
	}
	for _, stage := range f.events {
		if stage == "info-resolver" || stage == "begin-rule" {
			t.Fatal(stage)
		}
	}
}
func TestDesktopHeadStylesheetIncrementClassFreshNullFailsLengthNotSilentlyEmpty(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	info := desktopHeadStylesheetIncrementClassInfo("old")
	f.a.values = []any{info}
	f.hook = func(stage string) error {
		if stage == "class" {
			info.style.(*desktopHeadStylesheetIncrementStyle).class = nil
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != f.failure || len(f.rules) != 0 || f.events[len(f.events)-1] != "class" {
		t.Fatal(err, f.events)
	}
}
func TestDesktopHeadStylesheetIncrementStyleInfoStyleRereadAfterConcat(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	info := desktopHeadStylesheetIncrementClassInfo("c")
	f.a.values = []any{info}
	replacement := &desktopHeadStylesheetIncrementStyle{class: legacy.TextFromString("ignored")}
	f.hook = func(stage string) error {
		if stage == "concat" {
			info.style = replacement
			info.resolver = "new-resolver"
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 1 || f.rules[0].selector.String() != ".c" || f.rules[0].style != replacement || f.rules[0].resolver != "new-resolver" {
		t.Fatal(err, f.rules)
	}
}
func TestDesktopHeadStylesheetIncrementCountAndItemUseFreshList(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.a.values = []any{"not-info"}
	f.b.values = []any{desktopHeadStylesheetIncrementClassInfo("new")}
	f.hook = func(stage string) error {
		if stage == "count:a" {
			f.sheet.styles = f.b
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || f.rules[0].selector.String() != ".new" {
		t.Fatal(err, f.rules)
	}
}
func TestDesktopHeadStylesheetIncrementStyleLoopCountIsLive(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("one")}
	f.hook = func(stage string) error {
		if stage == "end-rule" && len(f.a.values) == 1 {
			f.a.values = append(f.a.values, desktopHeadStylesheetIncrementClassInfo("two"))
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 2 || f.rules[1].selector.String() != ".two" {
		t.Fatal(err, f.rules)
	}
}
func TestDesktopHeadStylesheetIncrementStylesFieldClearedAfterCtorSkipsLoop(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("unused")}
	f.hook = func(stage string) error {
		if stage == "css-ctor" {
			f.sheet.styles = nil
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 0 {
		t.Fatal(err, f.rules)
	}
}
func TestDesktopHeadStylesheetIncrementSelectorRawNullIsNotSkipped(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.selectors = f.b
	style := &desktopHeadStylesheetIncrementStyle{}
	f.b.values = []any{&desktopHeadStylesheetIncrementSelectorInfo{style: style, resolver: "r"}}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 1 || f.rules[0].selector != nil || f.rules[0].style != style {
		t.Fatal(err, f.rules)
	}
}
func TestDesktopHeadStylesheetIncrementStylesThenSelectorsThenRawCss(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.sheet.selectors = f.b
	f.sheet.css = legacy.TextFromString("tail")
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("one")}
	f.b.values = []any{&desktopHeadStylesheetIncrementSelectorInfo{selector: legacy.TextFromString("raw>selector"), style: &desktopHeadStylesheetIncrementStyle{}, resolver: "r"}}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || len(f.rules) != 2 || f.rules[0].selector.String() != ".one" || f.rules[1].selector.String() != "raw>selector" || f.output.String() != "<style>.one {  }raw>selector {  }tail</style>" {
		t.Fatal(err, f.rules, f.output.String())
	}
}
func TestDesktopHeadStylesheetIncrementBadInfoCastThrowsNotIsinstSkip(t *testing.T) {
	for _, selectors := range []bool{false, true} {
		f := desktopHeadStylesheetIncrementNew(t)
		if selectors {
			f.sheet.selectors = f.b
			f.b.values = []any{"wrong"}
		} else {
			f.sheet.styles = f.a
			f.a.values = []any{"wrong"}
		}
		if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != f.failure || len(f.rules) != 0 || f.output.String() != "<style>" {
			t.Fatal(err, f.output)
		}
	}
}
func TestDesktopHeadStylesheetIncrementRuleFailureLeavesPrefixWithoutEnd(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.hook = func(stage string) error {
		if stage == "get-attributes" {
			return f.failure
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadCssRule(f.p, "css-writer", legacy.TextFromString(".c"), "style", "resolver"); err != f.failure || f.output.String() != ".c { " {
		t.Fatal(err, f.output)
	}
	desktopHeadStylesheetIncrementTrace(t, f, "begin-rule", "get-attributes")
}
func TestDesktopHeadStylesheetIncrementCtorFailurePreservesWrapper(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	f.hook = func(stage string) error {
		if stage == "css-ctor" {
			return f.failure
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != f.failure || f.output.String() != "<style>" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopHeadStylesheetIncrementEveryFailureStopsAtOriginalPrefix(t *testing.T) {
	makeFixture := func() *desktopHeadStylesheetIncrementFixture {
		f := desktopHeadStylesheetIncrementNew(t)
		f.sheet.styles = f.a
		f.sheet.selectors = f.b
		f.sheet.css = legacy.TextFromString("tail")
		f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("one")}
		f.b.values = []any{&desktopHeadStylesheetIncrementSelectorInfo{selector: legacy.TextFromString("two"), style: &desktopHeadStylesheetIncrementStyle{}, resolver: "r"}}
		return f
	}
	baseline := makeFixture()
	if err := RenderLinkDesktopHtmlHeadStylesheet(baseline.p); err != nil {
		t.Fatal(err)
	}
	for index := range baseline.events {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			f := makeFixture()
			f.hook = func(stage string) error {
				if len(f.events) == index+1 {
					return f.failure
				}
				return nil
			}
			if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != f.failure {
				t.Fatal(err)
			}
			desktopHeadStylesheetIncrementTrace(t, f, baseline.events[:index+1]...)
		})
	}
}
func TestDesktopHeadStylesheetIncrementRendererForwardsSheetAndWriter(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	other := &desktopHeadStylesheetIncrementSheet{css: legacy.TextFromString("other")}
	f.p.NewCssWriter = func(writer any) (any, error) {
		if writer != "other-writer" {
			t.Fatal(writer)
		}
		return "css-writer", nil
	}
	if err := LinkDesktopHtmlHeadStylesheetRenderer(f.p)(other, "other-writer"); err != nil || f.writes[0].String() != "other" || f.p.StyleSheet != f.sheet {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopHeadStylesheetIncrementHeadBindingKeepsExistingGate(t *testing.T) {
	f := desktopHeadStylesheetIncrementNew(t)
	f.sheet.styles = f.a
	head := desktopHtmlHeadFormIncrementFixtureNew()
	head.sheet = f.sheet
	p := LinkDesktopHtmlHeadStylesheetSteps(head.p, f.p)
	if err := RenderLinkDesktopHtmlHeadStyleSheet(p); err != nil {
		t.Fatal(err)
	}
	desktopHtmlHeadFormIncrementTrace(t, head, []string{"sheet-field", "sheet-field"})
	if head.pageReads != 0 {
		t.Fatal("unrequested Page call")
	}
}
func TestDesktopHeadStylesheetIncrementMissingOperationsStayPending(t *testing.T) {
	if err := RenderLinkDesktopHtmlHeadStylesheet(LinkDesktopHtmlHeadStylesheetRenderSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f := desktopHeadStylesheetIncrementNew(t)
	f.p.CssBeginRule = nil
	if err := RenderLinkDesktopHtmlHeadCssRule(f.p, nil, nil, nil, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

// Production renderers compose here; CLR dictionaries, lists and Style fields
// remain synthetic providers, so these are not native byte-oracle tests.
func desktopHeadStylesheetIncrementActualComposition(t *testing.T) (*desktopHeadStylesheetIncrementFixture, *LinkDesktopHtmlTextWriter, *legacy.Text) {
	t.Helper()
	f := desktopHeadStylesheetIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	css := desktopCssWriterIncrementInitialized(t)
	host := css.h
	host.Output.Sink = func(owner any, method, sig string, args ...any) error {
		if owner != w {
			t.Fatal("CssTextWriter must wrap HtmlTextWriter itself", owner)
		}
		return owner.(*LinkDesktopHtmlTextWriter).WriteOverload(method, sig, args...)
	}
	collection := desktopStyleIncrementCssNew(t, nil)
	collectionHost := LinkDesktopCssStyleCollectionWriterHost(collection.host, host, css.r)
	f.p = LinkDesktopHtmlHeadStylesheetWriterSteps(f.p, host, css.r)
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
	return f, w, output
}

func TestDesktopHeadStylesheetIncrementActualWriterStyleCollectionAndRawTail(t *testing.T) {
	f, w, output := desktopHeadStylesheetIncrementActualComposition(t)
	f.sheet.styles = f.a
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("c")}
	f.sheet.css = legacy.TextFromString("tail<")
	want := "<style type=\"text/css\">\r\n\t.c { color:red; }\r\n\ttail<\r\n</style>"
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || output.String() != want || w.endTagCount != 0 || w.Indent() != 0 {
		t.Fatal(err, output.String(), w.endTagCount, w.Indent())
	}
}

func TestDesktopHeadStylesheetIncrementActualGetAttributesFailureLeavesOpenRule(t *testing.T) {
	f, w, output := desktopHeadStylesheetIncrementActualComposition(t)
	f.sheet.styles = f.a
	f.a.values = []any{desktopHeadStylesheetIncrementClassInfo("c")}
	f.p.GetStyleAttributes = func(style, resolver any) (any, error) { return nil, f.failure }
	want := "<style type=\"text/css\">\r\n\t.c { "
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != f.failure || output.String() != want || w.endTagCount != 1 || w.Indent() != 1 {
		t.Fatal(err, output.String(), w.endTagCount, w.Indent())
	}
}

func TestDesktopHeadStylesheetIncrementActualNullSelectorStillRendersRule(t *testing.T) {
	f, _, output := desktopHeadStylesheetIncrementActualComposition(t)
	f.sheet.selectors = f.b
	f.b.values = []any{&desktopHeadStylesheetIncrementSelectorInfo{style: &desktopHeadStylesheetIncrementStyle{}, resolver: "resolver"}}
	want := "<style type=\"text/css\">\r\n\t { color:red; }\r\n\r\n</style>"
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || output.String() != want {
		t.Fatal(err, output.String())
	}
}

func TestDesktopHeadStylesheetIncrementActualFinalRawCssPreservesUtf16(t *testing.T) {
	f, _, output := desktopHeadStylesheetIncrementActualComposition(t)
	f.sheet.css = legacy.Text{'&', '<', 0xD800}
	want := append(legacy.TextFromString("<style type=\"text/css\">\r\n\t"), f.sheet.css...)
	want = append(want, legacy.TextFromString("\r\n</style>")...)
	if err := RenderLinkDesktopHtmlHeadStylesheet(f.p); err != nil || !reflect.DeepEqual(*output, want) {
		t.Fatal(err, *output, want)
	}
}
