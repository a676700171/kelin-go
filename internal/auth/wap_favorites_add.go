package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPFavoritesAddState struct {
	*WAPMyFavoritesState
	INFO, Title, URL, ID legacy.Text
	ClassList            []*WAPFavoriteSubject
}

type WAPFavoritesAddPageSteps struct {
	WAPMyFavoritesPageSteps
	NewDetail func() (*WAPFavoriteDetail, error)
	Now       func() (legacy.CLRDateTimeValue, error)
	Add       func(any, *WAPFavoriteDetail) (int32, error)
}

func NewWAPFavoritesAddState(instance legacy.Text) *WAPFavoritesAddState {
	t := legacy.TextFromString
	return &WAPFavoritesAddState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance),
		INFO: t(""), Title: t(""), URL: t(""), ID: t(""), ClassList: []*WAPFavoriteSubject{}}
}

func LoadWAPFavoritesAdd(s *WAPFavoritesAddState, base WAPHomepageSteps, page WAPFavoritesAddPageSteps) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPFavoritesAddPage(s, page)
}

func wapFavoritesClassList(s *WAPMyFavoritesState, p WAPMyFavoritesPageSteps) []*WAPFavoriteSubject {
	r, t := wapFavoritesRun{}, legacy.TextFromString
	r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
	owner := wapBookActionMust(p.NewSubjects(s.InstanceName))
	condition := concatWAPGateText(t(" siteid = "), s.SiteID, t(" and userid="), s.UserID)
	r.reference(owner)
	r.need(p.SubjectList != nil, "favsubject_BLL.GetListVo")
	return wapBookActionMust(p.SubjectList(owner, WAPFavoritesListQuery{
		PageSize: 100, PageIndex: 1, Where: condition, Fields: t("*"), OrderField: t("ordernum"), TotalCount: 100, OrderType: 0}))
}

func wapFavoritesNewDetail(create func() (*WAPFavoriteDetail, error)) *WAPFavoriteDetail {
	if create != nil {
		return wapBookActionMust(create())
	}
	return &WAPFavoriteDetail{}
}

// Only the original write region is caught; request/category failures remain outside.
func wapFavoritesFormattedCatch(s *WAPMyFavoritesState, p WAPMyFavoritesPageSteps, body func() error) error {
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		return body()
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPFavoritesPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	r := wapFavoritesRun{}
	r.need(p.ExceptionText != nil, "Exception.ToString")
	text := wapBookActionMust(p.ExceptionText(inner))
	s.ERROR = r.text(p.ErrorToString, "WapTool.ErrorToString", text)
	return nil
}

func LoadWAPFavoritesAddPage(s *WAPFavoritesAddState, p WAPFavoritesAddPageSteps) (err error) {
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
	s.ID = r.text(p.RequestValue, "GetRequestValue(id)", t("id"))
	s.FavoriteTypeID = r.text(p.RequestValue, "GetRequestValue(favtypeid)", t("favtypeid"))
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	s.ClassList = wapFavoritesClassList(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps)
	if !textEqual(s.Action, "goadd") {
		return nil
	}
	s.Title = r.text(p.RequestValue, "GetRequestValue(title)", t("title"))
	s.URL = r.text(p.QueryValue, "QueryString.Get(url)", t("url"))
	if len(s.URL) == 0 {
		s.URL = r.text(p.FormValue, "Form.Get(url)", t("url"))
	}
	s.URL = r.text(p.URLtoWAP, "WapTool.URLtoWAP", s.URL)
	return wapFavoritesFormattedCatch(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps, func() error {
		if s.Title == nil {
			return legacy.ErrCLRNullString
		}
		blank := textEqual(s.Title.Trim(), "")
		if !blank {
			if s.URL == nil {
				return legacy.ErrCLRNullString
			}
			blank = textEqual(s.URL.Trim(), "")
		}
		if blank {
			s.INFO = t("NULL")
			return nil
		}
		r.need(p.NewDetails != nil, "favdetail_BLL constructor")
		owner := wapBookActionMust(p.NewDetails(s.InstanceName))
		model := wapFavoritesNewDetail(p.NewDetail)
		site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
		r.reference(model)
		model.SiteID = site
		model.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
		model.FavoriteTypeID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.FavoriteTypeID))
		model.Title, model.URL = s.Title, s.URL
		r.need(p.Now != nil, "DateTime.Now")
		model.AddDate = wapBookActionMust(p.Now())
		r.reference(owner)
		r.need(p.Add != nil, "favdetail_BLL.Add")
		_ = wapBookActionMust(p.Add(owner, model))
		s.INFO = t("ADDOK")
		return nil
	})
}
