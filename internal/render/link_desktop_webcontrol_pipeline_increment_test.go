package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic owners/sinks only; existing production bodies perform the routing.
func desktopWebPipelineIncrementNew() *desktopWebControlIncrementFixture {
	f := desktopWebControlIncrementFixtureNew()
	f.storedKey = 76
	f.p.TagKey, f.p.TagName = nil, nil
	f.p.AddAttributesToRender = nil
	f.p.RenderBeginTag, f.p.RenderContents, f.p.RenderEndTag = nil, nil, nil
	return f
}

func TestDesktopWebPipelineIncrementBaseRenderUsesAllThreeStages(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || f.writes[0].kind != "begin-enum" || f.writes[0].key != 76 {
		t.Fatal(f.writes)
	}
	if len(f.trace) < 2 || !reflect.DeepEqual(f.trace[len(f.trace)-2:], []string{"children", "end"}) {
		t.Fatal(f.trace)
	}
}

func TestDesktopWebPipelineIncrementBaseTagNameUsesFreshField(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.storedKey = 0
	f.storedName = legacy.TextFromString("custom")
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || f.writes[0].kind != "begin-name" || f.writes[0].name.String() != "custom" {
		t.Fatal(f.writes)
	}
	reads := 0
	for _, stage := range f.trace {
		if stage == "field-name" {
			reads++
		}
	}
	if reads != 2 {
		t.Fatal(reads, f.trace)
	}
}

func TestDesktopWebPipelineIncrementAttributeOverrideCanChangeTagBeforeBegin(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.p.AddAttributesToRender = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		f.storedKey = 0
		f.storedName = legacy.TextFromString("changed")
		return nil
	}
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != nil || len(f.writes) != 1 || f.writes[0].name.String() != "changed" {
		t.Fatal(err, f.writes)
	}
}

func TestDesktopWebPipelineIncrementExplicitVirtualSlotsAreNotReplaced(t *testing.T) {
	trace := []string{}
	owner := func(control any) {
		if control != "actual-control" {
			t.Fatal(control)
		}
	}
	stage := func(name string) func(any, any) error {
		return func(control, writer any) error {
			owner(control)
			if writer != "actual-writer" {
				t.Fatal(writer)
			}
			trace = append(trace, name)
			return nil
		}
	}
	p := LinkDesktopWebControlBaseRenderSteps(LinkDesktopWebControlRenderSteps{
		TagKey:                func(control any) (int32, error) { owner(control); trace = append(trace, "key"); return -12, nil },
		TagName:               func(control any) (legacy.Text, error) { owner(control); trace = append(trace, "name"); return nil, nil },
		AddAttributesToRender: stage("attributes"), RenderBeginTag: stage("begin"),
		RenderContents: stage("contents"), RenderEndTag: stage("end"),
	})
	if key, err := p.TagKey("actual-control"); err != nil || key != -12 {
		t.Fatal(key, err)
	}
	if name, err := p.TagName("actual-control"); err != nil || name != nil {
		t.Fatal(name, err)
	}
	if err := p.AddAttributesToRender("actual-control", "actual-writer"); err != nil {
		t.Fatal(err)
	}
	if err := LinkDesktopWebControlBaseRenderer(p)("actual-control", "actual-writer"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(trace, []string{"key", "name", "attributes", "begin", "contents", "end"}) {
		t.Fatal(trace)
	}
}

func TestDesktopWebPipelineIncrementBaseSlotsForwardActualArguments(t *testing.T) {
	control, writer := "actual-control", "actual-writer"
	p := LinkDesktopWebControlRenderSteps{Control: "template-control", Writer: "template-writer"}
	check := func(c any) {
		if c != control {
			t.Fatal(c)
		}
	}
	p.Text = func(c any, property string) (legacy.Text, error) { check(c); return nil, nil }
	p.Boolean = func(c any, property string) (bool, error) { check(c); return property == "Enabled", nil }
	p.WebControlFlag = func(c any, mask int32) (bool, error) { check(c); return false, nil }
	p.HasAttributeState = func(c any) (bool, error) { check(c); return false, nil }
	p.StoredTagKey = func(c any) (int32, error) { check(c); return 74, nil }
	p.StoredTagName = func(c any) (legacy.Text, error) { check(c); return legacy.TextFromString("cached"), nil }
	seen := []string{}
	p.BeginEnumTag = func(w any, key int32) error {
		if w != writer || key != 74 {
			t.Fatal(w, key)
		}
		seen = append(seen, "begin")
		return nil
	}
	p.RenderChildren = func(c, w any) error {
		check(c)
		if w != writer {
			t.Fatal(w)
		}
		seen = append(seen, "children")
		return nil
	}
	p.EndTag = func(w any) error {
		if w != writer {
			t.Fatal(w)
		}
		seen = append(seen, "end")
		return nil
	}
	bound := LinkDesktopWebControlBaseRenderSteps(p)
	if name, err := bound.TagName(control); err != nil || name.String() != "cached" {
		t.Fatal(name, err)
	}
	if err := LinkDesktopWebControlBaseRenderer(bound)(control, writer); err != nil {
		t.Fatal(err)
	}
	if p.Control != "template-control" || p.Writer != "template-writer" || !reflect.DeepEqual(seen, []string{"begin", "children", "end"}) {
		t.Fatal(p.Control, p.Writer, seen)
	}
}

func TestDesktopWebPipelineIncrementFactoryDoesNotShareCallOwners(t *testing.T) {
	seen := [][2]any{}
	stage := func(c, w any) error { seen = append(seen, [2]any{c, w}); return nil }
	render := LinkDesktopWebControlBaseRenderer(LinkDesktopWebControlRenderSteps{
		RenderBeginTag: stage, RenderContents: stage, RenderEndTag: stage,
	})
	for _, pair := range [][2]any{{"one", "sink1"}, {"two", "sink2"}} {
		if err := render(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(seen, [][2]any{{"one", "sink1"}, {"one", "sink1"}, {"one", "sink1"}, {"two", "sink2"}, {"two", "sink2"}, {"two", "sink2"}}) {
		t.Fatal(seen)
	}
}

func TestDesktopWebPipelineIncrementAttributeFailureDoesNotBeginOrClose(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.p.AddAttributesToRender = func(any, any) error { return f.failure }
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != f.failure || len(f.trace) != 0 || len(f.writes) != 0 {
		t.Fatal(err, f.trace, f.writes)
	}
}

func TestDesktopWebPipelineIncrementContentsFailureKeepsOpenTag(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.p.RenderChildren = func(any, any) error { return f.failure }
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != f.failure || len(f.writes) != 1 || desktopWebControlIncrementHas(f, "end") {
		t.Fatal(err, f.writes, f.trace)
	}
}

func TestDesktopWebPipelineIncrementVirtualBeginFailureStopsAllLaterStages(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.p.RenderBeginTag = func(any, any) error { return f.failure }
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != f.failure || len(f.trace) != 0 || len(f.writes) != 0 {
		t.Fatal(err, f.trace, f.writes)
	}
}

func TestDesktopWebPipelineIncrementEndFailureIsNotRetried(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	endCalls := 0
	f.p.EndTag = func(any) error { endCalls++; return f.failure }
	if err := LinkDesktopWebControlBaseRenderer(f.p)("control", "writer"); err != f.failure || endCalls != 1 || !desktopWebControlIncrementHas(f, "children") || len(f.writes) != 1 {
		t.Fatal(err, endCalls, f.trace, f.writes)
	}
}

func TestDesktopWebPipelineIncrementMissingBaseFieldsRemainPending(t *testing.T) {
	p := LinkDesktopWebControlBaseRenderSteps(LinkDesktopWebControlRenderSteps{})
	if _, err := p.TagKey("owner"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := p.TagName("owner"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := LinkDesktopWebControlBaseRenderer(p)("owner", "sink"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopWebPipelineIncrementStyleBridgeUsesActualVirtualOverloadOwner(t *testing.T) {
	seen := []any{}
	p := LinkDesktopWebControlStyleRendererSteps(LinkDesktopWebControlRenderSteps{}, LinkDesktopStyleRenderSteps{
		Style: "template-style", Writer: "template-writer", Resolver: "template-resolver",
		AddAttributesToRender: func(style, writer, owner any) error { seen = []any{style, writer, owner}; return nil },
	})
	if err := p.StyleAddAttributesToRender("actual-style", "actual-writer", "actual-control"); err != nil || !reflect.DeepEqual(seen, []any{"actual-style", "actual-writer", "actual-control"}) {
		t.Fatal(err, seen)
	}
}

func TestDesktopWebPipelineIncrementStyleBridgePreservesExplicitDispatcher(t *testing.T) {
	failure := errors.New("explicit dispatcher")
	p := LinkDesktopWebControlStyleRendererSteps(LinkDesktopWebControlRenderSteps{
		StyleAddAttributesToRender: func(any, any, any) error { return failure },
	}, LinkDesktopStyleRenderSteps{AddAttributesToRender: func(any, any, any) error { t.Fatal("replaced explicit dispatcher"); return nil }})
	if err := p.StyleAddAttributesToRender("s", "w", "c"); err != failure {
		t.Fatal(err)
	}
}

func TestDesktopWebPipelineIncrementStyleBridgeNullFailsBeforeVirtualDispatch(t *testing.T) {
	p := LinkDesktopWebControlStyleRendererSteps(LinkDesktopWebControlRenderSteps{}, LinkDesktopStyleRenderSteps{
		AddAttributesToRender: func(any, any, any) error { t.Fatal("entered null Style"); return nil },
	})
	var exception *LinkDesktopHtmlTextWriterException
	if err := p.StyleAddAttributesToRender(nil, "w", "c"); !errors.As(err, &exception) || exception.Kind != "NullReferenceException" {
		t.Fatal(err)
	}
}

func TestDesktopWebPipelineIncrementStyleBridgeBaseUsesFreshStyleAndWriter(t *testing.T) {
	seen := []any{}
	h := LinkDesktopStyleRenderSteps{
		Style: "template-style", Writer: "template-writer", Resolver: "template-control",
		SetBits: func(style any) (int32, error) { seen = append(seen, style); return 0, nil },
		RegisteredCssClass: func(style any) (legacy.Text, error) {
			seen = append(seen, style)
			return legacy.TextFromString("registered"), nil
		},
		AddWriterAttribute: func(writer any, key int32, value legacy.Text) error {
			if key != 10 || value.String() != "registered" {
				t.Fatal(key, value)
			}
			seen = append(seen, writer)
			return nil
		},
	}
	p := LinkDesktopWebControlStyleRendererSteps(LinkDesktopWebControlRenderSteps{}, h)
	if err := p.StyleAddAttributesToRender("actual-style", "actual-writer", "actual-control"); err != nil || !reflect.DeepEqual(seen, []any{"actual-style", "actual-style", "actual-style", "actual-writer"}) {
		t.Fatal(err, seen)
	}
	if h.Style != "template-style" || h.Writer != "template-writer" || h.Resolver != "template-control" {
		t.Fatal(h)
	}
}

func TestDesktopWebPipelineIncrementStyleBridgeFillReceivesActualResolver(t *testing.T) {
	failure := errors.New("stop before collection rendering")
	h := LinkDesktopStyleRenderSteps{
		SetBits:            func(any) (int32, error) { return 0, nil },
		RegisteredCssClass: func(any) (legacy.Text, error) { return nil, nil },
		FillStyleAttributes: func(style any, collection *LinkDesktopCssStyleCollection, resolver any) error {
			if style != "actual-style" || resolver != "actual-control" || collection == nil {
				t.Fatal(style, resolver, collection)
			}
			return failure
		},
	}
	p := LinkDesktopWebControlStyleRendererSteps(LinkDesktopWebControlRenderSteps{}, h)
	if err := p.StyleAddAttributesToRender("actual-style", "actual-writer", "actual-control"); err != failure {
		t.Fatal(err)
	}
}

func TestDesktopWebPipelineIncrementActualWriterRendersRawChildren(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	p := LinkDesktopDropDownListHtmlWriterSteps(f.p)
	p.RenderChildren = func(control, writer any) error {
		f.control(control)
		if writer != w.w {
			t.Fatal(writer)
		}
		return w.w.WriteText(legacy.TextFromString("raw<"))
	}
	if err := LinkDesktopWebControlBaseRenderer(p)("control", w.w); err != nil || w.output.String() != "<span>raw<</span>" || w.w.endTagCount != 0 {
		t.Fatal(err, w.output.String(), w.w.endTagCount)
	}
}

func TestDesktopWebPipelineIncrementActualWriterFailureDoesNotClose(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	p := LinkDesktopDropDownListHtmlWriterSteps(f.p)
	p.RenderChildren = func(any, any) error { return f.failure }
	if err := LinkDesktopWebControlBaseRenderer(p)("control", w.w); err != f.failure || w.output.String() != "<span>" || w.w.endTagCount != 1 {
		t.Fatal(err, w.output.String(), w.w.endTagCount)
	}
}

// These compositions also require the separately staged WebControl getters.
func TestDesktopWebPipelineIncrementActualReadonlyUnsetCompletesWithoutStyle(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	u := desktopWebStyleReadonlyIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	p := LinkDesktopDropDownListHtmlWriterSteps(f.p)
	p.Unit, p.Int32 = nil, nil
	p.UnitIsEmpty = func(unit any) (bool, error) { return unit == u.empty, nil }
	rawBoolean := p.Boolean
	p.Boolean = func(control any, property string) (bool, error) {
		if property == "ControlStyleCreated" {
			return u.p.ControlStyleCreated(control)
		}
		return rawBoolean(control, property)
	}
	p = LinkDesktopWebControlStyleReadonlyRenderSteps(p, u.p)
	p.RenderChildren = func(any, any) error { return w.w.WriteText(legacy.TextFromString("body")) }
	if err := LinkDesktopWebControlBaseRenderer(p)("control", w.w); err != nil || w.output.String() != "<span>body</span>" || len(u.seen) != 0 {
		t.Fatal(err, w.output.String(), u.seen)
	}
	desktopWebStyleReadonlyIncrementTrace(t, u, "created", "created", "static-empty", "created", "static-empty", "created", "static-empty", "created")
}

func TestDesktopWebPipelineIncrementActualReadonlyWidthOutputsInlineBlock(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	s := desktopStyleIncrementNew(t)
	w := desktopHtmlWriterIncrementNew(t, false)
	s.bits = 256
	s.state["bag:Width"] = &desktopStyleIncrementUnit{value: 185, text: legacy.TextFromString("185px")}
	h := LinkDesktopStyleReadonlyStateSteps(LinkDesktopStyleReadonlySteps{
		UnboxUnit: func(value any) (any, error) { return s.p.Unbox(value, "System.Web.UI.WebControls.Unit") },
		UnitEmpty: func() (any, error) { return s.borderWidth, nil },
		FontField: func(style any) (any, error) {
			if style != "style" {
				t.Fatal(style)
			}
			return s.font, nil
		},
	}, s.p)
	s.p = LinkDesktopStyleReadonlyRenderSteps(s.p, h)
	s.p.CollectionHost.HtmlAddStyleAttribute = func(writer any, key int32, value legacy.Text) error {
		return writer.(*LinkDesktopHtmlTextWriter).AddStyleAttribute(key, value)
	}
	s.p.CollectionHost.HtmlAddNamedStyleAttribute = func(writer any, name, value legacy.Text) error {
		return writer.(*LinkDesktopHtmlTextWriter).AddNamedStyleAttribute(name, value)
	}
	f.booleans["ControlStyleCreated"] = true
	p := LinkDesktopDropDownListHtmlWriterSteps(f.p)
	p.Unit, p.Int32 = nil, nil
	p.StyleIsEmpty, p.StyleAddAttributesToRender = nil, nil
	p.ControlStyle = func(control any) (any, error) { f.control(control); return "style", nil }
	p.UnitIsEmpty = s.p.UnitIsEmpty
	u := LinkDesktopWebControlStyleReadonlyControlSteps(LinkDesktopWebControlStyleReadonlySteps{}, p)
	u = LinkDesktopWebControlStyleReadonlyStyleSteps(u, h)
	p = LinkDesktopWebControlStyleReadonlyRenderSteps(p, u)
	p = LinkDesktopStyleReadonlyWebControlSteps(p, h)
	p = LinkDesktopWebControlStyleRendererSteps(p, s.p)
	p.RenderChildren = func(any, any) error { return nil }
	if err := LinkDesktopWebControlBaseRenderer(p)("control", w.w); err != nil || w.output.String() != "<span style=\"display:inline-block;width:185px;\"></span>" {
		t.Fatal(err, w.output.String())
	}
}

func TestDesktopWebPipelineIncrementActualStyleClassFeedsSameWriter(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	s := desktopStyleReadonlyIncrementNew()
	s.owner.class = legacy.TextFromString("registered")
	p := LinkDesktopDropDownListHtmlWriterSteps(f.p)
	f.booleans["ControlStyleCreated"] = true
	p.ControlStyle = func(control any) (any, error) { f.control(control); return s.owner, nil }
	p.StyleIsEmpty, p.StyleAddAttributesToRender = nil, nil
	p = LinkDesktopStyleReadonlyWebControlSteps(p, s.p)
	p = LinkDesktopWebControlStyleRendererSteps(p, LinkDesktopStyleRenderSteps{
		SetBits: s.p.SetBits, RegisteredCssClass: s.p.RegisteredCssClassField,
		AddWriterAttribute: LinkDesktopHtmlTextWriterStandardOutput().AddAttribute,
	})
	p.RenderChildren = func(any, any) error { return nil }
	if err := LinkDesktopWebControlBaseRenderer(p)("control", w.w); err != nil || w.output.String() != "<span class=\"registered\"></span>" {
		t.Fatal(err, w.output.String())
	}
}

func TestDesktopWebPipelineIncrementStyleGateFirstOwnerDoesNotReplaceFreshSecondOwner(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.booleans["ControlStyleCreated"] = true
	f.storedKey = 74
	seen := []any{}
	f.p.StyleIsEmpty = func(style any) (bool, error) {
		seen = append(seen, style)
		return false, nil
	}
	f.p.StyleAddAttributesToRender = nil
	p := LinkDesktopWebControlStyleRendererSteps(f.p, LinkDesktopStyleRenderSteps{
		AddAttributesToRender: func(style, writer, owner any) error { seen = append(seen, style); return nil },
	})
	if err := LinkDesktopWebControlBaseRenderer(p)("control", "writer"); err != nil || !reflect.DeepEqual(seen, []any{"style1", "style2"}) || f.styleReads != 2 {
		t.Fatal(err, seen, f.styleReads)
	}
}

func TestDesktopWebPipelineIncrementStyleVirtualFailureStopsBeforeBegin(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.booleans["ControlStyleCreated"] = true
	f.storedKey = 74
	f.p.StyleAddAttributesToRender = nil
	p := LinkDesktopWebControlStyleRendererSteps(f.p, LinkDesktopStyleRenderSteps{
		AddAttributesToRender: func(any, any, any) error { return f.failure },
	})
	if err := LinkDesktopWebControlBaseRenderer(p)("control", "writer"); err != f.failure || f.styleReads != 2 || len(f.writes) != 0 || desktopWebControlIncrementHas(f, "children") || desktopWebControlIncrementHas(f, "end") {
		t.Fatal(err, f.styleReads, f.writes, f.trace)
	}
}

func TestDesktopWebPipelineIncrementFreshNullStyleFailsBeforeRendererBody(t *testing.T) {
	f := desktopWebPipelineIncrementNew()
	f.booleans["ControlStyleCreated"] = true
	f.storedKey = 74
	reads := 0
	f.p.ControlStyle = func(any) (any, error) {
		reads++
		if reads == 1 {
			return "first", nil
		}
		return nil, nil
	}
	f.p.StyleIsEmpty = func(style any) (bool, error) {
		if style != "first" {
			t.Fatal(style)
		}
		return false, nil
	}
	f.p.StyleAddAttributesToRender = nil
	p := LinkDesktopWebControlStyleRendererSteps(f.p, LinkDesktopStyleRenderSteps{
		AddAttributesToRender: func(any, any, any) error { t.Fatal("entered null second Style"); return nil },
	})
	var exception *LinkDesktopHtmlTextWriterException
	err := LinkDesktopWebControlBaseRenderer(p)("control", "writer")
	if !errors.As(err, &exception) || exception.Kind != "NullReferenceException" || reads != 2 || len(f.writes) != 0 {
		t.Fatal(err, reads, f.writes)
	}
}
