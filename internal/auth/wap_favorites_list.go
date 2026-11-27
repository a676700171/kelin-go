package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPFavoritesListState struct {
	*WAPMyFavoritesState
	Book *WAPFavoriteSubject
}

func NewWAPFavoritesListState(instance legacy.Text) *WAPFavoritesListState {
	return &WAPFavoritesListState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance)}
}

type WAPFavoritesListPageSteps struct {
	WAPMyFavoritesPageSteps
	SiteNumber            func(any, string) (int64, error)
	Count                 func(any, legacy.Text) (int32, error)
	CheckCurrentPage      func(int64, int64, int64) (int64, error)
	URLEncode             func(legacy.Text) (legacy.Text, error)
	PageLinkTOP, PageLink func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	Subject               func(any, int64) (*WAPFavoriteSubject, error)
}

func LoadWAPFavoritesList(s *WAPFavoritesListState, base WAPHomepageSteps, page WAPFavoritesListPageSteps) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPFavoritesListPage(s, page)
}

func LoadWAPFavoritesListPage(s *WAPFavoritesListState, p WAPFavoritesListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Action = r.text(p.RequestValue, "GetRequestValue(action)", t("action"))
	s.BackURL = r.text(p.QueryValue, "QueryString.Get(backurl)", t("backurl"))
	if len(s.BackURL) == 0 {
		s.BackURL = r.text(p.FormValue, "Form.Get(backurl)", t("backurl"))
	}
	if len(s.BackURL) == 0 {
		s.BackURL = concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID)
	}
	s.BackURL = r.text(p.URLDecode, "HttpUtility.UrlDecode", s.BackURL)
	s.BackURL = r.text(p.URLtoWAP, "WapTool.URLtoWAP", s.BackURL)
	s.FavoriteTypeID = r.text(p.RequestValue, "GetRequestValue(favtypeid)", t("favtypeid"))
	if textEqual(s.FavoriteTypeID, "") {
		s.FavoriteTypeID = t("0")
	}
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "godel") {
		return nil
	}
	return ShowWAPFavoritesList(s, p)
}

func ShowWAPFavoritesList(s *WAPFavoritesListState, p WAPFavoritesListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Key = r.text(p.RequestValue, "GetRequestValue(key)", t("key"))
	s.Condition = concatWAPGateText(t(" siteid = "), s.SiteID, t(" and userid="), s.UserID)
	if !textEqual(s.FavoriteTypeID, "") && !textEqual(s.FavoriteTypeID, "0") {
		s.Condition = concatWAPGateText(s.Condition, t(" and favtypeid = "), s.FavoriteTypeID)
	}
	if s.Key == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.Key.Trim(), "") {
		s.Condition = concatWAPGateText(s.Condition, t(" and title like '%"), s.Key, t("%'"))
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if wapNullModelReference(s.Site) {
			return favoritesListException("site-reference", legacy.ErrCLRNullString)
		}
		r.need(p.SiteNumber != nil, "siteVo.MaxPerPage_Default")
		size := wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
		if size < -2147483648 || size > 2147483647 {
			return favoritesListException("site-int32", legacy.ErrCLROverflow)
		}
		s.PageSize = size
		r.need(p.NewDetails != nil, "favdetail_BLL constructor")
		details := wapBookActionMust(p.NewDetails(s.InstanceName))
		if !textEqual(r.text(p.RequestValue, "GetRequestValue(getTotal)", t("getTotal")), "") {
			s.Total = wapBookActionMust(favoritesListParse("total-parse", r.text(p.RequestValue, "GetRequestValue(getTotal)", t("getTotal"))))
		} else {
			r.reference(details)
			r.need(p.Count != nil, "favdetail_BLL.GetListCount")
			s.Total = int64(wapBookActionMust(p.Count(details, s.Condition)))
		}
		if !textEqual(r.text(p.RequestValue, "GetRequestValue(page)", t("page")), "") {
			s.CurrentPage = wapBookActionMust(favoritesListParse("page-parse", r.text(p.RequestValue, "GetRequestValue(page)", t("page"))))
		}
		r.need(p.CheckCurrentPage != nil, "CheckCurrpage")
		current, checkErr := p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage)
		s.CurrentPage = wapBookActionMust(current, favoritesListException("check-current-page", checkErr))
		s.Index = s.PageSize * (s.CurrentPage - 1)
		s.LinkURL = concatWAPGateText(s.HTTPStart, t("bbs/favlist.aspx?action=class&amp;siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;favtypeid="), s.FavoriteTypeID, t("&amp;key="),
			r.text(p.URLEncode, "UrlEncode(key)", s.Key), t("&amp;backurl="), r.text(p.URLEncode, "UrlEncode(backurl)", s.BackURL),
			t("&amp;getTotal="), t(strconv.FormatInt(s.Total, 10)), t("&amp;sid="), s.SID)
		r.need(p.PageLinkTOP != nil, "GetPageLinkShowTOP")
		s.LinkTOP = wapBookActionMust(p.PageLinkTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if s.Total < -2147483648 || s.Total > 2147483647 {
			return favoritesListException("total-int32", legacy.ErrCLROverflow)
		}
		r.need(p.PageLink != nil, "GetPageLink")
		s.LinkURL = wapBookActionMust(p.PageLink(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		r.reference(details)
		r.need(p.DetailList != nil, "favdetail_BLL.GetListVo")
		list, listErr := p.DetailList(details, WAPFavoritesListQuery{
			PageSize: s.PageSize, PageIndex: s.CurrentPage, Where: s.Condition, Fields: t("*"), OrderField: t("id"), TotalCount: s.Total, OrderType: 1})
		if _, qualified := listErr.(*WAPFavoritesListSQLFillError); qualified {
			listErr = favoritesListException("detail-list", listErr)
		}
		s.List = wapBookActionMust(list, listErr)
		if !textEqual(s.FavoriteTypeID, "0") {
			r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
			subjects := wapBookActionMust(p.NewSubjects(s.InstanceName))
			id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.FavoriteTypeID))
			r.reference(subjects)
			r.need(p.Subject != nil, "favsubject_BLL.GetModel")
			s.Book = wapBookActionMust(p.Subject(subjects, id))
		}
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPFavoritesPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	r.need(p.ExceptionText != nil, "Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionText(inner))
	return nil
}
