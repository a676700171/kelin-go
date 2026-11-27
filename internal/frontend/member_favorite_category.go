package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"strings"
)

//go:embed assets/member-favorite-categories.css
var memberFavoriteCategoryAssets embed.FS

var memberFavoriteCategoryTemplate = template.Must(template.New("member-favorite-categories.html").ParseFS(files, "templates/layout.html", "templates/member-favorite-categories.html"))

type memberFavoriteCategoryData struct {
	MemberFavoriteCategoryView
	Layout                      pageLayout
	Title, Submit, ConfirmLabel string
	Text, Safe, Success         bool
}

func MemberFavoriteCategoryPath(kind MemberFavoriteCategoryKind) (string, error) {
	switch kind {
	case MemberFavoriteCategoryAdmin:
		return "/bbs/myfav_admin.html", nil
	case MemberFavoriteCategoryModify:
		return "/bbs/myfav_admin_mod.html", nil
	case MemberFavoriteCategoryDelete:
		return "/bbs/myfav_admin_del.html", nil
	}
	return "", errors.New("unknown member favorite category page")
}

func memberFavoriteCategoryBase(view MemberFavoriteCategoryView) MemberSocialBaseView {
	return MemberSocialBaseView{
		PageContext: view.PageContext, RecordID: view.CategoryID,
		OriginalPage: view.OriginalPage, BackURL: view.BackURL, Variant: view.Variant,
	}
}

func memberFavoriteCategoryLabels(view MemberFavoriteCategoryView) (string, string, string) {
	title, submit, confirm := "收藏夹分类管理", "添加", "确定要删除吗？是！"
	if view.Kind == MemberFavoriteCategoryModify {
		title, submit = "修改分类", "修改"
	}
	if view.Kind == MemberFavoriteCategoryDelete {
		title, submit = "删除", ""
	}
	if view.Lang == "1" {
		confirm = "確定要刪除嗎？是！"
	}
	if view.Lang != "0" && view.Lang != "1" {
		title, submit, confirm = "my fav admin", "submit", "Are you sure? YES"
		if view.Kind == MemberFavoriteCategoryModify {
			title = "modify class"
		}
		if view.Kind == MemberFavoriteCategoryDelete {
			title, submit = "delete", ""
		}
	}
	return title, submit, confirm
}

func memberFavoriteCategoryValidateBase(view MemberFavoriteCategoryView) error {
	if !memberSocialNumber(view.SiteID, false) || !memberSocialNumber(view.ClassID, true) ||
		!memberSocialNumber(view.OriginalPage, false) || !memberSocialNumber(view.FavTypeID, true) ||
		(view.Variant != "HTML" && view.Variant != "TEXT") {
		return errors.New("favorite category original context is missing")
	}
	if err := memberSocialText(view.CategoryID, view.BackURL, view.Feedback.Info, view.Feedback.Text, view.ErrorText, view.SID); err != nil {
		return err
	}
	if err := ValidatePageContextNavigation(view.PageContext); err != nil {
		return err
	}
	if view.Navigation == nil {
		return errors.New("favorite category requires actual account navigation")
	}
	base := memberFavoriteCategoryBase(view)
	if view.BackURL != "" {
		if _, err := memberSocialNativeURL(view.BackURL, base, 0); err != nil {
			return err
		}
	}
	if view.Outcome == MemberFavoriteCategoryDenied || view.Outcome == MemberFavoriteCategoryPending {
		if view.Admission != nil || view.Receipt != nil || strings.TrimSpace(view.Feedback.Text) == "" {
			return errors.New("unavailable favorite category has owner facts or no actual message")
		}
		return nil
	}
	if view.Admission == nil || !view.Admission.Granted || !memberSocialNumber(view.Admission.OwnerUserID, false) || view.Navigation.State != NativeAccountMember {
		return errors.New("favorite category lacks actual admitted owner")
	}
	success := view.Outcome == MemberFavoriteCategoryAdded || view.Outcome == MemberFavoriteCategoryModified || view.Outcome == MemberFavoriteCategoryDeleted
	if success {
		r := view.Receipt
		if r == nil || !r.Committed || !r.ReadBackVerified || r.OwnerUserID != view.Admission.OwnerUserID ||
			r.RecordID != view.CategoryID || r.FromTypeID != "" || r.ToTypeID != "" || strings.TrimSpace(view.Feedback.Text) == "" {
			return errors.New("favorite category success requires actual owner commit and readback")
		}
		switch view.Outcome {
		case MemberFavoriteCategoryAdded:
			if view.Kind != MemberFavoriteCategoryAdmin || r.Operation != "goadd" || view.Feedback.Info != "ADDOK" || !memberSocialNumber(view.CategoryID, false) {
				return errors.New("favorite category add receipt differs from original result")
			}
		case MemberFavoriteCategoryModified:
			if view.Kind != MemberFavoriteCategoryModify || r.Operation != "gomod" || view.Feedback.Info != "MODOK" || !memberSocialNumber(view.CategoryID, false) {
				return errors.New("favorite category modify receipt differs from original result")
			}
		case MemberFavoriteCategoryDeleted:
			if view.Kind != MemberFavoriteCategoryDelete || (r.Operation != "godel" && r.Operation != "godelall") || view.Feedback.Info != "OK" {
				return errors.New("favorite category delete receipt differs from original result")
			}
			if r.Operation == "godel" && !memberSocialNumber(view.CategoryID, false) {
				return errors.New("favorite category individual delete receipt has no actual category")
			}
			if r.Operation == "godelall" && view.CategoryID != "" && view.CategoryID != "0" {
				return errors.New("favorite category clear receipt impersonates individual delete")
			}
		}
	} else {
		if view.Receipt != nil || view.Feedback.Info == "ADDOK" || view.Feedback.Info == "MODOK" || view.Feedback.Info == "OK" {
			return errors.New("favorite category forged success projection")
		}
		switch view.Outcome {
		case MemberFavoriteCategoryReady, MemberFavoriteCategoryConfirm, MemberFavoriteCategoryInvalid:
		default:
			return errors.New("unknown favorite category outcome")
		}
	}
	return nil
}

func memberFavoriteCategoryPrepareForm(view MemberFavoriteCategoryView) (*MemberFavoriteCategoryForm, error) {
	if view.Form == nil {
		return nil, errors.New("favorite category original form is missing")
	}
	form := *view.Form
	if err := memberSocialText(form.SubjectName, form.OrderNum); err != nil {
		return nil, err
	}
	order := []string{"action", "siteid", "classid"}
	expected := map[string]string{"backurl": view.BackURL}
	if view.Kind == MemberFavoriteCategoryAdmin {
		expected["action"] = "goadd"
	} else {
		expected["action"], expected["id"] = "gomod", view.CategoryID
		order = append(order, "id")
	}
	order = append(order, "backurl", "sid")
	var err error
	form.HiddenFields, err = memberSocialHidden(form.HiddenFields, memberFavoriteCategoryBase(view), order, expected, true)
	return &form, err
}

func memberFavoriteCategoryPrepareConfirmation(view MemberFavoriteCategoryView) (*MemberSocialDeleteConfirmation, error) {
	form := view.Confirmation
	if form == nil || form.ActionURL != "/bbs/myfav_admin_del.html" || (form.Operation != "godel" && form.Operation != "godelall") {
		return nil, errors.New("favorite category original delete confirmation is missing")
	}
	if form.Operation == "godel" && !memberSocialNumber(view.CategoryID, false) {
		return nil, errors.New("favorite category confirmation has no actual category")
	}
	if form.Operation == "godelall" && view.CategoryID != "" && view.CategoryID != "0" {
		return nil, errors.New("favorite category clear confirmation has an individual target")
	}
	copy := *form
	var err error
	copy.HiddenFields, err = memberSocialHidden(form.HiddenFields, memberFavoriteCategoryBase(view),
		[]string{"action", "siteid", "classid", "id", "page", "favtypeid", "backurl", "sid"},
		map[string]string{"action": form.Operation, "id": view.CategoryID, "page": view.OriginalPage, "favtypeid": view.FavTypeID, "backurl": view.BackURL}, true)
	return &copy, err
}

func RenderMemberFavoriteCategory(w io.Writer, source MemberFavoriteCategoryView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	if _, err := MemberFavoriteCategoryPath(view.Kind); err != nil {
		return err
	}
	if err := memberFavoriteCategoryValidateBase(view); err != nil {
		return err
	}
	safe := view.Outcome == MemberFavoriteCategoryDenied || view.Outcome == MemberFavoriteCategoryPending
	base := memberFavoriteCategoryBase(view)
	if !safe {
		if view.Feedback.Info != "" && strings.TrimSpace(view.Feedback.Text) == "" {
			return errors.New("favorite category original INFO has no actual display")
		}
		switch view.Kind {
		case MemberFavoriteCategoryAdmin:
			if view.Outcome != MemberFavoriteCategoryReady && view.Outcome != MemberFavoriteCategoryInvalid && view.Outcome != MemberFavoriteCategoryAdded {
				return errors.New("favorite category admin has a different page result")
			}
			if view.Feedback.Info != "" && view.Feedback.Info != "NULL" && view.Feedback.Info != "ADDOK" {
				return errors.New("favorite category admin INFO is unknown")
			}
			if view.Confirmation != nil || (view.RowsNull && len(view.Rows) != 0) || view.Clear == nil {
				return errors.New("favorite category admin mixes delete or null facts")
			}
			var err error
			view.Form, err = memberFavoriteCategoryPrepareForm(view)
			if err != nil {
				return err
			}
			view.Rows = append([]MemberFavoriteCategoryRow(nil), source.Rows...)
			seen := map[string]bool{}
			for _, row := range view.Rows {
				if !memberSocialNumber(row.ID, false) || seen[row.ID] || memberSocialText(row.SubjectName, row.OrderNum) != nil {
					return errors.New("favorite category original row is invalid or duplicated")
				}
				seen[row.ID] = true
				q := map[string]string{"action": "mod", "classid": "0", "id": row.ID, "backurl": view.BackURL}
				if err := memberSocialLink(row.Modify, base, "/bbs/myfav_admin_mod.html", q, false); err != nil {
					return err
				}
				q = map[string]string{"action": "del", "classid": "0", "id": row.ID, "backurl": view.BackURL}
				if err := memberSocialLink(row.Delete, base, "/bbs/myfav_admin_del.html", q, false); err != nil {
					return err
				}
			}
			if err := memberSocialLink(*view.Clear, base, "/bbs/myfav_admin_del.html", map[string]string{"action": "delall", "classid": "0", "backurl": view.BackURL}, false); err != nil {
				return err
			}
			if err := memberSocialLink(view.Overview, base, "/bbs/myfav.html", map[string]string{"classid": "0"}, false); err != nil {
				return err
			}
		case MemberFavoriteCategoryModify:
			if view.Outcome != MemberFavoriteCategoryReady && view.Outcome != MemberFavoriteCategoryInvalid && view.Outcome != MemberFavoriteCategoryModified {
				return errors.New("favorite category editor has a different page result")
			}
			if view.Feedback.Info != "" && view.Feedback.Info != "NULL" && view.Feedback.Info != "MODOK" {
				return errors.New("favorite category modify INFO is unknown")
			}
			if !memberSocialNumber(view.CategoryID, false) || len(view.Rows) != 0 || view.RowsNull || view.Clear != nil || view.Confirmation != nil {
				return errors.New("favorite category editor mixes list/delete facts")
			}
			if view.Outcome == MemberFavoriteCategoryModified {
				if view.Form != nil {
					return errors.New("original MODOK category form must be hidden")
				}
			} else {
				var err error
				view.Form, err = memberFavoriteCategoryPrepareForm(view)
				if err != nil {
					return err
				}
			}
			if err := memberSocialLink(view.Overview, base, "/bbs/myfav_admin.html", map[string]string{"classid": "0"}, false); err != nil {
				return err
			}
		case MemberFavoriteCategoryDelete:
			if view.Form != nil || len(view.Rows) != 0 || view.RowsNull || view.Clear != nil {
				return errors.New("favorite category deletion mixes list/editor facts")
			}
			if view.Feedback.Info != "" && view.Feedback.Info != "OK" {
				return errors.New("favorite category delete INFO is unknown")
			}
			if view.Outcome == MemberFavoriteCategoryConfirm {
				var err error
				view.Confirmation, err = memberFavoriteCategoryPrepareConfirmation(view)
				if err != nil {
					return err
				}
			} else if view.Confirmation != nil || (view.Outcome != MemberFavoriteCategoryDeleted && view.Outcome != MemberFavoriteCategoryInvalid) {
				return errors.New("favorite category deletion has no original confirmation or actual result")
			}
			if view.SourceReturn != (BookListLink{}) || view.Home != (BookListLink{}) {
				return errors.New("favorite category delete invents original source/home controls")
			}
			if err := memberSocialLink(view.Overview, base, "/bbs/myfav_admin.html", map[string]string{"classid": view.ClassID, "favtypeid": view.FavTypeID, "page": view.OriginalPage, "backurl": view.BackURL}, false); err != nil {
				return err
			}
		}
		if view.Kind != MemberFavoriteCategoryDelete {
			if err := memberSocialLink(view.SourceReturn, base, "", nil, false); err != nil {
				return err
			}
			if err := memberSocialLink(view.Home, base, "/wapindex.html", map[string]string{"classid": "0"}, false); err != nil {
				return err
			}
		}
	} else {
		if err := memberSocialLink(view.Overview, base, "", nil, false); err != nil {
			return err
		}
		// Safe output retains only the actual message and return capability.
		view.Form, view.Rows, view.Confirmation, view.Clear = nil, nil, nil, nil
		view.RowsNull, view.ErrorText = false, ""
		view.SourceReturn, view.Home = BookListLink{}, BookListLink{}
		view.CustomLayout = nil
	}
	page := ClonePageContext(view.PageContext)
	if safe {
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
	}
	for _, css := range page.Stylesheets {
		if bookViewURLHasSID(css) {
			return errors.New("favorite category stylesheet exposes SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberFavoriteCategoryStylesheetPath+"?v=20261117-original-v1")
	title, submit, confirm := memberFavoriteCategoryLabels(view)
	layout, err := newPageLayout(page, title)
	if err != nil {
		return err
	}
	data := memberFavoriteCategoryData{MemberFavoriteCategoryView: view, Layout: layout, Title: title, Submit: submit, ConfirmLabel: confirm, Text: view.Variant == "TEXT", Safe: safe,
		Success: view.Outcome == MemberFavoriteCategoryAdded || view.Outcome == MemberFavoriteCategoryModified || view.Outcome == MemberFavoriteCategoryDeleted}
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberFavoriteCategoryTemplate, "member-favorite-categories.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberFavoriteCategoryView(view MemberFavoriteCategoryView) error {
	return RenderMemberFavoriteCategory(io.Discard, view)
}
