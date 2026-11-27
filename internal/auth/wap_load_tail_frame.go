package auth

import "kelin-go/internal/legacy"

// Pointer slots and reference readers keep both entry points on live page
// storage. A model getter or request callback may replace that storage.
type wapLoadTailFrame struct {
	Site, User, Class, BLL             func() any
	Ver, Lang, CS, MyUA, Width         *legacy.Text
	SiteID, ClassID, Nickname, UserID  *legacy.Text
	SID, SID1, SID2, HTTPStart, IP, UA *legacy.Text
	GlobalTop, GlobalDown              *legacy.Text
	NonVIPTop, NonVIPDown, InOpen      *legacy.Text
	DeleteOnlineInterval               *legacy.Text
	CSS                                **WAPCSSBuffer
	WML                                **WAPWMLContext
	VersionValues                      *[]legacy.Text
	Random                             *WAPChromeRandom
}

func wapStandaloneTailFrame(s *WAPLoadTailState) *wapLoadTailFrame {
	return &wapLoadTailFrame{
		Site: func() any { return s.Site }, User: func() any { return s.User },
		Class: func() any { return s.Class }, BLL: func() any { return s.BLL },
		Ver: &s.Ver, Lang: &s.Lang, CS: &s.CS, MyUA: &s.MyUA, Width: &s.Width,
		SiteID: &s.SiteID, ClassID: &s.ClassID, Nickname: &s.Nickname, UserID: &s.UserID,
		SID: &s.SID, SID1: &s.SID1, SID2: &s.SID2, HTTPStart: &s.HTTPStart, IP: &s.IP, UA: &s.UA,
		GlobalTop: &s.GlobalTop, GlobalDown: &s.GlobalDown,
		NonVIPTop: &s.NonVIPTop, NonVIPDown: &s.NonVIPDown, InOpen: &s.InOpen,
		DeleteOnlineInterval: &s.DeleteOnlineInterval, CSS: &s.CSS, WML: &s.WML,
		VersionValues: &s.VersionValues, Random: &s.Random,
	}
}

// LoadWAPLiveTail starts at state119, after the caller has completed its
// self-owned authorization/domain stage. It is not a complete HTTP lifecycle.
func LoadWAPLiveTail(s *WAPLoadBodyState, p WAPLoadTailSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	return loadWAPTail(&wapLoadTailFrame{
		Site: func() any { return s.Site }, User: func() any { return s.User },
		Class: func() any {
			if s.Class == nil {
				return nil
			}
			return s.Class
		}, BLL: func() any { return s.BLL },
		Ver: &s.Ver, Lang: &s.Lang, CS: &s.CS, MyUA: &s.MyUA, Width: &s.Width,
		SiteID: &s.SiteID, ClassID: &s.ClassID, Nickname: &s.Nickname, UserID: &s.UserID,
		SID: &s.SID, SID1: &s.SID1, SID2: &s.SID2, HTTPStart: &s.HTTPStart, IP: &s.IP, UA: &s.UA,
		GlobalTop: wapPageStaticField(s, "KL_PAGE_TOP"), GlobalDown: wapPageStaticField(s, "KL_PAGE_DOWN"),
		NonVIPTop: wapPageStaticField(s, "KL_PAGE_NOTVIP_TOP"), NonVIPDown: wapPageStaticField(s, "KL_PAGE_NOTVIP_DOWN"), InOpen: wapPageStaticField(s, "KL_In_Open"),
		DeleteOnlineInterval: wapPageStaticField(s, "KL_DelOnlineTime"), CSS: &s.CSS, WML: &s.WML,
		VersionValues: &s.VersionValues, Random: &s.Random,
	}, p)
}
