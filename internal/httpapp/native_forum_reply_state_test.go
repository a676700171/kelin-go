package httpapp

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func TestReplyNextFlashDirectedFailureIsScopedAndOneShot(t *testing.T) {
	s, p, f, _ := replyNextFixture(t)
	p.floor, p.replyID, p.toUser = 2, 3, 4
	f.target = &repository.NativeForumDetailReply{ID: 3, SiteID: 7, PostID: 10, ClassID: sql.NullInt64{Int64: 9, Valid: true}, AuthorID: sql.NullInt64{Int64: 4, Valid: true}}
	replyNextFormSet(t, &p, "content", "failed content")
	replyNextFormSet(t, &p, "secret", "must not persist")
	replyNextFormSet(t, &p, "sendmsg2", "1")
	if err := nativeReplyFlashSave(p, NativeForumReplyWriteResult{Code: "WAITING", Message: "wait"}); err != nil {
		t.Fatal(err)
	}
	flash, err := nativeReplyFlashLoad(p)
	if err != nil || flash == nil || flash.Content != "failed content" || flash.Floor != 2 || flash.ReplyID != 3 || flash.ToUserID != 4 || !flash.SendMessage2 {
		t.Fatal(flash, err)
	}
	stored, _ := p.session.GetString(nativeReplyFlashKey(p))
	if strings.Contains(stored, "must not persist") {
		t.Fatal("stored secret")
	}
	if err := s.verifyDirectedTarget(context.Background(), &p); err != nil {
		t.Fatal(err)
	}
	f.target.AuthorID.Int64 = 5
	if err := s.verifyDirectedTarget(context.Background(), &p); err == nil {
		t.Fatal("accepted rebound directed actor")
	}
	p.backURL += "&title=different"
	other, err := nativeReplyFlashLoad(p)
	if err != nil || other != nil {
		t.Fatal("blocked a legitimate independent context", other, err)
	}
	if err := nativeReplyFlashSave(p, NativeForumReplyWriteResult{Code: "MAX", Message: "other context"}); err != nil {
		t.Fatal(err)
	}
	if err := nativeReplyFlashConsume(p); err != nil {
		t.Fatal(err)
	}
	p.backURL = strings.TrimSuffix(p.backURL, "&title=different")
	flash, err = nativeReplyFlashLoad(p)
	if err != nil || flash == nil || flash.Code != "WAITING" {
		t.Fatal("overwrote independent context", flash, err)
	}
	if err := nativeReplyFlashConsume(p); err != nil {
		t.Fatal(err)
	}
	flash, err = nativeReplyFlashLoad(p)
	if err != nil || flash != nil {
		t.Fatal(flash, err)
	}
}
func TestReplyNextFlashSuccessDoesNotCarryRejectedContent(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	if err := nativeReplyFlashSave(p, NativeForumReplyWriteResult{Code: "OK", Message: "done", ContinueURL: p.detailURL, RefreshSeconds: 4}); err != nil {
		t.Fatal(err)
	}
	flash, err := nativeReplyFlashLoad(p)
	if err != nil || flash == nil || flash.Content != "" || flash.RefreshSeconds != 4 || flash.ContinueURL != p.detailURL {
		t.Fatal(flash, err)
	}
}
func TestReplyNextFlashMalformedAndCrossActorRejected(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	if !p.session.SetString(nativeReplyFlashKey(p), "{") {
		t.Fatal("session write")
	}
	if _, err := nativeReplyFlashLoad(p); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	if err := nativeReplyFlashSave(p, NativeForumReplyWriteResult{Code: "NULL"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := p.session.GetString(nativeReplyFlashKey(p))
	raw = strings.Replace(raw, `"UserIDText":"8"`, `"UserIDText":"9"`, 1)
	p.session.SetString(nativeReplyFlashKey(p), raw)
	if _, err := nativeReplyFlashLoad(p); err == nil {
		t.Fatal("accepted cross actor")
	}
}
func TestReplyNextCacheClonesProfileAndSeparatesFilter(t *testing.T) {
	app := &auth.WAPApplicationState{}
	cache := NewNativeForumReplyCache(app)
	q := repository.NativeForumReplyQuery{SiteID: 7, ClassID: 9, PostID: 10, Page: 1, Size: 10, Descending: true}
	page := repository.NativeForumReplyPage{Page: 1, Size: 10, Rows: []repository.NativeForumReplyRecord{{Profile: &auth.UserInfo{SiteID: 7, UserID: 8, IDName: "rank"}}}, Pinned: []bool{true}}
	if err := cache.add(app, q, page); err != nil {
		t.Fatal(err)
	}
	page.Rows[0].Profile.IDName = "external mutation"
	page.Pinned[0] = false
	got, ok, err := cache.get(app, q)
	if err != nil || !ok || got.Rows[0].Profile.IDName != "rank" || !got.Pinned[0] {
		t.Fatal(got, ok, err)
	}
	got.Rows[0].Profile.IDName = "returned mutation"
	got, _, _ = cache.get(app, q)
	if got.Rows[0].Profile.IDName != "rank" {
		t.Fatal(got)
	}
	author := int64(8)
	q.AuthorID = &author
	if _, ok, err := cache.get(app, q); err != nil || ok {
		t.Fatal(ok, err)
	}
	if _, _, err := cache.get(&auth.WAPApplicationState{}, q); err == nil {
		t.Fatal("accepted other Application")
	}
	if err := cache.clear(app, nativeReplyCachePrefix(7, 10)); err != nil {
		t.Fatal(err)
	}
	q.AuthorID = nil
	if _, ok, _ := cache.get(app, q); ok {
		t.Fatal("did not evict original substring")
	}
}
func TestReplyNextBodyGETNeverReadsAndPOSTIsBoundedURLEncoded(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://localhost/bbs/book_re.html", strings.NewReader("content=never"))
	body, err := nativeReplyBody(r)
	if err != nil || body != nil {
		t.Fatal(body, err)
	}
	for _, media := range []string{"application/json", "application/x-www-form-urlencoded;charset=gb2312"} {
		r = httptest.NewRequest(http.MethodPost, "http://localhost/bbs/book_re.html", strings.NewReader("content=a"))
		r.Header.Set("Content-Type", media)
		if _, err := nativeReplyBody(r); err == nil {
			t.Fatal(media)
		}
	}
	r = httptest.NewRequest(http.MethodPost, "http://localhost/bbs/book_re.html", strings.NewReader(strings.Repeat("a", (4<<20)+1)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := nativeReplyBody(r); err == nil {
		t.Fatal("accepted oversized POST")
	}
}
func TestReplyNextMoneyNameUsesOriginalEmptyOnlyLanguageFallback(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	p.page.envelope.Site.SiteMoneyName = ""
	for _, test := range []struct{ lang, want string }{{"0", "\u79ef\u5206"}, {"1", "\u7a4d\u5206"}, {"2", "Integral"}} {
		p.page.context.Lang = test.lang
		name, err := nativeReplyMoneyName(p)
		if err != nil || name != test.want {
			t.Fatal(name, err)
		}
	}
	p.page.envelope.Site.SiteMoneyName = "gold|coin"
	name, err := nativeReplyMoneyName(p)
	if err != nil || name != "gold|coin" {
		t.Fatal(name, err)
	}
}
func TestReplyNextSuccessHasOriginalHTMLFourSecondRefresh(t *testing.T) {
	_, p, _, _ := replyNextFixture(t)
	result, err := nativeReplySuccess(p, NativeForumReplyWriteResult{Code: "OK", Message: "done", ContinueURL: p.detailURL, RefreshSeconds: 4})
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.BookViewReady || result.View.Success == nil || result.View.Success.RefreshSeconds != 4 {
		t.Fatal(result, err)
	}
	task, err := nativeReplySuccess(p, NativeForumReplyWriteResult{Code: "OK", TaskCompleted: true, Message: "task"})
	if err != nil || task.View.Success == nil || task.View.Success.Kind != frontend.BookRepliesActionReward || task.View.Success.RefreshSeconds != 0 || task.View.ListPresentation != frontend.BookRepliesListHidden {
		t.Fatal(task, err)
	}
	if _, err := nativeReplySuccess(p, NativeForumReplyWriteResult{Code: "OK", TaskCompleted: true, Message: "task", ContinueURL: p.detailURL, RefreshSeconds: 4}); err == nil {
		t.Fatal("silently treated terminal Action2 as timed ordinary success")
	}
}
func TestReplyNextAnonymousAuthorNeverLinksToUnsupportedZeroProfile(t *testing.T) {
	guest := nativeReplyProfileLink("7", "0", true)
	if guest.URL != "" || guest.PendingReason == "" {
		t.Fatal(guest)
	}
	member := nativeReplyProfileLink("7", "8", true)
	if member.URL != "/bbs/userinfo.html?siteid=7&touserid=8" || member.PendingReason != "" {
		t.Fatal(member)
	}
	missing := nativeReplyProfileLink("7", "8", false)
	if missing.URL != "" || missing.PendingReason == "" {
		t.Fatal(missing)
	}
}
func TestReplyNextAnonymousDirectedDisplaySeamRejectsBeforeAnyPrefix(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.floor, p.replyID, p.toUser = 2, 3, 0
	token, err := nativeReplyToken(p, true)
	if err != nil {
		t.Fatal(err)
	}
	replyNextFormSet(t, &p, "csrf", token)
	_, err = s.write(context.Background(), r, &p)
	if err == nil || p.progress.SessionContentWritten || len(f.log) != 0 {
		t.Fatal(f.log, p.progress, err)
	}
}
func TestReplyNextMissingMentionDoesNotInsertUnrenderableZeroProfile(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	replyNextFormSet(t, &p, "content", "@missing")
	_, err := s.write(context.Background(), r, &p)
	if err == nil || !p.progress.SessionContentWritten || !p.progress.RetryForbidden || f.model != nil || len(f.messages) != 0 {
		t.Fatal(f.log, p.progress, err)
	}
}
func TestReplyNextUninstalledQuickResponseSeamDoesNotStartCommonOrWrite(t *testing.T) {
	s, _, f, _ := replyNextFixture(t)
	r := httptest.NewRequest(http.MethodPost, "http://localhost/bbs/view.html", strings.NewReader("action=add&content=never"))
	result, err := s.SubmitBookViewPage(context.Background(), r)
	if err == nil || result.Status != 0 || len(f.log) != 0 {
		t.Fatal(result, f.log, err)
	}
}
func TestReplyNextSignedFloorDisplaySeamRejectsBeforeAnyPrefix(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.floor, p.replyID, p.toUser = -1, 3, 4
	if err := s.verifyDirectedTarget(context.Background(), &p); err == nil || len(f.log) != 0 {
		t.Fatal(f.log, err)
	}
	token, err := nativeReplyToken(p, true)
	if err != nil {
		t.Fatal(err)
	}
	replyNextFormSet(t, &p, "csrf", token)
	_, err = s.write(context.Background(), r, &p)
	if err == nil || p.progress.SessionContentWritten || len(f.log) != 0 {
		t.Fatal(f.log, p.progress, err)
	}
}
func TestReplyNextRawNumericMentionDoesNotInsertUnrenderableProfile(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	f.mentions = map[string][2]string{"0008": {"0008", "member"}}
	replyNextFormSet(t, &p, "content", "@0008")
	_, err := s.write(context.Background(), r, &p)
	if err == nil || !p.progress.SessionContentWritten || !p.progress.RetryForbidden || f.model != nil || len(f.messages) != 0 {
		t.Fatal(f.log, p.progress, err)
	}
}
