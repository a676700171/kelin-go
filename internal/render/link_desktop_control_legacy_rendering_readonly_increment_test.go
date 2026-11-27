package render

import (
	"errors"
	"reflect"
	"testing"
)

type desktopControlLegacyIncrementFixture struct {
	p                     LinkDesktopControlLegacyRenderingReadonlySteps
	page, adapter, config any
	pageMode, configMode  int32
	design                bool
	trace                 []string
	failure               error
	failAt                string
}

func (f *desktopControlLegacyIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func desktopControlLegacyIncrementNew(t *testing.T) *desktopControlLegacyIncrementFixture {
	t.Helper()
	f := &desktopControlLegacyIncrementFixture{config: "section", failure: errors.New("synthetic legacy rendering failure")}
	owner := func(control any) {
		if control != "control" {
			t.Fatal(control)
		}
	}
	f.p = LinkDesktopControlLegacyRenderingReadonlySteps{
		Control: "control",
		Page:    func(control any) (any, error) { owner(control); return f.page, f.step("page") },
		PageMode: func(page any) (int32, error) {
			if page != f.page {
				t.Fatal(page, f.page)
			}
			return f.pageMode, f.step("page-mode")
		},
		DesignMode: func(control any) (bool, error) { owner(control); return f.design, f.step("design") },
		Adapter:    func(control any) (any, error) { owner(control); return f.adapter, f.step("adapter") },
		XhtmlSection: func(control any) (any, error) {
			owner(control)
			return f.config, f.step("section")
		},
		SectionMode: func(section any) (int32, error) {
			if section != f.config {
				t.Fatal(section, f.config)
			}
			return f.configMode, f.step("section-mode")
		},
	}
	return f
}

func TestDesktopControlLegacyIncrementPageModeExactComparisonAndNoOtherReads(t *testing.T) {
	for _, mode := range []int32{-2147483648, -1, 0, 1, 2, 2147483647} {
		f := desktopControlLegacyIncrementNew(t)
		f.page, f.pageMode = "page", mode
		f.p.DesignMode, f.p.Adapter, f.p.XhtmlSection, f.p.SectionMode = nil, nil, nil, nil
		if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old != (mode == 1) || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "page-mode"}) {
			t.Fatal(mode, old, err, f.trace)
		}
	}
}

func TestDesktopControlLegacyIncrementNoPageDesignTrueSkipsAdapterAndConfig(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.design, f.p.Adapter, f.p.XhtmlSection, f.p.SectionMode = true, nil, nil, nil
	if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "design"}) {
		t.Fatal(old, err, f.trace)
	}
}

func TestDesktopControlLegacyIncrementAdapterPresentSkipsConfig(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.adapter, f.p.XhtmlSection, f.p.SectionMode = "adapter", nil, nil
	if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "design", "adapter"}) {
		t.Fatal(old, err, f.trace)
	}
}

func TestDesktopControlLegacyIncrementNoPageConfigModeExactComparison(t *testing.T) {
	for _, mode := range []int32{-2147483648, -1, 0, 1, 2, 2147483647} {
		f := desktopControlLegacyIncrementNew(t)
		f.configMode = mode
		if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old != (mode == 1) || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "design", "adapter", "section", "section-mode"}) {
			t.Fatal(mode, old, err, f.trace)
		}
	}
}

func TestDesktopControlLegacyIncrementPageLocalIsNotReadTwice(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	reads := 0
	f.p.Page = func(any) (any, error) { reads++; return "first", nil }
	f.p.PageMode = func(page any) (int32, error) {
		if page != "first" {
			t.Fatal(page)
		}
		return 1, nil
	}
	if old, err := ReadLinkDesktopControlLegacyRendering(f.p); !old || err != nil || reads != 1 {
		t.Fatal(old, err, reads)
	}
}

func TestDesktopControlLegacyIncrementEachInvocationUsesFreshPageAndMode(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	for _, mode := range []int32{1, 2, 0} {
		f.page, f.pageMode = &struct{ mode int32 }{mode}, mode
		if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old != (mode == 1) || err != nil {
			t.Fatal(old, err)
		}
	}
	if len(f.trace) != 6 {
		t.Fatal(f.trace)
	}
}

func TestDesktopControlLegacyIncrementPageErrorsStopBeforeNoPagePath(t *testing.T) {
	for _, stage := range []string{"page", "page-mode"} {
		f := desktopControlLegacyIncrementNew(t)
		f.page, f.failAt = "page", stage
		if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != f.failure || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, old, err, f.trace)
		}
	}
}

func TestDesktopControlLegacyIncrementNoPageErrorsStopAtExactStage(t *testing.T) {
	stages := []string{"page", "design", "adapter", "section", "section-mode"}
	for i, stage := range stages {
		f := desktopControlLegacyIncrementNew(t)
		f.failAt = stage
		if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != f.failure || !reflect.DeepEqual(f.trace, stages[:i+1]) {
			t.Fatal(stage, old, err, f.trace)
		}
	}
}

func TestDesktopControlLegacyIncrementNullSectionStillCallsModeProvider(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.config = nil
	f.p.SectionMode = func(section any) (int32, error) {
		if section != nil {
			t.Fatal(section)
		}
		return 0, f.failure
	}
	if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != f.failure {
		t.Fatal(old, err)
	}
}

func TestDesktopControlLegacyIncrementMissingProvidersArePendingOnlyWhenRead(t *testing.T) {
	for _, stage := range []string{"page", "page-mode", "design", "adapter", "section", "section-mode"} {
		f := desktopControlLegacyIncrementNew(t)
		switch stage {
		case "page":
			f.p.Page = nil
		case "page-mode":
			f.page, f.p.PageMode = "page", nil
		case "design":
			f.p.DesignMode = nil
		case "adapter":
			f.p.Adapter = nil
		case "section":
			f.p.XhtmlSection = nil
		case "section-mode":
			f.p.SectionMode = nil
		}
		if _, err := ReadLinkDesktopControlLegacyRendering(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(stage, err)
		}
	}
}

func TestDesktopControlLegacyIncrementReaderUsesActualOwnerWithoutTemplateMutation(t *testing.T) {
	seen := []any{}
	p := LinkDesktopControlLegacyRenderingReadonlySteps{Control: "template", Page: func(control any) (any, error) { seen = append(seen, control); return "page", nil }, PageMode: func(any) (int32, error) { return 1, nil }}
	read := LinkDesktopControlLegacyRenderingReader(p)
	for _, control := range []any{"one", "two"} {
		if old, err := read(control); !old || err != nil {
			t.Fatal(old, err)
		}
	}
	if p.Control != "template" || !reflect.DeepEqual(seen, []any{"one", "two"}) {
		t.Fatal(p.Control, seen)
	}
}

func TestDesktopControlLegacyIncrementNonvirtualGetterNeverFallsBack(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.page, f.pageMode = "page", 1
	reader := LinkDesktopControlLegacyRenderingBooleanReader(f.p, func(any, string) (bool, error) { t.Fatal("virtual legacy rendering fallback"); return false, nil })
	if old, err := reader("control", "EnableLegacyRendering"); !old || err != nil {
		t.Fatal(old, err)
	}
	f.failAt = "page"
	if old, err := reader("control", "EnableLegacyRendering"); old || err != f.failure {
		t.Fatal(old, err)
	}
}

func TestDesktopControlLegacyIncrementOtherPropertiesKeepFallbackOrPending(t *testing.T) {
	reader := LinkDesktopControlLegacyRenderingBooleanReader(LinkDesktopControlLegacyRenderingReadonlySteps{}, func(owner any, property string) (bool, error) {
		if owner != "owner" || property != "Enabled" {
			t.Fatal(owner, property)
		}
		return true, nil
	})
	if value, err := reader("owner", "Enabled"); !value || err != nil {
		t.Fatal(value, err)
	}
	if _, err := LinkDesktopControlLegacyRenderingBooleanReader(LinkDesktopControlLegacyRenderingReadonlySteps{}, nil)(nil, "Enabled"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopControlLegacyIncrementAllFiveBindersPreserveTemplates(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.page, f.pageMode = "page", 1
	web := LinkDesktopWebControlLegacyRenderingRenderSteps(LinkDesktopWebControlRenderSteps{Control: "template"}, f.p)
	textbox := LinkDesktopTextBoxLegacyRenderingRenderSteps(LinkDesktopStandardTextBoxRenderSteps{Control: "template"}, f.p)
	button := LinkDesktopButtonLegacyRenderingRenderSteps(LinkDesktopStandardButtonRenderSteps{Control: "template"}, f.p)
	list := LinkDesktopListLegacyRenderingRenderSteps(LinkDesktopStandardListRenderSteps{Control: "template"}, f.p)
	form := LinkDesktopHtmlFormLegacyRenderingRenderSteps(LinkDesktopHtmlFormAttributesSteps{}, f.p)
	if len(f.trace) != 0 || web.Control != "template" || textbox.Control != "template" || button.Control != "template" || list.Control != "template" {
		t.Fatal(f.trace, "template changed")
	}
	for _, read := range []func(any, string) (bool, error){web.Boolean, textbox.Boolean, button.Boolean, list.Boolean} {
		if old, err := read("control", "EnableLegacyRendering"); !old || err != nil {
			t.Fatal(old, err)
		}
	}
	if old, err := form.EnableLegacyRendering("control"); !old || err != nil {
		t.Fatal(old, err)
	}
}

func TestDesktopControlLegacyIncrementPageModeTakesPriorityOverDesignAdapterAndConfig(t *testing.T) {
	f := desktopControlLegacyIncrementNew(t)
	f.page, f.pageMode, f.design, f.adapter, f.configMode = "page", 2, true, "adapter", 1
	if old, err := ReadLinkDesktopControlLegacyRendering(f.p); old || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "page-mode"}) {
		t.Fatal(old, err, f.trace)
	}
}

func TestDesktopControlLegacyIncrementPresenceAndLegacyReadersComposeBothOrders(t *testing.T) {
	for _, legacyFirst := range []bool{true, false} {
		presence := desktopAttributePresenceIncrementNew(t)
		legacy := desktopControlLegacyIncrementNew(t)
		legacy.page, legacy.pageMode = "page", 1
		fallback := func(any, string) (bool, error) { return true, nil }
		var reader func(any, string) (bool, error)
		if legacyFirst {
			reader = LinkDesktopWebControlAttributePresenceBooleanReader(presence.p, LinkDesktopControlLegacyRenderingBooleanReader(legacy.p, fallback))
		} else {
			reader = LinkDesktopControlLegacyRenderingBooleanReader(legacy.p, LinkDesktopWebControlAttributePresenceBooleanReader(presence.p, fallback))
		}
		if has, err := reader("control", "HasAttributes"); has || err != nil {
			t.Fatal(legacyFirst, has, err)
		}
		if old, err := reader("control", "EnableLegacyRendering"); !old || err != nil {
			t.Fatal(legacyFirst, old, err)
		}
		if enabled, err := reader("control", "Enabled"); !enabled || err != nil {
			t.Fatal(legacyFirst, enabled, err)
		}
	}
}

func TestDesktopControlLegacyIncrementTextBoxLanguageFollowsOriginalPageMode(t *testing.T) {
	for _, mode := range []int32{1, 2} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.booleans["AutoPostBack"] = true
		legacy := desktopControlLegacyIncrementNew(t)
		legacy.p.Page = func(control any) (any, error) {
			if err := legacy.step("page"); err != nil {
				return nil, err
			}
			return f.p.Page(control)
		}
		legacy.p.PageMode = func(any) (int32, error) { return mode, legacy.step("page-mode") }
		p := LinkDesktopTextBoxLegacyRenderingRenderSteps(f.p, legacy.p)
		if err := AddLinkDesktopTextBoxAttributes(p); err != nil {
			t.Fatal(mode, err, f.trace)
		}
		_, languageWritten := f.named["language"]
		if languageWritten != (mode == 1) || !reflect.DeepEqual(legacy.trace, []string{"page", "page-mode"}) || f.pages != 2 {
			t.Fatal(mode, f.named, legacy.trace, f.pages)
		}
	}
}
