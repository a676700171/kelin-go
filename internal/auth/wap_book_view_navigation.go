package auth

import "kelin-go/internal/legacy"

type WAPBookViewNavigationSteps struct {
	GetPreNextTitle func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error)
	ReplyCache      WAPBookViewReplyCacheSteps
	ReplyList       WAPBookViewReplyListSteps
	LoadReplyList   func(*WAPBookViewState, any, any, any, WAPBookViewReplyListSteps) error
	Faces           WAPBookViewFaceSteps
	Tail            WAPBookViewTailSteps
}
