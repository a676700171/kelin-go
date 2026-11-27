package auth

import "kelin-go/internal/legacy"

// The original model constructor leaves every field at its CLR default.
type WAPBBSModel struct {
	ID            int64                   `json:"id"`
	UserID        int64                   `json:"userid"`
	BookClassID   int64                   `json:"book_classid"`
	BookTitle     legacy.Text             `json:"book_title"`
	BookAuthor    legacy.Text             `json:"book_author"`
	BookPub       legacy.Text             `json:"book_pub"`
	BookContent   legacy.Text             `json:"book_content"`
	BookRe        int64                   `json:"book_re"`
	BookClick     int64                   `json:"book_click"`
	BookDate      legacy.CLRDateTimeValue `json:"book_date"`
	BookGood      int64                   `json:"book_good"`
	BookTop       int64                   `json:"book_top"`
	SysID         int64                   `json:"sysid"`
	ReDate        legacy.CLRDateTimeValue `json:"reDate"`
	ReShow        int64                   `json:"reShow"`
	Suport        int64                   `json:"suport"`
	Oppose        int64                   `json:"oppose"`
	Topic         int64                   `json:"topic"`
	IsLock        int64                   `json:"islock"`
	IsCheck       int64                   `json:"ischeck"`
	IsVote        int64                   `json:"isVote"`
	WhyLock       legacy.Text             `json:"whylock"`
	SendMoney     int64                   `json:"sendMoney"`
	HasMoney      int64                   `json:"hasMoney"`
	IsDown        int64                   `json:"isdown"`
	HangBiaoShi   int64                   `json:"HangBiaoShi"`
	SmallType     int64                   `json:"smalltype"`
	ClassName     legacy.Text             `json:"classname"`
	ViewType      int64                   `json:"viewtype"`
	ViewMoney     int64                   `json:"viewmoney"`
	FreeMoney     int64                   `json:"freeMoney"`
	FreeLeftMoney int64                   `json:"freeLeftMoney"`
	FreeRule      legacy.Text             `json:"freeRule"`
}

func NewWAPBBSModel() *WAPBBSModel { return &WAPBBSModel{} }
