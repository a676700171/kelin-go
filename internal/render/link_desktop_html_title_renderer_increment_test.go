package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic tree/type/resource providers. No CLR or lifecycle oracle is run.
type desktopHtmlContentIncrementLiteral struct{ text legacy.Text }
type desktopHtmlContentIncrementBound struct{ text legacy.Text }
type desktopHtmlContentIncrementCollection struct {
	name  string
	count int32
	item  any
}
type desktopHtmlContentIncrementControl struct {
	title, literalText, id legacy.Text
	literal, has, delegate bool
	list                   *desktopHtmlContentIncrementCollection
}
type desktopHtmlContentIncrementFixture struct {
	p       LinkDesktopHtmlContentRenderSteps
	c       *desktopHtmlContentIncrementControl
	a, b    *desktopHtmlContentIncrementCollection
	events  []string
	writes  []legacy.Text
	hook    func(string) error
	failure error
}

func (f *desktopHtmlContentIncrementFixture) step(name string) error {
	f.events = append(f.events, name)
	if f.hook != nil {
		return f.hook(name)
	}
	return nil
}
func desktopHtmlContentIncrementNew(t *testing.T) *desktopHtmlContentIncrementFixture {
	t.Helper()
	f := &desktopHtmlContentIncrementFixture{
		a: &desktopHtmlContentIncrementCollection{name: "a"}, b: &desktopHtmlContentIncrementCollection{name: "b"},
		failure: errors.New("synthetic Html content failure"),
	}
	f.c = &desktopHtmlContentIncrementControl{list: f.a}
	f.p = LinkDesktopHtmlContentRenderSteps{
		Control: f.c, Writer: "writer",
		TitleTextField: func(control any) (legacy.Text, error) {
			value := control.(*desktopHtmlContentIncrementControl).title
			return value, f.step("title")
		},
		LiteralTextField: func(control any) (legacy.Text, error) {
			value := control.(*desktopHtmlContentIncrementControl).literalText
			return value, f.step("literal-field")
		},
		HasControls: func(control any) (bool, error) {
			value := control.(*desktopHtmlContentIncrementControl).has
			return value, f.step("has")
		},
		HasRenderDelegate: func(control any) (bool, error) {
			value := control.(*desktopHtmlContentIncrementControl).delegate
			return value, f.step("delegate")
		},
		RenderChildren: func(control, writer any) error { return f.step("children") },
		BeginEnumTag: func(writer any, tag int32) error {
			if tag != 89 {
				t.Fatal(tag)
			}
			return f.step("begin")
		},
		EndTag:    func(writer any) error { return f.step("end") },
		WriteText: func(writer any, value legacy.Text) error { f.writes = append(f.writes, value); return f.step("write") },
		IsLiteralContent: func(control any) (bool, error) {
			value := control.(*desktopHtmlContentIncrementControl).literal
			return value, f.step("is-literal")
		},
		Controls: func(control any) (any, error) {
			list := control.(*desktopHtmlContentIncrementControl).list
			return list, f.step("controls:" + list.name)
		},
		ControlCount: func(controls any) (int32, error) {
			list := controls.(*desktopHtmlContentIncrementCollection)
			value := list.count
			return value, f.step("count:" + list.name)
		},
		ControlItem: func(controls any, index int32) (any, error) {
			if index != 0 {
				t.Fatal(index)
			}
			list := controls.(*desktopHtmlContentIncrementCollection)
			value := list.item
			return value, f.step("item:" + list.name)
		},
		CastLiteralControl: func(value any) (any, error) {
			if err := f.step("cast-literal"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*desktopHtmlContentIncrementLiteral); !ok {
				return nil, f.failure
			}
			return value, nil
		},
		LiteralText: func(control any) (legacy.Text, error) {
			if err := f.step("literal-text"); err != nil {
				return nil, err
			}
			if control == nil {
				return nil, f.failure
			}
			return control.(*desktopHtmlContentIncrementLiteral).text, nil
		},
		AsDataBoundLiteralControl: func(value any) (any, error) {
			if err := f.step("isinst-bound"); err != nil {
				return nil, err
			}
			if _, ok := value.(*desktopHtmlContentIncrementBound); ok {
				return value, nil
			}
			return nil, nil
		},
		CastDataBoundLiteralControl: func(value any) (any, error) {
			if err := f.step("cast-bound"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*desktopHtmlContentIncrementBound); !ok {
				return nil, f.failure
			}
			return value, nil
		},
		DataBoundLiteralText: func(control any) (legacy.Text, error) {
			if err := f.step("bound-text"); err != nil {
				return nil, err
			}
			if control == nil {
				return nil, f.failure
			}
			return control.(*desktopHtmlContentIncrementBound).text, nil
		},
		InnerHtml: func(control any) (legacy.Text, error) {
			return legacy.TextFromString("virtual"), f.step("virtual-inner")
		},
		HtmlDecode: func(value legacy.Text) (legacy.Text, error) { return value, f.step("decode") },
		NewObjectArray: func(length int32) (any, error) {
			if length != 1 {
				t.Fatal(length)
			}
			return make([]any, 1), f.step("new-array")
		},
		ID: func(control any) (legacy.Text, error) {
			value := control.(*desktopHtmlContentIncrementControl).id
			return value, f.step("id")
		},
		SetObjectElement: func(array any, index int32, value any) error {
			array.([]any)[index] = value
			return f.step("set-element")
		},
		ResourceString: func(key legacy.Text, args any) (legacy.Text, error) {
			if key.String() != "Inner_Content_not_literal" || !reflect.DeepEqual(args.([]any)[0], f.c.id) {
				t.Fatal(key, args)
			}
			return legacy.TextFromString("localized"), f.step("resource")
		},
		ThrowHttpException: func(message legacy.Text) error {
			if message.String() != "localized" {
				t.Fatal(message)
			}
			if err := f.step("throw"); err != nil {
				return err
			}
			return f.failure
		},
	}
	return f
}
func desktopHtmlContentIncrementTrace(t *testing.T, f *desktopHtmlContentIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func TestDesktopHtmlContentIncrementTitleTextNullEmptyAndFresh(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	value, err := ReadLinkDesktopHtmlTitleText(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "title")
	f.events = nil
	f.c.title = legacy.Text{}
	f.hook = func(name string) error {
		if len(f.events) == 1 {
			f.c.title = nil
		}
		return nil
	}
	value, err = ReadLinkDesktopHtmlTitleText(f.p)
	if err != nil || value != nil {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "title", "title")
}
func TestDesktopHtmlContentIncrementLiteralTextRawSingleRead(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.literalText = legacy.Text{'&', 0xD800}
	f.hook = func(name string) error { f.c.literalText = nil; return nil }
	value, err := ReadLinkDesktopLiteralControlText(f.p)
	if err != nil || !reflect.DeepEqual(value, legacy.Text{'&', 0xD800}) {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "literal-field")
}
func TestDesktopHtmlContentIncrementLiteralRenderBypassesGetterAndWritesNull(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.p.LiteralText = func(any) (legacy.Text, error) { t.Fatal("virtual getter used"); return nil, nil }
	if err := RenderLinkDesktopLiteralControl(f.p); err != nil || len(f.writes) != 1 || f.writes[0] != nil {
		t.Fatal(err, f.writes)
	}
	desktopHtmlContentIncrementTrace(t, f, "literal-field", "write")
}
func TestDesktopHtmlContentIncrementTitleChildrenSkipsDelegateAndRawText(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.has = true
	f.p.HasRenderDelegate, f.p.TitleTextField = nil, nil
	if err := RenderLinkDesktopHtmlTitle(f.p); err != nil {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "begin", "has", "children", "end")
}
func TestDesktopHtmlContentIncrementTitleDelegatePrecedesRawText(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.delegate = true
	f.p.TitleTextField = nil
	if err := RenderLinkDesktopHtmlTitle(f.p); err != nil {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "begin", "has", "delegate", "children", "end")
}
func TestDesktopHtmlContentIncrementTitleRawTextNullSkipsWrite(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.p.WriteText = nil
	if err := RenderLinkDesktopHtmlTitle(f.p); err != nil {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "begin", "has", "delegate", "title", "end")
}
func TestDesktopHtmlContentIncrementTitleRawEmptyWritesAndFreshNullFlows(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.title = legacy.Text{}
	f.hook = func(name string) error {
		if name == "title" {
			f.c.title = nil
		}
		return nil
	}
	if err := RenderLinkDesktopHtmlTitle(f.p); err != nil || len(f.writes) != 1 || f.writes[0] != nil {
		t.Fatal(err, f.writes)
	}
	desktopHtmlContentIncrementTrace(t, f, "begin", "has", "delegate", "title", "title", "write", "end")
}
func TestDesktopHtmlContentIncrementTitleFailuresNeverClose(t *testing.T) {
	stages := []string{"begin", "has", "delegate", "title", "title", "write", "end"}
	for index := range stages {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			f := desktopHtmlContentIncrementNew(t)
			f.c.title = legacy.TextFromString("raw")
			f.hook = func(name string) error {
				if len(f.events) == index+1 {
					return f.failure
				}
				return nil
			}
			if err := RenderLinkDesktopHtmlTitle(f.p); err != f.failure {
				t.Fatal(err)
			}
			desktopHtmlContentIncrementTrace(t, f, stages[:index+1]...)
		})
	}
}
func TestDesktopHtmlContentIncrementInnerLiteralUsesCastAndVirtualText(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.literal = true
	f.a.item = &desktopHtmlContentIncrementLiteral{text: legacy.TextFromString("<raw&>")}
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != nil || value.String() != "<raw&>" {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "controls:a", "item:a", "cast-literal", "literal-text")
}
func TestDesktopHtmlContentIncrementInnerLiteralNullStillCallsText(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.literal = true
	_, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "controls:a", "item:a", "cast-literal", "literal-text")
}
func TestDesktopHtmlContentIncrementInnerLiteralWrongTypeFailsAtCast(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.literal = true
	f.a.item = "wrong"
	_, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "controls:a", "item:a", "cast-literal")
}
func TestDesktopHtmlContentIncrementInnerBoundUsesFreshListAndItemAfterGate(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.has = true
	f.a.count = 1
	f.a.item = &desktopHtmlContentIncrementBound{text: legacy.TextFromString("old")}
	f.b.item = &desktopHtmlContentIncrementBound{text: legacy.TextFromString("new")}
	f.hook = func(name string) error {
		if name == "isinst-bound" {
			f.c.list = f.b
		}
		return nil
	}
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != nil || value.String() != "new" {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a", "controls:a", "item:a", "isinst-bound", "controls:b", "item:b", "cast-bound", "bound-text")
}
func TestDesktopHtmlContentIncrementInnerBoundReplacementWrongTypeDoesNotReuseGate(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.has = true
	f.a.count = 1
	f.a.item = &desktopHtmlContentIncrementBound{}
	f.hook = func(name string) error {
		if name == "isinst-bound" {
			f.a.item = "wrong"
		}
		return nil
	}
	_, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a", "controls:a", "item:a", "isinst-bound", "controls:a", "item:a", "cast-bound")
}
func TestDesktopHtmlContentIncrementInnerNoHasStillReadsControlsCount(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a")
}
func TestDesktopHtmlContentIncrementInnerCountOtherThanOneSkipsItemThenRecounts(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.has = true
	f.a.count = 2
	f.hook = func(name string) error {
		if name == "count:a" {
			f.c.list = f.b
		}
		return nil
	}
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a", "controls:b", "count:b")
}
func TestDesktopHtmlContentIncrementInnerNonmatchRecountsWithoutCasting(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.c.has = true
	f.a.count = 1
	f.a.item = "not-bound"
	f.hook = func(name string) error {
		if name == "isinst-bound" {
			f.a.count = 0
		}
		return nil
	}
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a", "controls:a", "item:a", "isinst-bound", "controls:a", "count:a")
}
func TestDesktopHtmlContentIncrementInnerNonliteralResourceOrderAndNegativeCount(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.a.count = -1
	f.c.id = legacy.TextFromString("id")
	_, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:a", "count:a", "new-array", "id", "set-element", "resource", "throw")
}
func TestDesktopHtmlContentIncrementInnerResourceFailuresStopInOrder(t *testing.T) {
	stages := []string{"is-literal", "has", "controls:a", "count:a", "new-array", "id", "set-element", "resource", "throw"}
	for index := range stages {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			f := desktopHtmlContentIncrementNew(t)
			f.a.count = 1
			f.hook = func(name string) error {
				if len(f.events) == index+1 {
					return f.failure
				}
				return nil
			}
			_, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
			if err != f.failure {
				t.Fatal(err)
			}
			desktopHtmlContentIncrementTrace(t, f, stages[:index+1]...)
		})
	}
}
func TestDesktopHtmlContentIncrementInnerNilThrowIsPendingNotSuccess(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.a.count = 2
	f.p.ThrowHttpException = func(legacy.Text) error { return nil }
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p)
	if value != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(value, err)
	}
}
func TestDesktopHtmlContentIncrementInnerTextUsesVirtualAndDecoderOnce(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	value, err := ReadLinkDesktopHtmlContainerInnerText(f.p)
	if err != nil || value.String() != "virtual" {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "virtual-inner", "decode")
}
func TestDesktopHtmlContentIncrementInnerTextNullFlowsAndGetterErrorSkipsDecode(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.p.InnerHtml = func(control any) (legacy.Text, error) { return nil, f.step("virtual-null") }
	f.p.HtmlDecode = func(value legacy.Text) (legacy.Text, error) {
		if value != nil {
			t.Fatal(value)
		}
		return nil, f.step("decode-null")
	}
	value, err := ReadLinkDesktopHtmlContainerInnerText(f.p)
	if value != nil || err != nil {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "virtual-null", "decode-null")
	f.events = nil
	f.p.InnerHtml = func(control any) (legacy.Text, error) { return nil, f.failure }
	_, err = ReadLinkDesktopHtmlContainerInnerText(f.p)
	if err != f.failure || len(f.events) != 0 {
		t.Fatal(err, f.events)
	}
}
func TestDesktopHtmlContentIncrementFactoriesUseLiveControlAndWriter(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	other := &desktopHtmlContentIncrementControl{title: legacy.TextFromString("other"), list: f.b}
	f.p.WriteText = func(writer any, value legacy.Text) error {
		if writer != "other-writer" || value.String() != "other" {
			t.Fatal(writer, value)
		}
		return nil
	}
	if err := LinkDesktopHtmlTitleRenderer(f.p)(other, "other-writer"); err != nil {
		t.Fatal(err)
	}
	f.events = nil
	other.literalText = legacy.TextFromString("other")
	if err := LinkDesktopLiteralControlRenderer(f.p)(other, "other-writer"); err != nil {
		t.Fatal(err)
	}
	f.events = nil
	value, err := LinkDesktopHtmlContainerInnerHtmlReader(f.p)(other)
	if err != nil || value == nil || len(value) != 0 || f.p.Control != f.c {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, f, "is-literal", "has", "controls:b", "count:b")
}
func TestDesktopHtmlContentIncrementMissingCallbacksRemainPending(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	f.p.BeginEnumTag = nil
	if err := RenderLinkDesktopHtmlTitle(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f.p.LiteralTextField = nil
	if err := RenderLinkDesktopLiteralControl(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f.p.IsLiteralContent = nil
	if _, err := ReadLinkDesktopHtmlContainerInnerHtml(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f.p.InnerHtml = nil
	if _, err := ReadLinkDesktopHtmlContainerInnerText(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func desktopHtmlContentIncrementActualWriter(t *testing.T) (*LinkDesktopHtmlTextWriter, *legacy.Text) {
	t.Helper()
	output := legacy.Text{}
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		Sink: func(inner any, method, signature string, args ...any) error {
			if len(args) == 1 {
				switch value := args[0].(type) {
				case legacy.Text:
					output = append(output, value...)
				case uint16:
					output = append(output, value)
				}
			}
			if method == "WriteLine" {
				output = append(output, '\r', '\n')
			}
			return nil
		},
	}, "inner", legacy.Text{9}, false)
	if err != nil {
		t.Fatal(err)
	}
	return w, &output
}
func TestDesktopHtmlContentIncrementActualTitleRawUtf16NoEncoding(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	f.c.title = legacy.Text{'&', '<', 0xD800}
	p := LinkDesktopHtmlContentHtmlWriterSteps(f.p)
	p.Writer = w
	if err := RenderLinkDesktopHtmlTitle(p); err != nil {
		t.Fatal(err)
	}
	want := append(legacy.TextFromString("<title>\r\n\t"), f.c.title...)
	want = append(want, legacy.TextFromString("\r\n</title>")...)
	if !reflect.DeepEqual(*output, want) {
		t.Fatal(*output, "want", want)
	}
	desktopHtmlContentIncrementTrace(t, f, "has", "delegate", "title", "title")
}
func TestDesktopHtmlContentIncrementActualTitleChildLiteralBypassesTitleField(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	f.c.has = true
	f.p.TitleTextField = nil
	child := desktopHtmlContentIncrementNew(t)
	child.c.literalText = legacy.TextFromString("child<&")
	childRenderer := LinkDesktopLiteralControlRenderer(LinkDesktopHtmlContentHtmlWriterSteps(child.p))
	f.p.RenderChildren = func(control, writer any) error {
		if control != f.c || writer != w {
			t.Fatal(control, writer)
		}
		return childRenderer(child.c, writer)
	}
	p := LinkDesktopHtmlContentHtmlWriterSteps(f.p)
	p.Writer = w
	if err := RenderLinkDesktopHtmlTitle(p); err != nil || output.String() != "<title>\r\n\tchild<&\r\n</title>" {
		t.Fatal(err, output.String())
	}
	desktopHtmlContentIncrementTrace(t, f, "has")
	desktopHtmlContentIncrementTrace(t, child, "literal-field")
}
func TestDesktopHtmlContentIncrementActualHeadChildTitleSuppressesFallback(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	f.c.title = legacy.TextFromString("real-title")
	titleRenderer := LinkDesktopHtmlTitleRenderer(LinkDesktopHtmlContentHtmlWriterSteps(f.p))
	head := desktopHtmlHeadFormIncrementFixtureNew()
	head.title = f.c
	head.suppression = legacy.TextFromString("true")
	head.p.Writer = w
	head.p.BaseRenderChildren = func(control, writer any) error {
		if control != "control" || writer != w {
			t.Fatal(control, writer)
		}
		return titleRenderer(f.c, writer)
	}
	head.p.CachedTitleField = nil
	if err := RenderLinkDesktopHtmlHeadChildren(head.p); err != nil || output.String() != "<title>\r\n\treal-title\r\n</title>" {
		t.Fatal(err, output.String())
	}
	desktopHtmlContentIncrementTrace(t, f, "has", "delegate", "title", "title")
	desktopHtmlHeadFormIncrementTrace(t, head, []string{"title-field", "page:1", "request", "browser", "capability", "not-equal"})
}
func TestDesktopHtmlContentIncrementActualTitleErrorKeepsWriterPrefix(t *testing.T) {
	f := desktopHtmlContentIncrementNew(t)
	w, output := desktopHtmlContentIncrementActualWriter(t)
	f.hook = func(name string) error {
		if name == "has" {
			return f.failure
		}
		return nil
	}
	p := LinkDesktopHtmlContentHtmlWriterSteps(f.p)
	p.Writer = w
	if err := RenderLinkDesktopHtmlTitle(p); err != f.failure || output.String() != "<title>\r\n" || w.endTagCount != 1 {
		t.Fatal(err, output.String(), w.endTagCount)
	}
	desktopHtmlContentIncrementTrace(t, f, "has")
}
