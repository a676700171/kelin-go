package httpapp

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

// Source nonce belongs to the already resolved request. This leaf neither
// generates another value nor reads query r/go, SID, role or Session tokens.
func nativeMemberGuestbookConsumeNonce(view *NativeMemberGuestbookView, source string) error {
	if view == nil {
		return auth.ErrNativeMemberGuestbook
	}
	view.SourceNonce = ""
	view.SourceNoncePending = true
	view.ContentPostFieldName = "content"
	view.PagerInputName = "page"
	view.ContentInputName = "content"
	if view.Version == "1" {
		view.ContentInputName = ""
	}
	if view.Pager != nil {
		view.Pager.SourceNonce = ""
	}
	if source == "" {
		return nil
	}
	number, err := strconv.Atoi(source)
	if err != nil || number < 5000 || number >= 99999 || strconv.Itoa(number) != source {
		return auth.ErrNativeMemberGuestbook
	}
	view.SourceNonce = source
	view.SourceNoncePending = false
	if view.Version == "1" {
		view.ContentInputName = "con" + source + "tent"
	}
	if view.Pager != nil {
		view.Pager.SourceNonce = source
	}
	return nil
}

func (s NativeMemberGuestbookService) nativeMemberGuestbookNonceControls(f nativeProfileViewFrame, view *NativeMemberGuestbookView) {
	if view.Pager != nil {
		view.Pager.SourceNonce = view.SourceNonce
	}
	presenter := NativeMemberUserInfoPresenter{Routes: s.Routes}
	makeLink := func(key, label, path, order string) frontend.BookListLink {
		if view.SourceNoncePending {
			return frontend.BookListLink{Key: key, Label: label, PendingReason: "original page nonce provider is not bound"}
		}
		args := map[string]string{"action": "class", "page": strconv.FormatInt(view.CurrentPage, 10), "touserid": view.TargetUserIDText, "ot": order, "go": view.SourceNonce}
		link := presenter.link(f.page.context, key, path, args)
		link.Label = label
		return link
	}
	newest := func() frontend.BookListLink {
		return makeLink("newest", "\u6309\u6700\u65b0\u56de\u590d", NativeMemberGuestbookPath, "0")
	}
	earliest := func() frontend.BookListLink {
		return makeLink("earliest", "\u6309\u6700\u65e9\u56de\u590d", NativeMemberGuestbookPath, "1")
	}
	if view.Version == "1" {
		if view.Order == "1" {
			view.OrderActions = []frontend.BookListLink{newest()}
		} else {
			view.OrderActions = []frontend.BookListLink{earliest()}
		}
	} else {
		view.OrderActions = []frontend.BookListLink{newest(), earliest()}
	}
	view.FacePicker = makeLink("face", "\u8868\u60c5", "/bbs/userguessbook_pic.html", view.Order)
	// Reply/delete URLs and seven-argument TOP/bottom pager URLs do NOT use
	// go in the latest ASPX/WapTool. Carry context, never append a fake field.
}
