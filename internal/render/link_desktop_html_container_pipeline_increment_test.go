package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopHtmlContainerPipelineIncrementFixture struct {
	p                 LinkDesktopHtmlHeadFormRenderSteps
	w                 *desktopHtmlWriterIncrementFixture
	trace             []string
	tag               string
	id, client, body  legacy.Text
	attribute, cached legacy.Text
	title, sheet      any
	idReads, tagReads int
	uniqueReads       int
}

// Production writer/encoding, synthetic raw Control/Page fields and events.
func desktopHtmlContainerPipelineIncrementActual(t *testing.T, tag string) *desktopHtmlContainerPipelineIncrementFixture {
	t.Helper()
	f := &desktopHtmlContainerPipelineIncrementFixture{tag: tag, w: desktopHtmlWriterIncrementNew(t, false), body: legacy.TextFromString("body")}
	f.w.w.Host = LinkDesktopHttpUtilityHtmlWriterHost(f.w.w.Host, LinkDesktopHttpUtilityEncodingHost{})
	f.p = LinkDesktopHtmlHeadFormRenderSteps{Control: "template-control", Writer: "template-writer"}
	control := func(v any) {
		if v != "control" {
			t.Fatal("stale control", v)
		}
	}
	writer := func(v any) {
		if v != f.w.w {
			t.Fatal("stale writer", v)
		}
	}
	f.p.TagName = func(v any) (legacy.Text, error) {
		control(v)
		f.tagReads++
		f.trace = append(f.trace, "tag")
		return legacy.TextFromString(f.tag), nil
	}
	f.p.Text = func(v any, property string) (legacy.Text, error) {
		control(v)
		f.trace = append(f.trace, property)
		if property == "ID" {
			f.idReads++
			return f.id, nil
		}
		if property != "ClientID" {
			t.Fatal(property)
		}
		return f.client, nil
	}
	f.p.ViewState = func(v any) (any, error) { control(v); f.trace = append(f.trace, "state"); return "state", nil }
	f.p.RemoveViewStateItem = func(state any, key legacy.Text) error {
		if state != "state" || key.String() != "innerhtml" {
			t.Fatal(state, key)
		}
		f.trace = append(f.trace, "remove-innerhtml")
		return nil
	}
	f.p.Attributes = func(v any) (any, error) {
		control(v)
		f.trace = append(f.trace, "attributes")
		return "attributes", nil
	}
	f.p.RenderAttributeCollection = func(attributes, target any) error {
		writer(target)
		if attributes != "attributes" {
			t.Fatal(attributes)
		}
		f.trace = append(f.trace, "render-attributes")
		if f.attribute != nil {
			return f.p.WriteAttribute(target, legacy.TextFromString("data-x"), f.attribute)
		}
		return nil
	}
	f.p.BaseRenderChildren = func(v, target any) error {
		control(v)
		writer(target)
		f.trace = append(f.trace, "children")
		return f.p.WriteText(target, f.body)
	}
	f.p.TitleField = func(v any) (any, error) { control(v); f.trace = append(f.trace, "title"); return f.title, nil }
	f.p.CachedTitleField = func(v any) (legacy.Text, error) {
		control(v)
		f.trace = append(f.trace, "cached")
		return f.cached, nil
	}
	f.p.StyleSheetField = func(v any) (any, error) { control(v); f.trace = append(f.trace, "sheet"); return f.sheet, nil }
	f.p.Page = func(v any) (any, error) { control(v); f.trace = append(f.trace, "page"); return "page", nil }
	f.p.PageBoolean = func(page any, property string) (bool, error) {
		if page != "page" || property != "SmartNavigation" {
			t.Fatal(page, property)
		}
		f.trace = append(f.trace, "smart")
		return false, nil
	}
	f.p.Request = func(page any) (any, error) { f.trace = append(f.trace, "request"); return "request", nil }
	f.p.Browser = func(request any) (any, error) { f.trace = append(f.trace, "browser"); return "browser", nil }
	f.p.BrowserItem = func(browser any, key legacy.Text) (legacy.Text, error) {
		f.trace = append(f.trace, "capability")
		return nil, nil
	}
	f.p.StringNotEqual = func(left, right legacy.Text) (bool, error) { return !reflect.DeepEqual(left, right), nil }
	f.p.AsHttpWriter = func(inner any) (any, error) {
		if inner != "inner" {
			t.Fatal("wrong InnerWriter", inner)
		}
		f.trace = append(f.trace, "as-http")
		return nil, nil
	}
	f.p.UniqueID = func(v any) (legacy.Text, error) {
		control(v)
		f.uniqueReads++
		return legacy.TextFromString("form1"), nil
	}
	f.p.OnFormRender = func(page any) error { f.trace = append(f.trace, "on-form"); return nil }
	f.p.BeginFormRender = func(page, target any, id legacy.Text) error {
		writer(target)
		f.trace = append(f.trace, "begin-form")
		return nil
	}
	f.p.EndFormRender = func(page, target any, id legacy.Text) error {
		writer(target)
		f.trace = append(f.trace, "end-form")
		return nil
	}
	f.p.OnFormPostRender = func(page any) error { f.trace = append(f.trace, "post-form"); return nil }
	f.p = LinkDesktopHtmlHeadFormHtmlWriterSteps(f.p)
	return f
}

func desktopHtmlContainerPipelineIncrementForm(t *testing.T) (*desktopHtmlContainerPipelineIncrementFixture, *desktopHtmlFormAttrsIncrementFixture) {
	t.Helper()
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	a := desktopHtmlFormAttrsIncrementFixtureNew()
	a.p = LinkDesktopHtmlFormAttributesHtmlWriterSteps(a.p)
	a.p.IsValidFormAttribute = func(writer any, name legacy.Text) (bool, error) {
		if writer != f.w.w {
			t.Fatal(writer)
		}
		return true, nil
	}
	return f, a
}

func TestDesktopHtmlContainerPipelineIncrementControlOnlyRendersBegin(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	f.p.ViewState = func(any) (any, error) { t.Fatal("container state from HtmlControl.Render"); return nil, nil }
	if err := LinkDesktopHtmlControlBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<div>" || f.tagReads != 1 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
	if strings.Contains(strings.Join(f.trace, ","), "children") || f.p.RenderBeginTag != nil || f.p.RenderAttributes != nil {
		t.Fatal("template changed or children rendered", f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementContainerActualRawOutput(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	f.id, f.client, f.attribute = legacy.Text{}, legacy.TextFromString("<&\""), legacy.TextFromString("<&\"")
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<div id=\"<&\"\" data-x=\"<&\"\">body</div>" {
		t.Fatal(err, f.w.output.String())
	}
	want := []string{"tag", "state", "remove-innerhtml", "ID", "ClientID", "attributes", "render-attributes", "children", "tag"}
	if !reflect.DeepEqual(f.trace, want) || f.w.w.attrCount != 0 || f.w.w.endTagCount != 0 {
		t.Fatal(f.trace, f.w.w.attrCount, f.w.w.endTagCount)
	}
}

func TestDesktopHtmlContainerPipelineIncrementContainerNullIDSkipsClient(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "span")
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<span>body</span>" || desktopStyleIncrementCount(f.trace, "ClientID") != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementEndTagReadsFreshTag(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	raw := f.p.BaseRenderChildren
	f.p.BaseRenderChildren = func(control, writer any) error { f.tag = "span"; return raw(control, writer) }
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<div>body</span>" {
		t.Fatal(err, f.w.output.String())
	}
}

func TestDesktopHtmlContainerPipelineIncrementStateFailureKeepsRawBeginPrefix(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	failure := errors.New("state remove")
	f.p.RemoveViewStateItem = func(any, legacy.Text) error { return failure }
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != failure || f.w.output.String() != "<div" || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementMissingAttributesDoesNotClose(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	f.id, f.client = legacy.TextFromString("id"), legacy.TextFromString("client")
	f.p.RenderAttributeCollection = nil
	err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || f.w.output.String() != "<div id=\"client\"" {
		t.Fatal(err, f.w.output.String())
	}
}

func TestDesktopHtmlContainerPipelineIncrementPreservesEveryDerivedSlot(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "ignored")
	var calls []string
	bind := func(name string) func(any, any) error {
		return func(control, writer any) error {
			if control != "control" || writer != f.w.w {
				t.Fatal(control, writer)
			}
			calls = append(calls, name)
			return nil
		}
	}
	f.p.RenderBeginTag, f.p.RenderAttributes = bind("begin"), bind("attributes")
	f.p.RenderChildren, f.p.RenderEndTag = bind("children"), bind("end")
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != nil || !reflect.DeepEqual(calls, []string{"begin", "children", "end"}) || len(f.trace) != 0 {
		t.Fatal(err, calls, f.trace)
	}
	f.p.RenderBeginTag = nil
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != nil || !reflect.DeepEqual(calls, []string{"begin", "children", "end", "attributes", "children", "end"}) {
		t.Fatal(err, calls)
	}
}

func TestDesktopHtmlContainerPipelineIncrementChildrenErrorNoFinally(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "div")
	failure := errors.New("children")
	f.p.BaseRenderChildren = func(control, writer any) error {
		if err := f.p.WriteText(writer, legacy.TextFromString("prefix")); err != nil {
			return err
		}
		return failure
	}
	if err := LinkDesktopHtmlContainerBaseRenderer(f.p)("control", f.w.w); err != failure || f.w.output.String() != "<div>prefix" || f.tagReads != 1 {
		t.Fatal(err, f.w.output.String(), f.tagReads)
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadFallbackIsRaw(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	f.cached = legacy.TextFromString("<&raw>")
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<head>body<title><&raw></title></head>" || desktopStyleIncrementCount(f.trace, "cached") != 2 || f.w.w.endTagCount != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadActualTitlePreventsFallback(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	content := LinkDesktopHtmlContentHtmlWriterSteps(LinkDesktopHtmlContentRenderSteps{
		TitleTextField:    func(control any) (legacy.Text, error) { return legacy.TextFromString("<original>"), nil },
		HasControls:       func(control any) (bool, error) { return false, nil },
		HasRenderDelegate: func(control any) (bool, error) { return false, nil },
	})
	f.p.BaseRenderChildren = func(control, writer any) error {
		f.title = "title-control"
		return LinkDesktopHtmlTitleRenderer(content)(f.title, writer)
	}
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != nil || f.w.output.String() != "<head><title><original></title></head>" || desktopStyleIncrementCount(f.trace, "cached") != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadFailureLeavesTitleFrame(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	failure := errors.New("cached title")
	f.p.CachedTitleField = func(any) (legacy.Text, error) { return nil, failure }
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != failure || f.w.output.String() != "<head>body<title>" || f.w.w.endTagCount != 1 || f.tagReads != 1 {
		t.Fatal(err, f.w.output.String(), f.w.w.endTagCount)
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadNullPageDoesNotSkipRequest(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	failure := errors.New("null page request")
	f.p.Page = func(any) (any, error) { return nil, nil }
	f.p.Request = func(page any) (any, error) {
		if page != nil {
			t.Fatal(page)
		}
		return nil, failure
	}
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != failure || f.w.output.String() != "<head>body<title></title>" {
		t.Fatal(err, f.w.output.String())
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadKeepsUnpairedUTF16(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	f.body = legacy.Text{0xd800}
	f.cached = legacy.Text{0xdc00, '&'}
	want := append(legacy.TextFromString("<head>"), 0xd800)
	want = append(want, legacy.TextFromString("<title>")...)
	want = append(want, 0xdc00, '&')
	want = append(want, legacy.TextFromString("</title></head>")...)
	if err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w); err != nil || !reflect.DeepEqual(f.w.output, want) {
		t.Fatal(err, f.w.output, want)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormActualAttributesAndChildren(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.GetActionAttribute = func(control any) (legacy.Text, error) { return legacy.TextFromString("/<&\""), nil }
	if err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w); err != nil || f.w.output.String() != "<form name=\"name\" method=\"post\" action=\"/&lt;&amp;&quot;\">body</form>" || f.uniqueReads != 2 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
	want := []string{"page", "smart", "tag", "page", "browser", "state", "remove-innerhtml", "ID", "attributes", "render-attributes", "page", "on-form", "begin-form", "as-http", "children", "end-form", "post-form", "tag"}
	if !reflect.DeepEqual(f.trace, want) || !reflect.DeepEqual(a.removed, []legacy.Text{legacy.TextFromString("name"), legacy.TextFromString("method"), legacy.TextFromString("action")}) || f.p.BaseContainerRender != nil || a.p.Host.Writer != "writer" {
		t.Fatal(f.trace, a.removed, a.p.Host.Writer)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormMissingAttributeProviderKeepsPrefix(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	err := LinkDesktopHtmlFormBaseRenderer(f.p, LinkDesktopHtmlFormAttributesSteps{})("control", f.w.w)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || f.w.output.String() != "<form" || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormMissingIsValidIsPending(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.IsValidFormAttribute = nil
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || f.w.output.String() != "<form" || len(a.removed) != 0 {
		t.Fatal(err, f.w.output.String(), a.removed)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormBeginPageFailureNoChildrenOrClose(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	failure := errors.New("begin Page form")
	f.p.BeginFormRender = func(page, writer any, id legacy.Text) error { return failure }
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != failure || f.w.output.String() != "<form name=\"name\" method=\"post\" action=\"addUser.aspx?siteid=1\">" || desktopStyleIncrementCount(f.trace, "children") != 0 || f.tagReads != 1 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormEndPageFailureNoPostOrClose(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	failure := errors.New("end Page form")
	f.p.EndFormRender = func(page, writer any, id legacy.Text) error { return failure }
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != failure || !strings.HasSuffix(f.w.output.String(), ">body") || strings.Contains(f.w.output.String(), "</form>") || desktopStyleIncrementCount(f.trace, "post-form") != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormActualWriterEncodingFailurePrefix(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	failure := errors.New("attribute encode")
	f.w.w.Host.HtmlAttributeEncodeTo = func(value legacy.Text, writer any, internal bool) error {
		if err := f.w.w.Host.Sink(writer, "Write", "2001010E", legacy.TextFromString("partial")); err != nil {
			return err
		}
		return failure
	}
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != failure || f.w.output.String() != "<form name=\"name\" method=\"post\" action=\"partial" || len(a.removed) != 2 || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), a.removed)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormNullPageFailsBeforeTag(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	failure := errors.New("Form_Needs_Page")
	f.p.Page = func(any) (any, error) { return nil, nil }
	f.p.FormNeedsPage = func() error { return failure }
	if err := LinkDesktopHtmlFormBaseRenderer(f.p, LinkDesktopHtmlFormAttributesSteps{})("control", f.w.w); err != failure || len(f.w.output) != 0 || f.tagReads != 0 {
		t.Fatal(err, f.w.output, f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormKeepsNonvirtualHostContainerBinding(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	f.p.BaseContainerRender = func(control, writer any) error {
		if control != "control" || writer != f.w.w {
			t.Fatal(control, writer)
		}
		return f.p.WriteText(writer, legacy.TextFromString("host-base"))
	}
	if err := LinkDesktopHtmlFormBaseRenderer(f.p, LinkDesktopHtmlFormAttributesSteps{})("control", f.w.w); err != nil || f.w.output.String() != "host-base" || f.tagReads != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementWriterBindingRetainsWriteOverloads(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	var signatures []string
	f.w.w.Overrides.Write = func(w *LinkDesktopHtmlTextWriter, method, signature string, args ...any) error {
		signatures = append(signatures, method+":"+signature)
		return w.BaseWriteOverload(method, signature, args...)
	}
	if err := f.p.WriteText(f.w.w, legacy.Text{0xd800}); err != nil {
		t.Fatal(err)
	}
	if err := f.p.WriteChar(f.w.w, 0xdc00); err != nil {
		t.Fatal(err)
	}
	if err := f.p.WriteLineText(f.w.w, legacy.Text{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(signatures, []string{"Write:2001010E", "Write:20010103", "WriteLine:2001010E"}) || !reflect.DeepEqual(f.w.output, legacy.Text{0xd800, 0xdc00, '\r', '\n'}) {
		t.Fatal(signatures, f.w.output)
	}
}

func TestDesktopHtmlContainerPipelineIncrementInnerWriterIsFreshNotCachedClassification(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	if err := f.w.w.SetInnerWriter("new-inner"); err != nil {
		t.Fatal(err)
	}
	inner, err := f.p.InnerWriter(f.w.w)
	if err != nil || inner != "new-inner" {
		t.Fatal(inner, err)
	}
}

func TestDesktopHtmlContainerPipelineIncrementOutputBindingRejectsUnboundWriter(t *testing.T) {
	p := LinkDesktopHtmlHeadFormHtmlWriterSteps(LinkDesktopHtmlHeadFormRenderSteps{})
	for _, writer := range []any{nil, "writer", (*LinkDesktopHtmlTextWriter)(nil)} {
		if err := p.WriteBeginTag(writer, legacy.TextFromString("head")); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(writer, err)
		}
		if _, err := p.InnerWriter(writer); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(writer, err)
		}
	}
}

func TestDesktopHtmlContainerPipelineIncrementHeadProductionStylesheetWrapper(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "head")
	f.sheet = "sheet"
	sheet := LinkDesktopHtmlHeadStylesheetRenderSteps{
		StylesField:         func(sheet any) (any, error) { return nil, nil },
		SelectorStylesField: func(sheet any) (any, error) { return nil, nil },
		CSSStyleStringField: func(sheet any) (legacy.Text, error) {
			if sheet != "sheet" {
				t.Fatal(sheet)
			}
			return legacy.TextFromString(".x{color:red;}"), nil
		},
	}
	sheet = LinkDesktopHtmlHeadStylesheetWriterSteps(sheet, LinkDesktopCssTextWriterHost{TextWriterConstruct: func() error { return nil }}, nil)
	f.p = LinkDesktopHtmlHeadStylesheetSteps(f.p, sheet)
	err := LinkDesktopHtmlHeadBaseRenderer(f.p)("control", f.w.w)
	want := "<head>body<title></title><style type=\"text/css\">\r\n\t.x{color:red;}\r\n</style></head>"
	if err != nil || f.w.output.String() != want || desktopStyleIncrementCount(f.trace, "sheet") != 2 || f.w.w.endTagCount != 0 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormSmartPrefixUsesProductionLineAndEncoders(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	f.p.PageBoolean = func(page any, property string) (bool, error) { return true, nil }
	f.p.SetAttribute = func(control any, name, value legacy.Text) error {
		if control != "control" || name.String() != "__smartNavEnabled" || value.String() != "true" {
			t.Fatal(control, name, value)
		}
		return nil
	}
	f.p.NewStringBuilder = func(value legacy.Text) (any, error) {
		copy := append(legacy.Text{}, value...)
		return &copy, nil
	}
	f.p.StringBuilderAppend = func(builder any, value legacy.Text) (any, error) {
		text := builder.(*legacy.Text)
		*text = append(*text, value...)
		return "ignored-other-builder", nil
	}
	f.p.StringBuilderToString = func(builder any) (legacy.Text, error) { return *builder.(*legacy.Text), nil }
	f.p.ClientScript = func(page any) (any, error) { return "client", nil }
	f.p.HtmlFormType = func() (any, error) { return "form-type", nil }
	f.p.GetWebResourceURL = func(client, typ any, resource legacy.Text) (legacy.Text, error) {
		if resource.String() != "SmartNav.htm" {
			t.Fatal(resource)
		}
		return legacy.TextFromString("/a b?x=<&"), nil
	}
	f.p.HtmlAttributeEncode = EncodeLinkDesktopHttpAttribute
	f.p.URLEncodeSpaces = func(value legacy.Text) (legacy.Text, error) { return EncodeLinkDesktopHttpUrlSpaces(value), nil }
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	want := "<IFRAME id=\"__hifSmartNav\" name=\"__hifSmartNav\" style=\"display:none\" src=\"/a%20b?x=&lt;&amp;\"></IFRAME>\r\n<form name=\"name\" method=\"post\" action=\"addUser.aspx?siteid=1\">body</form>"
	if err != nil || f.w.output.String() != want {
		t.Fatal(err, f.w.output.String())
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormTopBranchUsesOriginalMoveCoordinates(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	var trace []string
	var moved [3]int32
	reads := 0
	f.p.AsHttpWriter = func(inner any) (any, error) { return "http", nil }
	f.p.Context = func(control any) (any, error) { return "context", nil }
	f.p.RuntimeConfig = func(context any) (any, error) { return "config", nil }
	f.p.PagesSection = func(config any) (any, error) { return "pages", nil }
	f.p.RenderAllHiddenFieldsAtTopOfForm = func(section any) (bool, error) { return true, nil }
	f.p.SetHasBeenClearedRecently = func(http any, value bool) error {
		if http != "http" || value {
			t.Fatal(http, value)
		}
		trace = append(trace, "set-false")
		return nil
	}
	f.p.ResponseBufferCountAfterFlush = func(http any) (int32, error) {
		values := []int32{3, 8, 11}
		value := values[reads]
		reads++
		trace = append(trace, "count")
		return value, nil
	}
	f.p.EndFormRenderHiddenFields = func(page, writer any, id legacy.Text) error { trace = append(trace, "hidden"); return nil }
	f.p.HasBeenClearedRecently = func(http any) (bool, error) { trace = append(trace, "cleared"); return false, nil }
	f.p.MoveResponseBufferRangeForward = func(http any, start, length, destination int32) error {
		moved = [3]int32{start, length, destination}
		trace = append(trace, "move")
		return nil
	}
	f.p.EndFormRenderArrayAndExpandoAttribute = func(page, writer any, id legacy.Text) error { trace = append(trace, "array"); return nil }
	f.p.EndFormRenderPostBackAndWebFormsScript = func(page, writer any, id legacy.Text) error { trace = append(trace, "scripts"); return nil }
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != nil || moved != [3]int32{8, 3, 3} || f.uniqueReads != 4 || !reflect.DeepEqual(trace, []string{"set-false", "count", "count", "hidden", "cleared", "count", "move", "array", "scripts"}) || desktopStyleIncrementCount(f.trace, "end-form") != 0 {
		t.Fatal(err, moved, trace, f.trace)
	}
}

func TestDesktopHtmlContainerPipelineIncrementFormAttributesFinallyReplacesBodyError(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.keys = []any{legacy.TextFromString("x")}
	bodyFailure, finalFailure := errors.New("valid attribute"), errors.New("dispose keys")
	a.p.IsValidFormAttribute = func(writer any, name legacy.Text) (bool, error) { return false, bodyFailure }
	a.errorsAt["effect:dispose:keys"] = finalFailure
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != finalFailure || f.w.output.String() != "<form" || len(a.removed) != 0 || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), a.removed)
	}
}
