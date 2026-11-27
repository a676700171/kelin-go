package frontend

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"unicode"
)

const adminClassDeletePath = "/admin/addclasswap_del.html"

func adminClassDeleteVersion(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

//go:embed templates/native_admin_class_delete.html
var nativeAdminClassDeleteFiles embed.FS

var nativeAdminClassDeleteTemplate = template.Must(template.Must(template.New("native_admin_class_delete.html").Funcs(template.FuncMap{
	"cdrich": adminLayoutClassRich, "cdlang": adminLayoutClassLang, "cdphrase": adminLayoutClassLang3,
}).ParseFS(files, "templates/layout.html")).ParseFS(nativeAdminClassDeleteFiles, "templates/native_admin_class_delete.html"))

func CloneAdminClassDeletePageView(source AdminClassDeletePageView) AdminClassDeletePageView {
	v := source
	v.PageContext = cloneAdminLayoutClassPageContext(source.PageContext)
	v.Error = cloneAdminLayoutClassContent(source.Error)
	if source.CustomLayout != nil {
		p := *source.CustomLayout
		v.CustomLayout = &p
	}
	return v
}

func adminClassDeleteLinkCheck(link AdminClassDeleteLink, path string, q url.Values) error {
	return adminLayoutClassLinkCheck(AdminLayoutClassLink{URL: link.URL}, path, q)
}

func ValidateAdminClassDeletePageView(v AdminClassDeletePageView) error {
	if !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.SelectedConfirmed || !adminLayoutClassID(v.SiteID, true) || !adminLayoutClassID(v.ClassID, false) || !adminLayoutClassID(v.UserID, false) || v.SelectedClassID != v.ClassID || !adminLayoutClassID(v.ParentClassID, false) || !adminClassDeleteVersion(v.SourceVersion) {
		return errors.New("admin class deletion actual admission/model required")
	}
	if v.SiteID != v.PageContext.SiteID || v.ClassID != v.PageContext.ClassID || v.SID != v.PageContext.SID || v.Lang != v.PageContext.Lang || v.LPage != "" {
		return errors.New("admin class deletion original context/default lpage changed")
	}
	if err := adminLayoutClassScalar(reflect.ValueOf(v)); err != nil {
		return err
	}
	if _, err := newPageLayout(v.PageContext, adminLayoutClassLang3(v.Lang, "\u5220\u9664\u680f\u76ee", "\u522a\u9664\u680f\u76ee", "Delete class")); err != nil {
		return err
	}
	if v.Info != "" && v.Info != "OK" || v.DeletionAttemptConfirmed != (v.Action == "godel") || v.DeletionConfirmed != (v.Info == "OK") || v.DeletionConfirmed && !v.DeletionAttemptConfirmed {
		return errors.New("admin class deletion original outcome receipt mismatch")
	}
	if v.DeletionConfirmed && v.Error != nil || !v.DeletionAttemptConfirmed && v.Error != nil || v.DeletionAttemptConfirmed && !v.DeletionConfirmed && v.Error == nil {
		return errors.New("admin class deletion original exception branch changed")
	}
	if _, err := adminLayoutClassRich(v.Error, v.PageContext); err != nil {
		return err
	}
	if v.Info == "" {
		q := url.Values{"action": {"godel"}, "id": {v.ID}, "siteid": {v.SiteID}, "classid": {v.ClassID}, "lpage": {v.LPage}}
		if err := adminClassDeleteLinkCheck(v.Confirm, adminClassDeletePath, q); err != nil {
			return err
		}
	} else if v.Confirm != (AdminClassDeleteLink{}) {
		return errors.New("admin class deletion successful page acquired confirmation")
	}
	return adminClassDeleteLinkCheck(v.Return, "/admin/wapindexeditwap.html", url.Values{"siteid": {v.SiteID}, "classid": {v.ParentClassID}, "lpage": {v.LPage}, "id": {v.ID}})
}

type adminClassDeleteRenderData struct {
	AdminClassDeletePageView
	Chrome  pageLayout
	Compact bool
	FormID  string
	Gate    *AdminClassDeleteGateView
}

func RenderAdminClassDeletePage(w io.Writer, ctx context.Context, source AdminClassDeletePageView) error {
	if ctx == nil || w == nil {
		return errors.New("admin class deletion render context/writer required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v := CloneAdminClassDeletePageView(source)
	if err := ValidateAdminClassDeletePageView(v); err != nil {
		return err
	}
	title := adminLayoutClassLang3(v.Lang, "\u5220\u9664\u680f\u76ee", "\u522a\u9664\u680f\u76ee", "Delete class")
	chrome, err := newPageLayout(v.PageContext, title)
	if err != nil {
		return err
	}
	t, err := nativeAdminClassDeleteTemplate.Clone()
	if err != nil {
		return err
	}
	d := adminClassDeleteRenderData{AdminClassDeletePageView: v, Chrome: chrome, Compact: v.SourceVersion == "1"}
	var out layoutBuffer
	if err := renderNativeLayout(&out, t, "native_admin_class_delete.html", v.CustomLayout, nativeLayoutData{Layout: chrome, Page: d}); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err = w.Write(out.Bytes())
	return err
}
