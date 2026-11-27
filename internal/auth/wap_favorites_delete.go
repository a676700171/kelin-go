package auth

import "kelin-go/internal/legacy"

type WAPFavoritesDeleteState struct {
	*WAPMyFavoritesState
	ID, Page, INFO legacy.Text
}

type WAPFavoritesDeletePageSteps struct {
	WAPMyFavoritesPageSteps
	IsNumeric func(legacy.Text) (bool, error)
	MainBLL   func() (any, error)
	UpdateSQL func(any, legacy.Text) error
}

func NewWAPFavoritesDeleteState(instance legacy.Text) *WAPFavoritesDeleteState {
	t := legacy.TextFromString
	return &WAPFavoritesDeleteState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance), ID: t(""), Page: t(""), INFO: t("")}
}

func LoadWAPFavoritesDelete(s *WAPFavoritesDeleteState, base WAPHomepageSteps, p WAPFavoritesDeletePageSteps) error {
	return loadWAPFavoritesDelete(s, base, p, false)
}

func LoadWAPFavoritesSubjectDelete(s *WAPFavoritesDeleteState, base WAPHomepageSteps, p WAPFavoritesDeletePageSteps) error {
	return loadWAPFavoritesDelete(s, base, p, true)
}

func loadWAPFavoritesDelete(s *WAPFavoritesDeleteState, base WAPHomepageSteps, p WAPFavoritesDeletePageSteps, subject bool) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return loadWAPFavoritesDeletePage(s, p, subject)
}

func LoadWAPFavoritesDeletePage(s *WAPFavoritesDeleteState, p WAPFavoritesDeletePageSteps) error {
	return loadWAPFavoritesDeletePage(s, p, false)
}

func LoadWAPFavoritesSubjectDeletePage(s *WAPFavoritesDeleteState, p WAPFavoritesDeletePageSteps) error {
	return loadWAPFavoritesDeletePage(s, p, true)
}

func loadWAPFavoritesDeletePage(s *WAPFavoritesDeleteState, p WAPFavoritesDeletePageSteps, subject bool) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Action = r.text(p.RequestValue, "GetRequestValue(action)", t("action"))
	s.BackURL = r.text(p.QueryValue, "QueryString.Get(backurl)", t("backurl"))
	s.ID = r.text(p.QueryValue, "QueryString.Get(id)", t("id"))
	s.Page = r.text(p.QueryValue, "QueryString.Get(page)", t("page"))
	s.FavoriteTypeID = r.text(p.QueryValue, "QueryString.Get(favtypeid)", t("favtypeid"))
	// Both original controllers reread raw backurl after the other query values.
	s.BackURL = r.text(p.QueryValue, "QueryString.Get(backurl)", t("backurl"))
	if len(s.BackURL) == 0 {
		s.BackURL = r.text(p.FormValue, "Form.Get(backurl)", t("backurl"))
	}
	if len(s.BackURL) == 0 {
		s.BackURL = concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID)
	}
	s.BackURL = r.text(p.URLDecode, "HttpUtility.UrlDecode", s.BackURL)
	s.BackURL = r.text(p.URLtoWAP, "WapTool.URLtoWAP", s.BackURL)
	isNumeric := p.IsNumeric
	if isNumeric == nil {
		isNumeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(isNumeric(s.ID)) {
		s.ID = t("0")
	}
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if !textEqual(s.Action, "godel") && !textEqual(s.Action, "godelall") {
		return nil
	}
	table := "favdetail"
	if subject {
		table = "favsubject"
	}
	all := textEqual(s.Action, "godelall")
	category := all && !subject && !textEqual(s.FavoriteTypeID, "0")
	r.need(p.MainBLL != nil, "MainBll")
	owner := wapBookActionMust(p.MainBLL())
	parseText := func(value legacy.Text) legacy.Text {
		n := wapBookActionMust(legacy.ParseCLRInt64ZhCN(value))
		return wapBookActionMust(legacy.FormatCLRMembershipInt64ZhCN(n))
	}
	sql := concatWAPGateText(t("delete  from "+table+" where siteid="), parseText(s.SiteID), t(" and userid="), parseText(s.UserID))
	if !all {
		sql = concatWAPGateText(sql, t(" and id="), parseText(s.ID))
	} else if category {
		sql = concatWAPGateText(sql, t(" and favtypeid="), parseText(s.FavoriteTypeID))
	}
	r.reference(owner)
	r.need(p.UpdateSQL != nil, "MainBll.UpdateSQL")
	if err := p.UpdateSQL(owner, sql); err != nil {
		return err
	}
	s.INFO = t("OK")
	return nil
}
