package auth

import "kelin-go/internal/legacy"

type WAPBBSVoteModel struct {
	VID, SiteID, ID, VoteClick, VoteWho, HangBiaoShi int64
	VoteTitle, WhoVote                               legacy.Text
}

func NewWAPBBSVoteModel() *WAPBBSVoteModel { return &WAPBBSVoteModel{} }

// The holder preserves the original List reference separately from its rows.
type WAPBBSVoteList struct{ Rows []*WAPBBSVoteModel }
