package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestDesktopTextBoxTagIncrementExactModeComparison(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 3, -1, -2147483648, 2147483647} {
		calls := 0
		p := LinkDesktopStandardTextBoxRenderSteps{Control: "owner", Int32: func(control any, property string) (int32, error) {
			if control != "owner" || property != "TextMode" {
				t.Fatal(control, property)
			}
			calls++
			return mode, nil
		}}
		want := int32(47)
		if mode == 1 {
			want = 85
		}
		if key, err := ReadLinkDesktopTextBoxTagKey(p); err != nil || key != want || calls != 1 {
			t.Fatal(mode, key, err, calls)
		}
	}
}

func TestDesktopTextBoxTagIncrementEveryCallReadsFreshMode(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	if key, err := ReadLinkDesktopTextBoxTagKey(f.p); err != nil || key != 85 {
		t.Fatal(key, err)
	}
	f.ints["TextMode"] = 2
	if key, err := ReadLinkDesktopTextBoxTagKey(f.p); err != nil || key != 47 || !reflect.DeepEqual(f.trace, []string{"int:TextMode", "int:TextMode"}) {
		t.Fatal(key, err, f.trace)
	}
}

func TestDesktopTextBoxTagIncrementVirtualFailureDoesNotUseStoredKey(t *testing.T) {
	failure := errors.New("virtual TextMode failure")
	calls := 0
	p := LinkDesktopStandardTextBoxRenderSteps{Int32: func(any, string) (int32, error) { calls++; return 1, failure }}
	if key, err := ReadLinkDesktopTextBoxTagKey(p); err != failure || key != 0 || calls != 1 {
		t.Fatal(key, err, calls)
	}
}

func TestDesktopTextBoxTagIncrementMissingModeProviderIsPending(t *testing.T) {
	if _, err := ReadLinkDesktopTextBoxTagKey(LinkDesktopStandardTextBoxRenderSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopTextBoxTagIncrementBindingPreservesDerivedSlot(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	p := LinkDesktopTextBoxReadonlyTagRenderSteps(LinkDesktopWebControlRenderSteps{TagKey: func(any) (int32, error) { return -99, nil }}, f.p)
	if key, err := p.TagKey("derived"); err != nil || key != -99 || len(f.trace) != 0 {
		t.Fatal(key, err, f.trace)
	}
}

func TestDesktopTextBoxTagIncrementBindingUsesActualOwnerWithoutMutatingTemplate(t *testing.T) {
	seen := []any{}
	template := LinkDesktopStandardTextBoxRenderSteps{Control: "template", Writer: "template-writer", Int32: func(control any, property string) (int32, error) {
		if property != "TextMode" {
			t.Fatal(property)
		}
		seen = append(seen, control)
		return 1, nil
	}}
	p := LinkDesktopTextBoxReadonlyTagRenderSteps(LinkDesktopWebControlRenderSteps{Control: "web-template"}, template)
	if key, err := p.TagKey("first"); err != nil || key != 85 {
		t.Fatal(key, err)
	}
	if key, err := p.TagKey("second"); err != nil || key != 85 || !reflect.DeepEqual(seen, []any{"first", "second"}) || template.Control != "template" || template.Writer != "template-writer" || p.Control != "web-template" {
		t.Fatal(key, err, seen, template.Control, p.Control)
	}
}

func TestDesktopTextBoxTagIncrementFactoryKeepsExplicitBeginEnd(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, LinkDesktopWebControlRenderSteps{})("control", "writer"); err != nil || !reflect.DeepEqual(f.trace, []string{"begin", "int:TextMode", "end"}) {
		t.Fatal(err, f.trace)
	}
}

// Real production encoder/writer/getters, with synthetic raw fields and sink.
func desktopTextBoxTagIncrementActual(t *testing.T) (*desktopStandardTextBoxIncrementFixture, *desktopHtmlWriterIncrementFixture, LinkDesktopWebControlRenderSteps) {
	t.Helper()
	f := desktopStandardTextBoxIncrementFixtureNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	w.w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.w.Host, LinkDesktopHttpUtilityEncodingHost{})
	f.p.Output = LinkDesktopHtmlTextWriterStandardOutput()
	f.p.BaseAddAttributesToRender = nil
	f.p.RenderBeginTag, f.p.RenderEndTag = nil, nil
	rawInt32 := f.p.Int32
	f.p.Int32 = func(control any, property string) (int32, error) {
		if control != "control" {
			t.Fatal(control)
		}
		return rawInt32(control, property)
	}
	web, _ := desktopInputRendererIncrementWeb(t, "control", w.w)
	web = LinkDesktopDropDownListHtmlWriterSteps(web)
	web.StoredTagKey = func(any) (int32, error) { t.Fatal("reached WebControl stored TagKey for TextBox"); return 0, nil }
	return f, w, web
}

func TestDesktopTextBoxTagIncrementActualSingleLine(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != nil || w.output.String() != "<input name=\"tb_title\" type=\"text\" value=\"hello\" />" || w.w.endTagCount != 0 || f.registrations != 1 {
		t.Fatal(err, w.output.String(), w.w.endTagCount, f.registrations)
	}
	if desktopStyleIncrementCount(f.trace, "int:TextMode") != 5 {
		t.Fatal("mode was cached across attributes/base/begin/render", f.trace)
	}
}

func TestDesktopTextBoxTagIncrementActualMultiLineUsesOriginalHtmlEncode(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	f.ints["TextMode"] = 1
	f.texts["Text"] = legacy.TextFromString("<&\">")
	err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w)
	want := "<textarea name=\"tb_title\" rows=\"2\" cols=\"20\">&lt;&amp;&quot;&gt;</textarea>"
	if err != nil || w.output.String() != want || w.w.endTagCount != 0 || desktopStyleIncrementCount(f.trace, "int:TextMode") != 5 {
		t.Fatal(err, w.output.String(), w.w.endTagCount, f.trace)
	}
}

func TestDesktopTextBoxTagIncrementActualPasswordDoesNotExposeTextValue(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	f.ints["TextMode"] = 2
	f.texts["Text"] = legacy.TextFromString("secret fixture text")
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != nil || w.output.String() != "<input name=\"tb_title\" type=\"password\" />" || desktopStyleIncrementCount(f.trace, "text:Text") != 0 {
		t.Fatal(err, w.output.String(), f.trace)
	}
}

func TestDesktopTextBoxTagIncrementActualUnknownModeIsNotNormalized(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	f.ints["TextMode"] = -7
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != nil || w.output.String() != "<input name=\"tb_title\" />" {
		t.Fatal(err, w.output.String())
	}
}

func TestDesktopTextBoxTagIncrementActualTagReadCanChangeAfterAttributeBranch(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	raw := f.p.Int32
	reads := 0
	f.p.Int32 = func(control any, property string) (int32, error) {
		if property == "TextMode" {
			reads++
			if reads > 1 {
				f.ints["TextMode"] = 1
			}
		}
		return raw(control, property)
	}
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != nil || w.output.String() != "<textarea name=\"tb_title\" type=\"text\" value=\"hello\">hello</textarea>" || reads != 5 {
		t.Fatal(err, w.output.String(), reads)
	}
}

func TestDesktopTextBoxTagIncrementActualModeFailureKeepsQueuedAttributesWithoutTag(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	raw := f.p.Int32
	reads := 0
	f.p.Int32 = func(control any, property string) (int32, error) {
		if property == "TextMode" {
			reads++
			if reads == 2 {
				return 1, f.failure
			}
		}
		return raw(control, property)
	}
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != f.failure || len(w.output) != 0 || w.w.attrCount != 3 || w.w.endTagCount != 0 {
		t.Fatal(err, w.output, w.w.attrCount, w.w.endTagCount)
	}
}

func TestDesktopTextBoxTagIncrementActualEncodeFailureDoesNotCloseTextarea(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	f.ints["TextMode"] = 1
	f.texts["Text"] = legacy.Text{'x', 160}
	err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || w.output.String() != "<textarea name=\"tb_title\" rows=\"2\" cols=\"20\">x&#" || w.w.endTagCount != 1 {
		t.Fatal(err, w.output.String(), w.w.endTagCount)
	}
}

func TestDesktopTextBoxTagIncrementActualRenderModeFailureKeepsBegunTagFrame(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	raw := f.p.Int32
	reads := 0
	f.p.Int32 = func(control any, property string) (int32, error) {
		if property == "TextMode" {
			reads++
			if reads == 5 {
				return 0, f.failure
			}
		}
		return raw(control, property)
	}
	if err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w); err != f.failure || w.output.String() != "<input name=\"tb_title\" type=\"text\" value=\"hello\" />" || w.w.endTagCount != 1 {
		t.Fatal(err, w.output.String(), w.w.endTagCount, reads)
	}
}

func TestDesktopTextBoxTagIncrementActualMultilineKeepsRawUtf16Units(t *testing.T) {
	f, w, web := desktopTextBoxTagIncrementActual(t)
	f.ints["TextMode"] = 1
	f.texts["Text"] = legacy.Text{0xd800, '&', 0xdc00}
	err := LinkDesktopTextBoxReadonlyTagRenderer(f.p, web)("control", w.w)
	want := append(legacy.TextFromString("<textarea name=\"tb_title\" rows=\"2\" cols=\"20\">"), 0xd800)
	want = append(want, legacy.TextFromString("&amp;")...)
	want = append(want, 0xdc00)
	want = append(want, legacy.TextFromString("</textarea>")...)
	if err != nil || !reflect.DeepEqual(w.output, want) {
		t.Fatal(err, w.output, want)
	}
}
