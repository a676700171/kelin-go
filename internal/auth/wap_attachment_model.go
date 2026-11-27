package auth

import "kelin-go/internal/legacy"

type WAPAttachmentModel struct {
	ID, SiteID, UserID, BookID, BookClick                         int64
	BookTitle, BookExt, BookSize, BookType, BookFile, BookContent legacy.Text
	Platform, Screen, Serial, Manual                              legacy.Text
}

func NewWAPAttachmentModel() *WAPAttachmentModel { return &WAPAttachmentModel{} }

type WAPAttachmentList struct{ Rows []*WAPAttachmentModel }
