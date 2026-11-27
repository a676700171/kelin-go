package auth

import (
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
)

var ErrWAPMyRepliesPending = errors.New("original Book_Re_My read dependency is pending")

type WAPMyRepliesState struct {
	*WAPLoadBodyState
	InstanceName, Action, ToUserID, LPage, OT         legacy.Text
	LinkURL, LinkTOP, Condition, ERROR, INFO, StrHTML legacy.Text
	PageSize, CurrentPage, KK                         int32
	Index, Total                                      int64
	List                                              *WAPBBSReplyList
}

// instance is the page constructor's captured PubConstant InstanceName;
// do not borrow a later BLL static or re-read it inside showclass.
func NewWAPMyRepliesState(instance legacy.Text) *WAPMyRepliesState {
	t := legacy.TextFromString
	return &WAPMyRepliesState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), ToUserID: t("0"), LPage: t(""), OT: t("0"),
		LinkURL: t(""), LinkTOP: t(""), Condition: t(""), ERROR: t(""), INFO: t(""),
		StrHTML: t(""), PageSize: 10, CurrentPage: 1, KK: 1}
}

type WAPMyRepliesPageSteps struct {
	RequestValue      func(legacy.Text) (legacy.Text, error)
	ClassText         func(*WAPClassModel, string) (legacy.Text, error)
	LowerText         func(legacy.Text) (legacy.Text, error)
	ShowTipInfo       func(legacy.Text, legacy.Text) error
	SiteNumber        func(any, string) (int64, error)
	NewReply          func(legacy.Text) (any, error)
	Count             func(any, legacy.Text) (int32, error)
	GetListVo         func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error)
	ParseInt32        func(legacy.Text) (int32, error)
	ConvertInt64      func(legacy.Text) (int64, error)
	PageTOP, PageLink func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	ExceptionString   func(error) (legacy.Text, error)
	ErrorToString     func(legacy.Text) (legacy.Text, error)
	IsPending         func(error) bool
}

func myRepliesNeed(name string) error { return fmt.Errorf("%w: %s", ErrWAPMyRepliesPending, name) }
func myRepliesInt32(value int64) (int32, error) {
	if value < -2147483648 || value > 2147483647 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(value), nil
}

func LoadWAPMyReplies(s *WAPMyRepliesState, base WAPHomepageSteps, p WAPMyRepliesPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMyRepliesPage(s, p)
}

// No new IsLogin, class filter, current-user override, or page clamp is added.
// The original page can show replies of its request touserid across classes.
func LoadWAPMyRepliesPage(s *WAPMyRepliesState, p WAPMyRepliesPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	if !textEqual(s.ClassID, "0") {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		value := s.Class.TypePath
		var err error
		if p.ClassText != nil {
			value, err = p.ClassText(s.Class, "typePath")
			if err != nil {
				return err
			}
		}
		if p.LowerText == nil {
			return myRepliesNeed("original classVo.typePath.ToLower")
		}
		value, err = p.LowerText(value)
		if err != nil {
			return err
		}
		if !textEqual(value, "bbs/index.aspx") {
			if p.ShowTipInfo == nil {
				return myRepliesNeed("ShowTipInfo")
			}
			if err = p.ShowTipInfo(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t("")); err != nil {
				return err
			}
		}
	}
	if p.RequestValue == nil {
		return myRepliesNeed("GetRequestValue")
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"touserid", &s.ToUserID}, {"lpage", &s.LPage}, {"ot", &s.OT}} {
		value, err := p.RequestValue(t(field.name))
		if err != nil {
			return err
		}
		*field.out = value
	}
	return LoadWAPMyRepliesShowClass(s, p)
}

func LoadWAPMyRepliesShowClass(s *WAPMyRepliesState, p WAPMyRepliesPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	s.Condition = concatWAPGateText(t(" devid='"), s.SiteID, t("' and userid="), s.ToUserID)
	err := loadMyRepliesInner(s, p)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPMyRepliesPending) || errors.Is(err, ErrWAPBBSReplyListPending) ||
		(p.IsPending != nil && p.IsPending(err)) {
		return err
	}
	// Preserve the original outer catch only with an actual CLR exception
	// formatter; never turn Go error.Error() into invented native evidence.
	if p.ExceptionString == nil || p.ErrorToString == nil {
		return myRepliesNeed("original exception string/ErrorToString")
	}
	text, e := p.ExceptionString(err)
	if e != nil {
		return e
	}
	s.ERROR, e = p.ErrorToString(text)
	return e
}

func loadMyRepliesInner(s *WAPMyRepliesState, p WAPMyRepliesPageSteps) error {
	t := legacy.TextFromString
	site := p.SiteNumber
	if site == nil {
		site = WAPUserModelAccessors().UserNumber
	}
	value, err := site(s.Site, "MaxPerPage_Default")
	if err != nil {
		return err
	}
	s.PageSize, err = myRepliesInt32(value)
	if err != nil {
		return err
	}
	if p.NewReply == nil {
		return myRepliesNeed("new wap_bbsre_BLL(a)")
	}
	owner, err := p.NewReply(s.InstanceName)
	if err != nil {
		return err
	}
	request := func(name string) (legacy.Text, error) {
		if p.RequestValue == nil {
			return nil, myRepliesNeed("GetRequestValue")
		}
		return p.RequestValue(t(name))
	}
	supplied, err := request("getTotal")
	if err != nil {
		return err
	}
	cached := !textEqual(supplied, "")
	if cached {
		supplied, err = request("getTotal")
		if err != nil {
			return err
		}
		cached = !textEqual(supplied, "0")
	}
	if cached {
		supplied, err = request("getTotal")
		if err != nil {
			return err
		}
		convert := p.ConvertInt64
		if convert == nil {
			convert = func(v legacy.Text) (int64, error) {
				if v == nil {
					return 0, nil
				}
				return legacy.ParseCLRInt64ZhCN(v)
			}
		}
		s.Total, err = convert(supplied)
		if err != nil {
			return err
		}
	} else {
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.Count == nil {
			return myRepliesNeed("saved GetListCount")
		}
		n, e := p.Count(owner, s.Condition)
		if e != nil {
			return e
		}
		s.Total = int64(n)
	}
	page, err := request("page")
	if err != nil {
		return err
	}
	if !textEqual(page, "") {
		page, err = request("page")
		if err != nil {
			return err
		}
		parse := p.ParseInt32
		if parse == nil {
			parse = wapBookViewParseInt32
		}
		s.CurrentPage, err = parse(page)
		if err != nil {
			return err
		}
	}
	s.Index = int64(s.PageSize * (s.CurrentPage - 1))
	base := concatWAPGateText(s.HTTPStart, t("bbs/book_re_my.aspx?action=class&amp;siteid="), s.SiteID,
		t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("&amp;lpage="), s.LPage,
		t("&amp;getTotal="), t(fmt.Sprint(s.Total)), t("&amp;ot="), s.OT, t("&amp;sid="), s.SID)
	s.LinkURL = base
	total, e := myRepliesInt32(s.Total)
	if e != nil {
		return e
	}
	top, links := p.PageTOP, p.PageLink
	if top == nil {
		top = WAPGetPageLinkShowTOP
	}
	if links == nil {
		links = WAPGetPageLink
	}
	s.LinkTOP, err = top(s.Ver, s.Lang, int64(total), int64(s.PageSize), int64(s.CurrentPage), base)
	if err != nil {
		return err
	}
	total, e = myRepliesInt32(s.Total)
	if e != nil {
		return e
	}
	s.LinkURL, err = links(s.Ver, s.Lang, int64(total), int64(s.PageSize), int64(s.CurrentPage), s.LinkURL)
	if err != nil {
		return err
	}
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.GetListVo == nil {
		return myRepliesNeed("saved GetListVo")
	}
	direction := int32(1)
	if textEqual(s.OT, "1") {
		direction = 0
	}
	s.List, err = p.GetListVo(owner, int64(s.PageSize), int64(s.CurrentPage), s.Condition, t("*"), t("id"), s.Total, direction)
	return err
}
