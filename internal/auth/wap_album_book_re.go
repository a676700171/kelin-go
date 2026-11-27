package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumBookRePending = errors.New("original album Book_Re dependency is pending")

type WAPAlbumBookReState struct {
	*WAPLoadBodyState
	InstanceName, CheckIPTime, Action, LinkURL, Condition legacy.Text
	ERROR, INFO, ID, LPage                                legacy.Text
	List                                                  []*WAPAlbumReply
	HTML                                                  *legacy.Text
	KK, Index, Total, PageSize, CurrentPage               int64
}

func NewWAPAlbumBookReState(instance, interval legacy.Text) *WAPAlbumBookReState {
	x := legacy.TextFromString
	html := x("")
	return &WAPAlbumBookReState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance, CheckIPTime: interval,
		Action: x(""), LinkURL: x(""), Condition: x(""), ERROR: x(""), INFO: x(""), ID: x("0"), LPage: x(""),
		HTML: &html, KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPAlbumBookRePageSteps struct {
	ReferenceTemplate     bool
	RequestValue          func(legacy.Text) (legacy.Text, error)
	FormAction            func() (legacy.Text, error)
	SiteNumber            func(any, string) (int64, error)
	NewPhotos, NewReplies func(legacy.Text) (any, error)
	Count                 func(any, legacy.Text) (int32, error)
	List                  func(any, WAPMyAlbumQuery) ([]*WAPAlbumReply, error)
	Counter               func(any, legacy.Text, legacy.Text, legacy.Text) error
	Insert                func(any, *WAPAlbumReply) (int32, error)
	CheckCurrentPage      func(int64, int64, int64) (int64, error)
	PageLink              func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	Redirect              func(legacy.Text) error
	SessionGet            func(legacy.Text) (any, error)
	SessionSet            func(legacy.Text, legacy.Text) error
	CheckIPTime           func(int64) (bool, error)
	IndexOf               WAPCultureIndexOf
	Now                   func() (legacy.CLRDateTimeValue, error)
	Visit                 func(legacy.Text) error
	ExceptionText         func(error) (legacy.Text, error)
	IsPending             func(error) bool
}

func albumReNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumBookRePending, stage)})
	}
}

func albumReRequest(p WAPAlbumBookRePageSteps, key string) legacy.Text {
	albumReNeed(p.RequestValue != nil, "GetRequestValue("+key+")")
	return wapBookActionMust(p.RequestValue(legacy.TextFromString(key)))
}

func LoadWAPAlbumBookRe(s *WAPAlbumBookReState, base WAPHomepageSteps, p WAPAlbumBookRePageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAlbumBookRePage(s, p)
}

func LoadWAPAlbumBookRePage(s *WAPAlbumBookReState, p WAPAlbumBookRePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.ReferenceTemplate {
		albumReNeed(p.FormAction != nil, "Request.Form.Get(action)")
		s.Action = wapBookActionMust(p.FormAction())
	} else {
		s.Action = albumReRequest(p, "action")
	}
	s.ID = albumReRequest(p, "id")
	s.LPage = albumReRequest(p, "lpage")
	if p.ReferenceTemplate && textEqual(s.LPage, "") {
		s.LPage = legacy.TextFromString("1")
	}
	if textEqual(s.Action, "add") {
		return AddWAPAlbumBookRe(s, p)
	}
	return ShowWAPAlbumBookRe(s, p)
}

func ShowWAPAlbumBookRe(s *WAPAlbumBookReState, p WAPAlbumBookRePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	s.Condition = cat(x(" devid='"), s.SiteID, x("' and ischeck=0 and  bookid="), s.ID)
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		size := s.Class.IsModel
		if size < 1 {
			if wapNullModelReference(s.Site) {
				return legacy.ErrCLRNullString
			}
			albumReNeed(p.SiteNumber != nil, "site.MaxPerPage_Default")
			size = wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
		}
		s.PageSize = int64(albumViewInt(size))
		albumReNeed(p.NewReplies != nil, "reply BLL constructor")
		owner := wapBookActionMust(p.NewReplies(s.InstanceName))
		if !textEqual(albumReRequest(p, "getTotal"), "") && !textEqual(albumReRequest(p, "getTotal"), "0") {
			s.Total = int64(wapBookActionMust(ConvertWAPProfileOnlineInt32ZhCN(albumReRequest(p, "getTotal"))))
		} else {
			if wapNullModelReference(owner) {
				return legacy.ErrCLRNullString
			}
			albumReNeed(p.Count != nil, "GetListCount")
			s.Total = int64(wapBookActionMust(p.Count(owner, s.Condition)))
		}
		if !textEqual(albumReRequest(p, "page"), "") {
			value := albumReRequest(p, "page")
			if p.ReferenceTemplate {
				s.CurrentPage = wapBookActionMust(legacy.ParseCLRInt64ZhCN(value))
			} else {
				s.CurrentPage = int64(wapBookActionMust(wapBookViewParseInt32(value)))
			}
		}
		if p.ReferenceTemplate {
			albumReNeed(p.CheckCurrentPage != nil, "CheckCurrpage")
			s.CurrentPage = wapBookActionMust(p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage))
			s.Index = s.PageSize * (s.CurrentPage - 1)
		} else {
			s.Index = int64(int32(s.PageSize) * (int32(s.CurrentPage) - 1))
		}
		s.LinkURL = cat(s.HTTPStart, x("album/book_re.aspx?action=class&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;id="), s.ID, x("&amp;lpage="), s.LPage, x("&amp;getTotal="), x(strconv.FormatInt(s.Total, 10)))
		if !p.ReferenceTemplate {
			s.LinkURL = cat(s.LinkURL, x("&amp;sid="), s.SID)
		}
		albumReNeed(p.PageLink != nil, "GetPageLink")
		s.LinkURL = wapBookActionMust(p.PageLink(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		albumReNeed(p.List != nil, "GetListVo")
		s.List = wapBookActionMust(p.List(owner, WAPMyAlbumQuery{ReferenceTemplate: p.ReferenceTemplate,
			PageSize: s.PageSize, PageIndex: s.CurrentPage, TotalCount: s.Total, OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: s.Condition}))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPAlbumBookRePending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	if p.ReferenceTemplate {
		s.ERROR = x("Operation failed.")
		return nil
	}
	albumReNeed(p.ExceptionText != nil, "Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionText(inner))
	return nil
}

func AddWAPAlbumBookRe(s *WAPAlbumBookReState, p WAPAlbumBookRePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	content, back := albumReRequest(p, "content"), albumReRequest(p, "backurl")
	if textEqual(s.UserID, "0") {
		if back == nil {
			return legacy.ErrCLRNullString
		}
		url := cat(s.HTTPStart, x("waplogin.aspx?siteid="), s.SiteID, x("&backurl="), back.Replace("&amp;", "&"))
		if !p.ReferenceTemplate {
			url = cat(url, x("&sid="), s.SID)
		}
		albumReNeed(p.Redirect != nil, "Response.Redirect")
		if err := p.Redirect(url); err != nil {
			return err
		}
	}
	if content == nil {
		return legacy.ErrCLRNullString
	}
	if len(content.Trim()) == 0 {
		s.INFO = x("NULL")
	} else {
		albumReNeed(p.IndexOf != nil, "content.IndexOf")
		if wapBookActionMust(p.IndexOf(content, x("$("))) >= 0 {
			s.INFO = x("ERR_FORMAT")
		} else {
			albumReNeed(p.SessionGet != nil, "Session content")
			prior := wapBookActionMust(p.SessionGet(x("content")))
			repeat := false
			switch prior := prior.(type) {
			case legacy.Text:
				repeat = prior != nil && slices.Equal(content, prior)
			case string:
				repeat = slices.Equal(content, x(prior))
			}
			if repeat {
				s.INFO = x("REPEAT")
			} else {
				interval := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.CheckIPTime))
				albumReNeed(p.CheckIPTime != nil, "isCheckIPTime")
				if wapBookActionMust(p.CheckIPTime(interval)) {
					s.INFO = x("WAITING")
				} else {
					albumReNeed(p.NewPhotos != nil, "album BLL constructor")
					owner := wapBookActionMust(p.NewPhotos(s.InstanceName))
					if wapNullModelReference(owner) {
						return legacy.ErrCLRNullString
					}
					albumReNeed(p.Counter != nil, "UpdateXiNuHan(type1)")
					if err := p.Counter(owner, s.SiteID, s.ID, x("1")); err != nil {
						return err
					}
					// The counter is already committed before any model conversion.
					if wapNullModelReference(s.Site) {
						return legacy.ErrCLRNullString
					}
					albumReNeed(p.SiteNumber != nil, "site.isCheck")
					check := wapBookActionMust(p.SiteNumber(s.Site, "isCheck"))
					item := &WAPAlbumReply{DeviceID: s.SiteID}
					item.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
					item.Nickname = s.Nickname
					item.ClassID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ClassID))
					item.BookID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
					item.Content = content
					albumReNeed(p.Now != nil, "DateTime.Now")
					item.Date = wapBookActionMust(p.Now())
					item.IsCheck = check
					albumReNeed(p.NewReplies != nil, "reply BLL constructor")
					replies := wapBookActionMust(p.NewReplies(s.InstanceName))
					if wapNullModelReference(replies) {
						return legacy.ErrCLRNullString
					}
					albumReNeed(p.Insert != nil, "reply Add")
					_ = wapBookActionMust(p.Insert(replies, item))
					s.INFO = x("OK")
					albumReNeed(p.SessionSet != nil, "Session content assignment")
					if err := p.SessionSet(x("content"), content); err != nil {
						return err
					}
					label := content
					if len(label) > 10 {
						label = cat(label[:10], x("..."))
					}
					prefix, suffix := "\u53d1\u8868\u8bc4\u8bba:<a href=\"", "&amp;sid=[sid]"
					if p.ReferenceTemplate {
						prefix, suffix = "????:<a href=\"", ""
					}
					albumReNeed(p.Visit != nil, "VisiteCount")
					if err := p.Visit(cat(x(prefix), s.HTTPStart, x("album/book_view.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
						x("&amp;id="), s.ID, x(suffix), x("\">"), label, x("</a>"))); err != nil {
						return err
					}
				}
			}
		}
	}
	return ShowWAPAlbumBookRe(s, p)
}
