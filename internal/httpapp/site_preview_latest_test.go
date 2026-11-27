package httpapp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const (
	sitePreviewLatestTestOldPrompt = `<option value ="0">` + "\u8bf7\u9009\u62e9CSS\u6837\u5f0f" + `</option>`
	sitePreviewLatestTestOldWAP    = `<option value ="0">` + "\u4e0d\u4f7f\u7528(WAP1.0)" + `</option>`
	sitePreviewLatestTestSelect    = `<select name="css" onChange='changelocation(document.sitepv.css.options[document.sitepv.css.selectedIndex].value)'>`
	sitePreviewLatestTestEditGuard = `if(document.sitepv.css.value=="0"){`
	sitePreviewLatestTestChange    = `function changelocation(css) {`
	sitePreviewLatestTestUnique    = `<option value="" disabled>` + "\u65b0\u7248\u6392\u7248 / CSS\u6837\u5f0f" + `</option>`
	sitePreviewLatestTestAbsent    = `<option value="" disabled selected>` + "\u672a\u8bbe\u7f6e\u9ed8\u8ba4\u65b0\u7248\u6837\u5f0f" + `</option>`
	sitePreviewLatestTestMultiple  = `<option value="" disabled selected>` + "\u5b58\u5728\u591a\u4e2a\u9ed8\u8ba4\u65b0\u7248\u6837\u5f0f" + `</option>`
)

type sitePreviewLatestTestFixture struct {
	site, sid, domain, enabled, out legacy.Text
	trace                           []string
	steps                           SitePreviewRenderSteps
}

func newSitePreviewLatestTestFixture() *sitePreviewLatestTestFixture {
	f := &sitePreviewLatestTestFixture{
		site:    legacy.TextFromString("1000"),
		sid:     append(legacy.TextFromString("raw'&<%SID%>"), 0xd800, 0),
		domain:  append(legacy.TextFromString("raw&<%Domain%>"), 0xdc00),
		enabled: legacy.TextFromString("1"),
		out:     legacy.Text{},
	}
	f.steps = SitePreviewRenderSteps{
		SetReflashJump: func(value legacy.Text) error { f.trace = append(f.trace, "session:"+value.String()); return nil },
		SiteID:         func() (legacy.Text, error) { f.trace = append(f.trace, "site"); return f.site, nil },
		SID:            func() (legacy.Text, error) { f.trace = append(f.trace, "sid"); return f.sid, nil },
		MyDomain:       func() (legacy.Text, error) { f.trace = append(f.trace, "domain"); return f.domain, nil },
		CacheEnabled:   func() (legacy.Text, error) { f.trace = append(f.trace, "cache"); return f.enabled, nil },
		Write:          func(value legacy.Text) error { f.out = append(f.out, value...); return nil },
	}
	return f
}

func sitePreviewLatestTestSourceTemplate(t *testing.T) *SitePreviewTemplate {
	t.Helper()
	p, err := ParseSitePreviewTemplate(readAdminPreviewOriginal(t, "SitePreview"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func sitePreviewLatestTestTextCopy(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func sitePreviewLatestTestTemplateCopy(p *SitePreviewTemplate) *SitePreviewTemplate {
	if p == nil {
		return nil
	}
	copy := *p
	if p.parts != nil {
		copy.parts = make([]sitePreviewPart, len(p.parts))
		for i, part := range p.parts {
			copy.parts[i] = sitePreviewPart{kind: part.kind, text: sitePreviewLatestTestTextCopy(part.text)}
		}
	}
	return &copy
}

func sitePreviewLatestTestModelsCopy(list []*auth.WAP2StyleModel) []*auth.WAP2StyleModel {
	if list == nil {
		return nil
	}
	copy := make([]*auth.WAP2StyleModel, len(list))
	for i, model := range list {
		if model != nil {
			value := *model
			value.Style = sitePreviewLatestTestTextCopy(model.Style)
			value.StyleName = sitePreviewLatestTestTextCopy(model.StyleName)
			value.StyleColor = sitePreviewLatestTestTextCopy(model.StyleColor)
			copy[i] = &value
		}
	}
	return copy
}

// The new policy is applied to the existing SOURCE serializer with fixed test
// literals and explicitly supplied expected StyleTypes, never RenderLatest.
func sitePreviewLatestTestExpected(t *testing.T, list []*auth.WAP2StyleModel, placeholder string, f *sitePreviewLatestTestFixture) legacy.Text {
	t.Helper()
	out := expectedSitePreview(t, list, f.site, f.sid, f.domain, f.enabled)
	out = out.Replace(sitePreviewLatestTestOldPrompt, placeholder)
	out = out.Replace(sitePreviewLatestTestOldWAP, "")
	out = out.Replace(sitePreviewLatestTestSelect, "<span>\u65b0\u7248\u6392\u7248 / CSS\u6837\u5f0f</span> "+sitePreviewLatestTestSelect)
	out = out.Replace(sitePreviewLatestTestEditGuard, `if(document.sitepv.css.value=="" || document.sitepv.css.value=="0"){`)
	return out.Replace(sitePreviewLatestTestChange, "function changelocation(css) {\r\n        if (css == \"\" || css == \"0\") { return; }")
}

func TestSitePreviewLatestPolicyMatrix(t *testing.T) {
	x := legacy.TextFromString
	cases := []struct {
		name        string
		list        []*auth.WAP2StyleModel
		types       []int64
		placeholder string
	}{
		{"nil_list", nil, nil, sitePreviewLatestTestAbsent},
		{"empty_list", []*auth.WAP2StyleModel{}, []int64{}, sitePreviewLatestTestAbsent},
		{"unique_default_266", []*auth.WAP2StyleModel{{ID: 266, StyleType: 1, StyleName: x("\u793e\u533a\u65b0\u7248")}}, []int64{1}, sitePreviewLatestTestUnique},
		{"single_without_default", []*auth.WAP2StyleModel{{ID: 266, StyleType: 0, StyleName: x("new")}}, []int64{0}, sitePreviewLatestTestAbsent},
		{"non_default_types_preserved", []*auth.WAP2StyleModel{{ID: 7, StyleType: -1, StyleName: x("minus")}, {ID: 266, StyleType: 2, StyleName: x("two")}}, []int64{-1, 2}, sitePreviewLatestTestAbsent},
		{"multiple_defaults_are_display_only", []*auth.WAP2StyleModel{{ID: 266, StyleType: 1, StyleName: x("first")}, {ID: 9, StyleType: 1, StyleName: x("second")}}, []int64{0, 0}, sitePreviewLatestTestMultiple},
		{"unique_default_in_middle_keeps_order", []*auth.WAP2StyleModel{{ID: 19, StyleType: 0, StyleName: x("first")}, {ID: 266, StyleType: 1, StyleName: x("middle")}, {ID: 7, StyleType: 0, StyleName: x("last")}}, []int64{0, 1, 0}, sitePreviewLatestTestUnique},
		{"raw_ids_and_utf16", []*auth.WAP2StyleModel{
			{ID: -9223372036854775808, StyleType: 0, StyleName: x("\u4e00\u4e8c\u4e09\u56db\u4e94\u516d\u4e03"), Style: append(x("css"), 0xd800), StyleColor: x("red"), Rank: 99},
			{ID: 0, StyleType: 0, StyleName: append(x("12345"), 0xd83d, 0xde42)},
			{ID: 266, StyleType: 1, StyleName: append(x("A"), 0, 0xd800, '<', '&', 'Z', 'Q')},
			{ID: 9223372036854775807, StyleType: -1, StyleName: x("<%raw%>")},
		}, []int64{0, 0, 1, -1}, sitePreviewLatestTestUnique},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sitePreviewLatestTestSourceTemplate(t)
			beforePage, beforeModels := sitePreviewLatestTestTemplateCopy(p), sitePreviewLatestTestModelsCopy(tc.list)
			wantModels := sitePreviewLatestTestModelsCopy(tc.list)
			for i, styleType := range tc.types {
				wantModels[i].StyleType = styleType
			}
			f := newSitePreviewLatestTestFixture()
			err := p.RenderLatest(tc.list, f.steps)
			want := sitePreviewLatestTestExpected(t, wantModels, tc.placeholder, f)
			if err != nil || !reflect.DeepEqual(f.out, want) {
				t.Fatalf("latest full UTF16 output differs: error %v, got %d units, want %d", err, len(f.out), len(want))
			}
			if !reflect.DeepEqual(p, beforePage) || !reflect.DeepEqual(tc.list, beforeModels) {
				t.Fatal("latest display modified the original template or CSS models")
			}
			if !reflect.DeepEqual(f.trace, []string{"session:eidt", "site", "sid", "domain", "domain", "cache"}) {
				t.Fatal("original render callback sequence changed", f.trace)
			}
			output := f.out.String()
			if strings.Contains(output, sitePreviewLatestTestOldPrompt) || strings.Contains(output, sitePreviewLatestTestOldWAP) || strings.Count(output, `<option value="" disabled`) != 1 || strings.Count(output, tc.placeholder) != 1 {
				t.Fatal("old entry options remain or latest disabled placeholder differs")
			}
			const submitChain = "function changelocation(css) {\r\n        if (css == \"\" || css == \"0\") { return; }\r\n        document.preview1.edit.action.value = \"updIsModel\"\r\n        document.preview1.edit.css.value = css;\r\n        document.preview1.edit.submit();"
			if !strings.Contains(output, submitChain) {
				t.Fatal("latest guard altered the original action/css/submit order")
			}
		})
	}
}

func sitePreviewLatestTestDrift(t *testing.T, p *SitePreviewTemplate, before, after string) {
	t.Helper()
	matches := 0
	for i, part := range p.parts {
		if part.kind == "" && strings.Contains(part.text.String(), before) {
			matches++
			p.parts[i].text = part.text.Replace(before, after)
		}
	}
	if matches != 1 {
		t.Fatal("source drift fixture did not target exactly one static part", matches)
	}
}

func TestSitePreviewLatestStaticDriftBeforeWrite(t *testing.T) {
	fragments := []struct{ name, literal string }{
		{"old_prompt", sitePreviewLatestTestOldPrompt},
		{"old_wap_option", sitePreviewLatestTestOldWAP},
		{"css_selector", sitePreviewLatestTestSelect},
		{"edit_guard", sitePreviewLatestTestEditGuard},
		{"change_function", sitePreviewLatestTestChange},
	}
	for _, fragment := range fragments {
		for _, duplicate := range []bool{false, true} {
			name, replacement := fragment.name+"_missing", "removed-static-fragment"
			if duplicate {
				name, replacement = fragment.name+"_duplicate", fragment.literal+fragment.literal
			}
			t.Run(name, func(t *testing.T) {
				p := sitePreviewLatestTestSourceTemplate(t)
				sitePreviewLatestTestDrift(t, p, fragment.literal, replacement)
				before := sitePreviewLatestTestTemplateCopy(p)
				f := newSitePreviewLatestTestFixture()
				err := p.RenderLatest(nil, f.steps)
				if !errors.Is(err, ErrSitePreviewLatestTemplate) || len(f.out) != 0 || len(f.trace) != 0 || !reflect.DeepEqual(p, before) {
					t.Fatal("static drift was not rejected before output without template mutation", err, f.trace)
				}
			})
		}
	}
}

func TestSitePreviewLatestInvalidTemplateShape(t *testing.T) {
	cases := []struct {
		name   string
		change func(*SitePreviewTemplate) *SitePreviewTemplate
	}{
		{"nil_template", func(*SitePreviewTemplate) *SitePreviewTemplate { return nil }},
		{"negative_loop_start", func(p *SitePreviewTemplate) *SitePreviewTemplate { p.loopStart = -1; return p }},
		{"empty_loop_window", func(p *SitePreviewTemplate) *SitePreviewTemplate { p.loopEnd = p.loopStart; return p }},
		{"loop_end_out_of_range", func(p *SitePreviewTemplate) *SitePreviewTemplate { p.loopEnd = len(p.parts); return p }},
		{"wrong_loop_start_kind", func(p *SitePreviewTemplate) *SitePreviewTemplate { p.parts[p.loopStart].kind = "site"; return p }},
		{"wrong_loop_end_kind", func(p *SitePreviewTemplate) *SitePreviewTemplate { p.parts[p.loopEnd].kind = "sid"; return p }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.change(sitePreviewLatestTestSourceTemplate(t))
			before := sitePreviewLatestTestTemplateCopy(p)
			f := newSitePreviewLatestTestFixture()
			err := p.RenderLatest(nil, f.steps)
			if !errors.Is(err, ErrSitePreviewLatestTemplate) || len(f.out) != 0 || len(f.trace) != 0 || !reflect.DeepEqual(p, before) {
				t.Fatal("invalid shape was not rejected before output", err, f.trace)
			}
		})
	}
}

func TestSitePreviewLatestNullRowsKeepOriginalFailure(t *testing.T) {
	cases := []struct {
		name       string
		list       []*auth.WAP2StyleModel
		wantPrefix string
	}{
		{"nil_row", []*auth.WAP2StyleModel{nil}, sitePreviewLatestTestAbsent},
		{"nil_after_default", []*auth.WAP2StyleModel{{ID: 266, StyleType: 1, StyleName: legacy.TextFromString("new")}, nil}, `<option value ="266" selected>`},
		{"nil_style_name", []*auth.WAP2StyleModel{{ID: 266, StyleType: 1}}, `<option value ="266" selected>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := sitePreviewLatestTestSourceTemplate(t)
			beforePage, beforeModels := sitePreviewLatestTestTemplateCopy(p), sitePreviewLatestTestModelsCopy(tc.list)
			f := newSitePreviewLatestTestFixture()
			err := p.RenderLatest(tc.list, f.steps)
			if !errors.Is(err, legacy.ErrCLRNullString) || !strings.Contains(f.out.String(), tc.wantPrefix) || strings.Contains(f.out.String(), `name="preview1"`) {
				t.Fatal("null row/name did not retain the original reached output and failure", err)
			}
			if !reflect.DeepEqual(p, beforePage) || !reflect.DeepEqual(tc.list, beforeModels) {
				t.Fatal("failed latest rendering modified template/models")
			}
		})
	}
}

func TestSitePreviewLatestOldRenderIsolation(t *testing.T) {
	t.Run("legacy_after_latest", func(t *testing.T) {
		p := sitePreviewLatestTestSourceTemplate(t)
		list := []*auth.WAP2StyleModel{{ID: 266, StyleType: 1, StyleName: legacy.TextFromString("new")}}
		latest := newSitePreviewLatestTestFixture()
		if err := p.RenderLatest(list, latest.steps); err != nil {
			t.Fatal(err)
		}
		old := newSitePreviewLatestTestFixture()
		if err := p.Render(list, old.steps); err != nil || !reflect.DeepEqual(old.out, expectedSitePreview(t, list, old.site, old.sid, old.domain, old.enabled)) {
			t.Fatal("old Render changed after latest rendering", err)
		}
		if !strings.Contains(old.out.String(), sitePreviewLatestTestOldPrompt) || !strings.Contains(old.out.String(), sitePreviewLatestTestOldWAP) || strings.Contains(old.out.String(), sitePreviewLatestTestUnique) {
			t.Fatal("latest-only options leaked into the original Render")
		}
	})
}
