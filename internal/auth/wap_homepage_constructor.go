package auth

import "kelin-go/internal/legacy"

// WapIndex initializes its list/builder/output before PageWap initializes its
// fields and full models. Static configuration and Load-time Random/BLL/site
// are intentionally not created here. No user row or authenticated identity.
func NewWAPHomepageState() *WAPLoadBodyState {
	children := &WAPClassList{Rows: make([]*WAPClassModel, 0)}
	body := make(legacy.Text, 0, 16)
	s := newWAPBaseState()
	s.Children, s.Body, s.Output = children, &body, legacy.TextFromString("")
	return s
}

// Each derived page initializes its own fields before this common PageWap
// constructor. Forum pages do not acquire WapIndex's list/output fields.
func newWAPBaseState() *WAPLoadBodyState {
	empty, zero := legacy.TextFromString(""), legacy.TextFromString("0")
	css := &WAPCSSBuffer{Text: make(legacy.Text, 0, 16)}
	class := NewWAPClassModel()
	user := NewWAPUserModel()
	wml := &WAPWMLContext{}
	return &WAPLoadBodyState{
		SIDReadState: &SIDReadState{SIDTemp: empty, SiteID: empty, SID1: empty,
			Ver: empty, CS: zero, Lang: empty, MyUA: zero, Width: empty, TJ: empty,
			FID: empty, UserID: zero, SessionID: empty},
		CSS:   css,
		Class: class, User: user, WML: wml,
		SID2: empty, SID: empty, Nickname: empty, R: empty,
		ClassID: empty, HTTPStart: empty, IP: empty, UA: empty,
	}
}
