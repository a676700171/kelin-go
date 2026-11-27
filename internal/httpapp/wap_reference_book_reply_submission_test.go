package httpapp

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceReplySubmissionActualSessionFormAndReplay(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, func() {})
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	action, object := x("bbs_reply_add"), x("568:1000:873")
	token, err := auth.GetWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session))
	if err != nil {
		t.Fatal(err)
	}
	requests, shows := 0, 0
	business := auth.WAPBookReplyAddSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) {
			requests++
			return nil, errors.New("controlled business failure")
		},
		ExceptionString: func(err error) (legacy.Text, error) { return x(err.Error()), nil },
		ErrorToString:   func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}
	run := func(method, form, query string) *auth.WAPBookReplyState {
		t.Helper()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "http://localhost/bbs/book_re.aspx?"+query, strings.NewReader(form))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		s := bookReplyHTTPState(t)
		s.ID, s.SiteID, s.ClassID = x("568"), x("1000"), x("873")
		s.Class = &auth.WAPClassModel{SmallImg: x("0|0|0|0")}
		s.Book = &auth.WAPBBSModel{ID: 568, BookClassID: 873}
		p := (LegacyFlow{}).bindReferenceBookReplySubmission(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), session, func(*auth.WAPBookReplyState) error { shows++; return nil }, business)
		if err := auth.LoadWAPReferenceBookReplySubmission(s, p); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := run("POST", "actiontoken="+token.String(), "actiontoken=wrong")
	fresh, err := auth.GetWAPReferenceActionToken(action, object, wapReferenceActionTokenSteps(session))
	if err != nil || fresh.String() == token.String() || len(fresh) != 32 || requests != 1 || shows != 0 || s.ERROR.String() != "controlled business failure" {
		t.Fatal(err, requests, shows, s.ERROR)
	}
	s = run("POST", "actiontoken="+token.String(), "actiontoken="+fresh.String())
	if requests != 1 || shows != 1 || s.ERROR.String() != "Invalid action request." {
		t.Fatal("stale Form fell back to Query or reached business", requests, shows, s.ERROR)
	}
	s = run("GET", "", "actiontoken="+fresh.String())
	if requests != 1 || shows != 2 || s.ERROR.String() != "Invalid action request." {
		t.Fatal("GET used token", requests, shows)
	}
	s = run("POST", "actiontoken=", "actiontoken="+fresh.String())
	if requests != 2 || shows != 2 || s.ERROR.String() != "controlled business failure" {
		t.Fatal("empty Form did not use Query", requests, shows, s.ERROR)
	}
}

func TestWAPReferenceReplySubmissionBindingLazyAndNonPOSTDoesNotReadBody(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_re.aspx", nil)
	c.Request.Body = referenceAjaxUnreadBody{t: t}
	s := bookReplyHTTPState(t)
	shows := 0
	p := (LegacyFlow{}).bindReferenceBookReplySubmission(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), nil, func(*auth.WAPBookReplyState) error { shows++; return nil }, auth.WAPBookReplyAddSteps{})
	if shows != 0 {
		t.Fatal("eager binding")
	}
	if err := auth.LoadWAPReferenceBookReplySubmission(s, p); err != nil || shows != 1 || s.ERROR.String() != "Invalid action request." {
		t.Fatal(err, shows, s.ERROR)
	}
}
