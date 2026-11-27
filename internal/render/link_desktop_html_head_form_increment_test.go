package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopHtmlHeadFormIncrementFixture struct {
	p                                                          LinkDesktopHtmlHeadFormRenderSteps
	trace, effects                                             []string
	failure                                                    error
	failOrdinal                                                int
	pageNull, httpWriter, top, cleared, clearOnHidden, smart   bool
	pageReads, idReads, bufferReads                            int
	counts                                                     []int32
	moved                                                      [3]int32
	title, sheet                                               any
	cachedTitle, suppression, resource, builder, written, line legacy.Text
	texts                                                      map[string]legacy.Text
	removedState, smartAttribute                               bool
}

func desktopHtmlHeadFormIncrementFixtureNew() *desktopHtmlHeadFormIncrementFixture {
	f := &desktopHtmlHeadFormIncrementFixture{
		failure: errors.New("html head/form increment failure"), failOrdinal: -1, httpWriter: true,
		counts: []int32{3, 8, 11}, sheet: "sheet", cachedTitle: legacy.TextFromString("<title&raw>"),
		resource: legacy.TextFromString("/r a&b"), texts: map[string]legacy.Text{"ID": legacy.TextFromString("form1"), "ClientID": legacy.TextFromString("parent_form1")},
	}
	f.p = LinkDesktopHtmlHeadFormRenderSteps{
		Control: "control", Writer: "writer",
		Page: func(control any) (any, error) {
			f.control(control)
			f.pageReads++
			err := f.step("page:" + strconv.Itoa(f.pageReads))
			if f.pageNull {
				return nil, err
			}
			return "page" + strconv.Itoa(f.pageReads), err
		},
		PageBoolean: func(page any, property string) (bool, error) {
			return f.smart, f.step("page-bool:" + page.(string) + ":" + property)
		},
		Request: func(page any) (any, error) {
			if err := f.step("request"); err != nil {
				return nil, err
			}
			if page == nil {
				return nil, f.failure
			}
			return "request", nil
		},
		Browser: func(request any) (any, error) {
			if request != "request" {
				panic("request identity")
			}
			return "browser", f.step("browser")
		},
		BrowserItem: func(browser any, key legacy.Text) (legacy.Text, error) {
			if browser != "browser" || key.String() != "requiresXhtmlCssSuppression" {
				panic("browser capability")
			}
			return f.suppression, f.step("capability")
		},
		StringNotEqual: func(left, right legacy.Text) (bool, error) {
			if right.String() != "true" {
				panic("suppression literal")
			}
			return !reflect.DeepEqual(left, right), f.step("not-equal")
		},
		TitleField: func(control any) (any, error) { f.control(control); return f.title, f.step("title-field") },
		CachedTitleField: func(control any) (legacy.Text, error) {
			f.control(control)
			return f.cachedTitle, f.step("cached-title")
		},
		StyleSheetField:        func(control any) (any, error) { f.control(control); return f.sheet, f.step("sheet-field") },
		RenderStyleSheetObject: func(sheet, writer any) error { f.writer(writer); return f.effect("effect:sheet") },
		BaseRenderChildren: func(control, writer any) error {
			f.control(control)
			f.writer(writer)
			return f.effect("effect:base-children")
		},
		UniqueID: func(control any) (legacy.Text, error) {
			f.control(control)
			f.idReads++
			return legacy.TextFromString("uid" + strconv.Itoa(f.idReads)), f.step("unique:" + strconv.Itoa(f.idReads))
		},
		OnFormRender: func(page any) error { return f.effect("effect:on-form:" + page.(string)) },
		BeginFormRender: func(page, writer any, id legacy.Text) error {
			f.writer(writer)
			return f.effect("effect:form-begin:" + page.(string) + ":" + id.String())
		},
		EndFormRender: func(page, writer any, id legacy.Text) error {
			f.writer(writer)
			return f.effect("effect:form-end:" + page.(string) + ":" + id.String())
		},
		EndFormRenderHiddenFields: func(page, writer any, id legacy.Text) error {
			f.writer(writer)
			if err := f.effect("effect:hidden:" + page.(string) + ":" + id.String()); err != nil {
				return err
			}
			if f.clearOnHidden {
				f.cleared = true
			}
			return nil
		},
		EndFormRenderArrayAndExpandoAttribute: func(page, writer any, id legacy.Text) error {
			f.writer(writer)
			return f.effect("effect:array:" + page.(string) + ":" + id.String())
		},
		EndFormRenderPostBackAndWebFormsScript: func(page, writer any, id legacy.Text) error {
			f.writer(writer)
			return f.effect("effect:scripts:" + page.(string) + ":" + id.String())
		},
		OnFormPostRender: func(page any) error { return f.effect("effect:post:" + page.(string)) },
		InnerWriter:      func(writer any) (any, error) { f.writer(writer); return "inner", f.step("inner-writer") },
		AsHttpWriter: func(inner any) (any, error) {
			if inner != "inner" {
				panic("inner identity")
			}
			err := f.step("is-http-writer")
			if !f.httpWriter {
				return nil, err
			}
			return "http-writer", err
		},
		Context: func(control any) (any, error) { f.control(control); return "context", f.step("context") },
		RuntimeConfig: func(context any) (any, error) {
			if context != "context" {
				panic("context identity")
			}
			return "config", f.step("config")
		},
		PagesSection: func(config any) (any, error) {
			if config != "config" {
				panic("config identity")
			}
			return "pages", f.step("pages-section")
		},
		RenderAllHiddenFieldsAtTopOfForm: func(pages any) (bool, error) {
			if pages != "pages" {
				panic("pages identity")
			}
			return f.top, f.step("top-setting")
		},
		SetHasBeenClearedRecently: func(writer any, value bool) error {
			f.http(writer)
			if value {
				panic("clear must be false")
			}
			if err := f.effect("effect:set-clear:false"); err != nil {
				return err
			}
			f.cleared = false
			return nil
		},
		HasBeenClearedRecently: func(writer any) (bool, error) { f.http(writer); return f.cleared, f.step("cleared") },
		ResponseBufferCountAfterFlush: func(writer any) (int32, error) {
			f.http(writer)
			i := f.bufferReads
			f.bufferReads++
			return f.counts[i], f.step("buffer:" + strconv.Itoa(i))
		},
		MoveResponseBufferRangeForward: func(writer any, start, length, destination int32) error {
			f.http(writer)
			if err := f.effect("effect:move"); err != nil {
				return err
			}
			f.moved = [3]int32{start, length, destination}
			return nil
		},
		FormNeedsPage: func() error { _ = f.step("throw-form-needs-page"); return f.failure },
		SetAttribute: func(control any, name, value legacy.Text) error {
			f.control(control)
			if name.String() != "__smartNavEnabled" || value.String() != "true" {
				panic("smart attribute")
			}
			if err := f.effect("effect:set-smart"); err != nil {
				return err
			}
			f.smartAttribute = true
			return nil
		},
		NewStringBuilder: func(value legacy.Text) (any, error) {
			if err := f.effect("effect:new-builder"); err != nil {
				return nil, err
			}
			f.builder = desktopHtmlHeadFormIncrementClone(value)
			return "builder", nil
		},
		StringBuilderAppend: func(builder any, value legacy.Text) (any, error) {
			if builder != "builder" {
				panic("builder identity")
			}
			if err := f.effect("effect:append"); err != nil {
				return nil, err
			}
			f.builder = append(f.builder, value...)
			return "ignored-return-value", nil
		},
		StringBuilderToString: func(builder any) (legacy.Text, error) {
			if builder != "builder" {
				panic("original builder not append return")
			}
			return f.builder, f.step("builder-string")
		},
		ClientScript: func(page any) (any, error) { return "client", f.step("client-script:" + page.(string)) },
		HtmlFormType: func() (any, error) { return "form-type", f.step("form-type") },
		GetWebResourceURL: func(client, typ any, name legacy.Text) (legacy.Text, error) {
			if client != "client" || typ != "form-type" || name.String() != "SmartNav.htm" {
				panic("resource identity")
			}
			return f.resource, f.step("resource")
		},
		// These marker transforms prove callback order only, not real encoders.
		HtmlAttributeEncode: func(value legacy.Text) (legacy.Text, error) {
			return append(legacy.TextFromString("encoded:"), value...), f.step("attribute-encode")
		},
		URLEncodeSpaces: func(value legacy.Text) (legacy.Text, error) {
			return append(legacy.TextFromString("spaces:"), value...), f.step("url-spaces")
		},
		WriteText: func(writer any, value legacy.Text) error {
			f.writer(writer)
			if err := f.effect("effect:write"); err != nil {
				return err
			}
			f.written = desktopHtmlHeadFormIncrementClone(value)
			return nil
		},
		WriteLineText: func(writer any, value legacy.Text) error {
			f.writer(writer)
			if err := f.effect("effect:line"); err != nil {
				return err
			}
			f.line = desktopHtmlHeadFormIncrementClone(value)
			return nil
		},
		BeginEnumTag: func(writer any, key int32) error {
			f.writer(writer)
			if key != 89 {
				panic("title enum")
			}
			return f.effect("effect:title-begin")
		},
		EndTag: func(writer any) error { f.writer(writer); return f.effect("effect:title-end") },
		TagName: func(control any) (legacy.Text, error) {
			f.control(control)
			return legacy.TextFromString("form"), f.step("tag-name")
		},
		Text: func(control any, property string) (legacy.Text, error) {
			f.control(control)
			return f.texts[property], f.step("text:" + property)
		},
		Attributes: func(control any) (any, error) { f.control(control); return "attributes", f.step("attributes") },
		RenderAttributeCollection: func(attributes, writer any) error {
			if attributes != "attributes" {
				panic("attribute collection")
			}
			f.writer(writer)
			return f.effect("effect:attribute-collection")
		},
		ViewState: func(control any) (any, error) { f.control(control); return "state", f.step("view-state") },
		RemoveViewStateItem: func(state any, key legacy.Text) error {
			if state != "state" || key.String() != "innerhtml" {
				panic("innerhtml remove")
			}
			if err := f.effect("effect:remove-state"); err != nil {
				return err
			}
			f.removedState = true
			return nil
		},
		WriteBeginTag: func(writer any, tag legacy.Text) error {
			f.writer(writer)
			if tag.String() != "form" {
				panic("begin tag")
			}
			return f.effect("effect:write-begin")
		},
		WriteEndTag: func(writer any, tag legacy.Text) error {
			f.writer(writer)
			if tag.String() != "form" {
				panic("end tag")
			}
			return f.effect("effect:write-end")
		},
		WriteAttribute: func(writer any, name, value legacy.Text) error {
			f.writer(writer)
			if name.String() != "id" {
				panic("id attribute")
			}
			return f.effect("effect:write-id")
		},
		WriteChar: func(writer any, value uint16) error {
			f.writer(writer)
			if value != 62 {
				panic("closing angle bracket")
			}
			return f.effect("effect:write-char")
		},
		// The Form.Render unit delegates the base container to a narrow fixture;
		// it does not stand in for the pending HtmlForm.RenderAttributes method.
		BaseContainerRender: func(control, writer any) error {
			f.control(control)
			f.writer(writer)
			return f.effect("effect:base-container")
		},
	}
	f.p.RenderAttributes = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopHtmlContainerAttributes(f.p)
	}
	f.p.RenderBeginTag = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopHtmlBeginTag(f.p)
	}
	f.p.RenderChildren = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return f.effect("effect:virtual-children")
	}
	f.p.RenderEndTag = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopHtmlEndTag(f.p)
	}
	return f
}
func desktopHtmlHeadFormIncrementClone(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}
func (f *desktopHtmlHeadFormIncrementFixture) control(control any) {
	if control != "control" {
		panic("control identity")
	}
}
func (f *desktopHtmlHeadFormIncrementFixture) writer(writer any) {
	if writer != "writer" {
		panic("writer identity")
	}
}
func (f *desktopHtmlHeadFormIncrementFixture) http(writer any) {
	if writer != "http-writer" {
		panic("http writer identity")
	}
}
func (f *desktopHtmlHeadFormIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}
func (f *desktopHtmlHeadFormIncrementFixture) effect(stage string) error {
	if err := f.step(stage); err != nil {
		return err
	}
	f.effects = append(f.effects, stage)
	return nil
}
func desktopHtmlHeadFormIncrementMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopHtmlHeadFormIncrementTrace(t *testing.T, f *desktopHtmlHeadFormIncrementFixture, want []string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("trace = %#v; want %#v", f.trace, want)
	}
}
func desktopHtmlHeadFormIncrementHas(f *desktopHtmlHeadFormIncrementFixture, stage string) bool {
	for _, s := range f.trace {
		if s == stage {
			return true
		}
	}
	return false
}
func desktopHtmlHeadFormIncrementPrefixes(t *testing.T, makeFixture func() *desktopHtmlHeadFormIncrementFixture, run func(LinkDesktopHtmlHeadFormRenderSteps) error) {
	t.Helper()
	base := makeFixture()
	desktopHtmlHeadFormIncrementMust(t, run(base.p))
	for i := range base.trace {
		t.Run(strconv.Itoa(i)+"-"+base.trace[i], func(t *testing.T) {
			f := makeFixture()
			f.failOrdinal = i
			if !errors.Is(run(f.p), f.failure) {
				t.Fatal("error lost")
			}
			desktopHtmlHeadFormIncrementTrace(t, f, base.trace[:i+1])
			committed := 0
			for _, s := range base.trace[:i] {
				if strings.HasPrefix(s, "effect:") {
					committed++
				}
			}
			var want []string
			if committed > 0 {
				want = base.effects[:committed]
			}
			if !reflect.DeepEqual(f.effects, want) {
				t.Fatal(f.effects, want)
			}
		})
	}
}

func TestLinkDesktopHtmlHeadFormIncrementHeadRawTitleAndCSS(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"effect:base-children", "title-field", "effect:title-begin", "cached-title", "cached-title", "effect:write", "effect:title-end", "page:1", "request", "browser", "capability", "not-equal", "sheet-field", "sheet-field", "effect:sheet"})
	if !reflect.DeepEqual(f.written, f.cachedTitle) {
		t.Fatal(f.written)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementChildCanProvideTitle(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	base := f.p.BaseRenderChildren
	f.p.BaseRenderChildren = func(control, writer any) error { f.title = "title-control"; return base(control, writer) }
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if desktopHtmlHeadFormIncrementHas(f, "effect:title-begin") || desktopHtmlHeadFormIncrementHas(f, "cached-title") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementNullTitleStillWritesTag(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.cachedTitle = nil
	f.p.WriteText = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if !desktopHtmlHeadFormIncrementHas(f, "effect:title-end") || desktopHtmlHeadFormIncrementHas(f, "effect:write") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementEmptyTitleStillWritesText(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.cachedTitle = legacy.Text{}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if f.written == nil || len(f.written) != 0 {
		t.Fatal(f.trace, f.written)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementCachedTitleReadIsFresh(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	reads := 0
	f.p.CachedTitleField = func(control any) (legacy.Text, error) {
		reads++
		if reads == 1 {
			return legacy.TextFromString("initial"), f.step("cached-title")
		}
		return nil, f.step("cached-title")
	}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if reads != 2 || f.written != nil || !desktopHtmlHeadFormIncrementHas(f, "effect:write") {
		t.Fatal(f.trace, f.written)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementRawUTF16Title(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.cachedTitle = legacy.Text{0xd800, 0, 0xdc00}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if !reflect.DeepEqual(f.written, f.cachedTitle) {
		t.Fatal(f.written)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementSuppressionExactTrue(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.suppression = legacy.TextFromString("true")
	f.p.StyleSheetField = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
	if desktopHtmlHeadFormIncrementHas(f, "sheet-field") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementSuppressionNotTruthiness(t *testing.T) {
	for _, v := range []legacy.Text{nil, {}, legacy.TextFromString("True"), legacy.TextFromString(" true"), legacy.TextFromString("false")} {
		f := desktopHtmlHeadFormIncrementFixtureNew()
		f.suppression = v
		desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadChildren(f.p))
		if !desktopHtmlHeadFormIncrementHas(f, "effect:sheet") {
			t.Fatal(v, f.trace)
		}
	}
}
func TestLinkDesktopHtmlHeadFormIncrementHeadMissingPageDoesNotSkip(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.pageNull = true
	if !errors.Is(RenderLinkDesktopHtmlHeadChildren(f.p), f.failure) || f.trace[len(f.trace)-1] != "request" || !desktopHtmlHeadFormIncrementHas(f, "effect:title-end") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementNoStyleSheetCreation(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.sheet = nil
	f.p.RenderStyleSheetObject = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadStyleSheet(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"sheet-field"})
}
func TestLinkDesktopHtmlHeadFormIncrementStyleSheetFieldReadIsFresh(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	reads := 0
	f.p.StyleSheetField = func(control any) (any, error) {
		reads++
		if reads == 1 {
			return "first", f.step("sheet-field")
		}
		return nil, f.step("sheet-field")
	}
	f.p.RenderStyleSheetObject = func(sheet, writer any) error {
		if sheet != nil {
			t.Fatal(sheet)
		}
		return f.effect("effect:sheet")
	}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlHeadStyleSheet(f.p))
	if reads != 2 {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementFormChildrenNormalOrder(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "effect:on-form:page1", "unique:1", "effect:form-begin:page1:uid1", "inner-writer", "is-http-writer", "context", "config", "pages-section", "top-setting", "effect:base-children", "unique:2", "effect:form-end:page1:uid2", "effect:post:page1"})
	if f.bufferReads != 0 || f.idReads != 2 || f.pageReads != 1 {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementNullPageStillInspectsInnerWriter(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.pageNull = true
	f.p.Context = nil
	f.p.OnFormRender = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "inner-writer", "is-http-writer", "effect:base-children"})
}
func TestLinkDesktopHtmlHeadFormIncrementNonHttpWriterSkipsConfig(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.httpWriter = false
	f.top = true
	f.p.Context = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	if desktopHtmlHeadFormIncrementHas(f, "context") || f.bufferReads != 0 {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementHiddenFieldsMoveOrder(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.top = true
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "effect:on-form:page1", "unique:1", "effect:form-begin:page1:uid1", "inner-writer", "is-http-writer", "context", "config", "pages-section", "top-setting", "effect:set-clear:false", "buffer:0", "effect:base-children", "buffer:1", "unique:2", "effect:hidden:page1:uid2", "cleared", "buffer:2", "effect:move", "unique:3", "effect:array:page1:uid3", "unique:4", "effect:scripts:page1:uid4", "effect:post:page1"})
	if f.moved != [3]int32{8, 3, 3} || f.idReads != 4 || f.pageReads != 1 {
		t.Fatal(f.moved, f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementClearedResponseSkipsMove(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.top = true
	f.clearOnHidden = true
	f.p.MoveResponseBufferRangeForward = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	if f.bufferReads != 2 || !f.cleared || !desktopHtmlHeadFormIncrementHas(f, "effect:scripts:page1:uid4") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementClearFlagResetBeforeChildren(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.top = true
	f.cleared = true
	base := f.p.BaseRenderChildren
	f.p.BaseRenderChildren = func(control, writer any) error {
		if f.cleared {
			t.Fatal("not reset")
		}
		return base(control, writer)
	}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	if f.cleared {
		t.Fatal("unexpected clear")
	}
}
func TestLinkDesktopHtmlHeadFormIncrementBufferSubtractUsesInt32(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.top = true
	f.counts = []int32{-7, 2147483647, -2147483648}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormChildren(f.p))
	if f.moved != [3]int32{2147483647, 1, -7} {
		t.Fatal(f.moved)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementChildrenFailureDoesNotFinalize(t *testing.T) {
	for _, top := range []bool{false, true} {
		f := desktopHtmlHeadFormIncrementFixtureNew()
		f.top = top
		f.p.BaseRenderChildren = func(control, writer any) error { _ = f.step("failed-children"); return f.failure }
		if !errors.Is(RenderLinkDesktopHtmlFormChildren(f.p), f.failure) || f.idReads != 1 || desktopHtmlHeadFormIncrementHas(f, "effect:post:page1") {
			t.Fatal(f.trace)
		}
	}
}
func TestLinkDesktopHtmlHeadFormIncrementFormRequiresPage(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.pageNull = true
	if !errors.Is(RenderLinkDesktopHtmlForm(f.p), f.failure) {
		t.Fatal("missing form exception")
	}
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "throw-form-needs-page"})
}
func TestLinkDesktopHtmlHeadFormIncrementFormExceptionAdapterMustThrow(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.pageNull = true
	f.p.FormNeedsPage = func() error { return nil }
	if !errors.Is(RenderLinkDesktopHtmlForm(f.p), ErrLinkDesktopAddUserRenderPending) {
		t.Fatal("nil exception accepted")
	}
}
func TestLinkDesktopHtmlHeadFormIncrementFormWithoutSmartNav(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.NewStringBuilder = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlForm(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "page-bool:page1:SmartNavigation", "effect:base-container"})
}
func TestLinkDesktopHtmlHeadFormIncrementSmartNavFreshPageAndEncodingOrder(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.smart = true
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlForm(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"page:1", "page-bool:page1:SmartNavigation", "effect:set-smart", "effect:new-builder", "page:2", "client-script:page2", "form-type", "resource", "attribute-encode", "url-spaces", "effect:append", "effect:append", "builder-string", "effect:line", "effect:base-container"})
	want := "<IFRAME id=\"__hifSmartNav\" name=\"__hifSmartNav\" style=\"display:none\" src=\"spaces:encoded:/r a&b\"></IFRAME>"
	if f.line.String() != want || !f.smartAttribute {
		t.Fatal(f.line.String(), f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementSmartNavFailureRetainsAttribute(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.smart = true
	f.p.HtmlAttributeEncode = func(value legacy.Text) (legacy.Text, error) { return nil, f.failure }
	if !errors.Is(RenderLinkDesktopHtmlForm(f.p), f.failure) || !f.smartAttribute || desktopHtmlHeadFormIncrementHas(f, "effect:base-container") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementSmartNavContainerFailureKeepsLine(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.smart = true
	f.p.BaseContainerRender = func(control, writer any) error { return f.failure }
	if !errors.Is(RenderLinkDesktopHtmlForm(f.p), f.failure) || f.line == nil {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementControlAttributeIDAndCollection(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlControlAttributes(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"text:ID", "text:ClientID", "effect:write-id", "attributes", "effect:attribute-collection"})
}
func TestLinkDesktopHtmlHeadFormIncrementNullIDStillCreatesAttributes(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.texts["ID"] = nil
	f.p.WriteAttribute = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlControlAttributes(f.p))
	desktopHtmlHeadFormIncrementTrace(t, f, []string{"text:ID", "attributes", "effect:attribute-collection"})
}
func TestLinkDesktopHtmlHeadFormIncrementEmptyIDKeepsClientNull(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.texts["ID"] = legacy.Text{}
	f.texts["ClientID"] = nil
	f.p.WriteAttribute = func(writer any, name, value legacy.Text) error {
		if value != nil {
			t.Fatal(value)
		}
		return f.effect("effect:write-id")
	}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlControlAttributes(f.p))
	if !desktopHtmlHeadFormIncrementHas(f, "effect:write-id") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementContainerRemovesInnerHTMLFirst(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		if !f.removedState {
			t.Fatal("state removal late")
		}
		return f.texts[property], f.step("text:" + property)
	}
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlContainerAttributes(f.p))
	if !f.removedState {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementRemovalPersistsOnAttributeFailure(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.Text = func(control any, property string) (legacy.Text, error) { return nil, f.failure }
	if !errors.Is(RenderLinkDesktopHtmlContainerAttributes(f.p), f.failure) || !f.removedState {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementContainerVirtualChildren(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlContainer(f.p))
	if !desktopHtmlHeadFormIncrementHas(f, "effect:virtual-children") || desktopHtmlHeadFormIncrementHas(f, "effect:base-children") || f.trace[len(f.trace)-1] != "effect:write-end" {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementControlOnlyBegins(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.RenderChildren = nil
	f.p.RenderEndTag = nil
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlControl(f.p))
	if f.trace[len(f.trace)-1] != "effect:write-char" {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementBeginFailureDoesNotWriteCloseChar(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.RenderAttributes = func(control, writer any) error { return f.failure }
	if !errors.Is(RenderLinkDesktopHtmlBeginTag(f.p), f.failure) || !desktopHtmlHeadFormIncrementHas(f, "effect:write-begin") || desktopHtmlHeadFormIncrementHas(f, "effect:write-char") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementContainerFailureDoesNotWriteEnd(t *testing.T) {
	f := desktopHtmlHeadFormIncrementFixtureNew()
	f.p.RenderChildren = func(control, writer any) error { return f.failure }
	if !errors.Is(RenderLinkDesktopHtmlContainer(f.p), f.failure) || desktopHtmlHeadFormIncrementHas(f, "effect:write-end") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopHtmlHeadFormIncrementHeadEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, desktopHtmlHeadFormIncrementFixtureNew, RenderLinkDesktopHtmlHeadChildren)
}
func TestLinkDesktopHtmlHeadFormIncrementFormNormalEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, desktopHtmlHeadFormIncrementFixtureNew, RenderLinkDesktopHtmlFormChildren)
}
func TestLinkDesktopHtmlHeadFormIncrementFormTopEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, func() *desktopHtmlHeadFormIncrementFixture {
		f := desktopHtmlHeadFormIncrementFixtureNew()
		f.top = true
		return f
	}, RenderLinkDesktopHtmlFormChildren)
}
func TestLinkDesktopHtmlHeadFormIncrementFormClearedEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, func() *desktopHtmlHeadFormIncrementFixture {
		f := desktopHtmlHeadFormIncrementFixtureNew()
		f.top = true
		f.clearOnHidden = true
		return f
	}, RenderLinkDesktopHtmlFormChildren)
}
func TestLinkDesktopHtmlHeadFormIncrementSmartNavEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, func() *desktopHtmlHeadFormIncrementFixture {
		f := desktopHtmlHeadFormIncrementFixtureNew()
		f.smart = true
		return f
	}, RenderLinkDesktopHtmlForm)
}
func TestLinkDesktopHtmlHeadFormIncrementContainerEveryFailurePrefix(t *testing.T) {
	desktopHtmlHeadFormIncrementPrefixes(t, desktopHtmlHeadFormIncrementFixtureNew, RenderLinkDesktopHtmlContainer)
}
func TestLinkDesktopHtmlHeadFormIncrementMissingAdaptersStayPending(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*desktopHtmlHeadFormIncrementFixture)
		run       func(LinkDesktopHtmlHeadFormRenderSteps) error
	}{
		{"head-children", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.BaseRenderChildren = nil }, RenderLinkDesktopHtmlHeadChildren},
		{"head-title", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.TitleField = nil }, RenderLinkDesktopHtmlHeadChildren},
		{"head-request", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.Request = nil }, RenderLinkDesktopHtmlHeadChildren},
		{"head-compare", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.StringNotEqual = nil }, RenderLinkDesktopHtmlHeadChildren},
		{"sheet", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.RenderStyleSheetObject = nil }, RenderLinkDesktopHtmlHeadStyleSheet},
		{"form-page", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.Page = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-begin", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.BeginFormRender = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-inner", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.InnerWriter = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-isinst", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.AsHttpWriter = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-config", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.RuntimeConfig = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-end", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.EndFormRender = nil }, RenderLinkDesktopHtmlFormChildren},
		{"form-top-move", func(f *desktopHtmlHeadFormIncrementFixture) { f.top = true; f.p.MoveResponseBufferRangeForward = nil }, RenderLinkDesktopHtmlFormChildren},
		{"smart-resource", func(f *desktopHtmlHeadFormIncrementFixture) { f.smart = true; f.p.GetWebResourceURL = nil }, RenderLinkDesktopHtmlForm},
		{"container-state", func(f *desktopHtmlHeadFormIncrementFixture) { f.p.ViewState = nil }, RenderLinkDesktopHtmlContainerAttributes},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := desktopHtmlHeadFormIncrementFixtureNew()
			c.configure(f)
			if err := c.run(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
				t.Fatal(err)
			}
		})
	}
}
