package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

// The reference source uses Int64 for all three counters. Never store them in
// the retained page's Int32 fields; the two profiles have separate lifetimes.
type WAPReferenceBookReplyState struct {
	Page                                                          *WAPBookReplyState
	Counter, PageSize, CurrentPage                                int64
	AnonymousOpen, ContentMaximum, SendMsg2, ToUserID, MainUserID legacy.Text
	ShowHead, MoneyCost, OrderBy, ReplyID, ShowAjax, REB          legacy.Text
	GetMoneyPercent, GetExprPercent                               int64
	NeedSecret                                                    bool
	Users                                                         []*WAPUserModel
}

func NewWAPReferenceBookReplyState(config func(legacy.Text) (legacy.Text, error)) (s *WAPReferenceBookReplyState, err error) {
	s = &WAPReferenceBookReplyState{Page: &WAPBookReplyState{}}
	defer wapReferenceBookReplyRecover(&err)
	t := legacy.TextFromString
	read := func(name string) legacy.Text {
		if config == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("reference config " + name)})
		}
		return wapBookReplyMust(config(t(name)))
	}
	p := s.Page
	p.InstanceName = read("InstanceName")
	s.AnonymousOpen = read("KL_BBSRE_Anonymous_Open")
	p.Action, p.LinkURL, p.Condition, p.ERROR, p.INFO = t(""), t(""), t(""), t(""), t("")
	p.ID, p.LPage, p.OT, p.ReplyShowInfo = t("0"), t(""), t("0"), t("")
	html := make(legacy.Text, 0, 16)
	p.HTML = &html
	s.Counter, s.PageSize, s.CurrentPage = 1, 10, 1
	p.GetMoney, p.GetExpr = t("0"), t("0")
	p.CheckBBSReCount = read("KL_CheckBBSreCount")
	p.CheckIPTime = read("KL_CheckIPTime")
	p.NeedPasswordFlag, p.ContentMax, s.ContentMaximum = t(""), t("2"), t("2")
	p.SendMsg, s.SendMsg2, s.ToUserID, s.MainUserID = t(""), t(""), t(""), t("")
	s.ShowHead, s.MoneyCost, s.OrderBy = t("0"), t(""), t("0")
	p.Reply, s.ReplyID, s.ShowAjax, s.REB = t(""), t(""), t("1"), t("0")
	p.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

func wapReferenceBookReplyRecover(err *error) {
	if caught := recover(); caught != nil {
		if f, ok := caught.(wapBookReplyFailure); ok {
			*err = f.err
		} else {
			panic(caught)
		}
	}
}

func wapReferenceBookReplyValid(s *WAPReferenceBookReplyState) bool {
	return s != nil && s.Page != nil && s.Page.WAPLoadBodyState != nil && s.Page.SIDReadState != nil
}

func wapReferencePositiveID(raw legacy.Text) legacy.Text {
	if raw == nil {
		raw = legacy.Text{}
	}
	n, err := legacy.ParseCLRInt64ZhCN(raw.Trim())
	if err != nil || n < 1 {
		return legacy.Text{}
	}
	return legacy.TextFromString(strconv.FormatInt(n, 10))
}

func wapReferenceOptionalID(raw legacy.Text) legacy.Text {
	value := wapReferencePositiveID(raw)
	if len(value) == 0 {
		return legacy.TextFromString("0")
	}
	return value
}

func wapReferenceReplyPageSize(n int64) int64 {
	if n < 1 {
		return 10
	}
	if n > 100 {
		return 100
	}
	return n
}

func wapReferenceReplyTotal(n int64) int64 {
	if n < 0 {
		return 0
	}
	if n > 1000000 {
		return 1000000
	}
	return n
}

func wapReferenceReplyRequestPage(raw legacy.Text) int64 {
	// Unlike the ID helper, this overload does not call String.Trim first.
	n, err := legacy.ParseCLRInt64ZhCN(raw)
	if err != nil || n < 1 {
		return 1
	}
	if n > 1000 {
		return 1000
	}
	return n
}
