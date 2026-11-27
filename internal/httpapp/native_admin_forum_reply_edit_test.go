package httpapp

import (
 "context"
 "database/sql"
 "errors"
 "net/http"
 "net/url"
 "reflect"
 "testing"

 "github.com/gin-gonic/gin"
 "kelin-go/internal/legacy"
 "kelin-go/internal/repository"
)

type nativeAdminForumReplyEditFixture struct {
 snapshot *repository.NativeAdminForumReplyEditSnapshot
 scope repository.NativeAdminForumReplyEditScope
 savedContent string
 events []string
 saveError error
 callback func()
}

func (f *nativeAdminForumReplyEditFixture) Read(_ context.Context, scope repository.NativeAdminForumReplyEditScope) (*repository.NativeAdminForumReplyEditSnapshot, error) {
 f.events = append(f.events, "read")
 f.scope = scope
 return f.snapshot, nil
}

func (f *nativeAdminForumReplyEditFixture) Save(ctx context.Context, scope repository.NativeAdminForumReplyEditScope, before *repository.NativeAdminForumReplyEditSnapshot, content string, revalidate func(context.Context) error) (repository.NativeAdminForumReplyEditSaveResult, error) {
 f.events = append(f.events, "save")
 f.savedContent = content
 if scope != f.scope { panic("changed selected reply scope") }
 if f.callback != nil { f.callback() }
 if err := revalidate(ctx); err != nil { return repository.NativeAdminForumReplyEditSaveResult{}, err }
 if f.saveError != nil { return repository.NativeAdminForumReplyEditSaveResult{}, f.saveError }
 if before == nil { return repository.NativeAdminForumReplyEditSaveResult{}, errors.New("blank original model") }
 after := *before
 after.Cells[6] = sql.NullString{String: content, Valid: true}
 device, _ := before.Column("devid")
 return repository.NativeAdminForumReplyEditSaveResult{Attempted: true, Confirmed: true, Matched: 1, Before: before, After: &after, ScopeWarning: scope.Role != "00" && device.String != "7"}, nil
}

func nativeAdminForumReplyEditHTTPFixture() *repository.NativeAdminForumReplyEditSnapshot {
 out := &repository.NativeAdminForumReplyEditSnapshot{}
 for i, value := range []string{"71", "other-site", "8", "nickname", "9", "101", "stored &lt;text&gt;", "2026-11-20 12:00:00", "0", "0", "2", "0", "0", "0"} { out.Cells[i] = sql.NullString{String: value, Valid: true} }
 return out
}

func TestNativeAdminForumReplyEditGETAllFourRolesGlobalIDPlainTextarea(t *testing.T) {
 for _, role := range []string{"00", "01", "03", "04"} {
  t.Run(role, func(t *testing.T) {
   reads, _, _, _, session := nativeAdminReadsTestFixture(t, role)
   fixture := &nativeAdminForumReplyEditFixture{snapshot: nativeAdminForumReplyEditHTTPFixture()}
   service, err := NewNativeAdminForumReplyEditService(reads, fixture, func(view NativeAdminForumReplyEditPresentation) (string, error) {
    if view.BookID != "71" || view.Content != "stored &lt;text&gt;" || view.ReturnURL != "/bbs/guestlist.html?classid=9" || !view.Found || view.Token == "" || view.Saved || view.ScopeWarning != "" { t.Fatal(view) }
    return "plain original editor", nil
   })
   if err != nil { t.Fatal(err) }
   response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, nativeAdminForumReplyEditRoute+"?bookid=71&classid=9", session.ID(), nil))
   if err != nil || response.Status != 200 || fixture.scope.ReplyID != 71 || fixture.scope.Role != role || !reflect.DeepEqual(fixture.events, []string{"read"}) { t.Fatal(response, err, fixture.scope) }
  })
 }
}

func TestNativeAdminForumReplyEditSaveKeepsWarningContinuationAndRawPostedTextarea(t *testing.T) {
 reads, _, _, _, session := nativeAdminReadsTestFixture(t, "04")
 fixture := &nativeAdminForumReplyEditFixture{snapshot: nativeAdminForumReplyEditHTTPFixture()}
 var last NativeAdminForumReplyEditPresentation
 service, err := NewNativeAdminForumReplyEditService(reads, fixture, func(view NativeAdminForumReplyEditPresentation) (string, error) { last = view; return "plain original editor", nil })
 if err != nil { t.Fatal(err) }
 path := nativeAdminForumReplyEditRoute+"?bookid=71&classid=9"
 if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil { t.Fatal(err) }
 oldToken := last.Token
 fixture.events = nil
 form := url.Values{"action": {"save"}, "csrf": {oldToken}, "FreeTextBox1": {"<new>$\r\n"}}
 response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
 if err != nil || response.Status != 200 || !last.Saved || last.ScopeWarning != "\u4f60\u6ca1\u6709\u6743\u9650\uff01" || last.Message != "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01" || last.Content != "<new>$\r\n" || last.Token == oldToken || fixture.savedContent != "&lt;new&gt;$[br]" || !reflect.DeepEqual(fixture.events, []string{"read", "save"}) { t.Fatal(response, err, last, fixture.savedContent, fixture.events) }
 fixture.events = nil
 response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form))
 if err != nil || response.Status != 403 || len(fixture.events) != 0 { t.Fatal("replay reached write", response, err, fixture.events) }
}

func TestNativeAdminForumReplyEditReturnOnlyRedirectsOriginalGuestlistNoMutation(t *testing.T) {
 reads, _, _, _, session := nativeAdminReadsTestFixture(t, "03")
 fixture := &nativeAdminForumReplyEditFixture{snapshot: nativeAdminForumReplyEditHTTPFixture()}
 var token string
 service, err := NewNativeAdminForumReplyEditService(reads, fixture, func(view NativeAdminForumReplyEditPresentation) (string, error) { token = view.Token; return "editor", nil })
 if err != nil { t.Fatal(err) }
 path := nativeAdminForumReplyEditRoute+"?bookid=71&classid=9"
 if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil { t.Fatal(err) }
 fixture.events = nil
 response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"action": {"return"}, "csrf": {token}}))
 if err != nil || response.Status != 302 || response.Header.Get("Location") != "/bbs/guestlist.html?classid=9" || len(fixture.events) != 0 { t.Fatal(response, err, fixture.events) }
}

func TestNativeAdminForumReplyEditMissingIDKeepsEmptyFormButCannotFakeSave(t *testing.T) {
 reads, _, _, _, session := nativeAdminReadsTestFixture(t, "01")
 fixture := &nativeAdminForumReplyEditFixture{}
 var last NativeAdminForumReplyEditPresentation
 service, err := NewNativeAdminForumReplyEditService(reads, fixture, func(view NativeAdminForumReplyEditPresentation) (string, error) { last = view; return "editor", nil })
 if err != nil { t.Fatal(err) }
 path := nativeAdminForumReplyEditRoute+"?bookid=71&classid=9"
 response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil))
 if err != nil || response.Status != 200 || last.Found || last.Content != "" { t.Fatal(response, err, last) }
 response, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"action": {"save"}, "csrf": {last.Token}, "FreeTextBox1": {"new"}}))
 if err != nil || response.Status != 404 || last.Saved || last.Message == "" || fixture.savedContent != "" { t.Fatal(response, err, last) }
}

func TestNativeAdminForumReplyEditSQLFailureAndIdentityDriftNeverReportSaved(t *testing.T) {
 reads, _, _, accounts, session := nativeAdminReadsTestFixture(t, "04")
 fixture := &nativeAdminForumReplyEditFixture{snapshot: nativeAdminForumReplyEditHTTPFixture(), saveError: errors.New("SQL failed")}
 var last NativeAdminForumReplyEditPresentation
 service, err := NewNativeAdminForumReplyEditService(reads, fixture, func(view NativeAdminForumReplyEditPresentation) (string, error) { last = view; return "editor", nil })
 if err != nil { t.Fatal(err) }
 path := nativeAdminForumReplyEditRoute+"?bookid=71&classid=9"
 if _, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil { t.Fatal(err) }
 response, err := service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"action": {"save"}, "csrf": {last.Token}, "FreeTextBox1": {"new"}}))
 if err != nil || response.Status != 503 || last.Saved { t.Fatal(response, err, last) }
 fixture.callback = func() { accounts.account.Profile.ManagerLevel = "02" }
 _, err = service.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"action": {"save"}, "csrf": {last.Token}, "FreeTextBox1": {"new"}}))
 if !errors.Is(err, repository.ErrNativeAdminForumReplyEditConflict) { t.Fatal(err) }
}

func TestNativeAdminForumReplyEditInputPreservesQueryReplyAndRejectsPostedReplacement(t *testing.T) {
 values, err := legacy.ParseRequestValues("bookid=71&classid=9", []byte("action=save&bookid=101&FreeTextBox1=new&csrf=x"), "utf-8")
 if err != nil { t.Fatal(err) }
 if _, _, _, _, err := nativeAdminForumReplyEditInputs(values, http.MethodPost); err == nil { t.Fatal("posted parent book overrides reply ID") }
 values, err = legacy.ParseRequestValues("classid=9", nil, "utf-8")
 if err != nil { t.Fatal(err) }
 book, class, _, id, err := nativeAdminForumReplyEditInputs(values, http.MethodGet)
 if err != nil || book != "" || class != "9" || id != 0 { t.Fatal(book, class, id, err) }
}

func TestNativeAdminForumReplyEditRegistrarIsNativeDedicatedGETPOSTNoAlias(t *testing.T) {
 reads, _, _, _, _ := nativeAdminReadsTestFixture(t, "01")
 service, err := NewNativeAdminForumReplyEditService(reads, &nativeAdminForumReplyEditFixture{}, func(NativeAdminForumReplyEditPresentation) (string, error) { return "editor", nil })
 if err != nil { t.Fatal(err) }
 router := gin.New()
 if err := service.RegisterNativeRoutes(router); err != nil { t.Fatal(err) }
 if len(router.Routes()) != 2 { t.Fatal(router.Routes()) }
 for _, route := range router.Routes() { if route.Path != nativeAdminForumReplyEditRoute || route.Method != "GET" && route.Method != "POST" { t.Fatal(route) } }
 if err := service.RegisterNativeRoutes(router); err == nil { t.Fatal("double registration") }
}
