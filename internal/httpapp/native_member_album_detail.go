package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeAlbumReplyForm(f nativeAlbumFrame, token string, detail bool) *frontend.MemberAlbumForm {
	kind, rows, maxLength := "textarea", 5, 0
	if f.base.Variant == "TEXT" {
		kind, rows, maxLength = "text", 0, 300
		if detail {
			maxLength = 200
		}
	}
	return &frontend.MemberAlbumForm{Name: "reply", ActionURL: f.path, Method: "post", SubmitName: "go", SubmitLabel: "\u53d1\u8868", HiddenFields: f.hidden([]string{"action", "id", "siteid", "lpage", "classid", "sid", "backurl"}, "add", token, nil), Fields: []frontend.MemberAlbumField{{Name: "content", Label: "\u8bc4\u8bba", Kind: kind, Rows: rows, MaxLength: maxLength}}}
}
func (s NativeMemberAlbumService) replyRows(ctx context.Context, f nativeAlbumFrame, rows []*auth.WAPAlbumReply, total, index int64, detail bool) ([]frontend.MemberAlbumReply, error) {
	if s.ProfileURL == nil {
		return nil, auth.ErrNativeMemberAlbum
	}
	out := []frontend.MemberAlbumReply{}
	for i, row := range rows {
		if row == nil {
			return nil, auth.ErrNativeMemberAlbum
		}
		content := row.Content
		if detail && f.base.Variant == "TEXT" && len(content) > 10 {
			content = append(slices.Clone(content[:9]), legacy.TextFromString("...")...)
		}
		body, e := s.renderContent(ctx, f, content)
		if e != nil {
			return nil, e
		}
		date, e := nativeAlbumDate(row.Date)
		if e != nil {
			return nil, e
		}
		author, e := s.ProfileURL(f.base.SiteID, nativeAlbumNumber(row.UserID), f.base.BackURL)
		if e != nil {
			return nil, e
		}
		floor := nativeAlbumNumber(total - index - int64(i))
		if detail {
			floor = nativeAlbumNumber(int64(i + 1))
		}
		out = append(out, frontend.MemberAlbumReply{Floor: floor, ContentHTML: body, Date: date, Author: frontend.BookListLink{Key: "author-" + nativeAlbumNumber(row.ID), Label: row.Nickname.String(), URL: author}})
	}
	return out, nil
}
func (s NativeMemberAlbumService) submitReply(ctx context.Context, r *http.Request, f *nativeAlbumFrame, view *frontend.MemberAlbumView) error {
	if f.scope.ActorID <= 0 {
		return &nativeAlbumTerminal{Result: nativeAlbumLogin(*f)}
	}
	out, e := s.mutate(ctx, r, f, "reply", []string{"content"})
	if e != nil {
		return e
	}
	return nativeAlbumWriteView(*f, view, "add", out.Info, out.Receipts)
}
func (s NativeMemberAlbumService) replies(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	if f.action == "add" {
		if e := s.submitReply(ctx, r, f, &view); e != nil {
			return view, e
		}
	}
	where := legacy.TextFromString(" devid='" + view.SiteID + "' and ischeck=0 and bookid=" + view.RecordID)
	pageSize := f.page.envelope.Site.MaxPerPageDefault
	if f.page.class != nil && f.page.class.IsModel >= 1 {
		pageSize = f.page.class.IsModel
	}
	hint, e := f.get("getTotal")
	if e != nil {
		return view, e
	}
	total := int64(0)
	if len(hint) != 0 && hint.String() != "0" {
		value, e := legacy.ParseCLRInt64ZhCN(hint)
		if e != nil {
			return view, e
		}
		if value < int64(-2147483648) || value > 2147483647 {
			return view, legacy.ErrCLROverflow
		}
		total = value
	} else {
		total, e = s.Store.CountAlbumReplies(ctx, f.scope, where)
		if e != nil {
			return view, e
		}
	}
	page, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.OriginalPage))
	if e != nil {
		return view, e
	}
	page, e = auth.WAPCheckCurrentPage(total, pageSize, page)
	if e != nil {
		return view, e
	}
	query := auth.WAPMyAlbumQuery{PageSize: pageSize, PageIndex: page, Where: where, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), TotalCount: total, OrderType: 1, ReferenceTemplate: true}
	rows, e := s.Store.ListAlbumReplies(ctx, f.scope, query)
	if e != nil {
		return view, e
	}
	display, e := s.replyRows(ctx, *f, rows, total, pageSize*(page-1), false)
	if e != nil {
		return view, e
	}
	token := ""
	extra := url.Values{"action": {"class"}, "id": {view.RecordID}, "lpage": {view.OriginalPage}, "gettotal": {nativeAlbumNumber(total)}}
	body := &frontend.MemberAlbumRepliesView{Form: nativeAlbumReplyForm(*f, token, false), Rows: display, RowsNull: rows == nil, TopPager: nativeAlbumPager(*f, f.path, total, pageSize, page, "page", extra), BottomPager: nativeAlbumPager(*f, f.path, total, pageSize, page, "page", extra), Navigation: []frontend.BookListLink{f.link(frontend.MemberAlbumDetailPath, "photo", "\u8fd4\u56de\u76f8\u7247", url.Values{"id": {view.RecordID}, "lpage": {view.OriginalPage}})}}
	view.Replies = body
	return view, nil
}

func (s NativeMemberAlbumService) detail(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	vpage, e := f.get("vpage")
	if e != nil {
		return view, e
	}
	current := int64(1)
	if len(vpage) != 0 {
		current, e = legacy.ParseCLRInt64ZhCN(vpage)
		if e != nil {
			return view, e
		}
		if current > 2147483647 || current < -2147483648 {
			return view, legacy.ErrCLROverflow
		}
		current = max(int64(1), current)
	}
	// A native inline reply executes the Book_Re branch, not Book_View's paid
	// read/click branch. The rendered detail is a read-back, not another visit.
	reply := f.post && f.action == "add"
	if reply {
		if e := s.submitReply(ctx, r, f, &view); e != nil {
			return view, e
		}
	} else {
		price := "0"
		if f.page.class != nil {
			price = f.page.class.SubMoney
		}
		money := int64(0)
		if f.page.user != nil {
			money = f.page.user.Money
		}
		id, e := f.get("id")
		if e != nil {
			return view, e
		}
		paid, e := auth.ChargeNativeAlbumRead(ctx, auth.NativeAlbumPaidReadInput{Scope: f.scope, IDText: id, Price: legacy.TextFromString(price), InitialMoney: money, Nickname: f.page.nickname.String(), IP: f.page.ip, IndexOf: s.Pages.Matching.IndexOf}, s.Store)
		f.progress.Receipts = append(f.progress.Receipts, paid.Receipts...)
		f.progress.RetryForbidden = f.progress.RetryForbidden || paid.RetryForbidden
		if e != nil {
			return view, e
		}
		if paid.LoginRequired {
			return view, &nativeAlbumTerminal{Result: nativeAlbumLogin(*f)}
		}
		if paid.Denied {
			return nativeAlbumTerminalView(*f, frontend.MemberAlbumDenied, paid.Message)
		}
		if current == 1 {
			receipt, e := s.Store.IncrementAlbumCounter(ctx, f.scope, f.id, false)
			f.progress.Receipts = append(f.progress.Receipts, receipt)
			f.progress.RetryForbidden = f.progress.RetryForbidden || receipt.Attempted
			if e != nil {
				return view, e
			}
			if !receipt.Committed || !receipt.ReadBackVerified {
				return view, auth.ErrNativeMemberAlbum
			}
		}
	}
	book, e := s.Store.ReadAlbumPhoto(ctx, f.scope, f.id)
	if e != nil {
		return view, e
	}
	if book == nil {
		return nativeAlbumTerminalView(*f, frontend.MemberAlbumNotFound, "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")
	}
	owner := false
	if member := f.page.envelope.Identity.Member; member != nil {
		owner = member.PasswordIdentity().UserIDText.String() == nativeAlbumNumber(book.MakerID)
	}
	if book.IsCheck == 1 {
		return nativeAlbumTerminalView(*f, frontend.MemberAlbumPending, "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01")
	}
	if book.IsHidden == 1 && !owner {
		return nativeAlbumTerminalView(*f, frontend.MemberAlbumDenied, "\u9690\u79c1\u76f8\u7247\uff01")
	}
	view.Title = book.Title.String()
	f.base.Title = view.Title
	view.Admission = &frontend.MemberAlbumAdmission{ActorUserID: f.base.Admission.ActorUserID, TargetUserID: nativeAlbumNumber(book.MakerID), Granted: true, Owner: owner}
	f.base.Admission = view.Admission
	if view.Receipt != nil {
		view.Receipt.TargetUserID = view.Admission.TargetUserID
	}
	if f.action == "addhead" && owner {
		f.initialBook = book
		out, e := s.mutate(ctx, r, f, "avatar", nil)
		if e != nil {
			return view, e
		}
		if e := nativeAlbumWriteView(*f, &view, "addhead", out.Info, out.Receipts); e != nil {
			return view, e
		}
	}
	view.TopAd, view.BottomAd, e = s.ads(ctx, *f, true)
	if e != nil {
		return view, e
	}
	contentView, e := f.get("view")
	if e != nil {
		return view, e
	}
	leave, e := f.get("viewleave")
	if e != nil {
		return view, e
	}
	size := f.page.envelope.Site.MaxPerPageContent
	if size > 2147483647 || size < -2147483648 {
		return view, legacy.ErrCLROverflow
	}
	sliced, e := auth.SliceNativeAlbumContent(auth.NativeAlbumContentInput{Content: book.Content, View: contentView, Leave: leave, PageSize: int32(size), CurrentPage: int32(current)})
	if e != nil {
		return view, e
	}
	// Kernel paging markers are transport, not untrusted business HTML.
	contentBody, e := nativeAlbumDetailDisplayBody(sliced.Content, contentView.String() == "all")
	if e != nil {
		return view, e
	}
	html, e := s.renderContent(ctx, *f, contentBody)
	if e != nil {
		return view, e
	}
	if contentView.String() != "all" {
		html += nativeAlbumDetailNextMarker
	}
	date, e := nativeAlbumDate(book.Date)
	if e != nil {
		return view, e
	}
	if s.ProfileURL == nil {
		return view, auth.ErrNativeMemberAlbum
	}
	author, e := s.ProfileURL(view.SiteID, view.Admission.TargetUserID, f.link(f.path, "back", "back", url.Values{"id": {view.RecordID}}).URL)
	if e != nil {
		return view, e
	}
	body := &frontend.MemberAlbumDetailView{Title: book.Title.String(), UploadedAt: date, Clicks: nativeAlbumNumber(book.Clicks), ContentHTML: html, Author: frontend.BookListLink{Key: "author", Label: book.Author.String(), URL: author}, AuthorAlbum: f.link(frontend.MemberAlbumOverviewPath, "author-album", "TA\u7684\u76f8\u518c", url.Values{"touserid": {view.Admission.TargetUserID}, "backurl": {view.BackURL}})}
	if book.File == nil {
		return view, legacy.ErrCLRNullString
	}
	for i, file := range nativeAlbumSplitText(book.File, '|') {
		if len(file.Trim()) == 0 {
			continue
		}
		address, e := nativeAlbumFileURL(file)
		if e != nil {
			return view, e
		}
		download := f.link(frontend.MemberAlbumResizePath, "download-"+strconv.Itoa(i), "\u81ea\u5b9a\u4e49\u4e0b\u8f7d", url.Values{"id": {view.RecordID}, "lpage": {view.OriginalPage}, "path": {stringsTrimAlbumFilePath(address)}})
		image := frontend.MemberAlbumImage{URL: address, Alt: book.Title.String(), Download: &download}
		if len(body.Images) == 0 && owner {
			image.SetAvatar = &frontend.MemberAlbumConfirmation{Method: "get", ActionURL: f.path, Label: "\u8bbe\u4e3a\u5934\u50cf", HiddenFields: f.hidden([]string{"action", "siteid", "classid", "id", "sid"}, "addhead", "", nil)}
		}
		body.Images = append(body.Images, image)
	}
	if contentView.String() != "all" && sliced.TotalPage > 0 {
		body.ContentPager = nativeAlbumPager(*f, f.path, int64(sliced.TotalPage), 1, int64(sliced.CurrentPage), "vpage", url.Values{"id": {view.RecordID}, "lpage": {view.OriginalPage}})
	}
	adjacent, e := s.Store.ReadAlbumPreviousNext(ctx, f.scope, f.id)
	if e != nil {
		return view, e
	}
	for _, photo := range adjacent {
		body.PreviousNext = append(body.PreviousNext, f.link(f.path, "adjacent-"+nativeAlbumNumber(photo.ID), photo.Title.String(), url.Values{"id": {nativeAlbumNumber(photo.ID)}, "lpage": {view.OriginalPage}}))
	}
	query := auth.WAPMyAlbumQuery{PageSize: 5, PageIndex: 1, Where: legacy.TextFromString(" devid='" + view.SiteID + "' and ischeck=0 and bookid=" + view.RecordID), Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), TotalCount: 10, OrderType: 1, ReferenceTemplate: true}
	replies, e := s.Store.ListAlbumReplies(ctx, f.scope, query)
	if e != nil {
		return view, e
	}
	body.RepliesNull = replies == nil
	body.Replies, e = s.replyRows(ctx, *f, replies, 0, 0, true)
	if e != nil {
		return view, e
	}
	body.ReplyForm = nativeAlbumReplyForm(*f, "", true)
	more := f.link(frontend.MemberAlbumRepliesPath, "more-replies", "\u66f4\u591a\u8bc4\u8bba", url.Values{"id": {view.RecordID}, "lpage": {view.OriginalPage}})
	body.MoreReplies = &more
	body.OwnerLinks = []frontend.BookListLink{f.link(frontend.MemberAlbumOverviewPath, "album", "\u8fd4\u56de\u76f8\u518c", url.Values{"touserid": {view.Admission.TargetUserID}, "backurl": {view.BackURL}}), f.link(frontend.MemberAlbumListPath, "list", "\u8fd4\u56de\u76f8\u7247\u5217\u8868", url.Values{"touserid": {view.Admission.TargetUserID}, "smalltypeid": {nativeAlbumNumber(book.SmallType)}, "page": {view.OriginalPage}})}
	view.Detail = body
	if !reply {
		if e := s.visit(ctx, r, f, legacy.TextFromString("\u6d4f\u89c8:<a href=\""+f.link(f.path, "view", "view", url.Values{"id": {view.RecordID}}).URL+"\">"+book.Title.String()+"</a>")); e != nil {
			return view, e
		}
	}
	return view, nil
}

func stringsTrimAlbumFilePath(value string) string {
	if len(value) > 0 && value[0] == '/' {
		return value[1:]
	}
	return value
}
func nativeAlbumSplitText(value legacy.Text, separator uint16) []legacy.Text {
	out := []legacy.Text{}
	start := 0
	for i, unit := range value {
		if unit == separator {
			out = append(out, slices.Clone(value[start:i]))
			start = i + 1
		}
	}
	return append(out, slices.Clone(value[start:]))
}

const nativeAlbumDetailNextMarker = "<span id=\"KL_show_next_list\"></span>"

// Remove only the envelope just emitted by SliceNativeAlbumContent. Nested
// user comments and controls remain untrusted and must pass the content guard.
func nativeAlbumDetailDisplayBody(content legacy.Text, all bool) (legacy.Text, error) {
	if content == nil {
		return nil, legacy.ErrCLRNullString
	}
	if all {
		return slices.Clone(content), nil
	}
	marker := legacy.TextFromString(nativeAlbumDetailNextMarker)
	if len(content) < len(marker) || !slices.Equal(content[len(content)-len(marker):], marker) {
		return nil, auth.ErrNativeMemberAlbum
	}
	body := content[:len(content)-len(marker)]
	if len(body) == 0 {
		return legacy.Text{}, nil
	}
	start, end := legacy.TextFromString("<!--listS-->"), legacy.TextFromString("<!--listE-->")
	if len(body) < len(start)+len(end) || !slices.Equal(body[:len(start)], start) || !slices.Equal(body[len(body)-len(end):], end) {
		return nil, auth.ErrNativeMemberAlbum
	}
	return slices.Clone(body[len(start) : len(body)-len(end)]), nil
}
