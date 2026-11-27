package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// The detail reader passes its existing resolved page and session. This binder
// does not open a second request, resolve the page or execute another Visit.
type NativeForumDetailReplyBinder interface {
	BindForumDetailReplies(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession, nativeMemberResolvedPage, repository.NativeForumDetailPost, *frontend.BookViewView) error
}

func (s *NativeForumReplyService) detailPage(r *http.Request, values legacy.RequestValues, session *ASPNETSession, page nativeMemberResolvedPage, post repository.NativeForumDetailPost, view *frontend.BookViewView) (nativeReplyPage, error) {
	if s == nil || !s.RoutesInstalled || r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Path != frontend.BookViewPath || session == nil || view == nil || page.envelope.Site == nil || page.class == nil ||
		post.SiteID != page.envelope.Site.SiteID || post.ClassID != page.class.ClassID || view.ID != strconv.FormatInt(post.ID, 10) || view.SiteID != page.context.SiteID || view.ClassID != page.context.ClassID {
		return nativeReplyPage{}, auth.ErrNativeForumReply
	}
	p := nativeReplyPage{page: page, values: values, session: session, post: post, progress: &NativeForumReplyError{Stage: "same detail reply binding"}, replyText: "0", replyIDText: "0", toUserText: "0",
		query: repository.NativeForumReplyQuery{SiteID: post.SiteID, ClassID: post.ClassID, PostID: post.ID, Page: 1, Size: 10, Descending: true}}
	lpage, err := p.read("lpage")
	if err != nil {
		return p, err
	}
	back, err := nativeForumDetailBack(r, page, post.ClassID, nativeForumNumber(lpage, 1, 1000))
	if err != nil {
		return p, err
	}
	back.SID = ""
	p.backURL, err = back.URL()
	if err != nil {
		return p, err
	}
	p.detailURL = frontend.BookViewPath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "id": {view.ID}, "lpage": {strconv.FormatInt(back.Page, 10)}, "return": {p.backURL}}.Encode()
	role := "02"
	if page.user != nil {
		role = page.user.ManagerLevel
	}
	p.policy, err = auth.NativeForumReplyPolicyFrom(*page.envelope.Site, *page.class, nativeForumDetailUserText(page), role)
	if err != nil {
		return p, err
	}
	if err := s.bindSecretPolicy(&p, role); err != nil {
		return p, err
	}
	return p, nil
}

func (s *NativeForumReplyService) BindForumDetailReplies(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession, page nativeMemberResolvedPage, post repository.NativeForumDetailPost, view *frontend.BookViewView) error {
	if ctx == nil {
		return auth.ErrNativeForumReply
	}
	p, err := s.detailPage(r, values, session, page, post, view)
	if err != nil {
		return err
	}
	view.ReplyTools = []frontend.BookListLink{{Key: "reply-more", Label: "\u66f4\u591a\u56de\u5e16(" + strconv.FormatInt(post.Replies.Int64, 10) + ")", URL: nativeReplyReadURL(p, nil)},
		{Key: "reply-author", Label: "\u53ea\u770b\u697c\u4e3b\u56de\u590d", URL: nativeReplyReadURL(p, url.Values{"mainuserid": {post.AuthorID.String}})}}
	// Reuse the one admitted detail context; do not prepare another request or
	// derive the original list context a second time just to bind its form.
	return s.bindPreparedQuickReply(ctx, p, view)
}

// Complete backend quick preparation for the frontend's smallest successor:
// native Book_Re form, real class hint/face/notification/slot47 and bound token.
// The additive QuickReply ABI uses this same preparation, not BookViewForm.
func (s *NativeForumReplyService) PrepareQuickBookRepliesForm(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession, page nativeMemberResolvedPage, post repository.NativeForumDetailPost, view *frontend.BookViewView) (*frontend.BookRepliesForm, error) {
	if ctx == nil {
		return nil, auth.ErrNativeForumReply
	}
	p, err := s.detailPage(r, values, session, page, post, view)
	if err != nil {
		return nil, err
	}
	return s.prepareQuickReplyForm(ctx, p)
}

func (s *NativeForumReplyService) prepareQuickReplyForm(ctx context.Context, p nativeReplyPage) (*frontend.BookRepliesForm, error) {
	if s == nil || !s.RoutesInstalled || ctx == nil {
		return nil, auth.ErrNativeForumReply
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.form(ctx, p, false)
}

func (s *NativeForumReplyService) bindPreparedQuickReply(ctx context.Context, p nativeReplyPage, view *frontend.BookViewView) error {
	if view == nil || view.Outcome != frontend.BookViewReady {
		return auth.ErrNativeForumReply
	}
	form, err := s.prepareQuickReplyForm(ctx, p)
	if err != nil {
		return err
	}
	candidate := *view
	candidate.ReplyForm, candidate.QuickReply = nil, nil
	candidate.ReplyPendingReason = "\u5f53\u524d\u5e16\u5b50\u6216\u8eab\u4efd\u4e0d\u5141\u8bb8\u56de\u590d"
	if form != nil {
		candidate.ReplyPendingReason = ""
		candidate.QuickReply = &frontend.BookViewQuickReply{
			Purpose:          frontend.BookViewQuickReplySubmit,
			OriginalQueryURL: p.backURL,
			Form:             form,
		}
		if err := frontend.ValidateBookViewQuickReply(candidate.QuickReply, candidate); err != nil {
			return err
		}
	}
	view.ReplyForm, view.QuickReply, view.ReplyPendingReason = candidate.ReplyForm, candidate.QuickReply, candidate.ReplyPendingReason
	return nil
}
