package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceFriendListPending = errors.New("original friend list dependency is pending")

type WAPReferenceFriendListItem struct {
	ID, SiteID, UserID, FriendUserID, Rank, FriendType, HangBiaoShi int64
	FriendUsername, FriendNickname                                  legacy.Text
	AddTime                                                         legacy.CLRDateTimeValue
}

type WAPReferenceFriendListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key                  legacy.Text
	FriendType, ToUserID, BackURL, LinkTOP, INFO, AddFriendCount, StrHTML legacy.Text
	KK, Index, Total, PageSize, CurrentPage                               int64
	List                                                                  []*WAPReferenceFriendListItem
}

func NewWAPReferenceFriendListState(instance, limit legacy.Text) *WAPReferenceFriendListState {
	t := legacy.TextFromString
	return &WAPReferenceFriendListState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), LinkURL: t(""), Condition: t(""), ERROR: t(""), Key: t(""), FriendType: t(""),
		ToUserID: t(""), BackURL: t(""), LinkTOP: t(""), INFO: t(""), AddFriendCount: limit, StrHTML: t(""),
		KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPReferenceFriendListPageSteps struct {
	RequestValue, RawRequestValue              func(legacy.Text) (legacy.Text, error)
	ToHtm, URLDecode, URLtoWAP, LowerInvariant func(legacy.Text) (legacy.Text, error)
	StartsWith                                 WAPCultureStartsWith
	IndexOf                                    WAPCultureIndexOf
	IsLogin                                    func(legacy.Text, legacy.Text) error
	SiteNumber                                 func(any, string) (int64, error)
	NewFriends                                 func(legacy.Text) (any, error)
	Count                                      func(any, legacy.Text, bool) (int64, error)
	List                                       func(any, WAPReferenceUserInfoListQuery, bool) ([]*WAPReferenceFriendListItem, error)
	CheckCurrentPage                           func(int64, int64, int64) (int64, error)
	PageLinkTOP, PageLink                      func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	Add                                        func(*WAPReferenceFriendListState) error
	IsPending                                  func(error) bool
}

func referenceFriendListNeed(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPReferenceFriendListPending, stage)
}

func LoadWAPReferenceFriendList(s *WAPReferenceFriendListState, base WAPHomepageSteps, p WAPReferenceFriendListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceFriendListPage(s, p)
}

// Raw Form-first parameters are separate from PageWap.GetRequestValue.
func WAPReferenceFriendRawValue(name legacy.Text, form, query func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	if form == nil || query == nil {
		return nil, referenceFriendListNeed("raw request collections")
	}
	v, err := form(name)
	if err != nil {
		return nil, err
	}
	if len(v) == 0 {
		v, err = query(name)
	}
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = legacy.TextFromString("")
	}
	return v, nil
}

func NormalizeWAPReferenceFriendType(raw legacy.Text, incoming bool) (legacy.Text, bool) {
	n, err := legacy.ParseCLRInt64ZhCN(raw.Trim())
	if err != nil || n < -2147483648 || n > 2147483647 {
		return legacy.TextFromString("0"), false
	}
	if n == 0 || n == 1 || n == 2 || n == 5 || incoming && n == 4 {
		return legacy.TextFromString(strconv.FormatInt(n, 10)), true
	}
	return legacy.TextFromString("0"), false
}

func normalizeReferenceFriendBackURL(s *WAPReferenceFriendListState, p WAPReferenceFriendListPageSteps) (legacy.Text, error) {
	t := legacy.TextFromString
	fallback := concatWAPGateText(t("myfile.aspx?siteid="), s.SiteID)
	value, err := p.RawRequestValue(t("backurl"))
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		value = fallback
	}
	for _, step := range []func(legacy.Text) (legacy.Text, error){p.ToHtm, p.URLDecode, p.URLtoWAP} {
		if step == nil {
			return nil, referenceFriendListNeed("backurl transform")
		}
		value, err = step(value)
		if err != nil {
			return nil, err
		}
	}
	if value == nil || len(value.Trim()) == 0 {
		return fallback, nil
	}
	lower := p.LowerInvariant
	if lower == nil {
		lower = legacy.CLRLowerInvariant
	}
	text, err := lower(value.Trim())
	if err != nil {
		return nil, err
	}
	if p.StartsWith == nil {
		return nil, referenceFriendListNeed("IsUnsafeBackUrl StartsWith")
	}
	for _, prefix := range []string{"javascript:", "vbscript:", "data:", "//"} {
		unsafe, err := p.StartsWith(text, t(prefix))
		if err != nil {
			return nil, err
		}
		if unsafe {
			return fallback, nil
		}
	}
	if p.IndexOf == nil {
		return nil, referenceFriendListNeed("IsUnsafeBackUrl IndexOf")
	}
	for _, value := range []string{"\r", "\n"} {
		index, err := p.IndexOf(text, t(value))
		if err != nil {
			return nil, err
		}
		if index >= 0 {
			return fallback, nil
		}
	}
	return value, nil
}

func LoadWAPReferenceFriendListPage(s *WAPReferenceFriendListState, p WAPReferenceFriendListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil || p.RawRequestValue == nil {
		return referenceFriendListNeed("page request")
	}
	t := legacy.TextFromString
	v, err := p.RequestValue(t("action"))
	if err != nil {
		return err
	}
	if v == nil {
		v = t("")
	}
	lower := p.LowerInvariant
	if lower == nil {
		lower = legacy.CLRLowerInvariant
	}
	v, err = lower(v.Trim())
	if err != nil {
		return err
	}
	s.Action = v
	v, err = normalizeReferenceFriendBackURL(s, p)
	if err != nil {
		return err
	}
	s.BackURL = v
	v, err = p.RawRequestValue(t("friendtype"))
	if err != nil {
		return err
	}
	s.FriendType, _ = NormalizeWAPReferenceFriendType(v, true)
	if p.IsLogin == nil {
		return referenceFriendListNeed("IsLogin")
	}
	if err = p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	if textEqual(s.Action, "addfriend") {
		if p.Add == nil {
			return referenceFriendListNeed("goaddfriend")
		}
		return p.Add(s)
	}
	return ShowWAPReferenceFriendList(s, p)
}

func ShowWAPReferenceFriendList(s *WAPReferenceFriendListState, p WAPReferenceFriendListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RawRequestValue == nil {
		return referenceFriendListNeed("showclass raw request")
	}
	t := legacy.TextFromString
	v, err := p.RawRequestValue(t("key"))
	if err != nil {
		return err
	}
	if v == nil {
		return legacy.ErrCLRNullString
	}
	s.Key = v.Trim()
	hasKey := len(s.Key) != 0
	key, parseErr := legacy.ParseCLRInt64ZhCN(s.Key.Trim())
	if hasKey && (parseErr != nil || key <= 0) {
		s.ERROR = t("Invalid parameter.")
		s.Key = t("")
		hasKey = false
	}
	s.Condition = concatWAPGateText(t(" siteid= "), s.SiteID, t(" and  userid="), s.UserID, t(" and friendtype="), s.FriendType)
	if hasKey {
		s.Condition = concatWAPGateText(s.Condition, t(" and  frienduserid = "), t(strconv.FormatInt(key, 10)), t(" "))
	}
	if textEqual(s.FriendType, "4") {
		s.Condition = concatWAPGateText(t(" siteid= "), s.SiteID, t(" and frienduserid="), s.UserID)
		if hasKey {
			s.Condition = concatWAPGateText(s.Condition, t(" and  userid = "), t(strconv.FormatInt(key, 10)), t(" "))
		}
	}
	if err = loadReferenceFriendListQuery(s, p); err != nil {
		if errors.Is(err, ErrWAPReferenceFriendListPending) || p.IsPending != nil && p.IsPending(err) {
			return err
		}
		s.ERROR = t("Operation failed.")
	}
	return nil
}

func loadReferenceFriendListQuery(s *WAPReferenceFriendListState, p WAPReferenceFriendListPageSteps) error {
	reader := p.SiteNumber
	if reader == nil {
		reader = WAPUserModelAccessors().UserNumber
	}
	size, err := reader(s.Site, "MaxPerPage_Default")
	if err != nil {
		return err
	}
	if size <= 0 || size > 20 {
		size = 20
	}
	s.PageSize = size
	if p.NewFriends == nil {
		return referenceFriendListNeed("new wap_friends_BLL")
	}
	owner, err := p.NewFriends(s.InstanceName)
	if err != nil {
		return err
	}
	t := legacy.TextFromString
	v, err := p.RawRequestValue(t("getTotal"))
	if err != nil {
		return err
	}
	total, parseErr := legacy.ParseCLRInt64ZhCN(v)
	incoming := textEqual(s.FriendType, "4")
	if parseErr != nil {
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.Count == nil {
			return referenceFriendListNeed("GetListCount/2")
		}
		where := s.Condition
		if incoming {
			where = concatWAPGateText(t("select count(id) as n from wap_friends_VIEW where "), where)
		}
		total, err = p.Count(owner, where, incoming)
		if err != nil {
			return err
		}
	}
	s.Total = min(int64(2000), max(int64(0), total))
	v, err = p.RawRequestValue(t("page"))
	if err != nil {
		return err
	}
	page, parseErr := legacy.ParseCLRInt64ZhCN(v.Trim())
	if parseErr != nil || page <= 0 {
		page = 1
	}
	page = min(int64(100), page)
	s.CurrentPage = page
	check := p.CheckCurrentPage
	if check == nil {
		check = WAPCheckCurrentPage
	}
	page, err = check(s.Total, s.PageSize, s.CurrentPage)
	if err != nil {
		return err
	}
	s.CurrentPage = min(int64(100), page)
	s.Index = s.PageSize * (s.CurrentPage - 1)
	s.LinkURL = concatWAPGateText(s.HTTPStart, t("bbs/FriendList.aspx?action=class&amp;siteid="), s.SiteID,
		t("&amp;classid="), s.ClassID, t("&amp;friendtype="), s.FriendType, t("&amp;key="), t(legacy.URLEncode(s.Key)),
		t("&amp;backurl="), t(legacy.URLEncode(s.BackURL)), t("&amp;getTotal="), t(strconv.FormatInt(s.Total, 10)))
	top := p.PageLinkTOP
	if top == nil {
		top = WAPReferenceFriendPageLinkTOP
	}
	v, err = top(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	s.LinkTOP = v
	link := p.PageLink
	if link == nil {
		link = WAPReferenceGetPageLink
	}
	if s.Total < -2147483648 || s.Total > 2147483647 {
		return legacy.ErrCLROverflow
	}
	v, err = link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	s.LinkURL = v
	incoming = textEqual(s.FriendType, "4")
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.List == nil {
		return referenceFriendListNeed("GetListVo/2")
	}
	rows, err := p.List(owner, WAPReferenceUserInfoListQuery{Size: s.PageSize, Page: s.CurrentPage, Where: s.Condition, Fields: t("*"), Order: t("id"), Total: s.Total, Direction: 1}, incoming)
	if err == nil {
		s.List = rows
	}
	return err
}

// Unlike the first-package pager, both links are emitted at the boundaries.
func WAPReferenceFriendPageLinkTOP(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	t, n := legacy.TextFromString, wapPaginationNumber
	out := legacy.Text{}
	if !textEqual(ver, "1") {
		out = append(out, t("<div class=\"btBox\"><div class=\"bt2\">")...)
	}
	out = concatWAPGateText(out, t("<a href=\""), url, t("&amp;page="), n(page+1), t("\">\u4e0b\u4e00\u9875</a> "),
		t("<a href=\""), url, t("&amp;page="), n(page-1), t("\">\u4e0a\u4e00\u9875</a> "))
	if !textEqual(ver, "1") {
		out = append(out, t("</div></div>")...)
	}
	if textEqual(ver, "1") && len(out) != 0 {
		out = append(out, t("<br/>")...)
	}
	if count > 1 {
		return out, nil
	}
	return t(""), nil
}
