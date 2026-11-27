package frontend

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strconv"
	"unicode"
	"unicode/utf8"
)

//go:embed templates/native_admin_layout_class.html
var nativeAdminLayoutClassFiles embed.FS

func adminLayoutClassPath(k AdminLayoutClassPageKind) string {
	switch k {
	case AdminLayoutClassLayout:
		return "/admin/wapindexeditwap.html"
	case AdminLayoutClassAdd:
		return "/admin/addclasswap.html"
	case AdminLayoutClassModify:
		return "/admin/modifyclasswap.html"
	}
	return ""
}

func adminLayoutClassID(s string, positive bool) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n >= 0 && (!positive || n > 0) && strconv.FormatInt(n, 10) == s
}

func adminLayoutClassLang(lang, cn, en string) string {
	if lang == "0" || lang == "1" {
		return cn
	}
	return en
}

func adminLayoutClassLang3(lang, cn, tw, en string) string {
	if lang == "0" {
		return cn
	}
	if lang == "1" {
		return tw
	}
	return en
}

func adminLayoutClassTitle(v AdminLayoutClassPageView) string {
	if v.Layout != nil {
		return v.Layout.Selected.ClassName
	}
	if v.Kind == AdminLayoutClassAdd {
		return adminLayoutClassLang(v.Lang, "\u65b0\u589e\u680f\u76ee", "add class")
	}
	return adminLayoutClassLang(v.Lang, "\u4fee\u6539\u680f\u76ee", "modify class")
}

func adminLayoutClassQuery(v AdminLayoutClassPageView, classID string, pairs ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {classID}}
	for i := 0; i < len(pairs); i += 2 {
		q[pairs[i]] = []string{pairs[i+1]}
	}
	return q
}

func adminLayoutClassLinkCheck(l AdminLayoutClassLink, path string, want url.Values) error {
	if _, err := NativePageURL(l.URL); err != nil {
		return err
	}
	u, err := url.Parse(l.URL)
	if err != nil || u.Path != path || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || layoutURLHasLegacyTarget(l.URL) {
		return errors.New("admin layout original native target changed")
	}
	got, err := url.ParseQuery(u.RawQuery)
	if err != nil || !reflect.DeepEqual(got, want) {
		return errors.New("admin layout original native query changed")
	}
	return nil
}

func adminLayoutClassRich(c *HomepageContent, p PageContext) (template.HTML, error) {
	if c == nil {
		return "", nil
	}
	return renderHomepageContent(CloneHomepageContent(c), p)
}

// Raw fragments are never written to the response. They enter only the whole
// converter, whose migrated output passes the shared rich URL/chrome validator.
func adminLayoutClassRaw(s *string) template.HTML {
	if s == nil {
		return ""
	}
	return template.HTML(*s)
}

func adminLayoutClassScalar(v reflect.Value) error {
	if !v.IsValid() {
		return nil
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		if _, ok := v.Interface().(*HomepageContent); ok {
			return nil
		}
		return adminLayoutClassScalar(v.Elem())
	}
	switch v.Kind() {
	case reflect.String:
		s := v.String()
		if !utf8.ValidString(s) || len(s) > maxLayoutSource {
			return errors.New("admin layout invalid source projection")
		}
		for _, r := range s {
			if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
				return errors.New("admin layout control in projection")
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).Name != "PageContext" {
				if err := adminLayoutClassScalar(v.Field(i)); err != nil {
					return err
				}
			}
		}
	case reflect.Slice:
		if v.Len() > 10000 {
			return errors.New("admin layout oversized original list")
		}
		for i := 0; i < v.Len(); i++ {
			if err := adminLayoutClassScalar(v.Index(i)); err != nil {
				return err
			}
		}
	}
	return nil
}

func adminLayoutClassEditor(v AdminLayoutClassPageView) *AdminLayoutClassEditorCommon {
	if v.Add != nil {
		return &v.Add.AdminLayoutClassEditorCommon
	}
	if v.Modify != nil {
		return &v.Modify.AdminLayoutClassEditorCommon
	}
	return nil
}

func ValidateAdminLayoutClassPageView(v AdminLayoutClassPageView) error {
	if adminLayoutClassPath(v.Kind) == "" || !v.AdmissionConfirmed || !v.DisplayConfirmed || !adminLayoutClassID(v.SiteID, true) || !adminLayoutClassID(v.ClassID, false) || !adminLayoutClassID(v.UserID, false) || v.SourceVersion == "" {
		return errors.New("admin layout actual page context required")
	}
	if v.SiteID != v.PageContext.SiteID || v.ClassID != v.PageContext.ClassID || v.SID != v.PageContext.SID || v.Lang != v.PageContext.Lang || len(v.SourceVersion) > 128 || len(v.Random) > 128 {
		return errors.New("admin layout resolved context/projection mismatch")
	}
	for _, r := range v.SourceVersion {
		if unicode.IsControl(r) {
			return errors.New("admin layout source version has control")
		}
	}
	count := 0
	for _, yes := range []bool{v.Layout != nil, v.Add != nil, v.Modify != nil} {
		if yes {
			count++
		}
	}
	if count != 1 || v.Kind == AdminLayoutClassLayout && v.Layout == nil || v.Kind == AdminLayoutClassAdd && v.Add == nil || v.Kind == AdminLayoutClassModify && v.Modify == nil {
		return errors.New("admin layout exactly one matched original payload required")
	}
	if _, err := newPageLayout(v.PageContext, adminLayoutClassTitle(v)); err != nil {
		return err
	}
	if err := adminLayoutClassScalar(reflect.ValueOf(v)); err != nil {
		return err
	}
	vs := v.Kind == AdminLayoutClassLayout || v.SourceVersion == "1"
	if vs != v.VersionSwitchConfirmed || !vs && v.VersionSwitch != nil {
		return errors.New("admin layout original GetVS branch changed")
	}
	if _, err := adminLayoutClassRich(v.VersionSwitch, v.PageContext); err != nil {
		return err
	}
	if _, err := adminLayoutClassRich(v.Error, v.PageContext); err != nil {
		return err
	}
	var first error
	check := func(l AdminLayoutClassLink, path string, q url.Values) {
		if first == nil {
			first = adminLayoutClassLinkCheck(l, path, q)
		}
	}
	zero := func(l AdminLayoutClassLink) {
		if first == nil && l != (AdminLayoutClassLink{}) {
			first = errors.New("admin layout hidden source branch acquired link")
		}
	}
	q := func(class string, pairs ...string) url.Values { return adminLayoutClassQuery(v, class, pairs...) }
	if p := v.Layout; p != nil {
		if !p.SelectedConfirmed || !p.ChildrenConfirmed || !p.CacheClearedConfirmed && !p.CacheFreshReadConfirmed || !p.WholeConversionConfirmed || p.Selected.ClassID != v.ClassID || !adminLayoutClassID(p.Selected.ParentID, false) || v.Error != nil {
			return errors.New("admin layout real model/cache/whole converter missing")
		}
		check(p.Management, "/admin/basesitemodifywml.html", url.Values{"siteid": {v.SiteID}})
		check(p.CSS, "/wapstyle/style_list01.html", q(v.ClassID, "sid", v.SID))
		check(p.Browse, "/wapindex.html", q(v.ClassID))
		if v.SourceVersion == "1" {
			for _, x := range []struct {
				link  AdminLayoutClassLink
				value string
			}{{p.PositionLeft, "left"}, {p.PositionCenter, "center"}, {p.PositionRight, "right"}} {
				check(x.link, adminLayoutClassPath(AdminLayoutClassLayout), q(v.ClassID, "action", "updpostion", "siteposition", x.value))
			}
		} else {
			zero(p.PositionLeft)
			zero(p.PositionCenter)
			zero(p.PositionRight)
		}
		for _, x := range []struct {
			link AdminLayoutClassLink
			path string
		}{{p.AddClass, "/admin/addclasswap.html"}, {p.GlobalTop, "/admin/addtopwapall.html"}, {p.Logo, "/admin/addpicwap.html"}, {p.MyFile, "/admin/myfile_towap.html"}, {p.Top, "/admin/addtopwap.html"}, {p.Bottom, "/admin/adddownwap.html"}, {p.GlobalBottom, "/admin/adddownwapall.html"}} {
			check(x.link, x.path, q(v.ClassID))
		}
		check(p.Cache, "/admin/applicationadmin.html", q(v.ClassID, "action", "remove"))
		check(p.ShowHide, adminLayoutClassPath(AdminLayoutClassLayout), q(v.ClassID, "action", "isclose", "values", strconv.Itoa(p.Selected.SiteList)))
		if p.Selected.SiteList == 1 {
			back := "/admin/wapindexeditwap.html?siteid=" + v.SiteID + "&classid=" + v.ClassID
			for _, x := range []struct {
				link AdminLayoutClassLink
				path string
			}{{p.Skin, "/wapstyle/skin.html"}, {p.Language, "/wapstyle/lang.html"}, {p.MobileAgent, "/wapstyle/mobileua.html"}} {
				check(x.link, x.path, url.Values{"siteid": {v.SiteID}, "backurl": {back}})
			}
		} else {
			zero(p.Skin)
			zero(p.Language)
			zero(p.MobileAgent)
		}
		image := ""
		if p.Selected.SiteImage != nil {
			image = *p.Selected.SiteImage
		}
		if image == "UploadFiles/no.gif" || image == "NetImages/no.gif" {
			if p.LogoURL != "" {
				return errors.New("admin layout excluded source logo supplied")
			}
		} else if p.LogoURL == "" || !myFileImageURL(p.LogoURL) || layoutURLHasLegacyTarget(p.LogoURL) {
			return errors.New("admin layout actual source logo URL required")
		}
		for _, row := range p.Children {
			if !adminLayoutClassID(row.ClassID, true) {
				return errors.New("admin layout actual child identity missing")
			}
			check(row.Insert, "/admin/addrowinfowap.html", q(row.ClassID))
			check(row.Modify, "/admin/modifyclasswap.html", q(row.ClassID))
			check(row.Layout, adminLayoutClassPath(AdminLayoutClassLayout), q(row.ClassID, "path", row.TypePath))
		}
		if v.ClassID != "0" {
			check(p.Parent, adminLayoutClassPath(AdminLayoutClassLayout), q(p.Selected.ParentID))
			check(p.Root, adminLayoutClassPath(AdminLayoutClassLayout), q("0"))
		} else {
			zero(p.Parent)
			zero(p.Root)
		}
	} else {
		p := adminLayoutClassEditor(v)
		if !p.ValuesConfirmed || p.CategoriesConfirmed != (p.Info != "OK") || p.SuccessConfirmed != (p.Info == "OK") || p.FormOperationConfirmed != (p.Info != "OK") || p.Info == "OK" && len(p.Categories) != 0 {
			return errors.New("admin class real values/options/operation receipt required")
		}
		back := adminLayoutClassPath(v.Kind) + "?siteid=" + v.SiteID + "&classid=" + v.ClassID
		if p.Info != "OK" {
			check(p.MemberIdentity, "/bbs/smalltypelist.html", url.Values{"siteid": {v.SiteID}, "backurl": {back}})
		} else {
			zero(p.MemberIdentity)
		}
		parent := v.ClassID
		if v.Modify != nil {
			if v.Modify.SelectedClassID != v.ClassID || !adminLayoutClassID(v.Modify.ParentID, false) {
				return errors.New("admin class real selected class missing")
			}
			parent = v.Modify.ParentID
			check(v.Modify.Delete, "/admin/addclasswap_del.html", q(v.Modify.SelectedClassID))
		}
		check(p.Return, adminLayoutClassPath(AdminLayoutClassLayout), q(parent))
	}
	return first
}

type adminLayoutClassOption struct {
	Value, Label string
	Selected     bool
}
type adminLayoutClassInput struct{ Name, OriginalName, Value, Label, Help, Size string }
type adminLayoutClassRenderData struct {
	AdminLayoutClassPageView
	Chrome                           pageLayout
	Title, Path, SubmitName, FormID  string
	Compact, ShowForm, ShowLogo      bool
	Editor                           *AdminLayoutClassEditorCommon
	Inputs                           []adminLayoutClassInput
	Types, HiddenOptions, RowOptions []adminLayoutClassOption
	WholeBody                        template.HTML
	Gate                             *AdminLayoutClassGateView
}

func adminLayoutClassData(v AdminLayoutClassPageView, chrome pageLayout) adminLayoutClassRenderData {
	d := adminLayoutClassRenderData{AdminLayoutClassPageView: v, Chrome: chrome, Title: adminLayoutClassTitle(v), Path: adminLayoutClassPath(v.Kind), Compact: v.SourceVersion == "1", FormID: "admin-class-original-form", SubmitName: "f", Editor: adminLayoutClassEditor(v)}
	if v.Layout != nil {
		d.ShowLogo = v.Layout.LogoURL != ""
		return d
	}
	p := d.Editor
	d.ShowForm = p.Info != "OK"
	if v.Modify != nil {
		d.SubmitName = "g"
	}
	f := p.Fields
	add := func(name, value, label, help, size string) {
		original := name
		if d.Compact {
			original += v.Random
		}
		d.Inputs = append(d.Inputs, adminLayoutClassInput{name, original, value, label, help, size})
	}
	add("ismodel", f.IsModel, "*\u884c\u6570:", "(\u5982\u6587\u7ae0\u5217\u8868\u4e2d\u663e\u793a\u591a\u5c11\u884c)  ", "5")
	add("adminusername", f.AdminUsername, "\u7ba1\u7406\u5458(\u7248\u4e3b):", "(\u586b\u7528\u6237ID,\u6709\u591a\u4e2a\u7528 | \u533a\u5206) ", "")
	add("rank", f.Rank, "\u680f\u76ee\u6392\u5e8f\u53f7:", "(\u60a8\u53ef\u4ee5\u6539\u6210\u4ece1\u5f00\u59cb\u6216\u4e0d\u586b)  ", "5")
	add("needMoney", f.NeedMoney, "\u5141\u8bb8\u5e01\u6570:", "", "5")
	add("subMoney", f.SubMoney, "\u6d88\u8d39\u5e01\u6570:", "", "5")
	if !d.Compact && v.Modify != nil {
		d.Types = append(d.Types, adminLayoutClassOption{f.TypeID, f.TypeID, false})
	}
	selected := false
	for _, x := range p.Categories {
		label := x.TypeName
		if !d.Compact && v.Modify != nil {
			label = x.TypeID + "_" + label
		}
		yes := d.Compact && !selected && x.TypeID == f.TypeID
		if yes {
			selected = true
		}
		d.Types = append(d.Types, adminLayoutClassOption{x.TypeID, label, yes})
	}
	hidden := f.IsHidden
	if v.Modify != nil && d.Compact {
		hidden = v.Modify.CompactIsHidden
	}
	if v.Modify != nil && !d.Compact {
		d.HiddenOptions = append(d.HiddenOptions, adminLayoutClassOption{hidden, hidden, false})
	}
	for _, x := range []struct{ value, label string }{{"0", "\u5426"}, {"1", "\u662f"}} {
		label := x.label
		if v.Modify != nil && !d.Compact {
			label = x.value + "_" + label
		}
		d.HiddenOptions = append(d.HiddenOptions, adminLayoutClassOption{x.value, label, d.Compact && x.value == hidden})
	}
	if v.Add != nil {
		for _, x := range []struct{ value, label string }{{"", "\u5426"}, {"[br]", "\u662f"}} {
			d.RowOptions = append(d.RowOptions, adminLayoutClassOption{x.value, x.label, d.Compact && x.value == v.Add.SiteRowRemark})
		}
	}
	return d
}

var nativeAdminLayoutClassTemplate = template.Must(template.Must(template.New("native_admin_layout_class.html").Funcs(template.FuncMap{
	"alrich": adminLayoutClassRich, "alraw": adminLayoutClassRaw, "allang": adminLayoutClassLang, "alphrase": adminLayoutClassLang3,
	"alnil": func(x []AdminLayoutClassChild) bool { return x == nil },
	"alfield": func(name, random string, compact bool) string {
		if compact {
			return name + random
		}
		return name
	},
}).ParseFS(files, "templates/layout.html")).ParseFS(nativeAdminLayoutClassFiles, "templates/native_admin_layout_class.html"))

func cloneAdminLayoutClassString(s *string) *string {
	if s == nil {
		return nil
	}
	x := *s
	return &x
}

// Shared clones own the data but canonicalize some nil/empty collections.
// Preserve this page's exact source shape without changing shared helpers.
func adminLayoutClassKeepEmpty[T any](source, cloned []T) []T {
	if source != nil && len(source) == 0 && cloned == nil {
		return make([]T, 0)
	}
	return cloned
}

func cloneAdminLayoutClassContent(source *HomepageContent) *HomepageContent {
	p := CloneHomepageContent(source)
	if source == nil {
		return nil
	}
	if source.Values == nil {
		p.Values = nil
	}
	if source.Lists == nil {
		p.Lists = nil
	} else {
		for key, items := range source.Lists {
			p.Lists[key] = adminLayoutClassKeepEmpty(items, p.Lists[key])
		}
	}
	return p
}

func cloneAdminLayoutClassPageContext(source PageContext) PageContext {
	p := ClonePageContext(source)
	p.Stylesheets = adminLayoutClassKeepEmpty(source.Stylesheets, p.Stylesheets)
	p.InlineCSS = adminLayoutClassKeepEmpty(source.InlineCSS, p.InlineCSS)
	p.Breadcrumbs = adminLayoutClassKeepEmpty(source.Breadcrumbs, p.Breadcrumbs)
	if source.Header != nil {
		p.Header.Menu = adminLayoutClassKeepEmpty(source.Header.Menu, p.Header.Menu)
		p.Header.ThirdParty = adminLayoutClassKeepEmpty(source.Header.ThirdParty, p.Header.ThirdParty)
		if source.Header.Member != nil {
			s, d := source.Header.Member, p.Header.Member
			d.QuickLinks = adminLayoutClassKeepEmpty(s.QuickLinks, d.QuickLinks)
			for _, pair := range [][2]*MyFileDisplayContent{{s.Nickname, d.Nickname}, {s.UI0, d.UI0}, {s.UI2, d.UI2}} {
				if pair[0] != nil {
					pair[1].Parts = adminLayoutClassKeepEmpty(pair[0].Parts, pair[1].Parts)
				}
			}
		}
	}
	if source.Footer != nil {
		p.Footer.PartnerTools = adminLayoutClassKeepEmpty(source.Footer.PartnerTools, p.Footer.PartnerTools)
		p.Footer.Partners = adminLayoutClassKeepEmpty(source.Footer.Partners, p.Footer.Partners)
		p.Footer.Links = adminLayoutClassKeepEmpty(source.Footer.Links, p.Footer.Links)
		p.Footer.Copyright = adminLayoutClassKeepEmpty(source.Footer.Copyright, p.Footer.Copyright)
	}
	return p
}

func CloneAdminLayoutClassPageView(source AdminLayoutClassPageView) AdminLayoutClassPageView {
	v := source
	v.PageContext = cloneAdminLayoutClassPageContext(source.PageContext)
	if source.CustomLayout != nil {
		c := *source.CustomLayout
		v.CustomLayout = &c
	}
	v.VersionSwitch = cloneAdminLayoutClassContent(source.VersionSwitch)
	v.Error = cloneAdminLayoutClassContent(source.Error)
	cloneEditor := func(p AdminLayoutClassEditorCommon) AdminLayoutClassEditorCommon {
		if p.Categories != nil {
			p.Categories = append(make([]AdminLayoutClassCategory, 0, len(p.Categories)), p.Categories...)
		}
		return p
	}
	if source.Layout != nil {
		p := *source.Layout
		p.Selected.SiteImage = cloneAdminLayoutClassString(p.Selected.SiteImage)
		p.Selected.Introduce = cloneAdminLayoutClassString(p.Selected.Introduce)
		p.Selected.SiteDownTip = cloneAdminLayoutClassString(p.Selected.SiteDownTip)
		if p.Children != nil {
			p.Children = append(make([]AdminLayoutClassChild, 0, len(p.Children)), p.Children...)
			for i := range p.Children {
				p.Children[i].SiteRowRemark = cloneAdminLayoutClassString(p.Children[i].SiteRowRemark)
			}
		}
		v.Layout = &p
	}
	if source.Add != nil {
		p := *source.Add
		p.AdminLayoutClassEditorCommon = cloneEditor(p.AdminLayoutClassEditorCommon)
		v.Add = &p
	}
	if source.Modify != nil {
		p := *source.Modify
		p.AdminLayoutClassEditorCommon = cloneEditor(p.AdminLayoutClassEditorCommon)
		v.Modify = &p
	}
	return v
}

// AdminLayoutClassWholeBodySource returns the sole complete layout-body source.
// It is not response-safe HTML and does not prove a real whole conversion.
func AdminLayoutClassWholeBodySource(view AdminLayoutClassPageView) (string, error) {
	v := CloneAdminLayoutClassPageView(view)
	if v.Kind != AdminLayoutClassLayout || v.Layout == nil {
		return "", errors.New("admin layout whole body source requires layout page")
	}
	if err := ValidateAdminLayoutClassPageView(v); err != nil {
		return "", err
	}
	chrome, err := newPageLayout(v.PageContext, adminLayoutClassTitle(v))
	if err != nil {
		return "", err
	}
	t, err := nativeAdminLayoutClassTemplate.Clone()
	if err != nil {
		return "", err
	}
	var raw layoutBuffer
	if err := t.ExecuteTemplate(&raw, "al-layout-body", adminLayoutClassData(v, chrome)); err != nil {
		return "", err
	}
	return raw.String(), nil
}

func RenderAdminLayoutClassPage(w io.Writer, ctx context.Context, source AdminLayoutClassPageView, converter AdminLayoutClassPageService) error {
	if ctx == nil || w == nil {
		return errors.New("admin layout render context/writer required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v := CloneAdminLayoutClassPageView(source)
	if err := ValidateAdminLayoutClassPageView(v); err != nil {
		return err
	}
	chrome, err := newPageLayout(v.PageContext, adminLayoutClassTitle(v))
	if err != nil {
		return err
	}
	t, err := nativeAdminLayoutClassTemplate.Clone()
	if err != nil {
		return err
	}
	d := adminLayoutClassData(v, chrome)
	if v.Layout != nil {
		if nativeServiceMissing(converter) {
			return errors.New("admin layout whole original body converter required")
		}
		raw, e := AdminLayoutClassWholeBodySource(v)
		if e != nil {
			return e
		}
		converted, e := converter.ConvertAdminLayoutBody(ctx, v.PageContext, raw)
		if e != nil {
			return e
		}
		if converted == nil {
			return errors.New("admin layout converter cannot silently omit complete body")
		}
		d.WholeBody, err = adminLayoutClassRich(converted, v.PageContext)
		if err != nil {
			return err
		}
	}
	var out layoutBuffer
	if err = renderNativeLayout(&out, t, "native_admin_layout_class.html", v.CustomLayout, nativeLayoutData{Layout: chrome, Page: d}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
