package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeMemberRelationsService) LoadMemberFavoritePage(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteKind) (frontend.MemberFavoriteResult, error) {
	return s.favorite(ctx, r, kind, false)
}
func (s NativeMemberRelationsService) SubmitMemberFavoritePage(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteKind) (frontend.MemberFavoriteResult, error) {
	return s.favorite(ctx, r, kind, true)
}

func (s NativeMemberRelationsService) favorite(ctx context.Context, r *http.Request, kind frontend.MemberFavoriteKind, submit bool) (result frontend.MemberFavoriteResult, err error) {
	stage, written := "request", false
	release := func() {}
	var receipts []repository.NativeMemberRelationReceipt
	defer func() {
		defer release()
		if err == nil && result.RedirectURL == "" {
			stage = "native result presentation"
			err = frontend.ValidateMemberFavoriteView(result.View)
		}
		if err != nil {
			err = nativeRelationsFailure(stage, err, written, receipts...)
			result = frontend.MemberFavoriteResult{}
		}
	}()
	path, err := frontend.MemberFavoritePath(kind)
	if err != nil {
		return result, err
	}
	f, unlock, redirect, err := s.open(ctx, r, path)
	release = unlock
	if err != nil {
		return result, err
	}
	result.SetCookies, result.Status = slices.Clone(f.cookies), http.StatusOK
	if redirect != "" {
		result.Status, result.RedirectURL = http.StatusFound, redirect
		return result, nil
	}
	view := frontend.MemberFavoriteView{MemberSocialBaseView: f.base, Kind: kind, FavTypeID: "0", Title: "\u6240\u6709\u5206\u7c7b"}
	result.View = view
	if f.base.Outcome == frontend.MemberSocialDenied {
		result.Status = http.StatusForbidden
		return result, nil
	}
	stage = "original favorite parameters"
	fav, err := f.get("favtypeid")
	if err != nil {
		return result, err
	}
	favID, err := nativeRelationsNumber(fav, 0)
	if err != nil || favID < 0 {
		return result, auth.ErrNativeMemberRelations
	}
	view.FavTypeID = strconv.FormatInt(favID, 10)
	id, err := nativeRelationsNumber(f.raw("id"), 0)
	if err != nil {
		return result, err
	}
	view.RecordID = strconv.FormatInt(id, 10)
	view.Overview = f.link("/bbs/myfav.html", "\u8fd4\u56de\u6536\u85cf\u9996\u9875", nil)
	listReturn := f.link("/bbs/favlist.html", "\u8fd4\u56de\u5217\u8868", map[string]string{"action": "class", "favtypeid": view.FavTypeID, "page": view.OriginalPage, "backurl": view.BackURL})
	if kind == frontend.MemberFavoriteMove || kind == frontend.MemberFavoriteDelete {
		view.SourceReturn = listReturn
	}
	if kind == frontend.MemberFavoriteAdd {
		view.Overview = listReturn
	}
	operation := ""
	switch kind {
	case frontend.MemberFavoriteAdd:
		if f.action == "goadd" {
			operation = f.action
		}
	case frontend.MemberFavoriteMove:
		if f.action == "gomod" {
			operation = f.action
		}
	case frontend.MemberFavoriteDelete:
		if f.action == "godel" || f.action == "godelall" {
			operation = f.action
		}
	}
	allowed := false
	if operation != "" && submit && f.post {
		stage = "session action reservation"
		record := view.RecordID
		if kind == frontend.MemberFavoriteAdd {
			record = ""
		}
		typeKey := view.FavTypeID
		if kind == frontend.MemberFavoriteAdd {
			typeKey = ""
		}
		allowed, err = f.consume(path, operation, record, typeKey)
		if err != nil {
			return result, err
		}
	}
	action := f.action
	if operation != "" && !allowed {
		action = ""
		if kind != frontend.MemberFavoriteDelete {
			nativeRelationsInvalid(&view.MemberSocialBaseView, "\u8bf7\u4f7f\u7528\u5f53\u524d\u4f1a\u8bdd\u7684 POST \u786e\u8ba4\u8868\u5355\u3002")
		}
	}
	p := s.favoriteSteps(ctx, f, action)
	// Latest ZIP favorites use ToHtm before URLDecode, unlike the frozen old
	// Go favorite leaf. Keep that transform in this request-scoped binding.
	p.URLDecode = func(value legacy.Text) (legacy.Text, error) {
		value, err := f.page.filter.ToHtm(value)
		if err != nil {
			return nil, err
		}
		return legacy.ReferenceURLDecode(value)
	}
	var receipt repository.NativeMemberRelationReceipt
	switch kind {
	case frontend.MemberFavoriteOverview:
		stage = "original favorite overview"
		state := auth.NewWAPMyFavoritesState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		if err := auth.LoadWAPMyFavoritesPage(state, p); err != nil {
			return result, err
		}
		view.RowsNull, view.CategoriesNull = state.List == nil, state.Subjects == nil
		view.RecentItems, err = nativeFavoriteItems(f, state.List, 0, false, view.FavTypeID, view.OriginalPage)
		if err != nil {
			return result, err
		}
		view.DefaultCategory = f.link("/bbs/favlist.html", "\u7cfb\u7edf\u5206\u7c7b\u6240\u6709", map[string]string{"favtypeid": "0", "action": "class"})
		for _, category := range state.Subjects {
			if category == nil {
				return result, legacy.ErrCLRNullString
			}
			value := strconv.FormatInt(category.ID, 10)
			view.Categories = append(view.Categories, frontend.MemberFavoriteCategory{ID: value, Title: category.SubjectName.String(), Link: f.link("/bbs/favlist.html", category.SubjectName.String(), map[string]string{"favtypeid": value, "action": "class"})})
		}
		view.Add = f.link("/bbs/favlist_add.html", "\u6dfb\u52a0\u6536\u85cf", map[string]string{"favtypeid": "0"})
		view.AddCategory = frontend.BookListLink{Key: "add-category", Label: "\u6dfb\u52a0\u5206\u7c7b", PendingReason: "\u539f\u751f\u5206\u7c7b\u7ba1\u7406\u9875\u5c1a\u672a\u63a5\u5165"}
		if s.CategoryRoutesEnabled {
			view.AddCategory = f.link("/bbs/myfav_admin.html", "\u6dfb\u52a0\u5206\u7c7b", map[string]string{"classid": "0", "backurl": view.BackURL})
		}
	case frontend.MemberFavoriteList:
		stage = "original favorite list"
		state := auth.NewWAPFavoritesListState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		lp := auth.WAPFavoritesListPageSteps{WAPMyFavoritesPageSteps: p,
			SiteNumber: func(any, string) (int64, error) { return f.page.envelope.Site.MaxPerPageDefault, nil },
			Count:      func(_ any, where legacy.Text) (int32, error) { return s.Storage.FavoriteCount(ctx, f.owner, where) }, CheckCurrentPage: auth.WAPCheckCurrentPage, URLEncode: favoritesURLEncode,
			PageLinkTOP: auth.WAPGetPageLinkShowTOP, PageLink: auth.WAPGetPageLink,
			Subject: func(_ any, id int64) (*auth.WAPFavoriteSubject, error) {
				model, err := s.Storage.Category(ctx, f.owner, id)
				if err == nil && model != nil && !f.owner.Owns(model.SiteID, model.UserID) {
					return nil, auth.ErrNativeMemberRelations
				}
				return model, err
			},
		}
		if err := auth.LoadWAPFavoritesListPage(state, lp); err != nil {
			return result, err
		}
		view.FavTypeID = state.FavoriteTypeID.String()
		view.OriginalPage = strconv.FormatInt(state.CurrentPage, 10)
		f.base.OriginalPage = view.OriginalPage
		if favID != 0 {
			if state.Book == nil {
				return result, auth.ErrNativeMemberRelations
			}
			view.Title = state.Book.SubjectName.String()
		}
		view.RowsNull = state.List == nil
		view.Items, err = nativeFavoriteItems(f, state.List, state.Index, true, view.FavTypeID, view.OriginalPage)
		if err != nil {
			return result, err
		}
		view.ListForm = &frontend.MemberSocialSearch{Key: state.Key.String(), HiddenFields: f.fields(map[string]string{"action": "class", "favtypeid": view.FavTypeID, "backurl": view.BackURL}, "")}
		view.Add = f.link("/bbs/favlist_add.html", "\u6dfb\u52a0\u6536\u85cf", map[string]string{"favtypeid": view.FavTypeID, "backurl": view.BackURL})
		clear := f.link("/bbs/favlist_del.html", "\u6e05\u7a7a", map[string]string{"action": "delall", "favtypeid": view.FavTypeID, "page": view.OriginalPage, "backurl": view.BackURL})
		view.Clear = &clear
		view.TopPager, err = f.pager(path, "favtypeid", view.FavTypeID, state.Key.String(), state.Total, state.PageSize, state.CurrentPage)
		if err != nil {
			return result, err
		}
		view.BottomPager = view.TopPager
	case frontend.MemberFavoriteAdd:
		stage = "original favorite add"
		state := auth.NewWAPFavoritesAddState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		ap := auth.WAPFavoritesAddPageSteps{WAPMyFavoritesPageSteps: p, Now: s.now,
			Add: func(_ any, model *auth.WAPFavoriteDetail) (int32, error) {
				category, err := s.Storage.Category(ctx, f.owner, model.FavoriteTypeID)
				if err != nil {
					return 0, err
				}
				if model.FavoriteTypeID != 0 && (category == nil || !f.owner.Owns(category.SiteID, category.UserID)) {
					return 0, auth.ErrNativeMemberRelations
				}
				receipt, err = s.Storage.AddFavorite(ctx, f.owner, model)
				receipts = append(receipts, receipt)
				written = written || receipt.Attempted || receipt.Committed
				return int32(receipt.RecordID), err
			},
		}
		if err := auth.LoadWAPFavoritesAddPage(state, ap); err != nil {
			return result, err
		}
		if state.INFO.String() == "ADDOK" {
			view.Outcome = frontend.MemberSocialAdded
			view.RecordID = strconv.FormatInt(receipt.RecordID, 10)
			view.Feedback = frontend.MemberSocialFeedback{Info: "ADDOK", Text: "\u6dfb\u52a0\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, view.FavTypeID, "")
		} else {
			if state.INFO.String() == "NULL" {
				view.Outcome = frontend.MemberSocialInvalid
				view.Feedback = frontend.MemberSocialFeedback{Info: "NULL", Text: "\u6807\u9898\u6216\u5730\u5740\u4e0d\u80fd\u4e3a\u7a7a"}
			}
			token, err := f.token(path, "goadd", "", "")
			if err != nil {
				return result, err
			}
			view.AddForm = &frontend.MemberFavoriteAddForm{Title: state.Title.String(), URL: state.URL.String(), Options: nativeFavoriteOptions(state.ClassList, view.FavTypeID), HiddenFields: f.fields(map[string]string{"action": "goadd", "backurl": view.BackURL}, token)}
		}
	case frontend.MemberFavoriteMove:
		stage = "favorite move owner"
		if id <= 0 {
			return result, auth.ErrNativeMemberRelations
		}
		current, err := s.Storage.Favorite(ctx, f.owner, id)
		if err != nil {
			return result, err
		}
		if current == nil || !f.owner.Owns(current.SiteID, current.UserID) {
			return result, auth.ErrNativeMemberRelations
		}
		state := auth.NewWAPFavoritesChangeState(legacy.Text{})
		state.WAPLoadBodyState = f.body
		cp := auth.WAPFavoritesChangePageSteps{WAPMyFavoritesPageSteps: p,
			Detail: func(_ any, id int64) (*auth.WAPFavoriteDetail, error) { return s.Storage.Favorite(ctx, f.owner, id) },
			Update: func(_ any, model *auth.WAPFavoriteDetail) error {
				category, err := s.Storage.Category(ctx, f.owner, model.FavoriteTypeID)
				if err != nil {
					return err
				}
				if model.FavoriteTypeID != 0 && (category == nil || !f.owner.Owns(category.SiteID, category.UserID)) {
					return auth.ErrNativeMemberRelations
				}
				receipt, err = s.Storage.MoveFavorite(ctx, f.owner, model)
				receipts = append(receipts, receipt)
				written = written || receipt.Attempted || receipt.Committed
				return err
			},
		}
		stage = "original favorite move"
		if err := auth.LoadWAPFavoritesChangePage(state, cp); err != nil {
			return result, err
		}
		view.ToFavTypeID = state.ToFavoriteTypeID.String()
		if state.INFO.String() == "OK" {
			view.Outcome = frontend.MemberSocialSucceeded
			view.Feedback = frontend.MemberSocialFeedback{Info: "OK", Text: "\u64cd\u4f5c\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, view.FavTypeID, view.ToFavTypeID)
			view.Overview = f.link("/bbs/favlist.html", "\u67e5\u770b\u76ee\u6807\u5206\u7c7b", map[string]string{"favtypeid": view.ToFavTypeID, "page": "1"})
		} else if state.INFO.String() == "NULL" {
			view.Outcome = frontend.MemberSocialInvalid
			view.Feedback = frontend.MemberSocialFeedback{Info: "NULL", Text: "\u539f\u5206\u7c7b\u4e0d\u80fd\u4e3a\u7a7a"}
		}
		token, err := f.token(path, "gomod", view.RecordID, view.FavTypeID)
		if err != nil {
			return result, err
		}
		// Original transfer form remains present even after INFO=OK.
		view.MoveForm = &frontend.MemberFavoriteMoveForm{Options: nativeFavoriteOptions(state.ClassList, view.FavTypeID), HiddenFields: f.fields(map[string]string{"action": "gomod", "id": view.RecordID, "page": view.OriginalPage, "favtypeid": view.FavTypeID}, token)}
	case frontend.MemberFavoriteDelete:
		operation := "godel"
		if f.action == "delall" || f.action == "godelall" {
			operation = "godelall"
		}
		if allowed {
			stage = "original favorite delete"
			state := auth.NewWAPFavoritesDeleteState(legacy.Text{})
			state.WAPLoadBodyState = f.body
			dp := auth.WAPFavoritesDeletePageSteps{WAPMyFavoritesPageSteps: p, MainBLL: func() (any, error) { return s.Storage, nil },
				UpdateSQL: func(_ any, _ legacy.Text) error {
					record, err := nativeRelationsNumber(state.ID, 0)
					if err != nil {
						return err
					}
					category, err := nativeRelationsNumber(state.FavoriteTypeID, 0)
					if err != nil {
						return err
					}
					receipt, err = s.Storage.DeleteRelations(ctx, f.owner, true, record, category, operation == "godelall")
					receipts = append(receipts, receipt)
					written = written || receipt.Attempted || receipt.Committed
					return err
				},
			}
			if err := auth.LoadWAPFavoritesDeletePage(state, dp); err != nil {
				return result, err
			}
			if state.INFO.String() != "OK" {
				return result, auth.ErrNativeMemberRelations
			}
			view.Outcome = frontend.MemberSocialSucceeded
			view.Feedback = frontend.MemberSocialFeedback{Info: "OK", Text: "\u64cd\u4f5c\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, view.FavTypeID, "")
		} else if f.post && operation != "" && (f.action == "godel" || f.action == "godelall") {
			nativeRelationsInvalid(&view.MemberSocialBaseView, "\u64cd\u4f5c\u786e\u8ba4\u5df2\u5931\u6548\uff0c\u8bf7\u8fd4\u56de\u5217\u8868\u91cd\u65b0\u786e\u8ba4\u3002")
		} else {
			token, err := f.token(path, operation, view.RecordID, view.FavTypeID)
			if err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberSocialConfirm
			view.Confirmation = &frontend.MemberSocialDeleteConfirmation{ActionURL: path, Operation: operation, HiddenFields: f.fields(map[string]string{"action": operation, "id": view.RecordID, "page": view.OriginalPage, "favtypeid": view.FavTypeID, "backurl": view.BackURL}, token)}
		}
	default:
		return result, auth.ErrNativeMemberRelations
	}
	result.View = view
	return result, nil
}

func nativeFavoriteOptions(categories []*auth.WAPFavoriteSubject, selected string) []frontend.MemberFavoriteOption {
	out := []frontend.MemberFavoriteOption{{Value: "0", Label: "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709", Selected: selected == "0"}}
	for _, category := range categories {
		if category == nil {
			continue
		}
		value := strconv.FormatInt(category.ID, 10)
		out = append(out, frontend.MemberFavoriteOption{Value: value, Label: value + "_" + category.SubjectName.String(), Selected: selected == value})
	}
	return out
}
func nativeFavoriteItems(f nativeRelationsFrame, rows []*auth.WAPFavoriteDetail, index int64, controls bool, kind, page string) (out []frontend.MemberFavoriteItem, err error) {
	for i, row := range rows {
		if row == nil {
			return nil, legacy.ErrCLRNullString
		}
		date, err := nativeRelationsDate(row.AddDate)
		if err != nil {
			return nil, err
		}
		id := strconv.FormatInt(row.ID, 10)
		target := row.URL.String()
		if u, e := urlParseFavorite(target); e != nil {
			return nil, e
		} else if !u {
			target, err = nativeFavoriteTargetURL(target, f.base)
			if err != nil {
				return nil, err
			}
		}
		item := frontend.MemberFavoriteItem{ID: id, IndexText: strconv.FormatInt(index+int64(i)+1, 10), Title: row.Title.String(), URL: target, Date: date}
		if controls {
			params := map[string]string{"id": id, "favtypeid": kind, "page": page, "backurl": f.base.BackURL}
			move := f.link("/bbs/favlist_change.html", "\u79fb\u52a8", params)
			del := f.link("/bbs/favlist_del.html", "\u5220\u9664", params)
			item.Move, item.Delete = &move, &del
		}
		out = append(out, item)
	}
	return out, nil
}

func urlParseFavorite(value string) (bool, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.User != nil || strings.ContainsAny(value, "\x00\r\n") {
		return false, auth.ErrNativeMemberRelations
	}
	if parsed.IsAbs() {
		if parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
			return false, auth.ErrNativeMemberRelations
		}
		return true, nil
	}
	if parsed.Host != "" || parsed.Opaque != "" {
		return false, auth.ErrNativeMemberRelations
	}
	return false, nil
}
