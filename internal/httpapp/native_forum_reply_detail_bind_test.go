package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeForumRepliesFinalDetailBindingKeepsOneContextAndRealReturn(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	r := httptest.NewRequest(http.MethodGet, "http://localhost/bbs/view.html?siteid=7&classid=9&id=10&lpage=3&return="+url.QueryEscape(p.backURL), nil)
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	view := &frontend.BookViewView{PageContext: p.page.context, Outcome: frontend.BookViewReady, ID: "10"}
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err != nil {
		t.Fatal(err)
	}
	if len(store.log) != 0 || len(view.ReplyTools) != 2 || view.ReplyForm != nil || view.ReplyPendingReason != "" || view.QuickReply == nil || view.QuickReply.Purpose != frontend.BookViewQuickReplySubmit {
		t.Fatal("extra lifecycle or missing original quick capability", view, store.log)
	}
	target, err := url.Parse(view.ReplyTools[0].URL)
	if err != nil || target.Path != frontend.BookRepliesPath || target.Query().Get("return") != p.backURL || target.Query().Get("lpage") != "3" {
		t.Fatal(target, err)
	}
	s.RoutesInstalled = false
	if err := s.BindForumDetailReplies(context.Background(), r, values, p.session, p.page, p.post, view); err == nil {
		t.Fatal("uninstalled reply route advertised")
	}
}

func TestNativeForumRepliesFinalQuickPreparationHasOriginalNativeFormWithoutSecondRead(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	r := httptest.NewRequest(http.MethodGet, "http://localhost/bbs/view.html?siteid=7&classid=9&id=10&lpage=3&return="+url.QueryEscape(p.backURL), nil)
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	view := &frontend.BookViewView{PageContext: p.page.context, ID: "10"}
	form, err := s.PrepareQuickBookRepliesForm(context.Background(), r, values, p.session, p.page, p.post, view)
	if err != nil || form == nil || form.ActionURL != frontend.BookRepliesPath || form.Hidden["lpage"] != "3" || form.Hidden["csrf"] == "" || len(form.FaceOptions) != 1 || len(store.log) != 0 {
		t.Fatal(form, err, store.log)
	}
	view.ID = "99"
	if _, err := s.PrepareQuickBookRepliesForm(context.Background(), r, values, p.session, p.page, p.post, view); err == nil {
		t.Fatal("accepted rebound post")
	}
}
