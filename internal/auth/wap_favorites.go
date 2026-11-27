package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPFavoritesPending = errors.New("original favorites dependency is pending")

type WAPFavoriteDetail struct {
	ID, SiteID, UserID, FavoriteTypeID, HangBiaoShi int64
	Title, URL                                      legacy.Text
	AddDate                                         legacy.CLRDateTimeValue
}

type WAPFavoriteSubject struct {
	ID, SiteID, UserID, SubjectLogNum, OrderNum, HangBiaoShi int64
	SubjectName                                              legacy.Text
}

type WAPFavoritesListQuery struct {
	PageSize, PageIndex, TotalCount, OrderType int64
	Where, Fields, OrderField                  legacy.Text
}

type WAPMyFavoritesState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key legacy.Text
	FriendType, BackURL, LinkTOP, FavoriteTypeID         legacy.Text
	Subjects                                             []*WAPFavoriteSubject
	List                                                 []*WAPFavoriteDetail
	KK, Index, Total, PageSize, CurrentPage              int64
}

func NewWAPMyFavoritesState(instance legacy.Text) *WAPMyFavoritesState {
	t := legacy.TextFromString
	return &WAPMyFavoritesState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), LinkURL: t(""), Condition: t(""), ERROR: t(""), Key: t(""),
		FriendType: t(""), BackURL: t(""), LinkTOP: t(""), FavoriteTypeID: t(""),
		KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPMyFavoritesPageSteps struct {
	RequestValue, QueryValue, FormValue func(legacy.Text) (legacy.Text, error)
	URLDecode, URLtoWAP                 func(legacy.Text) (legacy.Text, error)
	IsLogin                             func(legacy.Text, legacy.Text) error
	NewDetails, NewSubjects             func(legacy.Text) (any, error)
	DetailList                          func(any, WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error)
	SubjectList                         func(any, WAPFavoritesListQuery) ([]*WAPFavoriteSubject, error)
	ExceptionText                       func(error) (legacy.Text, error)
	ErrorToString                       func(legacy.Text) (legacy.Text, error)
	IsPending                           func(error) bool
}

func favoritesPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPFavoritesPending, name)
}

type wapFavoritesRun struct{}

func (wapFavoritesRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{favoritesPending(name)})
	}
}

func (wapFavoritesRun) reference(owner any) {
	if wapNullModelReference(owner) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
}

func (r wapFavoritesRun) text(call func(legacy.Text) (legacy.Text, error), name string, value legacy.Text) legacy.Text {
	r.need(call != nil, name)
	return wapBookActionMust(call(value))
}

func LoadWAPMyFavorites(s *WAPMyFavoritesState, base WAPHomepageSteps, page WAPMyFavoritesPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMyFavoritesPage(s, page)
}

// myFav.Page_Load retains the raw Query-before-Form backurl, unlike newer
// friends pages. The original godel branch deliberately performs no action.
func LoadWAPMyFavoritesPage(s *WAPMyFavoritesState, p WAPMyFavoritesPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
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
	r.need(p.IsLogin != nil, "IsLogin")
	if err := p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "godel") {
		return nil
	}
	return ShowWAPMyFavorites(s, p)
}

func ShowWAPMyFavorites(s *WAPMyFavoritesState, p WAPMyFavoritesPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Key = r.text(p.RequestValue, "GetRequestValue(key)", t("key"))
	s.Condition = concatWAPGateText(t(" siteid = "), s.SiteID, t(" and userid="), s.UserID)
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		r.need(p.NewDetails != nil, "favdetail_BLL constructor")
		details := wapBookActionMust(p.NewDetails(s.InstanceName))
		r.reference(details)
		r.need(p.DetailList != nil, "favdetail_BLL.GetListVo")
		s.List = wapBookActionMust(p.DetailList(details, WAPFavoritesListQuery{
			PageSize: 5, PageIndex: 1, Where: s.Condition, Fields: t("*"), OrderField: t("id"), TotalCount: 100, OrderType: 1}))
		r.need(p.NewSubjects != nil, "favsubject_BLL constructor")
		subjects := wapBookActionMust(p.NewSubjects(s.InstanceName))
		r.reference(subjects)
		r.need(p.SubjectList != nil, "favsubject_BLL.GetListVo")
		s.Subjects = wapBookActionMust(p.SubjectList(subjects, WAPFavoritesListQuery{
			PageSize: 100, PageIndex: 1, Where: s.Condition, Fields: t("*"), OrderField: t("ordernum"), TotalCount: 100, OrderType: 0}))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPFavoritesPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	r.need(p.ExceptionText != nil, "Exception.ToString")
	text := wapBookActionMust(p.ExceptionText(inner))
	s.ERROR = r.text(p.ErrorToString, "WapTool.ErrorToString", text)
	return nil
}
