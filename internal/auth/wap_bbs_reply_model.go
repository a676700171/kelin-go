package auth

import "kelin-go/internal/legacy"

// HangBiaoShi participates in SQL ordering but the original list mapper never
// assigns it. The CLR constructor leaves all slots at their zero/null defaults.
type WAPBBSReplyModel struct {
	Reference                   *WAPReferenceReplyData `json:"-"`
	ID, UserID, ClassID, BookID int64
	DevID, Nickname, Content    legacy.Text
	ReDate                      legacy.CLRDateTimeValue
	BookTop, MyGetMoney         int64
	IsDown, IsCheck, Reply      int64
	HangBiaoShi                 int64
}

func NewWAPBBSReplyModel() *WAPBBSReplyModel { return &WAPBBSReplyModel{} }

// A holder preserves List identity independently of the backing slice.
type WAPBBSReplyList struct{ Rows []*WAPBBSReplyModel }
