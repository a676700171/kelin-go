package frontend

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

// Synthetic ordinary tests, AUTHORED_NOTRUN. No backend or actual rendering
// has been executed for this successor.
func TestAdminLayoutClassClonePreservesRichNilAndEmptyMapsAndLists(t *testing.T) {
	contents := []*HomepageContent{
		nil,
		{Template: "fixture"},
		{Template: "fixture", Values: map[string]string{}, Lists: map[string][]HomepageItem{}},
		{Template: "fixture", Lists: map[string][]HomepageItem{"nil": nil, "empty": {}, "row": {{}}}},
	}
	for i, content := range contents {
		v := adminLayoutTestView(AdminLayoutClassLayout, "4")
		v.VersionSwitch, v.Error = content, content
		clone := CloneAdminLayoutClassPageView(v)
		if !reflect.DeepEqual(v, clone) {
			t.Fatal("rich nil/empty shape changed", i)
		}
		if content != nil && (clone.VersionSwitch == content || clone.Error == content || clone.VersionSwitch == clone.Error) {
			t.Fatal("rich pointers alias source or each other", i)
		}
	}
}

func TestAdminLayoutClassCloneRichMapsAndItemSlicesRemainOwned(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.VersionSwitch = &HomepageContent{Template: "fixture", Values: map[string]string{"text": "BEFORE"}, Lists: map[string][]HomepageItem{"rows": {{}}}}
	clone := CloneAdminLayoutClassPageView(v)
	if !reflect.DeepEqual(v, clone) || &v.VersionSwitch.Lists["rows"][0] == &clone.VersionSwitch.Lists["rows"][0] {
		t.Fatal("rich collection clone is not equal and owned")
	}
	v.VersionSwitch.Values["text"] = "AFTER"
	v.VersionSwitch.Lists["rows"] = nil
	if clone.VersionSwitch.Values["text"] != "BEFORE" || len(clone.VersionSwitch.Lists["rows"]) != 1 {
		t.Fatal("rich clone retained mutable source maps")
	}
}

func TestAdminLayoutClassClonePreservesAllContextEmptyCollectionShapes(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.PageContext.Stylesheets = []string{}
	v.PageContext.InlineCSS = []string{}
	v.PageContext.Breadcrumbs = []NativeBreadcrumbItem{}
	v.PageContext.Header = &NativeHeaderPresentation{Menu: []NativeHeaderLink{}, ThirdParty: []NativeHeaderThirdParty{}, Member: &NativeHeaderMemberPresentation{
		QuickLinks: []MyFileLink{}, Nickname: &MyFileDisplayContent{Parts: []MyFileDisplayPart{}}, UI0: &MyFileDisplayContent{Parts: []MyFileDisplayPart{}}, UI2: &MyFileDisplayContent{Parts: []MyFileDisplayPart{}},
	}}
	v.PageContext.Footer = &NativeFooterPresentation{PartnerTools: []NativePublicDisplayLink{}, Partners: []NativePublicDisplayLink{}, Links: []NativePublicDisplayLink{}, Copyright: []NativeFooterPart{}}
	clone := CloneAdminLayoutClassPageView(v)
	if !reflect.DeepEqual(v, clone) {
		t.Fatal("context nonnil-empty collection changed to nil")
	}
	if clone.Header == v.Header || clone.Header.Member == v.Header.Member || clone.Header.Member.Nickname == v.Header.Member.Nickname || clone.Footer == v.Footer {
		t.Fatal("context shape repair restored source-owned pointers")
	}
	v.PageContext.Stylesheets, v.PageContext.InlineCSS, v.PageContext.Breadcrumbs = nil, nil, nil
	v.PageContext.Header.Menu, v.PageContext.Header.ThirdParty, v.PageContext.Header.Member.QuickLinks = nil, nil, nil
	v.PageContext.Header.Member.Nickname.Parts, v.PageContext.Header.Member.UI0.Parts, v.PageContext.Header.Member.UI2.Parts = nil, nil, nil
	v.PageContext.Footer.PartnerTools, v.PageContext.Footer.Partners, v.PageContext.Footer.Links, v.PageContext.Footer.Copyright = nil, nil, nil, nil
	if !reflect.DeepEqual(v, CloneAdminLayoutClassPageView(v)) {
		t.Fatal("context nil collection changed to nonnil-empty")
	}
}

func TestAdminLayoutClassCloneContextNonemptyCollectionsAndPointersStayOwned(t *testing.T) {
	v := adminLayoutTestView(AdminLayoutClassLayout, "4")
	v.PageContext.Stylesheets, v.PageContext.InlineCSS = []string{"before.css"}, []string{"before-css"}
	v.PageContext.Breadcrumbs = []NativeBreadcrumbItem{{Label: "BEFORE"}}
	v.PageContext.Header = &NativeHeaderPresentation{Menu: []NativeHeaderLink{{}}, ThirdParty: []NativeHeaderThirdParty{{}}, Member: &NativeHeaderMemberPresentation{QuickLinks: []MyFileLink{{}}, Nickname: &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "BEFORE", Image: &MyFileDisplayImage{}}}}}}
	v.PageContext.Footer = &NativeFooterPresentation{Links: []NativePublicDisplayLink{{Label: "BEFORE"}}, Copyright: []NativeFooterPart{{Link: &NativePublicDisplayLink{Label: "BEFORE"}}}}
	clone := CloneAdminLayoutClassPageView(v)
	if !reflect.DeepEqual(v, clone) || &clone.Header.Menu[0] == &v.Header.Menu[0] || &clone.Header.ThirdParty[0] == &v.Header.ThirdParty[0] || &clone.Header.Member.QuickLinks[0] == &v.Header.Member.QuickLinks[0] || clone.Header.Member.Nickname.Parts[0].Image == v.Header.Member.Nickname.Parts[0].Image || clone.Footer.Copyright[0].Link == v.Footer.Copyright[0].Link {
		t.Fatal("context nonempty clone lost equality or ownership")
	}
	v.PageContext.Stylesheets[0], v.PageContext.InlineCSS[0] = "after.css", "after-css"
	v.PageContext.Breadcrumbs[0].Label = "AFTER"
	v.PageContext.Header.Member.Nickname.Parts[0].Text = "AFTER"
	v.PageContext.Footer.Links[0].Label = "AFTER"
	v.PageContext.Footer.Copyright[0].Link.Label = "AFTER"
	if clone.PageContext.Stylesheets[0] != "before.css" || clone.PageContext.InlineCSS[0] != "before-css" || clone.PageContext.Breadcrumbs[0].Label != "BEFORE" || clone.Header.Member.Nickname.Parts[0].Text != "BEFORE" || clone.Footer.Links[0].Label != "BEFORE" || clone.Footer.Copyright[0].Link.Label != "BEFORE" {
		t.Fatal("context source mutation reached clone")
	}
}

func TestAdminLayoutClassCloneKeepsExistingChildrenAndCategoriesNullEmpty(t *testing.T) {
	for _, empty := range []bool{false, true} {
		v := adminLayoutTestView(AdminLayoutClassLayout, "4")
		v.Layout.Children = nil
		if empty {
			v.Layout.Children = []AdminLayoutClassChild{}
		}
		clone := CloneAdminLayoutClassPageView(v)
		if !reflect.DeepEqual(v, clone) || (clone.Layout.Children != nil) != empty {
			t.Fatal("existing nullable children clone branch changed")
		}
		for _, kind := range []AdminLayoutClassPageKind{AdminLayoutClassAdd, AdminLayoutClassModify} {
			v := adminLayoutTestView(kind, "4")
			adminLayoutClassEditor(v).Categories = nil
			if empty {
				adminLayoutClassEditor(v).Categories = []AdminLayoutClassCategory{}
			}
			clone := CloneAdminLayoutClassPageView(v)
			if !reflect.DeepEqual(v, clone) || (adminLayoutClassEditor(clone).Categories != nil) != empty {
				t.Fatal("existing nullable categories clone branch changed")
			}
		}
	}
}

func TestAdminLayoutClassCustomMainClassIsSharedAndStrictlySingle(t *testing.T) {
	legal := `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native" data-fixture-custom="clone-shape">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</body></html>`
	for _, ver := range []string{"1", "4"} {
		gate := adminLayoutTestGate(AdminLayoutClassAdd, ver, AdminLayoutClassPasswordRequired)
		gate.CustomLayout = &NativePageLayout{Template: legal}
		var out bytes.Buffer
		if err := RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassAdd, gate); err != nil {
			t.Fatal("legal complete custom gate failed", err)
		}
		if strings.Count(out.String(), `class="kl-native-main kl-native-page"`) != 1 || !strings.Contains(out.String(), `data-fixture-custom="clone-shape"`) {
			t.Fatal("shared protected main missing, duplicated or ignored")
		}
		for _, invalid := range []string{
			strings.Replace(legal, `{{template "native-page-body" .Page}}`, `<div class="kl-native-main"></div>{{template "native-page-body" .Page}}`, 1),
			strings.Replace(legal, `class="kl-native"`, `class="not-native"`, 1),
		} {
			gate.CustomLayout = &NativePageLayout{Template: invalid}
			out.Reset()
			if RenderAdminLayoutClassGate(&out, context.Background(), AdminLayoutClassAdd, gate) == nil || out.Len() != 0 {
				t.Fatal("invalid custom classes bypassed production validation")
			}
		}
	}
}
