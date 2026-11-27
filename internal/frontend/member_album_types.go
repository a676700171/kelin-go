package frontend

import (
	"context"
	"net/http"
)

type MemberAlbumKind string

const (
	MemberAlbumOverview           MemberAlbumKind = "OVERVIEW"
	MemberAlbumList               MemberAlbumKind = "LIST"
	MemberAlbumPublicList         MemberAlbumKind = "PUBLIC_LIST"
	MemberAlbumSearch             MemberAlbumKind = "SEARCH"
	MemberAlbumDetail             MemberAlbumKind = "DETAIL"
	MemberAlbumUpload             MemberAlbumKind = "UPLOAD"
	MemberAlbumEdit               MemberAlbumKind = "EDIT"
	MemberAlbumMove               MemberAlbumKind = "MOVE"
	MemberAlbumDelete             MemberAlbumKind = "DELETE"
	MemberAlbumCategories         MemberAlbumKind = "CATEGORIES"
	MemberAlbumCategoryEdit       MemberAlbumKind = "CATEGORY_EDIT"
	MemberAlbumCategoryDelete     MemberAlbumKind = "CATEGORY_DELETE"
	MemberAlbumReplies            MemberAlbumKind = "REPLIES"
	MemberAlbumResize             MemberAlbumKind = "RESIZE"
	MemberAlbumStylesheetPath                     = "/Template/unified/kelin-member-album.css"
	MemberAlbumScriptPath                         = "/Template/unified/kelin-member-album.js"
	MemberAlbumOverviewPath                       = "/album/myalbum.html"
	MemberAlbumListPath                           = "/album/albumlist.html"
	MemberAlbumPublicListPath                     = "/album/book_list.html"
	MemberAlbumSearchPath                         = "/album/book_search.html"
	MemberAlbumDetailPath                         = "/album/book_view.html"
	MemberAlbumUploadPath                         = "/album/admin_wapadd.html"
	MemberAlbumEditPath                           = "/album/albumlist_mod.html"
	MemberAlbumMovePath                           = "/album/albumlist_change.html"
	MemberAlbumDeletePath                         = "/album/albumlist_del.html"
	MemberAlbumCategoriesPath                     = "/album/myalbum_admin.html"
	MemberAlbumCategoryEditPath                   = "/album/myalbum_admin_mod.html"
	MemberAlbumCategoryDeletePath                 = "/album/myalbum_admin_del.html"
	MemberAlbumRepliesPath                        = "/album/book_re.html"
	MemberAlbumResizePath                         = "/album/picdiy.html"
)

type MemberAlbumOutcome string

const (
	MemberAlbumReady            MemberAlbumOutcome = "READY"
	MemberAlbumConfirm          MemberAlbumOutcome = "CONFIRM"
	MemberAlbumSuccess          MemberAlbumOutcome = "SUCCESS"
	MemberAlbumInvalid          MemberAlbumOutcome = "INVALID"
	MemberAlbumDenied           MemberAlbumOutcome = "DENIED"
	MemberAlbumNotFound         MemberAlbumOutcome = "NOT_FOUND"
	MemberAlbumPending          MemberAlbumOutcome = "PENDING"
	MemberAlbumPasswordRequired MemberAlbumOutcome = "PASSWORD_REQUIRED"
	MemberAlbumPasswordRejected MemberAlbumOutcome = "PASSWORD_REJECTED"
)

type MemberAlbumAdmission struct {
	ActorUserID, TargetUserID string
	Granted, Owner            bool
}

type MemberAlbumReceipt struct {
	ActorUserID, TargetUserID, Operation, RecordID string
	Committed, ReadBackVerified                    bool
}

type MemberAlbumImage struct {
	URL, Alt  string
	Download  *BookListLink
	SetAvatar *MemberAlbumConfirmation
}

type MemberAlbumPhoto struct {
	ID, IndexText, Title, Clicks, Replies, UploadedAt string
	Detail                                            BookListLink
	Thumbnail                                         MemberAlbumImage
	Images                                            []MemberAlbumImage
	Hidden                                            bool
	Move, Edit, Delete                                *BookListLink
}

type MemberAlbumCategory struct {
	ID, Order, Title string
	Link             BookListLink
	Edit, Delete     *BookListLink
}

type MemberAlbumOption struct {
	Value, Label string
	Selected     bool
}

// Fields retain original control names and order. The renderer checks an
// operation-specific allowlist; these do not grant an upload or write right.
type MemberAlbumField struct {
	Name, Label, Value, Kind, Hint string
	Size, Rows, MaxLength          int
	Required                       bool
	Options                        []MemberAlbumOption
}

type MemberAlbumForm struct {
	Name, ActionURL, Method, Encoding, SubmitName, SubmitLabel string
	HiddenFields                                               []NativeHiddenField
	Fields                                                     []MemberAlbumField
}

type MemberAlbumConfirmation struct {
	Method, ActionURL, Label string
	LinkURL                  string
	SourceAction             string
	HiddenFields             []NativeHiddenField
}

type MemberAlbumPager struct {
	Summary string
	Links   []BookListLink
	Jump    *MemberAlbumForm
}

type MemberAlbumOverviewView struct {
	Recent                     []MemberAlbumPhoto
	Categories                 []MemberAlbumCategory
	RecentNull, CategoriesNull bool
	DefaultCategory, ViewAll   BookListLink
	Upload, AddCategory        *BookListLink
}

type MemberAlbumListView struct {
	LayoutKind, LogoURL   string
	Introduction          *BookListFragment
	Rows                  []MemberAlbumPhoto
	RowsNull              bool
	Search                *MemberAlbumForm
	Upload                *BookListLink
	TopPager, BottomPager *MemberAlbumPager
	Navigation            []BookListLink
}

type MemberAlbumReply struct {
	Floor, ContentHTML, Date string
	Author                   BookListLink
	Delete                   *BookListLink
}

type MemberAlbumDetailView struct {
	Title, UploadedAt, Clicks, ContentHTML string
	Author, AuthorAlbum                    BookListLink
	Images                                 []MemberAlbumImage
	ContentPager                           *MemberAlbumPager
	PreviousNext                           []BookListLink
	ReplyForm                              *MemberAlbumForm
	ReplyPendingReason                     string
	Replies                                []MemberAlbumReply
	RepliesNull                            bool
	MoreReplies                            *BookListLink
	OwnerLinks                             []BookListLink
}

type MemberAlbumEditorView struct {
	NumberForm         *MemberAlbumForm
	Form               *MemberAlbumForm
	Upgrade            *BookListLink
	FileSlots          int
	UploadAddresses    []string
	ReviewRequired     bool
	OriginalDownload   *BookListLink
	GeneratedDownloads []BookListLink
}

type MemberAlbumCategoryView struct {
	Form     *MemberAlbumForm
	Rows     []MemberAlbumCategory
	RowsNull bool
	Clear    *BookListLink
}

type MemberAlbumRepliesView struct {
	Form                  *MemberAlbumForm
	Rows                  []MemberAlbumReply
	RowsNull              bool
	TopPager, BottomPager *MemberAlbumPager
	Navigation            []BookListLink
}

type MemberAlbumView struct {
	PageContext
	Kind                                         MemberAlbumKind
	Outcome                                      MemberAlbumOutcome
	Variant, Title, Info, Message                string
	RecordID, SmallTypeID, OriginalPage, BackURL string
	Admission                                    *MemberAlbumAdmission
	Receipt                                      *MemberAlbumReceipt
	PasswordPrompt                               *MemberPasswordPrompt
	Overview                                     *MemberAlbumOverviewView
	List                                         *MemberAlbumListView
	Detail                                       *MemberAlbumDetailView
	Editor                                       *MemberAlbumEditorView
	Categories                                   *MemberAlbumCategoryView
	Replies                                      *MemberAlbumRepliesView
	Confirmation                                 *MemberAlbumConfirmation
	ReturnLinks                                  []BookListLink
	TopAd, BottomAd                              *BookListFragment
	CustomLayout                                 *NativePageLayout
}

type MemberAlbumResult struct {
	Status      int
	View        MemberAlbumView
	SetCookies  []string
	RedirectURL string
}

// The complete request is delegated once, including multipart data. Backend
// owns authorization, original quotas, file validation, storage and receipts.
// Load can include the original admitted read-mark/GET action branches.
type MemberAlbumPageService interface {
	LoadMemberAlbumPage(context.Context, *http.Request, MemberAlbumKind) (MemberAlbumResult, error)
	SubmitMemberAlbumPage(context.Context, *http.Request, MemberAlbumKind) (MemberAlbumResult, error)
}
