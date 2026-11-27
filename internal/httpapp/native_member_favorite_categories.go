package httpapp

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeMemberRelationsService) LoadMemberFavoriteCategoryPage(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteCategoryKind) (frontend.MemberFavoriteCategoryResult, error) {
	return s.favoriteCategory(ctx, r, kind, false)
}
func (s NativeMemberRelationsService) SubmitMemberFavoriteCategoryPage(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteCategoryKind) (frontend.MemberFavoriteCategoryResult, error) {
	return s.favoriteCategory(ctx, r, kind, true)
}

func (s NativeMemberRelationsService) favoriteCategory(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteCategoryKind, submit bool) (result frontend.MemberFavoriteCategoryResult, err error) {
	stage, written := "category request", false
	release := func() {}
	var receipts []repository.NativeMemberRelationReceipt
	defer func() {
		defer release()
		if err == nil && result.RedirectURL == "" {
			stage = "category native result presentation"
			err = frontend.ValidateMemberFavoriteCategoryView(result.View)
		}
		if err != nil {
			err = nativeRelationsFailure(stage, err, written, receipts...)
			result = frontend.MemberFavoriteCategoryResult{}
		}
	}()
	path, err := frontend.MemberFavoriteCategoryPath(kind)
	if err != nil {
		return result, err
	}
	f, unlock, redirect, err := s.open(ctx, r, path)
	release = unlock
	if err != nil {
		return result, err
	}
	result.Status, result.SetCookies = http.StatusOK, slices.Clone(f.cookies)
	if redirect != "" {
		result.Status, result.RedirectURL = http.StatusFound, redirect
		return result, nil
	}
	view := frontend.MemberFavoriteCategoryView{PageContext: f.base.PageContext, Kind: kind, Outcome: frontend.MemberFavoriteCategoryReady, Admission: f.base.Admission,
		OriginalPage: f.base.OriginalPage, FavTypeID: "0", CategoryID: "0", BackURL: f.base.BackURL, Variant: f.base.Variant, CustomLayout: f.base.CustomLayout,
		SourceReturn: f.base.SourceReturn, Home: f.link("/wapindex.html", "\u8fd4\u56de\u9996\u9875", map[string]string{"classid": "0"})}
	view.Overview = f.link("/bbs/myfav_admin.html", "\u8fd4\u56de\u4e0a\u7ea7", map[string]string{"classid": "0"})
	if kind == frontend.MemberFavoriteCategoryAdmin {
		view.Overview = f.link("/bbs/myfav.html", "\u8fd4\u56de\u6536\u85cf\u9996\u9875", map[string]string{"classid": "0"})
	}
	result.View = view
	if f.base.Outcome == frontend.MemberSocialDenied {
		view.Outcome, view.Admission, view.Feedback = frontend.MemberFavoriteCategoryDenied, nil, f.base.Feedback
		result.Status, result.View = http.StatusForbidden, view
		return result, nil
	}
	if !s.CategoryRoutesEnabled {
		view.Outcome, view.Admission = frontend.MemberFavoriteCategoryPending, nil
		view.Feedback.Text = "\u539f\u751f\u5206\u7c7b\u8def\u7531\u5c1a\u672a\u6574\u6279\u63a5\u5165"
		result.Status, result.View = http.StatusServiceUnavailable, view
		return result, nil
	}
	id, err := nativeRelationsNumber(f.raw("id"), 0)
	if err != nil || id < 0 {
		return result, auth.ErrNativeMemberRelations
	}
	view.CategoryID = strconv.FormatInt(id, 10)
	fav, err := nativeRelationsNumber(f.raw("favtypeid"), 0)
	if err != nil || fav < 0 {
		return result, auth.ErrNativeMemberRelations
	}
	view.FavTypeID = strconv.FormatInt(fav, 10)
	operation := ""
	switch kind {
	case frontend.MemberFavoriteCategoryAdmin:
		if f.action == "goadd" {
			operation = "goadd"
		}
	case frontend.MemberFavoriteCategoryModify:
		if f.action == "gomod" {
			operation = "gomod"
		}
	case frontend.MemberFavoriteCategoryDelete:
		if f.action == "godel" || f.action == "godelall" {
			operation = f.action
		}
	}
	if kind == frontend.MemberFavoriteCategoryDelete && (f.action == "delall" || f.action == "godelall") {
		id = 0
		view.CategoryID = "0"
	}
	allowed := false
	record, typeKey := view.CategoryID, view.FavTypeID
	if kind == frontend.MemberFavoriteCategoryAdmin {
		record, typeKey = "", ""
	}
	if kind == frontend.MemberFavoriteCategoryModify {
		typeKey = ""
	}
	if operation != "" && submit && f.post {
		stage = "category session action reservation"
		allowed, err = f.consume(path, operation, record, typeKey)
		if err != nil {
			return result, err
		}
	}
	action := f.action
	if operation != "" && !allowed {
		action = ""
		view.Outcome = frontend.MemberFavoriteCategoryInvalid
		view.Feedback.Text = "\u8bf7\u4f7f\u7528\u5f53\u524d\u4f1a\u8bdd\u7684 POST \u786e\u8ba4\u8868\u5355\u3002"
	}
	p := s.favoriteSteps(ctx, f, action)
	p.URLDecode = func(value legacy.Text) (legacy.Text, error) {
		value, err := f.page.filter.ToHtm(value)
		if err != nil {
			return nil, err
		}
		return legacy.ReferenceURLDecode(value)
	}
	var receipt repository.NativeMemberRelationReceipt
	save := func(r repository.NativeMemberRelationReceipt, e error) error {
		receipt = r
		receipts = append(receipts, r)
		written = written || r.Attempted || r.Committed
		return e
	}
	switch kind {
	case frontend.MemberFavoriteCategoryAdmin:
		stage = "original category admin/add"
		state := auth.NewWAPFavoritesAdminState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		ap := auth.WAPFavoritesAdminPageSteps{WAPMyFavoritesPageSteps: p, IsNumeric: auth.NativeMemberRelationsIsNumeric,
			Add: func(_ any, model *auth.WAPFavoriteSubject) (int64, error) {
				r, e := s.Storage.AddCategory(ctx, f.owner, model)
				e = save(r, e)
				return r.RecordID, e
			}}
		if err := auth.LoadWAPFavoritesAdminPage(state, ap); err != nil {
			return result, err
		}
		if state.INFO.String() == "ADDOK" {
			view.Outcome = frontend.MemberFavoriteCategoryAdded
			view.CategoryID = strconv.FormatInt(receipt.RecordID, 10)
			view.Feedback = frontend.MemberSocialFeedback{Info: "ADDOK", Text: "\u6dfb\u52a0\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
		}
		if state.INFO.String() == "NULL" {
			view.Outcome = frontend.MemberFavoriteCategoryInvalid
			view.Feedback = frontend.MemberSocialFeedback{Info: "NULL", Text: "\u5206\u7c7b\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a"}
		}
		token, err := f.token(path, "goadd", "", "")
		if err != nil {
			return result, err
		}
		// The source keeps both editor and refreshed rows after ADDOK/NULL.
		view.Form = &frontend.MemberFavoriteCategoryForm{SubjectName: state.SubjectName.String(), OrderNum: state.OrderNum.String(), HiddenFields: f.fields(map[string]string{"action": "goadd", "backurl": view.BackURL}, token)}
		view.RowsNull = state.Subjects == nil
		for _, row := range state.Subjects {
			if row == nil || !f.owner.Owns(row.SiteID, row.UserID) {
				return result, auth.ErrNativeMemberRelations
			}
			rowID := strconv.FormatInt(row.ID, 10)
			view.Rows = append(view.Rows, frontend.MemberFavoriteCategoryRow{ID: rowID, SubjectName: row.SubjectName.String(), OrderNum: strconv.FormatInt(row.OrderNum, 10),
				Modify: f.link("/bbs/myfav_admin_mod.html", "\u4fee", map[string]string{"action": "mod", "classid": "0", "id": rowID, "backurl": view.BackURL}),
				Delete: f.link("/bbs/myfav_admin_del.html", "\u5220", map[string]string{"action": "del", "classid": "0", "id": rowID, "backurl": view.BackURL})})
		}
		clear := f.link("/bbs/myfav_admin_del.html", "\u6e05\u7a7a", map[string]string{"action": "delall", "classid": "0", "backurl": view.BackURL})
		view.Clear = &clear
	case frontend.MemberFavoriteCategoryModify:
		if id <= 0 {
			return result, auth.ErrNativeMemberRelations
		}
		stage = "original category model/owner/modify"
		state := auth.NewWAPFavoritesAdminModState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		mp := auth.WAPFavoritesAdminModPageSteps{WAPMyFavoritesPageSteps: p, IsNumeric: auth.NativeMemberRelationsIsNumeric,
			Subject: func(_ any, id int64) (*auth.WAPFavoriteSubject, error) {
				model, e := s.Storage.Category(ctx, f.owner, id)
				if e == nil && (model == nil || !f.owner.Owns(model.SiteID, model.UserID)) {
					e = auth.ErrNativeMemberRelations
				}
				return model, e
			},
			Update: func(_ any, model *auth.WAPFavoriteSubject) error {
				r, e := s.Storage.ModifyCategory(ctx, f.owner, model)
				return save(r, e)
			}, End: func() error { return auth.ErrNativeMemberRelations }}
		if err := auth.LoadWAPFavoritesAdminModPage(state, mp); err != nil {
			return result, err
		}
		if state.INFO.String() == "MODOK" {
			view.Outcome = frontend.MemberFavoriteCategoryModified
			view.Feedback = frontend.MemberSocialFeedback{Info: "MODOK", Text: "\u4fee\u6539\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
		} else {
			if state.INFO.String() == "NULL" {
				view.Outcome = frontend.MemberFavoriteCategoryInvalid
				view.Feedback = frontend.MemberSocialFeedback{Info: "NULL", Text: "\u5206\u7c7b\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a"}
			}
			token, err := f.token(path, "gomod", view.CategoryID, "")
			if err != nil {
				return result, err
			}
			view.Form = &frontend.MemberFavoriteCategoryForm{SubjectName: state.Book.SubjectName.String(), OrderNum: strconv.FormatInt(state.Book.OrderNum, 10), HiddenFields: f.fields(map[string]string{"action": "gomod", "id": view.CategoryID, "backurl": view.BackURL}, token)}
		}
	case frontend.MemberFavoriteCategoryDelete:
		view.SourceReturn, view.Home = frontend.BookListLink{}, frontend.BookListLink{}
		view.Overview = f.link("/bbs/myfav_admin.html", "\u8fd4\u56de\u4e0a\u7ea7", map[string]string{"favtypeid": view.FavTypeID, "page": view.OriginalPage, "backurl": view.BackURL})
		deleteOperation := "godel"
		if f.action == "delall" || f.action == "godelall" {
			deleteOperation = "godelall"
		}
		if deleteOperation == "godel" {
			if id <= 0 {
				return result, auth.ErrNativeMemberRelations
			}
			stage = "category delete owner"
			model, err := s.Storage.Category(ctx, f.owner, id)
			if err != nil || model == nil || !f.owner.Owns(model.SiteID, model.UserID) {
				return result, auth.ErrNativeMemberRelations
			}
		}
		if allowed {
			stage = "original category delete"
			r, e := s.Storage.DeleteCategories(ctx, f.owner, id, deleteOperation == "godelall")
			if err := save(r, e); err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberFavoriteCategoryDeleted
			view.Feedback = frontend.MemberSocialFeedback{Info: "OK", Text: "\u64cd\u4f5c\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
		} else if f.post && operation != "" {
			view.Outcome = frontend.MemberFavoriteCategoryInvalid
		} else {
			token, err := f.token(path, deleteOperation, view.CategoryID, view.FavTypeID)
			if err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberFavoriteCategoryConfirm
			view.Feedback = frontend.MemberSocialFeedback{}
			view.Confirmation = &frontend.MemberSocialDeleteConfirmation{ActionURL: path, Operation: deleteOperation, HiddenFields: f.fields(map[string]string{"action": deleteOperation, "id": view.CategoryID, "page": view.OriginalPage, "favtypeid": view.FavTypeID, "backurl": view.BackURL}, token)}
		}
	default:
		return result, auth.ErrNativeMemberRelations
	}
	result.View = view
	return result, nil
}
