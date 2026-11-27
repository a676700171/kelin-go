package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func bookRepliesSubmitFixture() BookRepliesView {
	view := bookRepliesTemplateFixture()
	view.SID, view.ReplyPendingReason = "admitted-member-sid", ""
	view.ReplyForm = &BookRepliesForm{
		ActionURL: BookRepliesPath, Title: "Publish reply", SubmitLabel: "Quick reply", ContentLabel: "Content",
		Content: "Rejected <reply> & text", Message: "Producer validation failure", SecretLabel: "Column secret",
		FaceLabel: "Face", Face: "smile", FaceOptions: []BookRepliesFaceOption{{Value: "smile", Label: "Smile", ImageURL: "/bbs/face/smile", InsertText: "/Smile "}},
		SendMessageLabel: "Notify author", SendMessage: true,
		Hidden: map[string]string{"action": "add", "id": view.PostID, "siteid": view.SiteID, "lpage": "3", "classid": view.ClassID,
			"reply": "0", "replyid": "", "touserid": "", "sid": view.SID, "csrf": "real-service-token"},
	}
	return view
}

type bookRepliesSubmitStub struct {
	result         BookRepliesResult
	err            error
	loads, submits int
}

func (s *bookRepliesSubmitStub) LoadBookRepliesPage(context.Context, *http.Request) (BookRepliesResult, error) {
	s.loads++
	return s.result, s.err
}

func (s *bookRepliesSubmitStub) SubmitBookRepliesPage(context.Context, *http.Request) (BookRepliesResult, error) {
	s.submits++
	return s.result, s.err
}

func TestNativeBookRepliesSubmitOptionalRouteDispatch(t *testing.T) {
	s := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesSubmitFixture()}}
	f, err := NewBookRepliesFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, BookRepliesPath+"?action=add", strings.NewReader("action=add&content=fixture")))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="book-replies-form"`) {
			t.Fatal("native form dispatch failed", w.Code)
		}
	}
	if s.loads != 1 || s.submits != 1 {
		t.Fatal("GET action wrote or POST called read service", s.loads, s.submits)
	}
}

func TestNativeBookRepliesSubmitAtomicRouteCollision(t *testing.T) {
	f, _ := NewBookRepliesFrontend(&bookRepliesSubmitStub{})
	r := gin.New()
	r.POST(BookRepliesPath, func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(r); err == nil {
		t.Fatal("POST collision accepted")
	}
	for _, route := range r.Routes() {
		if route.Method == http.MethodGet {
			t.Fatal("failed native registration leaked read or asset routes")
		}
	}
}

func TestNativeBookRepliesSubmitDeadFormRejected(t *testing.T) {
	s := &bookRepliesRouteStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesSubmitFixture(), SetCookies: []string{"probe=1; Path=/"}}}
	f, _ := NewBookRepliesFrontend(s)
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookRepliesPath, nil))
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "book-replies-form") {
		t.Fatal("read-only service exposed an active dead form")
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookRepliesPath, nil))
	if w.Code != http.StatusNotFound || s.calls != 1 {
		t.Fatal("unimplemented POST invoked read service")
	}
}

func TestBookRepliesSubmitOriginalFormControlsAndRedisplay(t *testing.T) {
	view := bookRepliesSubmitFixture()
	view.ReplyForm.Hidden["reply"], view.ReplyForm.Hidden["replyid"], view.ReplyForm.Hidden["touserid"] = "2", "205", "42"
	view.ReplyForm.ReplyLabel, view.ReplyForm.SendMessage2Label, view.ReplyForm.SendMessage2 = "Reply floor 2", "Notify floor 2", true
	output := renderBookRepliesTemplateFixture(t, view)
	start := strings.Index(output, `id="book-replies-form"`)
	if start < 0 {
		t.Fatal("original form missing")
	}
	end := strings.Index(output[start:], "</form>")
	if end < 0 {
		t.Fatal("original form missing")
	}
	form := output[start : start+end]
	position := -1
	for _, name := range []string{"content", "secret", "action", "id", "siteid", "lpage", "classid", "reply", "replyid", "touserid", "sid", "csrf", "face", "sendmsg", "sendmsg2", "g"} {
		needle := `name="` + name + `"`
		next := strings.Index(form, needle)
		if next <= position || strings.Count(form, needle) != 1 {
			t.Fatal("original controls missing, duplicated or reordered", name)
		}
		position = next
	}
	for _, expected := range []string{`method="post"`, `value="add"`, `value="admitted-member-sid"`, `value="real-service-token"`, `name="secret" value=""`, `Rejected &lt;reply&gt; &amp; text`, `type="hidden" name="face" value="smile"`, `data-face-insert="/Smile "`, `src="/bbs/face/smile"`, `name="sendmsg2" value="1" checked`} {
		if !strings.Contains(form, expected) {
			t.Fatal("producer redisplay or original field lost", expected)
		}
	}
	view = bookRepliesSubmitFixture()
	view.ReplyForm.SecretLabel = ""
	output = renderBookRepliesTemplateFixture(t, view)
	if strings.Contains(output, `name="secret"`) || strings.Contains(output, `name="sendmsg2"`) || !strings.Contains(output, `data-replies-slot="records"`) {
		t.Fatal("conditional controls or original GET records changed")
	}
}

func TestBookRepliesSubmitDirectedGetTargetRemainsReadOnly(t *testing.T) {
	view := bookRepliesSubmitFixture()
	target := view.TopToolbar[3].URL + "&reply=-2&replyid=205&touserid=42"
	if !bookRepliesReadMatchesView(target, view) {
		t.Fatal("original directed read target rejected")
	}
	for _, bad := range []string{target + "&action=add", target + "&sid=private", target + "&csrf=private", target + "&replyid=206", strings.Replace(target, "reply=-2", "reply=-02", 1)} {
		if bookRepliesReadMatchesView(bad, view) {
			t.Fatal("directed read admitted write, identity leak or duplicate state")
		}
	}
	view.ReplyForm.Hidden["reply"] = "-2"
	view.ReplyForm.ReplyLabel, view.ReplyForm.SendMessage2Label = "Reply floor -2", "Notify floor -2"
	if err := ValidateBookRepliesView(view); err != nil {
		t.Fatal("signed producer floor was rewritten", err)
	}
}

func TestBookRepliesSubmitFormValidationAtomic(t *testing.T) {
	changes := map[string]func(*BookRepliesView){
		"missing csrf":           func(v *BookRepliesView) { delete(v.ReplyForm.Hidden, "csrf") },
		"empty csrf":             func(v *BookRepliesView) { v.ReplyForm.Hidden["csrf"] = "" },
		"wrong action":           func(v *BookRepliesView) { v.ReplyForm.Hidden["action"] = "class" },
		"wrong sid":              func(v *BookRepliesView) { v.ReplyForm.Hidden["sid"] = "other" },
		"no identity":            func(v *BookRepliesView) { v.SID, v.ReplyForm.Hidden["sid"] = "", "" },
		"wrong original page":    func(v *BookRepliesView) { v.ReplyForm.Hidden["lpage"] = "1" },
		"wrong post":             func(v *BookRepliesView) { v.ReplyForm.Hidden["id"] = "102" },
		"wrong site":             func(v *BookRepliesView) { v.ReplyForm.Hidden["siteid"] = "1001" },
		"control shadow":         func(v *BookRepliesView) { v.ReplyForm.Hidden["sendmsg2"] = "1" },
		"secret reflection":      func(v *BookRepliesView) { v.ReplyForm.Hidden["secret"] = "private" },
		"mixed case identity":    func(v *BookRepliesView) { v.ReplyForm.Hidden["SID"] = v.SID },
		"missing original reply": func(v *BookRepliesView) { delete(v.ReplyForm.Hidden, "reply") },
		"legacy target":          func(v *BookRepliesView) { v.ReplyForm.ActionURL = "/bbs/book_re.aspx" },
		"query shadow":           func(v *BookRepliesView) { v.ReplyForm.ActionURL += "?content=secret" },
		"query duplicate":        func(v *BookRepliesView) { v.ReplyForm.ActionURL += "?id=101&id=101" },
		"unknown face":           func(v *BookRepliesView) { v.ReplyForm.Face = "unknown" },
		"duplicate face": func(v *BookRepliesView) {
			v.ReplyForm.FaceOptions = append(v.ReplyForm.FaceOptions, v.ReplyForm.FaceOptions[0])
			v.ReplyForm.FaceOptions[len(v.ReplyForm.FaceOptions)-1].InsertText = "/not-the-original-name "
		},
		"directed controls missing": func(v *BookRepliesView) { v.ReplyForm.Hidden["reply"] = "2" },
		"undirected notify":         func(v *BookRepliesView) { v.ReplyForm.SendMessage2 = true },
		"pending plus form":         func(v *BookRepliesView) { v.ReplyPendingReason = "pending" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesSubmitFixture()
			change(&view)
			var output bytes.Buffer
			if err := RenderBookReplies(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("invalid form accepted or partially rendered")
			}
		})
	}
}

func TestBookRepliesSubmitFormDeniedAndDeepClone(t *testing.T) {
	view := bookRepliesSubmitFixture()
	copy := CloneBookRepliesView(view)
	copy.ReplyForm.Hidden["csrf"] = "changed"
	copy.ReplyForm.FaceOptions[0].Label = "changed"
	if view.ReplyForm.Hidden["csrf"] != "real-service-token" || view.ReplyForm.FaceOptions[0].Label != "Smile" {
		t.Fatal("form clone aliases producer state")
	}
	for _, outcome := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewPending, BookViewNotFound} {
		v := CloneBookRepliesView(view)
		v.Outcome, v.Message = outcome, "Public denial"
		v.ReplyForm.Hidden["secret"] = "poison"
		output := renderBookRepliesTemplateFixture(t, v)
		for _, forbidden := range []string{"book-replies-form", "real-service-token", "admitted-member-sid", "poison", "Rejected"} {
			if strings.Contains(output, forbidden) {
				t.Fatal("non-ready page leaked private form", outcome, forbidden)
			}
		}
	}
}

func TestNativeBookRepliesSubmitResultAtomicity(t *testing.T) {
	for _, name := range []string{"success redirect", "dirty redirect", "bad cookie", "service error", "status mismatch"} {
		t.Run(name, func(t *testing.T) {
			s := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusSeeOther, RedirectURL: "/bbs/book_re.html?siteid=1000&id=101", SetCookies: []string{"fixture=1; Path=/"}}}
			switch name {
			case "dirty redirect":
				s.result.View.ReplyForm = bookRepliesSubmitFixture().ReplyForm
			case "bad cookie":
				s.result.SetCookies = append(s.result.SetCookies, "not-a-cookie")
			case "service error":
				s.err = errors.New("private write failure")
			case "status mismatch":
				s.result.RedirectURL = ""
				s.result.Status = http.StatusCreated
				s.result.View = bookRepliesSubmitFixture()
			}
			f, _ := NewBookRepliesFrontend(s)
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookRepliesPath, nil))
			if s.loads != 0 || s.submits != 1 {
				t.Fatal("POST dispatched outside submit capability")
			}
			if name == "success redirect" {
				if w.Code != http.StatusSeeOther || w.Header().Get("Location") != s.result.RedirectURL {
					t.Fatal("producer original return lost")
				}
			} else if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" || w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
				t.Fatal("failed result leaked partial output")
			}
		})
	}
}
