package auth

import "kelin-go/internal/legacy"

// Field pointers retain the page's live frame across callbacks. In particular,
// allocating wmlVo is visible to URL/template/response code immediately.
type wapMessageFrame struct {
	Site, User, Class                  func() any
	Ver, Lang, CS, MyUA, Width         *legacy.Text
	SiteID, ClassID, Nickname, UserID  *legacy.Text
	SID, SID1, SID2, HTTPStart, IP, UA *legacy.Text
	GlobalTop, GlobalDown              *legacy.Text
	CSS                                func() *WAPCSSBuffer
	WML                                **WAPWMLContext
}

func wapMessageModel(value any) any {
	if wapNullModelReference(value) {
		return nil
	}
	return value
}

func wapDetachedMessageFrame(s *WAPMessageState) *wapMessageFrame {
	if s == nil {
		return nil
	}
	return &wapMessageFrame{
		Site: func() any { return wapMessageModel(s.Site) }, User: func() any { return wapMessageModel(s.User) }, Class: func() any { return wapMessageModel(s.Class) },
		Ver: &s.Ver, Lang: &s.Lang, CS: &s.CS, MyUA: &s.MyUA, Width: &s.Width,
		SiteID: &s.SiteID, ClassID: &s.ClassID, Nickname: &s.Nickname, UserID: &s.UserID,
		SID: &s.SID, SID1: &s.SID1, SID2: &s.SID2, HTTPStart: &s.HTTPStart, IP: &s.IP, UA: &s.UA,
		GlobalTop: &s.GlobalTop, GlobalDown: &s.GlobalDown, CSS: func() *WAPCSSBuffer { return s.CSS }, WML: &s.WML,
	}
}

// ShowWAPLiveTipInfo uses the same renderer as the original isolated message
// API, without a copied page/model/WML snapshot or a replacement guest model.
func ShowWAPLiveTipInfo(s *WAPLoadBodyState, message, back legacy.Text, p WAPMessageSteps) error {
	if message == nil || len(message) == 0 {
		return nil
	}
	f := wapLiveMessageFrame(s)
	if f == nil {
		return ErrWAPMessagePending
	}
	return showWAPTipInfo(f, message, back, p)
}

func wapLiveMessageFrame(s *WAPLoadBodyState) *wapMessageFrame {
	if s == nil || s.SIDReadState == nil {
		return nil
	}
	return &wapMessageFrame{
		Site: func() any { return wapMessageModel(s.Site) }, User: func() any { return wapMessageModel(s.User) }, Class: func() any { return wapMessageModel(s.Class) },
		Ver: &s.Ver, Lang: &s.Lang, CS: &s.CS, MyUA: &s.MyUA, Width: &s.Width,
		SiteID: &s.SiteID, ClassID: &s.ClassID, Nickname: &s.Nickname, UserID: &s.UserID,
		SID: &s.SID, SID1: &s.SID1, SID2: &s.SID2, HTTPStart: &s.HTTPStart, IP: &s.IP, UA: &s.UA,
		GlobalTop: wapPageStaticField(s, "KL_PAGE_TOP"), GlobalDown: wapPageStaticField(s, "KL_PAGE_DOWN"), CSS: func() *WAPCSSBuffer { return s.CSS }, WML: &s.WML,
	}
}

// Password rendering uses the page's existing WML, including null. Unlike a
// tip, it never prepares a context or returns early for an empty TIP argument.
func ShowWAPLiveNeedPassword(s *WAPLoadBodyState, tip, back legacy.Text, p WAPMessageSteps) error {
	return showWAPNeedPassword(wapLiveMessageFrame(s), tip, back, p)
}
