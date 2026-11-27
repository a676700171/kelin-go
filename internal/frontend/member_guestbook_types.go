package frontend

const (
	MemberGuestbookPath           = "/bbs/userguessbook.html"
	MemberGuestbookStylesheetPath = "/Template/unified/kelin-member-guestbook.css"
	MemberGuestbookScriptPath     = "/Template/unified/kelin-member-guestbook.js"
	MemberGuestbookAssetVersion   = "20261118-original-guestbook-v1"
)

// Safe native projections only. The httpapp owner maps its already completed
// result once; this package never imports httpapp/auth or executes effects.
type MemberGuestbookView struct {
	Page                                                                PageContext
	CustomLayout                                                        *NativePageLayout
	Outcome, Info, PublicError, PendingReason                           string
	Version, LPage, Order, TargetUserIDText, Face                       string
	IPTimeText, ZoneLimitText                                           string
	ModerationNotice, SourceNoncePending                                bool
	SourceNonce, ContentInputName, ContentPostFieldName, PagerInputName string
	OrderActions                                                        []BookListLink
	FacePicker                                                          BookListLink
	Total, PageSize, CurrentPage, Index                                 int64
	ListAttempted, ListReached, SourceListNil                           bool
	Entries                                                             []MemberGuestbookEntry
	PendingSlots                                                        []MemberUserInfoPendingSlot
	Pager                                                               *MemberGuestbookPager
	Form                                                                *MemberUserInfoGuestbookForm
	Parent, MyFile                                                      BookListLink
	TextTail                                                            *MemberProfileViewTextTail
}

type MemberGuestbookEntry struct {
	Number        int64
	Alternate     bool
	Content       *BookViewContent
	PendingReason string
	Reply         BookListLink
	Delete        *BookListLink
}

// SourceLink is the purpose-mapped native HTML route, not an executable ASPX
// witness. SourceNonce is context only: never append it to pager GET fields.
// All range endpoints are lazy, preserving large source counts without a
// server-side allocation proportional to the number of pages.
type MemberGuestbookPager struct {
	Version, Language, Flag, Mode, SourceLink, SourceNonce string
	Total, PageSize, PageCount, TopPage, BottomPage        int64
	TopVisible, TopWrapped, TopTextBreak                   bool
	TopNext, TopPrevious                                   int64
	BottomVisible, BottomWrapped, BottomPreviousVisible    bool
	BottomNext, BottomPrevious, InputPage                  int64
	GroupFirst, GroupLast, SelectFirst, SelectLast         int64
	LoadMore, Classic, TextForm, NeedsNativeScript         bool
	GETFields                                              []NativeHiddenField
}
