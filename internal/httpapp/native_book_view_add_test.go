package httpapp

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// NOTRUN. No native server, browser, filesystem upload or DB is executed here.
func TestNativeBookViewAddRequestKeepsActionFormOnly(t *testing.T) {
	r := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?action=gomod", nil)
	values, files, cleanup, err := nativeBookViewAddRequest(r)
	defer cleanup()
	if err != nil || len(files) != 0 || values.Form.Get("action") != nil || values.Query.Get("action").String() != "gomod" {
		t.Fatal(err)
	}
}

func TestNativeBookViewAddSensitiveQueryAndShadowReject(t *testing.T) {
	for _, query := range []string{"needpw=x", "SECRET=x", "csrf=x", "book_content=x", "sid=x", "managerlvl=00"} {
		values, err := legacy.ParseRequestValues(query, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if err := nativeBookViewAddScalar(values); err == nil {
			t.Fatal(query)
		}
	}
	values, err := legacy.ParseRequestValues("siteid=1000", []byte("siteid=1000"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeBookViewAddScalar(values); err == nil {
		t.Fatal("query-first shadow accepted")
	}
}

func TestNativeBookViewAddMultipartRetainsOrderedFilesAndNotSecretsInURLs(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("action", "gomod"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("needpw", "fixture-only"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "second.txt"} {
		part, err := writer.CreateFormFile("book_file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://example.invalid/bbs/book_view_add.html", &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	values, files, cleanup, err := nativeBookViewAddRequest(r)
	defer cleanup()
	if err != nil || values.Form.Get("action").String() != "gomod" || len(files) != 2 || files[0].Filename != "first.txt" || files[1].Filename != "second.txt" || strings.Contains(r.URL.String(), "fixture-only") {
		t.Fatal(err)
	}
}

func TestNativeBookViewAddDuplicateScalarReject(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("action=gomod&book_title=x&BOOK_TITLE=y"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeBookViewAddScalar(values); err == nil {
		t.Fatal("duplicate scalar merged")
	}
}

func TestNativeBookViewAddOriginalSixToolsAndRealReturnContext(t *testing.T) {
	p := NativeBookViewAddPage{Context: frontend.PageContext{SiteID: "1000", ClassID: "12"}}
	tools, links := nativeBookViewAddLinks(p, "3")
	if len(tools) != 6 {
		t.Fatal("original tool group is incomplete", tools)
	}
	for i, key := range []string{"bet", "gift", "friends", "vote", "file", "ubb"} {
		if key == "ubb" {
			_, want, _, err := frontend.BookViewUBBLinks("1000", "12", "3")
			if err != nil || tools[i].Key != key || tools[i].URL != want || tools[i].PendingReason != "" {
				t.Fatal(tools[i], err)
			}
			continue
		}
		if tools[i].Key != key || tools[i].URL != "" || tools[i].PendingReason == "" {
			t.Fatal(tools[i])
		}
	}
	if len(links) != 2 {
		t.Fatal(links)
	}
	for i, link := range links {
		u, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			t.Fatal(err)
		}
		for key := range query {
			if strings.EqualFold(key, "sid") {
				t.Fatal("return navigation carried a SID query parameter", link)
			}
		}
		if len(query["siteid"]) != 1 || query.Get("siteid") != "1000" {
			t.Fatal("return navigation changed the selected site", link)
		}
		if i == 0 {
			if link.Key != "list" || u.Path != frontend.BookListPath || len(query) != 3 || len(query["classid"]) != 1 || query.Get("classid") != "12" || len(query["page"]) != 1 || query.Get("page") != "3" {
				t.Fatal("return navigation changed the selected forum/page", link)
			}
		} else if link.Key != "home" || u.Path != frontend.HomepagePath || len(query) != 2 || len(query["classid"]) != 1 || query.Get("classid") != "0" {
			t.Fatal("return navigation changed the selected homepage", link)
		}
	}
}

func TestNativeBookViewAddSourceFaceAndSubtypeProtocol(t *testing.T) {
	faces := nativeBookViewAddOptions("happy|sad_happy.gif|sad.gif", true)
	if len(faces) != 2 || faces[0].Value != "happy.gif" || faces[1].Label != "sad" {
		t.Fatal(faces)
	}
	types := nativeBookViewAddOptions("news|chat_ignored", false)
	if len(types) != 2 || types[1].Value != "chat" {
		t.Fatal(types)
	}
	if len(nativeBookViewAddOptions("unseparated", true)) != 0 {
		t.Fatal("source underscore fallback changed")
	}
}

func TestNativeBookViewAddShowHTMLPreservesOriginalFirstMatchReplacement(t *testing.T) {
	content := "[showhtml][a][/showhtml][showhtml][b][/showhtml]"
	want := "[showhtml]［b］[/showhtml][showhtml][b][/showhtml][next]"
	if got := nativeBookViewAddShowHTML(content); got != want {
		t.Fatal(got)
	}
	if got := nativeBookViewAddShowHTML("[/showhtml]plain"); got != "[/showhtml]plain" {
		t.Fatal(got)
	}
}

func TestNativeBookViewAddNoGuessedChallengeAndMissingServiceDoesNotRegister(t *testing.T) {
	if err := RegisterNativeOrdinaryPostRoutes(nil, nil); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal("missing dependencies admitted registrar", err)
	}
	if !nativeBookViewAddMentionPattern.MatchString("hello @member") || nativeBookViewAddMentionPattern.MatchString("no mentions") {
		t.Fatal("original mention boundary changed")
	}
}

type nativeBookViewAddTestIdentity struct {
	record auth.NativeMemberIdentityRecord
}

func (s nativeBookViewAddTestIdentity) LoadNativeMemberIdentity(context.Context, int64, int64) (*auth.NativeMemberIdentityRecord, error) {
	copy := s.record
	return &copy, nil
}

type nativeBookViewAddTestSource struct {
	page    NativeBookViewAddPage
	session *ASPNETSession
}

func (s *nativeBookViewAddTestSource) PrepareNativeBookViewAddPage(_ context.Context, _ *http.Request, _ legacy.RequestValues, session *ASPNETSession) (NativeBookViewAddPage, error) {
	s.session = session
	return s.page, nil
}

type nativeBookViewAddTestStore struct{ extras, classes, writes int }

func (s *nativeBookViewAddTestStore) ReadBookViewAddActorExtras(context.Context, auth.NativeBookViewAddPolicy) (repository.NativeBookViewAddActorExtras, error) {
	s.extras++
	return repository.NativeBookViewAddActorExtras{}, errors.New("unreached fixture storage")
}
func (s *nativeBookViewAddTestStore) ListBookViewAddClasses(context.Context, int64) ([]*auth.ClassInfo, error) {
	s.classes++
	return nil, errors.New("unreached fixture storage")
}
func (s *nativeBookViewAddTestStore) OpenBookViewAddWrite(context.Context, repository.NativeBookViewAddWrite) (*repository.NativeBookViewAddOperation, error) {
	s.writes++
	return nil, errors.New("unreached fixture storage")
}

func nativeBookViewAddHTTPFixture(t *testing.T, role string) (*NativeBookViewAddService, *nativeBookViewAddTestSource, *nativeBookViewAddTestStore) {
	t.Helper()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return now }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	digest, err := legacy.MD5Text(legacy.TextFromString("fixture-only"))
	if err != nil {
		t.Fatal(err)
	}
	token, err := legacy.EncodeSIDPayload("1000_8_42_unused_fixture-digest")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeBookViewAddTestIdentity{auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 42, ManagerLevel: legacy.TextFromString(role), Password: digest, SIDTimeOut: legacy.TextFromString("fixture-digest")}}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatal("fixture identity verifier", err)
	}
	source := &nativeBookViewAddTestSource{page: NativeBookViewAddPage{Access: NativeMemberLoginAllowed, Identity: identity.Member, Context: frontend.PageContext{SiteID: "1000", ClassID: "12", Lang: "0", SiteName: "fixture"}, Policy: auth.NativeBookViewAddPolicy{Site: &auth.SiteInfo{UserID: 1000, SiteID: 1000, Version: strings.Repeat("|", 67), SiteMoneyName: "coin"}, Class: &auth.ClassInfo{UserID: 1000, ClassID: 12, Name: "forum", SmallImg: strings.Repeat("|", 50), TypePath: "bbs/index.aspx"}, User: &auth.UserInfo{SiteID: 1000, UserID: 42, ManagerLevel: role, Password: digest.String(), SIDTimeOut: "fixture-digest", RegTime: now.Add(-time.Hour)}, Now: now}}}
	db := &nativeBookViewAddTestStore{}
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}
	return &NativeBookViewAddService{Pages: source, Store: db, Sessions: store, Cache: &auth.WAPCacheRuntime{}, Visits: &NativeMemberVisitExecutor{}, Matching: matching}, source, db
}

func TestNativeBookViewAddGETGomodHasNativeFormAndNoBusinessWrite(t *testing.T) {
	service, source, store := nativeBookViewAddHTTPFixture(t, "02")
	r := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?action=gomod&siteid=1000&classid=12&page=3", nil)
	result, err := service.LoadBookViewAddPage(context.Background(), r)
	if err != nil || result.Status != 200 || result.View.Outcome != frontend.BookViewAddForm || result.View.Form == nil || result.View.Form.Challenge != nil || store.extras != 0 || store.classes != 0 || store.writes != 0 {
		t.Fatal(result.View.Outcome, err)
	}
	form := result.View.Form
	if form.HiddenFields[0].Value != "gomod" || form.HiddenFields[3].Value != "" || form.HiddenFields[4].Value == "" || form.Page != "3" || form.Upload != nil || form.UploadPendingReason == "" {
		t.Fatal("native form protocol changed")
	}
	if _, ok := source.session.GetString("content"); ok {
		t.Fatal("GET changed duplicate content state")
	}
}

func TestNativeBookViewAddCSRFDenialNeverReachesSQL(t *testing.T) {
	service, _, store := nativeBookViewAddHTTPFixture(t, "02")
	body := "action=gomod&siteid=1000&classid=12&page=1&sid=&csrf=wrong&book_title=title&book_content=body"
	r := httptest.NewRequest("POST", "http://example.invalid/bbs/book_view_add.html", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result, err := service.SubmitBookViewAddPage(context.Background(), r)
	if err != nil || result.Status != 403 || result.View.Outcome != frontend.BookViewAddDenied || store.writes != 0 || store.extras != 0 {
		t.Fatal(result.View.Outcome, err)
	}
}

func TestNativeBookViewAddSecretFailureDoesNotEnterSessionOrEcho(t *testing.T) {
	service, source, store := nativeBookViewAddHTTPFixture(t, "00")
	parts := strings.Split(source.page.Policy.Site.Version, "|")
	parts[31] = "1"
	source.page.Policy.Site.Version = strings.Join(parts, "|")
	source.page.Policy.Class.TopicID = "answer-only"
	get := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12", nil)
	form, err := service.LoadBookViewAddPage(context.Background(), get)
	if err != nil {
		t.Fatal(err)
	}
	values := url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"12"}, "page": {"1"}, "sid": {""}, "csrf": {form.View.Form.HiddenFields[4].Value}, "needpw": {"fixture-only"}, "secret": {"wrong-answer-only"}, "book_title": {"title"}, "book_content": {"body"}, "viewtype": {"0"}}
	r := httptest.NewRequest("POST", "http://example.invalid/bbs/book_view_add.html", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: source.session.ID()})
	result, err := service.SubmitBookViewAddPage(context.Background(), r)
	if err != nil || result.Status != 400 || result.View.Outcome != frontend.BookViewAddInvalid || result.View.Form == nil || store.writes != 0 || store.extras != 0 {
		t.Fatal(result.View.Outcome, err)
	}
	for _, key := range []string{"needpw", "secret", "password", "content"} {
		if _, ok := source.session.GetString(key); ok {
			t.Fatal("secret or premature content entered Session")
		}
	}
	for _, field := range result.View.Form.HiddenFields {
		if strings.Contains(field.Value, "fixture-only") || strings.Contains(field.Value, "answer-only") {
			t.Fatal("private input entered hidden context")
		}
	}
	if result.RedirectURL != "" {
		t.Fatal("private error redirected")
	}
}
