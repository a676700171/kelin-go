package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceGuestbookPending = errors.New("reference guestbook dependency is pending")

type WAPReferenceGuestbookItem struct {
	ID, SiteID, UserID, FromUserID, IsCheck int64
	FromNickname, Content                   legacy.Text
	AddTime                                 legacy.CLRDateTimeValue
}

type WAPReferenceGuestbookState struct {
	*WAPLoadBodyState
	InstanceName, CheckIPTime, CheckZoneReCount      legacy.Text
	Action, LinkURL, LinkTOP, Condition, ERROR, INFO legacy.Text
	ID, LPage, OT, ToUserID, Face, StrHTML           legacy.Text
	List                                             []*WAPReferenceGuestbookItem
	KK, Index, Total, PageSize, CurrentPage          int64
}

func NewWAPReferenceGuestbookState(instance, ipTime, count legacy.Text) *WAPReferenceGuestbookState {
	t := legacy.TextFromString
	return &WAPReferenceGuestbookState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		CheckIPTime: ipTime, CheckZoneReCount: count, Action: t(""), LinkURL: t(""), LinkTOP: t(""), Condition: t(""),
		ERROR: t(""), INFO: t(""), ID: t("0"), LPage: t(""), OT: t("0"), ToUserID: t(""), Face: t(""), StrHTML: t(""),
		KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPReferenceGuestbookPageSteps struct {
	IsPost                  func() (bool, error)
	RequestValue, FormValue func(legacy.Text) (legacy.Text, error)
	ShowTip                 func(legacy.Text, legacy.Text) error
	SiteNumber              func(any, string) (int64, error)
	List                    func(site, target, size, page int64, order int32) ([]*WAPReferenceGuestbookItem, error)
	PageLinkTOP             func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	PageLink                func(WAPLayoutPaginationInput) (legacy.Text, error)
	Add                     func(*WAPReferenceGuestbookState) error
	IsPending               func(error) bool
}

func referenceGuestbookNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPReferenceGuestbookPending, stage)})
	}
}

func referenceGuestbookPositive(raw legacy.Text) legacy.Text {
	n, err := legacy.ParseCLRInt64ZhCN(raw.Trim())
	if err != nil || n <= 0 {
		return legacy.TextFromString("")
	}
	return legacy.TextFromString(strconv.FormatInt(n, 10))
}

func WAPReferenceGuestbookFace(raw legacy.Text) legacy.Text {
	n, err := legacy.ParseCLRInt64ZhCN(raw.Trim())
	if err != nil || n < 0 || n > 20 {
		return legacy.TextFromString("face")
	}
	return legacy.TextFromString(strconv.FormatInt(n, 10))
}

func WAPReferenceGuestbookActionObject(s *WAPReferenceGuestbookState) legacy.Text {
	t := legacy.TextFromString(":")
	return concatWAPGateText(s.ToUserID, t, s.SiteID, t, s.ClassID)
}

func LoadWAPReferenceGuestbook(s *WAPReferenceGuestbookState, base WAPHomepageSteps, p WAPReferenceGuestbookPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceGuestbookPage(s, p)
}

func LoadWAPReferenceGuestbookPage(s *WAPReferenceGuestbookState, p WAPReferenceGuestbookPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	referenceGuestbookNeed(p.IsPost != nil, "HttpMethod")
	s.Action = t("class")
	if wapBookActionMust(p.IsPost()) {
		referenceGuestbookNeed(p.FormValue != nil, "Form.action")
		if textEqual(wapBookActionMust(p.FormValue(t("action"))), "add") {
			s.Action = t("add")
		}
	}
	referenceGuestbookNeed(p.RequestValue != nil, "request values")
	get := func(name string) legacy.Text { return wapBookActionMust(p.RequestValue(t(name))) }
	s.LPage = referenceGuestbookPositive(get("lpage"))
	if textEqual(s.LPage, "") {
		s.LPage = t("1")
	}
	s.OT = t("0")
	if textEqual(get("ot"), "1") {
		s.OT = t("1")
	}
	s.ToUserID = referenceGuestbookPositive(get("touserid"))
	if textEqual(s.ToUserID, "") {
		referenceGuestbookNeed(p.ShowTip != nil, "invalid target ShowTipInfo")
		return p.ShowTip(t("\u53c2\u6570\u9519\u8bef\uff01"), t(""))
	}
	s.Face = WAPReferenceGuestbookFace(get("face"))
	if textEqual(s.Action, "add") {
		referenceGuestbookNeed(p.Add != nil, "add")
		return p.Add(s)
	}
	return ShowWAPReferenceGuestbook(s, p)
}

func ShowWAPReferenceGuestbook(s *WAPReferenceGuestbookState, p WAPReferenceGuestbookPageSteps) (err error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	s.Condition = concatWAPGateText(t(" ischeck=0 and siteid="), s.SiteID, t(" and userid="), s.ToUserID)
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(wapBookActionFailure)
			if !ok {
				panic(v)
			}
			err = f.err
		}
		if err != nil && !errors.Is(err, ErrWAPReferenceGuestbookPending) && (p.IsPending == nil || !p.IsPending(err)) {
			s.ERROR, err = t("Operation failed."), nil
		}
	}()
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	target := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToUserID))
	referenceGuestbookNeed(p.SiteNumber != nil, "MaxPerPage_Default")
	s.PageSize = wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
	if s.PageSize < 1 {
		s.PageSize = 10
	}
	s.PageSize = min(int64(20), s.PageSize)
	referenceGuestbookNeed(p.RequestValue != nil, "page request")
	page, parseErr := legacy.ParseCLRInt64ZhCN(wapBookActionMust(p.RequestValue(t("page"))))
	if parseErr != nil || page < 1 {
		page = 1
	}
	s.CurrentPage = min(int64(100), page)
	s.Index = s.PageSize * (s.CurrentPage - 1)
	order := int32(1)
	if textEqual(s.OT, "1") {
		order = 0
	}
	referenceGuestbookNeed(p.List != nil, "GetGuestbookPage")
	s.List = wapBookActionMust(p.List(site, target, s.PageSize, s.CurrentPage, order))
	// The original infers a bounded total from this page; it never runs COUNT.
	inferred := s.Index + int64(len(s.List))
	if int64(len(s.List)) >= s.PageSize && s.CurrentPage < 100 {
		inferred += s.PageSize
	}
	requested, parseErr := legacy.ParseCLRInt64ZhCN(wapBookActionMust(p.RequestValue(t("getTotal"))))
	if parseErr != nil || requested < 1 || requested > 2000 {
		requested = 0
	}
	s.Total = max(inferred, requested)
	if s.Total < 1 {
		s.Total = s.PageSize
	}
	s.Total = min(s.Total, 100*s.PageSize)
	s.LinkURL = concatWAPGateText(s.HTTPStart, t("bbs/userGuessBook.aspx?action=class&amp;siteid="), s.SiteID,
		t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT,
		t("&amp;getTotal="), t(strconv.FormatInt(s.Total, 10)))
	referenceGuestbookNeed(p.PageLinkTOP != nil && p.PageLink != nil, "original pagination overloads")
	s.LinkTOP = wapBookActionMust(p.PageLinkTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
	s.LinkURL = wapBookActionMust(p.PageLink(WAPLayoutPaginationInput{Version: s.Ver, Language: s.Lang,
		Total: s.Total, PageSize: s.PageSize, CurrentPage: s.CurrentPage, URL: s.LinkURL, Style: t("1")}))
	return nil
}
