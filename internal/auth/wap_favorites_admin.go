package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

type WAPFavoritesAdminState struct {
	*WAPMyFavoritesState
	INFO, SubjectName, OrderNum legacy.Text
}

type WAPFavoritesAdminPageSteps struct {
	WAPMyFavoritesPageSteps
	IsNumeric  func(legacy.Text) (bool, error)
	NewSubject func() (*WAPFavoriteSubject, error)
	Add        func(any, *WAPFavoriteSubject) (int64, error)
}

type WAPFavoritesAdminModState struct {
	*WAPMyFavoritesState
	ID, INFO legacy.Text
	Book     *WAPFavoriteSubject
	BLL      any
}

type WAPFavoritesAdminModPageSteps struct {
	WAPMyFavoritesPageSteps
	IsNumeric func(legacy.Text) (bool, error)
	Subject   func(any, int64) (*WAPFavoriteSubject, error)
	Update    func(any, *WAPFavoriteSubject) error
	End       func() error
}

func NewWAPFavoritesAdminState(instance legacy.Text) *WAPFavoritesAdminState {
	t := legacy.TextFromString
	return &WAPFavoritesAdminState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance), INFO: t(""), SubjectName: t(""), OrderNum: t("")}
}

func NewWAPFavoritesAdminModState(instance legacy.Text) *WAPFavoritesAdminModState {
	t := legacy.TextFromString
	return &WAPFavoritesAdminModState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance), ID: t(""), INFO: t(""), Book: &WAPFavoriteSubject{}}
}

func LoadWAPFavoritesAdmin(s *WAPFavoritesAdminState, base WAPHomepageSteps, p WAPFavoritesAdminPageSteps) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPFavoritesAdminPage(s, p)
}

func LoadWAPFavoritesAdminMod(s *WAPFavoritesAdminModState, base WAPHomepageSteps, p WAPFavoritesAdminModPageSteps) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPFavoritesAdminModPage(s, p)
}

func wapFavoritesAdminBackURL(s *WAPMyFavoritesState, p WAPMyFavoritesPageSteps) {
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.BackURL = r.text(p.QueryValue, "QueryString.Get(backurl)", t("backurl"))
	if len(s.BackURL) == 0 {
		s.BackURL = r.text(p.FormValue, "Form.Get(backurl)", t("backurl"))
	}
	if len(s.BackURL) == 0 {
		s.BackURL = concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID)
	}
	s.BackURL = r.text(p.URLDecode, "HttpUtility.UrlDecode", s.BackURL)
	s.BackURL = r.text(p.URLtoWAP, "WapTool.URLtoWAP", s.BackURL)
}

func LoadWAPFavoritesAdminPage(s *WAPFavoritesAdminState, p WAPFavoritesAdminPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapFavoritesRun{}
	s.Action = r.text(p.RequestValue, "GetRequestValue(action)", legacy.TextFromString("action"))
	wapFavoritesAdminBackURL(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps)
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "goadd") {
		return AddWAPFavoritesSubject(s, p)
	}
	return ShowWAPFavoritesAdmin(s, p)
}

func ShowWAPFavoritesAdmin(s *WAPFavoritesAdminState, p WAPFavoritesAdminPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Condition = concatWAPGateText(t(" siteid = "), s.SiteID, t(" and userid="), s.UserID)
	return wapFavoritesFormattedCatch(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps, func() error {
		r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
		owner := wapBookActionMust(p.NewSubjects(s.InstanceName))
		r.reference(owner)
		r.need(p.SubjectList != nil, "favsubject_BLL.GetListVo")
		s.Subjects = wapBookActionMust(p.SubjectList(owner, WAPFavoritesListQuery{PageSize: 100, PageIndex: 1, Where: s.Condition, Fields: t("*"), OrderField: t("ordernum"), TotalCount: 100, OrderType: 0}))
		return nil
	})
}

func AddWAPFavoritesSubject(s *WAPFavoritesAdminState, p WAPFavoritesAdminPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.SubjectName = r.text(p.RequestValue, "GetRequestValue(subjectname)", t("subjectname"))
	s.OrderNum = r.text(p.RequestValue, "GetRequestValue(ordernum)", t("ordernum"))
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(numeric(s.OrderNum)) {
		s.OrderNum = t("0")
	}
	model := &WAPFavoriteSubject{}
	if p.NewSubject != nil {
		model = wapBookActionMust(p.NewSubject())
	}
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	r.reference(model)
	model.SiteID = site
	model.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	model.OrderNum = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.OrderNum))
	model.SubjectName = s.SubjectName
	err = wapFavoritesFormattedCatch(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps, func() error {
		if s.SubjectName == nil {
			return legacy.ErrCLRNullString
		}
		if textEqual(s.SubjectName.Trim(), "") {
			s.INFO = t("NULL")
			return nil
		}
		r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
		owner := wapBookActionMust(p.NewSubjects(s.InstanceName))
		r.reference(owner)
		r.need(p.Add != nil, "favsubject_BLL.Add")
		_ = wapBookActionMust(p.Add(owner, model))
		s.INFO = t("ADDOK")
		return nil
	})
	if err != nil {
		return err
	}
	// The source refreshes after NULL and ordinary caught failures, not just success.
	return ShowWAPFavoritesAdmin(s, p)
}

func LoadWAPFavoritesAdminModPage(s *WAPFavoritesAdminModState, p WAPFavoritesAdminModPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Action = r.text(p.RequestValue, "GetRequestValue(action)", t("action"))
	wapFavoritesAdminBackURL(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps)
	s.ID = r.text(p.RequestValue, "GetRequestValue(id)", t("id"))
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
	s.BLL = wapBookActionMust(p.NewSubjects(s.InstanceName))
	owner := s.BLL
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	r.reference(owner)
	r.need(p.Subject != nil, "favsubject_BLL.GetModel")
	s.Book = wapBookActionMust(p.Subject(owner, id))
	r.reference(s.Book)
	site := wapBookActionMust(legacy.FormatCLRMembershipInt64ZhCN(s.Book.SiteID))
	if !slices.Equal(site, s.SiteID) {
		r.need(p.End != nil, "Response.End")
		if err := p.End(); err != nil {
			return err
		}
	}
	r.reference(s.Book)
	user := wapBookActionMust(legacy.FormatCLRMembershipInt64ZhCN(s.Book.UserID))
	if !slices.Equal(user, s.UserID) {
		r.need(p.End != nil, "Response.End")
		if err := p.End(); err != nil {
			return err
		}
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	model := s.Book
	name := r.text(p.RequestValue, "GetRequestValue(subjectname)", t("subjectname"))
	r.reference(model)
	model.SubjectName = name
	order := r.text(p.RequestValue, "GetRequestValue(ordernum)", t("ordernum"))
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if wapBookActionMust(numeric(order)) {
		model = s.Book
		number := wapBookActionMust(legacy.ParseCLRInt64ZhCN(order))
		r.reference(model)
		model.OrderNum = number
	}
	return wapFavoritesFormattedCatch(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps, func() error {
		r.reference(s.Book)
		if s.Book.SubjectName == nil {
			return legacy.ErrCLRNullString
		}
		if textEqual(s.Book.SubjectName.Trim(), "") {
			s.INFO = t("NULL")
			return nil
		}
		owner, model := s.BLL, s.Book
		r.reference(owner)
		r.need(p.Update != nil, "favsubject_BLL.Update")
		if err := p.Update(owner, model); err != nil {
			return err
		}
		s.INFO = t("MODOK")
		return nil
	})
}
