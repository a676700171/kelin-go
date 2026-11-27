package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Deliberate synthetic TagKey providers are not TextBox getter evidence.
func desktopInputRendererIncrementWeb(t *testing.T, control, writer any) (LinkDesktopWebControlRenderSteps, *[]string) {
	t.Helper()
	trace := []string{}
	owner := func(c any) {
		if c != control {
			t.Fatal(c, "want control", control)
		}
	}
	p := LinkDesktopWebControlRenderSteps{
		Control: "template-control", Writer: "template-writer",
		Text:              func(c any, property string) (legacy.Text, error) { owner(c); return nil, nil },
		Boolean:           func(c any, property string) (bool, error) { owner(c); return property == "Enabled", nil },
		WebControlFlag:    func(c any, mask int32) (bool, error) { owner(c); return false, nil },
		HasAttributeState: func(c any) (bool, error) { owner(c); return false, nil },
		StoredTagKey:      func(c any) (int32, error) { owner(c); trace = append(trace, "stored-key"); return 47, nil },
		BeginEnumTag: func(w any, key int32) error {
			if w != writer || key != 47 {
				t.Fatal(w, key)
			}
			trace = append(trace, "begin")
			return nil
		},
		EndTag: func(w any) error {
			if w != writer {
				t.Fatal(w)
			}
			trace = append(trace, "end")
			return nil
		},
		RenderChildren: func(any, any) error { t.Fatal("generic child renderer entered for input"); return nil },
	}
	return p, &trace
}

func TestDesktopInputRendererIncrementButtonUsesInheritedPipelineAndEmptyContents(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	b.p.BaseAddAttributesToRender = nil
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != nil {
		t.Fatal(err)
	}
	if b.registered != 1 || len(*trace) < 2 || !reflect.DeepEqual((*trace)[len(*trace)-2:], []string{"begin", "end"}) {
		t.Fatal(b.registered, *trace)
	}
}

func TestDesktopInputRendererIncrementButtonMissingOptionsUsesOriginalBaseGetter(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	b.p.GetPostBackOptions = nil
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != nil || b.options.fields["ClientSubmit"] != false {
		t.Fatal(err, b.options.fields)
	}
	if desktopStyleIncrementCount(b.trace, "new-options") != 1 || desktopStyleIncrementCount(*trace, "end") != 1 {
		t.Fatal(b.trace, *trace)
	}
}

func TestDesktopInputRendererIncrementButtonExplicitOptionsFailureIsPreserved(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	b.p.GetPostBackOptions = func() (any, error) { return nil, b.failure }
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != b.failure || len(*trace) != 0 || desktopStyleIncrementCount(b.trace, "new-options") != 0 {
		t.Fatal(err, *trace, b.trace)
	}
}

func TestDesktopInputRendererIncrementButtonConstructorFailureDoesNotBegin(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	b.p.GetPostBackOptions = nil
	b.p.NewPostBackOptions = func(any, legacy.Text) (any, error) { return nil, b.failure }
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != b.failure || len(*trace) != 0 {
		t.Fatal(err, *trace)
	}
}

func TestDesktopInputRendererIncrementButtonExplicitContentsOverrideRunsOnce(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	calls := 0
	w.RenderContents = func(control, writer any) error {
		if control != b.control || writer != "writer" {
			t.Fatal(control, writer)
		}
		calls++
		return nil
	}
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != nil || calls != 1 || desktopStyleIncrementCount(*trace, "end") != 1 {
		t.Fatal(err, calls, *trace)
	}
}

func TestDesktopInputRendererIncrementButtonVirtualBeginEndArePreserved(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	seen := [][2]any{}
	stage := func(c, w any) error { seen = append(seen, [2]any{c, w}); return nil }
	w := LinkDesktopWebControlRenderSteps{RenderBeginTag: stage, RenderEndTag: stage}
	if err := LinkDesktopStandardButtonRenderer(b.p, w)("actual", "sink"); err != nil || !reflect.DeepEqual(seen, [][2]any{{"actual", "sink"}, {"actual", "sink"}}) || len(b.trace) != 0 {
		t.Fatal(err, seen, b.trace)
	}
}

func TestDesktopInputRendererIncrementButtonBaseAttributeFailureKeepsPrefix(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	b.p.BaseAddAttributesToRender = func(any, any) error { return b.failure }
	w, trace := desktopInputRendererIncrementWeb(t, b.control, "writer")
	if err := LinkDesktopStandardButtonRenderer(b.p, w)(b.control, "writer"); err != b.failure || len(*trace) != 0 || b.added[37].String() != "caption" || b.registered != 1 {
		t.Fatal(err, *trace, b.added, b.registered)
	}
}

func TestDesktopInputRendererIncrementTextBoxUsesResolvedTagAndBaseAttributes(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.BaseAddAttributesToRender = nil
	f.p.RenderBeginTag, f.p.RenderEndTag = nil, nil
	w, trace := desktopInputRendererIncrementWeb(t, "control", "writer")
	w.TagKey = func(control any) (int32, error) {
		if control != "control" {
			t.Fatal(control)
		}
		return 47, nil
	}
	if err := LinkDesktopStandardTextBoxRenderer(f.p, w)("control", "writer"); err != nil || f.encodes != 0 || f.registrations != 1 || !reflect.DeepEqual(*trace, []string{"begin", "end"}) {
		t.Fatal(err, f.encodes, f.registrations, *trace)
	}
}

func TestDesktopInputRendererIncrementTextBoxMissingTagDoesNotReadBaseStoredKey(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.BaseAddAttributesToRender = nil
	f.p.RenderBeginTag, f.p.RenderEndTag = nil, nil
	w, trace := desktopInputRendererIncrementWeb(t, "control", "writer")
	w.StoredTagKey = func(any) (int32, error) { t.Fatal("TextBox incorrectly used base stored TagKey"); return 47, nil }
	if err := LinkDesktopStandardTextBoxRenderer(f.p, w)("control", "writer"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(*trace) != 0 || f.added[37].String() != "hello" {
		t.Fatal(err, *trace, f.added)
	}
}

func TestDesktopInputRendererIncrementTextBoxBeginCanChangeFreshTextMode(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.RenderBeginTag = func(control, writer any) error {
		if control != "control" || writer != "writer" {
			t.Fatal(control, writer)
		}
		f.ints["TextMode"] = 1
		return f.step("derived-begin")
	}
	if err := LinkDesktopStandardTextBoxRenderer(f.p, LinkDesktopWebControlRenderSteps{})("control", "writer"); err != nil || f.encodes != 1 || !reflect.DeepEqual(f.trace, []string{"derived-begin", "int:TextMode", "text:Text", "html-encode", "end"}) {
		t.Fatal(err, f.encodes, f.trace)
	}
}

func TestDesktopInputRendererIncrementTextBoxEncodeFailureDoesNotEnd(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	f.p.Output.HtmlEncode = func(legacy.Text, any) error { return f.failure }
	if err := LinkDesktopStandardTextBoxRenderer(f.p, LinkDesktopWebControlRenderSteps{})("control", "writer"); err != f.failure || desktopStyleIncrementCount(f.trace, "end") != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopInputRendererIncrementTextBoxWebBeginEndOverridesReceiveActualOwner(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.RenderBeginTag, f.p.RenderEndTag = nil, nil
	seen := [][2]any{}
	stage := func(c, w any) error { seen = append(seen, [2]any{c, w}); return nil }
	w := LinkDesktopWebControlRenderSteps{RenderBeginTag: stage, RenderEndTag: stage}
	if err := LinkDesktopStandardTextBoxRenderer(f.p, w)("actual-control", "actual-writer"); err != nil || !reflect.DeepEqual(seen, [][2]any{{"actual-control", "actual-writer"}, {"actual-control", "actual-writer"}}) {
		t.Fatal(err, seen)
	}
}

func TestDesktopInputRendererIncrementTextBoxExplicitBeginFailureStopsBeforeMode(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.RenderBeginTag = func(any, any) error { return f.failure }
	if err := LinkDesktopStandardTextBoxRenderer(f.p, LinkDesktopWebControlRenderSteps{})("control", "writer"); err != f.failure || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestDesktopInputRendererIncrementTextBoxFactoryDoesNotMutateTemplate(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	seen := [][2]any{}
	stage := func(c, w any) error { seen = append(seen, [2]any{c, w}); return nil }
	f.p.RenderBeginTag, f.p.RenderEndTag = stage, stage
	render := LinkDesktopStandardTextBoxRenderer(f.p, LinkDesktopWebControlRenderSteps{})
	if err := render("one", "sink1"); err != nil {
		t.Fatal(err)
	}
	if err := render("two", "sink2"); err != nil {
		t.Fatal(err)
	}
	if f.p.Control != "control" || f.p.Writer != "writer" || !reflect.DeepEqual(seen, [][2]any{{"one", "sink1"}, {"one", "sink1"}, {"two", "sink2"}, {"two", "sink2"}}) {
		t.Fatal(f.p.Control, f.p.Writer, seen)
	}
}

func TestDesktopInputRendererIncrementActualWriterTextBoxSingleLine(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	f.p.Output = LinkDesktopHtmlTextWriterStandardOutput()
	f.p.BaseAddAttributesToRender = nil
	f.p.RenderBeginTag, f.p.RenderEndTag = nil, nil
	web, _ := desktopInputRendererIncrementWeb(t, "control", w.w)
	web = LinkDesktopDropDownListHtmlWriterSteps(web)
	web.TagKey = func(any) (int32, error) { return 47, nil }
	if err := LinkDesktopStandardTextBoxRenderer(f.p, web)("control", w.w); err != nil || w.output.String() != "<input name=\"tb_title\" type=\"text\" value=\"hello\" />" || f.registrations != 1 || w.w.endTagCount != 0 {
		t.Fatal(err, w.output.String(), f.registrations, w.w.endTagCount)
	}
}

func TestDesktopInputRendererIncrementActualWriterButtonAttributesAndEmptyContents(t *testing.T) {
	b := desktopStandardButtonIncrementFixtureNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	b.p.Output = LinkDesktopHtmlTextWriterStandardOutput()
	b.p.GetPostBackOptions = nil
	b.p.BaseAddAttributesToRender = nil
	web, _ := desktopInputRendererIncrementWeb(t, b.control, w.w)
	web = LinkDesktopDropDownListHtmlWriterSteps(web)
	if err := LinkDesktopStandardButtonRenderer(b.p, web)(b.control, w.w); err != nil || w.output.String() != "<input type=\"submit\" name=\"bt_ok\" value=\"caption\" onclick=\"CheckSave();postback;\" />" || b.registered != 1 || w.w.endTagCount != 0 {
		t.Fatal(err, w.output.String(), b.registered, w.w.endTagCount)
	}
}
