package frontend

import (
	"context"
	"net/http"
)

const (
	MemberUserInfoPath           = "/bbs/userinfo.html"
	MemberUserInfoStylesheetPath = "/Template/unified/kelin-member-userinfo.css"
	MemberUserInfoScriptPath     = "/Template/unified/kelin-member-userinfo.js"
	MemberUserInfoAssetPath      = "/Template/default/useinfo/"
	MemberUserInfoAssetVersion   = "20261118-userinfo-remaining-v2"
)

type MemberUserInfoOutcome string

const (
	MemberUserInfoReady        MemberUserInfoOutcome = "READY"
	MemberUserInfoInvalid      MemberUserInfoOutcome = "INVALID_PARAMETER"
	MemberUserInfoMissing      MemberUserInfoOutcome = "NOT_FOUND"
	MemberUserInfoLocked       MemberUserInfoOutcome = "LOCKED_TARGET"
	MemberUserInfoDenied       MemberUserInfoOutcome = "DENIED"
	MemberUserInfoPending      MemberUserInfoOutcome = "PENDING"
	MemberUserInfoRewardNotice MemberUserInfoOutcome = "REWARD_NOTICE"
)

// This is the actual completed native page admission, including the reached
// summary/visit/zone/daily-action path. It is not inferred from public roles,
// SID syntax, or a profile row alone. The service may instead return its real
// redirect/cookie result when a reached reward/tip flow terminates the page.
type MemberUserInfoAdmission struct {
	ViewerUserID, TargetUserID         string
	PageFlowCompleted                  bool
	ViewerUserIDText, TargetUserIDText string
	SourceSelf                         *bool
}

// The original daily-action tip requires the real completed reward/bank-log
// path and verified read-back. The renderer cannot manufacture this receipt.
type MemberUserInfoRewardReceipt struct {
	ViewerUserID, TaskCount, MoneyName, Money, Experience string
	Completed, ReadBackVerified                           bool
	SourceReturnEmpty                                     bool
}
type MemberUserInfoStat struct {
	Key, Count string
	Link       BookListLink
}
type MemberUserInfoAdminMoneyOperations struct{ Ledger, RMB BookListLink }
type MemberUserInfoProfileRows struct {
	UserIDDecoration, Honour                   BookViewContent
	LevelContent, RankContent, IdentityContent *BookViewContent
	ManageHonour                               *BookListLink
	Experience, Level, Money                   string
	Rank, Transfer, Bank, Identity             BookListLink
	AdminMoney                                 *MemberUserInfoAdminMoneyOperations
	SexLabel, Age, Permissions                 string
	ManagedClasses                             *BookViewContent
	Clan                                       BookViewContent
}
type MemberUserInfoIconOperation struct {
	Key  string
	Link BookListLink
}
type MemberUserInfoActivity struct {
	TimeAgo string
	Content BookViewContent
}
type MemberUserInfoPhoto struct {
	Link     BookListLink
	ImageURL string
}
type MemberUserInfoGuestbookForm struct {
	ActionURL    string
	HiddenFields []NativeHiddenField
}

// Nil lists preserve the original null-list branch. Empty non-nil lists do
// not receive placeholders. No raw model, role numbers or private contacts
// are carried; all money/age/permissions/rich fragments are approved display
// projections from the actual service, not renderer access-policy guesses.
type MemberUserInfoPendingSlot struct{ Key, Reason string }

type MemberUserInfoData struct {
	UserID, Nickname, Pronoun, Fans, Popularity string
	BackgroundURL                               string
	BackgroundSettings                          *BookListLink
	Follow, Message, NicknameAction             BookListLink
	Avatar, Signature                           BookViewContent
	StatusImageURL                              string
	Stats                                       []MemberUserInfoStat
	Profile                                     MemberUserInfoProfileRows
	Icons                                       []MemberUserInfoIconOperation
	Activities                                  []MemberUserInfoActivity
	ActivitiesMore                              BookListLink
	Microblogs                                  []BookListLink
	MicroblogsMore                              BookListLink
	Photos                                      []MemberUserInfoPhoto
	PhotosMore                                  BookListLink
	Guestbook                                   []BookViewContent
	GuestbookMore                               BookListLink
	GuestbookForm                               *MemberUserInfoGuestbookForm
	GuestbookFormPendingReason                  string
	SuppressNilGuestbookPlaceholder             bool
	PendingSlots                                []MemberUserInfoPendingSlot
}
type MemberUserInfoView struct {
	PageContext
	Outcome           MemberUserInfoOutcome
	Admission         *MemberUserInfoAdmission
	RewardNotice      *MemberUserInfoRewardReceipt
	Data              *MemberUserInfoData
	Home, ErrorReturn BookListLink
	CustomLayout      *NativePageLayout
}
type MemberUserInfoResult struct {
	Status      int
	View        MemberUserInfoView
	SetCookies  []string
	RedirectURL string
}

// The unchanged request reaches the real native service. It owns resolution,
// target lookup/locks, public summary caching, manager checks, actual zone
// visit/dedup updates, activity log, daily-action/reward/bank-log completion,
// data formatting and native action capabilities. It must never call the
// legacy UserInfo page/ASPX lifecycle just to produce this typed projection.
// Guestbook POST remains the separate real /bbs/userguessbook.html service;
// this adapter neither submits it nor creates an unregistered fake endpoint.
type MemberUserInfoPageService interface {
	LoadMemberUserInfoPage(context.Context, *http.Request) (MemberUserInfoResult, error)
}
