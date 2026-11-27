package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMyAlbumPending = errors.New("original MyAlbum dependency is pending")

type WAPMyAlbumPhoto struct {
	// GetListVo does not assign book_re; keep the original model's default zero.
	Replies                                                   int64
	UserID, ClassID, ID, IsCheck, IsHidden, Clicks, SmallType int64
	ClassName, Title, Author, Image, File                     legacy.Text
	Date                                                      legacy.CLRDateTimeValue
}

type WAPMyAlbumSubject struct {
	ID, OrderNum int64
	Name         legacy.Text
}

type WAPMyAlbumQuery struct {
	ReferenceTemplate                          bool
	PageSize, PageIndex, TotalCount, OrderType int64
	Where, Fields, OrderField                  legacy.Text
}

type WAPMyAlbumState struct {
	*WAPLoadBodyState
	InstanceName, Action, BackURL, Key, ToUserID, ToNickname legacy.Text
	Condition, PhotoCondition, ERROR                         legacy.Text
	List                                                     []*WAPMyAlbumPhoto
	Subjects                                                 []*WAPMyAlbumSubject
	KK, Index                                                int64
}

func NewWAPMyAlbumState(instance legacy.Text) *WAPMyAlbumState {
	t := legacy.TextFromString
	return &WAPMyAlbumState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), BackURL: t(""), Key: t(""), ToUserID: t(""), ToNickname: t(""),
		Condition: t(""), PhotoCondition: t(""), ERROR: t(""), KK: 1}
}

type WAPMyAlbumPageSteps struct {
	ReferenceTemplate                   bool
	RequestValue, QueryValue, FormValue func(legacy.Text) (legacy.Text, error)
	ToHtm, URLDecode, URLtoWAP          func(legacy.Text) (legacy.Text, error)
	UserNickname                        func(any) (legacy.Text, error)
	NicknameFromID                      func(legacy.Text, legacy.Text) (legacy.Text, error)
	NewPhotos, NewSubjects              func(legacy.Text) (any, error)
	PhotoList                           func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumPhoto, error)
	SubjectList                         func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error)
	ExceptionText                       func(error) (legacy.Text, error)
	ErrorToString                       func(legacy.Text) (legacy.Text, error)
	IsPending                           func(error) bool
}

func myAlbumNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPMyAlbumPending, stage)})
	}
}

func myAlbumText(call func(legacy.Text) (legacy.Text, error), stage string, value legacy.Text) legacy.Text {
	myAlbumNeed(call != nil, stage)
	return wapBookActionMust(call(value))
}

func LoadWAPMyAlbum(s *WAPMyAlbumState, base WAPHomepageSteps, p WAPMyAlbumPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMyAlbumPage(s, p)
}

func LoadWAPMyAlbumPage(s *WAPMyAlbumState, p WAPMyAlbumPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	s.Action = myAlbumText(p.RequestValue, "GetRequestValue(action)", t("action"))
	s.BackURL = myAlbumText(p.QueryValue, "QueryString.Get(backurl)", t("backurl"))
	if len(s.BackURL) == 0 {
		s.BackURL = myAlbumText(p.FormValue, "Form.Get(backurl)", t("backurl"))
	}
	if len(s.BackURL) == 0 {
		s.BackURL = concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID)
	}
	if p.ReferenceTemplate {
		s.BackURL = myAlbumText(p.ToHtm, "ToHtm(backurl)", s.BackURL)
	}
	s.BackURL = myAlbumText(p.URLDecode, "HttpUtility.UrlDecode", s.BackURL)
	s.BackURL = myAlbumText(p.URLtoWAP, "WapTool.URLtoWAP", s.BackURL)
	// The source has no page-level IsLogin call and godel performs no delete.
	if textEqual(s.Action, "godel") {
		return nil
	}
	return ShowWAPMyAlbum(s, p)
}

func ShowWAPMyAlbum(s *WAPMyAlbumState, p WAPMyAlbumPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	s.Key = myAlbumText(p.RequestValue, "GetRequestValue(key)", t("key"))
	s.ToUserID = myAlbumText(p.RequestValue, "GetRequestValue(touserid)", t("touserid"))
	if textEqual(s.ToUserID, "") {
		s.ToUserID = s.UserID
		if wapNullModelReference(s.User) {
			return legacy.ErrCLRNullString
		}
		myAlbumNeed(p.UserNickname != nil, "userVo.nickname")
		s.ToNickname = wapBookActionMust(p.UserNickname(s.User))
	} else {
		myAlbumNeed(p.NicknameFromID != nil, "MainBll.GetNicknameFromID")
		s.ToNickname = wapBookActionMust(p.NicknameFromID(s.SiteID, s.ToUserID))
	}
	s.Condition = concatWAPGateText(t(" siteid = "), s.SiteID, t(" and userid="), s.ToUserID)
	s.PhotoCondition = concatWAPGateText(t(" userid="), s.SiteID, t(" and makerid ="), s.ToUserID)
	if p.ReferenceTemplate {
		s.Condition = concatWAPGateText(t(" siteid = "), s.SiteID, t("  and userid="), s.ToUserID)
		s.PhotoCondition = concatWAPGateText(t(" userid="), s.SiteID, t(" and ishidden=0 and makerid ="), s.ToUserID)
	}
	// Only construction and list reads are inside the original catch. In
	// particular, target/nickname failures are not converted to empty albums.
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		myAlbumNeed(p.NewPhotos != nil, "wap_album_BLL constructor")
		photos := wapBookActionMust(p.NewPhotos(s.InstanceName))
		if wapNullModelReference(photos) {
			return legacy.ErrCLRNullString
		}
		myAlbumNeed(p.PhotoList != nil, "wap_album_BLL.GetListVo")
		s.List = wapBookActionMust(p.PhotoList(photos, WAPMyAlbumQuery{
			ReferenceTemplate: p.ReferenceTemplate,
			PageSize:          5, PageIndex: 1, TotalCount: 100, OrderType: 1,
			Where: s.PhotoCondition, Fields: t("*"), OrderField: t("id")}))
		myAlbumNeed(p.NewSubjects != nil, "wap_albumSubject_BLL constructor")
		subjects := wapBookActionMust(p.NewSubjects(s.InstanceName))
		if wapNullModelReference(subjects) {
			return legacy.ErrCLRNullString
		}
		myAlbumNeed(p.SubjectList != nil, "wap_albumSubject_BLL.GetListVo")
		s.Subjects = wapBookActionMust(p.SubjectList(subjects, WAPMyAlbumQuery{
			ReferenceTemplate: p.ReferenceTemplate,
			PageSize:          100, PageIndex: 1, TotalCount: 100, OrderType: 0,
			Where: s.Condition, Fields: t("*"), OrderField: t("ordernum")}))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPMyAlbumPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	myAlbumNeed(p.ExceptionText != nil, "Exception.ToString")
	exception := wapBookActionMust(p.ExceptionText(inner))
	s.ERROR = myAlbumText(p.ErrorToString, "WapTool.ErrorToString", exception)
	return nil
}
