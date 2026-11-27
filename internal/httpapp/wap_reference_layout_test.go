package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func referenceLayoutHTTP(t *testing.T, method, target, body string) *WAPHomepageHTTP {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	if method == "POST" {
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(v legacy.RequestValues, key legacy.Text) (legacy.Text, error) {
		return v.GetRequestValue(key.String(), legacy.InputFilter{}, false)
	}})
}

func TestWAPReferenceLayoutHTTPUsesSharedModelsIncludesAndDynamicChrome(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	f.WAPReferenceLayout = &wapReferenceLayoutRuntime{}
	rows := []*auth.WAPReferencePageModel{
		{Part: x("1"), Ver: x("2"), KeyClassID: x(""), KeyFunction: x("bbs;"), PageName: x(""), HTMLCode: x("<header>[classname]:[include]heading[/include]</header>"), TypeID: 7},
		{Part: x("3"), Ver: x("2"), KeyClassID: x(""), KeyFunction: x("bbs;"), PageName: x(""), HTMLCode: x("<footer>tail</footer>"), TypeID: 7},
		{Part: x("0"), Ver: x("2"), KeyClassID: x(""), KeyFunction: x(""), PageName: x("heading"), HTMLCode: x("database fragment"), TypeID: 7},
	}
	if err := f.WAPApplication.Set(x("PM1000"), rows); err != nil {
		t.Fatal(err)
	}
	h := referenceLayoutHTTP(t, "GET", "http://wap.site.test/bbs/book_view.aspx?siteid=1000&classid=873&id=568", "")
	h.options.PageURLIndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	s := auth.NewWAPHomepageState()
	s.SiteID, s.ClassID, s.Ver, s.Width = x("1000"), x("873"), x("2"), x("0")
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown, s.InOpen = x(""), x(""), x(""), x(""), x("1")
	s.VersionValues = make([]legacy.Text, 60)
	for i := range s.VersionValues {
		s.VersionValues[i] = x("")
	}
	s.Site, s.User = auth.NewWAPUserModel(), auth.NewWAPUserModel()
	site, user := s.Site.(*auth.WAPUserModel), s.User.(*auth.WAPUserModel)
	site.Version, site.SiteName, site.SiteVIP = x(strings.Repeat("|", 59)), x("Site"), x("1")
	site.Sex, site.Age, user.Sex, user.Age = 8, 99, 3, 40
	s.Class.Name = x("Board")
	beforeSite, beforeUser := *site, *user
	u := auth.WAPUserModelAccessors()
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: u, LookupCSS: func(legacy.Text, legacy.Text) (*auth.WAPCSSBuffer, error) {
		t.Fatal("custom header loaded default CSS")
		return nil, nil
	}}, Input: auth.WAPLoadInputSteps{Source: auth.WAPLoadSourceSteps{RequestValue: h.RequestValue}}, Completion: auth.WAPLoadCompletionSteps{Tail: auth.WAPLoadTailSteps{URL: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }}}}
	p, frame := f.bindReferenceLayout(context.Background(), s, h, base)
	if base.Completion.ReferenceLayout != nil || frame.prepared {
		t.Fatal("eager or shared binding")
	}
	if err := p.Completion.ReferenceLayout.Prepare(s); err != nil {
		t.Fatal(err)
	}
	if s.VersionValues[10].String() != "<header>Board:database fragment</header>" || s.VersionValues[11].String() != "<footer>tail</footer>" {
		t.Fatal(s.VersionValues)
	}
	counts, views := 0, 0
	tail := auth.WAPLoadTailSteps{
		UserText: u.UserText, UserNumber: u.UserNumber, ClassParent: func(v any) (int64, error) { return v.(*auth.WAPClassModel).ParentID, nil },
		URL: base.Completion.Tail.URL, RequestValue: h.RequestValue,
		Session: func() (*auth.WAPLoadTailSession, error) {
			return &auth.WAPLoadTailSession{Get: func(legacy.Text) (*auth.WAPLoadTailObject, error) { return nil, nil }}, nil
		},
		Request: func() (*auth.WAPLoadTailRequest, error) {
			return &auth.WAPLoadTailRequest{Cookies: h.request.Cookies}, nil
		},
		KillNone:   func() (legacy.Text, error) { return x("0"), nil },
		ClassCount: func() error { counts++; return nil }, CheckView: func() error { views++; return nil },
	}
	if err := p.Completion.ReferenceLayout.Tail(s, tail); err != nil {
		t.Fatal(err)
	}
	if counts != 1 || views != 1 || !frame.completed {
		t.Fatal(counts, views, frame)
	}
	if !reflect.DeepEqual(beforeSite, *site) || !reflect.DeepEqual(beforeUser, *user) {
		t.Fatal("profile properties changed")
	}
	chrome := f.bindReferenceBookChrome(context.Background(), s, p, frame)
	top, err := chrome.Page.Top(x("Title"), s.WML)
	if err != nil || !strings.Contains(top.String(), "Board:database fragment") || strings.Contains(top.String(), "<!DOCTYPE") {
		t.Fatal(top, err)
	}
	down, err := chrome.Page.Down(s.WML)
	if err != nil || !strings.Contains(down.String(), "<footer>tail</footer>") {
		t.Fatal(down, err)
	}
	rows[2].HTMLCode = x("changed fragment")
	got, err := f.referenceLayoutInclude(context.Background(), x("[include]heading[/include]"), x("2"), x("1000"), 7, s.WML)
	if err != nil || got.String() != "database fragment" {
		t.Fatal("include did not use absolute cache", got, err)
	}
}

func TestWAPReferenceLayoutCachePreservesUTF16CaseExpiryAndIsolation(t *testing.T) {
	r := &wapReferenceLayoutRuntime{}
	now := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	key, value := legacy.Text{'A', 0xd800}, legacy.Text{'x', 0xdfff}
	if err := r.insert(key, value, now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	value[0] = 'z'
	got, err := r.get(key, now)
	if err != nil || !slices.Equal(got.(legacy.Text), legacy.Text{'x', 0xdfff}) {
		t.Fatal(got, err)
	}
	got.(legacy.Text)[0] = 'q'
	if got, err := r.get(legacy.Text{'a', 0xd800}, now); err != nil || got != nil {
		t.Fatal("case alias", got, err)
	}
	if got, err := r.get(legacy.Text{'A', 0xfffd}, now); err != nil || got != nil {
		t.Fatal("surrogate alias", got, err)
	}
	if got, err := r.get(key, now.Add(5*time.Minute-time.Nanosecond)); err != nil || got.(legacy.Text)[0] != 'x' {
		t.Fatal(got, err)
	}
	if got, err := r.get(key, now.Add(5*time.Minute)); err != nil || got != nil {
		t.Fatal("expired", got, err)
	}
	if err := r.insert(key, nil, now); err == nil {
		t.Fatal("null cache value accepted")
	}
}

func TestWAPReferenceLayoutCollectionsRetainOrderRepeatedValuesAndFormChoice(t *testing.T) {
	h := referenceLayoutHTTP(t, "POST", "http://wap.site.test/bbs/book_view.aspx?A=q&b=2", "A=one&a=two&bare&B=&c=3")
	values, err := referenceLayoutCollection(h, "Form")
	if err != nil {
		t.Fatal(err)
	}
	keys, err := referenceLayoutAllKeys(values)
	if err != nil {
		t.Fatal(err)
	}
	want := []legacy.Text{legacy.TextFromString("A"), nil, legacy.TextFromString("B"), legacy.TextFromString("c")}
	if !reflect.DeepEqual(keys, want) || values.Get("A").String() != "one,two" {
		t.Fatal(keys, values)
	}
	query, err := referenceLayoutCollection(h, "QueryString")
	if err != nil || query.Get("A").String() != "q" {
		t.Fatal(query, err)
	}
	if _, err := referenceLayoutAllKeys(legacy.Values{{Name: legacy.Text{0xd800}}}); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
		t.Fatal(err)
	}
}

func TestWAPReferenceLayoutTransferPreservesSessionFormPathAndResponse(t *testing.T) {
	x := legacy.TextFromString
	h := referenceLayoutHTTP(t, "POST", "http://wap.site.test/bbs/source.aspx?old=1", "payload=keep")
	created := 0
	f := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { created++ })}
	s, emit, err := f.openReferenceLayoutSession(h, nil, true)
	if err != nil || !emit {
		t.Fatal(err, emit)
	}
	unlock := s.LockRequest()
	if err := h.Write(x("prefix")); err != nil {
		t.Fatal(err)
	}
	signal := newWAPReferenceLayoutTransfer(x("/bbs/book_re.aspx?KL_route=1&id=568"))
	unlock()
	var transfer *wapReferenceLayoutTransfer
	if !errors.As(signal, &transfer) {
		t.Fatal(signal)
	}
	err = executeReferenceLayoutTransfer(h, transfer.target, func(path string) error {
		if path != "/bbs/book_re.aspx" {
			t.Fatal(path)
		}
		target, emit, err := f.openReferenceLayoutSession(h, nil, true)
		if err != nil || emit || target != s || created != 1 {
			t.Fatal(err, emit, target == s, created)
		}
		release := target.LockRequest()
		defer release()
		values, err := h.Values()
		if err != nil || values.Form.Get("payload").String() != "keep" || values.Query.Get("old") != nil || values.Query.Get("KL_route").String() != "1" {
			t.Fatal(values, err)
		}
		pathValue, err := h.Path()
		if err != nil || pathValue.String() != "/bbs/source.aspx" || h.buffer.String() != "prefix" {
			t.Fatal(pathValue, err, h.buffer)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := executeReferenceLayoutTransfer(h, transfer.target, func(string) error { t.Fatal("cyclic transfer executed"); return nil }); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
		t.Fatal(err)
	}
	for _, bad := range []string{"https://other.test/bbs/book_view.aspx", "//other.test/bbs/book_view.aspx", "/bbs/missing.aspx", "/bbs/book_view.aspx#fragment"} {
		if err := newWAPReferenceLayoutTransfer(x(bad)); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
			t.Fatal(bad, err)
		}
	}
}

func TestWAPReferenceLayoutCallerTransferStopsSourceRenderAndUnlocksSession(t *testing.T) {
	x := legacy.TextFromString
	frame := referenceHTTPPrepared(t)
	f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
	h := referenceLayoutHTTP(t, "POST", "http://wap.site.test/bbs/book_view.aspx?siteid=1000&id=568", "message=body")
	signal := newWAPReferenceLayoutTransfer(x("/bbs/book_re.aspx?KL_route=1&id=568"))
	err := f.loadBookViewHTTPProfile(h, frame.Preparation.Page, frame, &wapBookViewHTTPHooks{
		Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			return signal
		},
		ReferenceRender: func(*auth.WAPBookViewState, render.WAPReferenceBookViewRenderSteps) (bool, error) {
			t.Fatal("source rendered after transfer")
			return false, nil
		},
	})
	if err != signal || h.ended || h.committed || h.referenceSession == nil {
		t.Fatal(err, h.ended, h.committed)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
	oldSession := h.referenceSession
	err = executeReferenceLayoutTransfer(h, x("/bbs/book_re.aspx?KL_route=1&id=568"), func(string) error {
		reply, err := auth.NewWAPReferenceBookReplyState(func(legacy.Text) (legacy.Text, error) { return x("0"), nil })
		if err != nil {
			return err
		}
		return f.loadBookReplyHTTPProfile(h, reply.Page, reply, &wapBookReplyHTTPHooks{
			Load: func(s *auth.WAPBookReplyState, _ auth.WAPHomepageSteps, _ auth.WAPBookReplyPageSteps) error {
				bookListLifecycleLocked(t, f.Sessions, true)
				if h.referenceSession != oldSession {
					t.Fatal("new Session on target")
				}
				s.Ver = x("2")
				return nil
			},
			ReferenceRender: func(_ *auth.WAPBookReplyState, p render.WAPReferenceBookReplyRenderSteps) (bool, error) {
				return false, p.Write(x("target"))
			},
		})
	})
	if err != nil || !h.ended || !h.committed || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 {
		t.Fatal(err, h.ended, h.committed, h.context.Writer.Header())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPReferenceLayoutModelsUsesOrderedSavedProviderOnMiss(t *testing.T) {
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolves := 0
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "kelinkWAP_Check" {
			t.Fatal(instance)
		}
		return &repository.WAPBLLConnection{CommandDB: db}, nil
	}}
	if err := f.WAPApplication.Set(x("PM1000"), nil); err != nil {
		t.Fatal(err)
	}
	query := "SELECT * FROM `wap_pagemodel` WHERE `siteid`=? AND `ishidden`=1 AND `issystem`=0 ORDER BY `rank` ASC"
	mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"id"})).RowsWillBeClosed()
	got, err := f.referenceLayoutModels(context.Background(), x("1000"))
	if err != nil || got != nil || resolves != 1 {
		t.Fatal(got, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
