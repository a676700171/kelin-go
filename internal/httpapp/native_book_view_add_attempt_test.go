package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These are Session/CAS and service-stop fixtures, not SQL publication receipts.
func nativeBookViewAddAttemptFixture(t *testing.T, title string, bounty bool) (*ASPNETSession, *nativeBookViewAddAttemptState) {
	t.Helper()
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()) }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil || !session.SetString(nativeBookViewAddCSRF, strings.Repeat("a", 64)) {
		t.Fatal(err)
	}
	attempt, err := nativeBookViewAddReserveAttempt(session, strings.Repeat("a", 64), title, bounty)
	if err != nil {
		t.Fatal(err)
	}
	return session, attempt
}

func nativeBookViewAddAttemptReturned(id int64, logs int) (repository.NativeBookViewAddWriteProgress, frontend.BookViewAddResult) {
	p := NativeBookViewAddPage{Context: frontend.PageContext{SiteID: "1000", ClassID: "12", Lang: "0", SiteName: "fixture"}}
	tools, links := nativeBookViewAddLinks(p, "1")
	text := strconv.FormatInt(id, 10)
	progress := repository.NativeBookViewAddWriteProgress{Attempted: true, PostID: id, MainConfirmed: true, RewardConfirmed: true, BankLogsConfirmed: logs}
	result := frontend.BookViewAddResult{Status: 200, View: frontend.BookViewAddView{PageContext: p.Context, Outcome: frontend.BookViewAddCreated, Message: "fixture returned", Tools: tools, ReturnLinks: links,
		Receipt: &frontend.BookViewAddReceipt{PostID: text, Message: "fixture returned", Continue: frontend.BookListLink{Key: "post", Label: "post", URL: frontend.BookViewPath + "?siteid=1000&classid=12&id=" + text}}}}
	return progress, result
}

func TestNativeBookViewAddAttemptReservationConsumesOnlyOneIntent(t *testing.T) {
	session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
	token, _ := session.GetString(nativeBookViewAddCSRF)
	current, _ := session.GetString(nativeBookViewAddAttempt)
	if len(token) != 64 || token == attempt.token || token != attempt.nextToken || current != attempt.token {
		t.Fatal("intent was not atomically consumed")
	}
	if _, ok := session.GetString("content"); ok {
		t.Fatal("reservation moved original content before the directory")
	}
	if _, err := nativeBookViewAddReserveAttempt(session, attempt.token, "replay", false); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal(err)
	}
	if _, err := nativeBookViewAddReserveAttempt(session, attempt.nextToken, "second", false); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal("uncertain attempt was replaced", err)
	}
}

func TestNativeBookViewAddAttemptConfirmedDispositionPreservesOriginalContentAndSession(t *testing.T) {
	session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
	entry := session.entry
	if !session.SetString("content", "first") || !session.SetString("SID1", "incoming-fixture") {
		t.Fatal("fixture session")
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := frontend.ValidateBookViewAddView(result.View); err != nil {
		t.Fatal(err)
	}
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); err != nil {
		t.Fatal(err)
	}
	if _, ok := session.GetString(nativeBookViewAddAttempt); ok {
		t.Fatal("confirmed reservation retained")
	}
	content, _ := session.GetString("content")
	sid, _ := session.GetString("SID1")
	token, _ := session.GetString(nativeBookViewAddCSRF)
	if content != "first" || sid != "incoming-fixture" || token != attempt.nextToken || session.entry != entry {
		t.Fatal("disposition cleared original or unrelated state")
	}
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal("disposition replay admitted", err)
	}
}

func TestNativeBookViewAddAttemptSameSessionNewTitleCanReserveSecondAttempt(t *testing.T) {
	session, first := nativeBookViewAddAttemptFixture(t, "first", false)
	if !session.SetString("content", "first") {
		t.Fatal("fixture content")
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := nativeBookViewAddConfirmAttempt(first, progress, result); err != nil {
		t.Fatal(err)
	}
	second, err := nativeBookViewAddReserveAttempt(session, first.nextToken, "second", true)
	if err != nil || second == nil || second.token == first.token || second.nextToken == first.nextToken {
		t.Fatal("new Session intent was left permanently pending", err)
	}
	if !session.SetString("content", "second") {
		t.Fatal("fixture content")
	}
	progress, result = nativeBookViewAddAttemptReturned(42, 2)
	if err := nativeBookViewAddConfirmAttempt(second, progress, result); err != nil {
		t.Fatal(err)
	}
	content, _ := session.GetString("content")
	if content != "second" || session.entry != first.session.entry {
		t.Fatal("second intent replaced the Session")
	}
}

func TestNativeBookViewAddAttemptOriginalSameTitleStillRepeat(t *testing.T) {
	service, source, _ := nativeBookViewAddHTTPFixture(t, "02")
	_ = service
	session, attempt := nativeBookViewAddAttemptFixture(t, "same title", false)
	if !session.SetString("content", "same title") {
		t.Fatal("fixture content")
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); err != nil {
		t.Fatal(err)
	}
	previous, _ := session.GetString("content")
	prepared, err := auth.PrepareNativeBookViewAdd(source.page.Policy, auth.NativeBookViewAddInput{Title: "same title", Content: "body", ViewType: "0"}, previous, nil)
	if err != nil || prepared.Code != "REPEAT" {
		t.Fatal("original duplicate-title rule was reset", prepared.Code, err)
	}
}

func TestNativeBookViewAddAttemptUncertainProgressRetainsReservation(t *testing.T) {
	cases := []struct {
		name   string
		change func(*repository.NativeBookViewAddWriteProgress)
	}{
		{"not-attempted", func(p *repository.NativeBookViewAddWriteProgress) { p.Attempted = false }},
		{"unknown-id", func(p *repository.NativeBookViewAddWriteProgress) { p.PostID = 0 }},
		{"unconfirmed-main", func(p *repository.NativeBookViewAddWriteProgress) { p.MainConfirmed = false }},
		{"unconfirmed-reward", func(p *repository.NativeBookViewAddWriteProgress) { p.RewardConfirmed = false }},
		{"missing-log", func(p *repository.NativeBookViewAddWriteProgress) { p.BankLogsConfirmed = 0 }},
		{"unexpected-attachment", func(p *repository.NativeBookViewAddWriteProgress) { p.AttachmentsConfirmed = 1 }},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
			if !session.SetString("content", "first") {
				t.Fatal("fixture content")
			}
			progress, result := nativeBookViewAddAttemptReturned(41, 1)
			item.change(&progress)
			if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
				t.Fatal(err)
			}
			current, _ := session.GetString(nativeBookViewAddAttempt)
			if current != attempt.token {
				t.Fatal("uncertain prefix cleared")
			}
		})
	}
}

func TestNativeBookViewAddAttemptBountyBankLogConfirmationRequired(t *testing.T) {
	session, attempt := nativeBookViewAddAttemptFixture(t, "first", true)
	if !session.SetString("content", "first") {
		t.Fatal("fixture content")
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal("missing bounty log admitted", err)
	}
	progress.BankLogsConfirmed = 2
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); err != nil {
		t.Fatal(err)
	}
}

func TestNativeBookViewAddAttemptDirtyOrUnmatchedReceiptCannotDispose(t *testing.T) {
	cases := []struct {
		name   string
		change func(*frontend.BookViewAddResult)
	}{
		{"denied-status", func(r *frontend.BookViewAddResult) { r.Status = 503 }},
		{"not-created", func(r *frontend.BookViewAddResult) { r.View.Outcome = frontend.BookViewAddPending }},
		{"missing-receipt", func(r *frontend.BookViewAddResult) { r.View.Receipt = nil }},
		{"different-id", func(r *frontend.BookViewAddResult) { r.View.Receipt.PostID = "42" }},
		{"dirty-form", func(r *frontend.BookViewAddResult) { r.View.Form = &frontend.BookViewAddFormData{} }},
		{"redirect", func(r *frontend.BookViewAddResult) { r.RedirectURL = "/bbs/view.html" }},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
			if !session.SetString("content", "first") {
				t.Fatal("fixture content")
			}
			progress, result := nativeBookViewAddAttemptReturned(41, 1)
			item.change(&result)
			if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
				t.Fatal(err)
			}
			if current, _ := session.GetString(nativeBookViewAddAttempt); current != attempt.token {
				t.Fatal("unmatched receipt cleared reservation")
			}
		})
	}
}

func TestNativeBookViewAddAttemptCASProtectsAttemptCSRFAndTitle(t *testing.T) {
	for _, key := range []string{nativeBookViewAddAttempt, nativeBookViewAddCSRF, "content"} {
		t.Run(key, func(t *testing.T) {
			session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
			if !session.SetString("content", "first") || !session.SetString(key, "changed-fixture") {
				t.Fatal("fixture mutation")
			}
			progress, result := nativeBookViewAddAttemptReturned(41, 1)
			if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
				t.Fatal("mismatched state cleared", err)
			}
			if value, _ := session.GetString(key); value != "changed-fixture" {
				t.Fatal("CAS changed unrelated/newer state")
			}
		})
	}
}

func TestNativeBookViewAddAttemptOldIncarnationCannotDisposeOrReserve(t *testing.T) {
	for _, expiry := range []bool{false, true} {
		t.Run(strconv.FormatBool(expiry), func(t *testing.T) {
			session, attempt := nativeBookViewAddAttemptFixture(t, "first", false)
			if !session.SetString("content", "first") {
				t.Fatal("fixture content")
			}
			if expiry {
				session.store.now = func() time.Time { return time.Date(2026, 11, 17, 14, 0, 0, 0, legacy.Shanghai()) }
			} else if !session.Abandon() {
				t.Fatal("fixture abandon")
			}
			id := session.ID()
			fresh, _, err := session.store.Open(&id)
			if err != nil || fresh.entry == session.entry {
				t.Fatal("fixture incarnation", err)
			}
			if !fresh.SetString(nativeBookViewAddCSRF, attempt.token) || !fresh.SetString(nativeBookViewAddAttempt, attempt.token) || !fresh.SetString("content", "first") {
				t.Fatal("fixture new incarnation")
			}
			progress, result := nativeBookViewAddAttemptReturned(41, 1)
			if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
				t.Fatal("old incarnation cleared fresh attempt", err)
			}
			if _, err := nativeBookViewAddReserveAttempt(session, attempt.token, "second", false); !errors.Is(err, auth.ErrNativeBookViewAddPending) {
				t.Fatal("old incarnation reserved fresh attempt", err)
			}
			if value, _ := fresh.GetString(nativeBookViewAddAttempt); value != attempt.token {
				t.Fatal("new incarnation changed")
			}
		})
	}
}

func TestNativeBookViewAddAttemptConcurrentReservationConsumesOneToken(t *testing.T) {
	session, initial := nativeBookViewAddAttemptFixture(t, "initial", false)
	if !session.SetString("content", "initial") {
		t.Fatal("fixture content")
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := nativeBookViewAddConfirmAttempt(initial, progress, result); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := nativeBookViewAddReserveAttempt(session, initial.nextToken, "second", false)
			results <- err
		}()
	}
	group.Wait()
	close(results)
	passed := 0
	for err := range results {
		if err == nil {
			passed++
		} else if !errors.Is(err, auth.ErrNativeBookViewAddPending) {
			t.Fatal(err)
		}
	}
	if passed != 1 {
		t.Fatal("same intent was consumed more than once", passed)
	}
}

func nativeBookViewAddAttemptPOST(session *ASPNETSession, token string) *http.Request {
	values := url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"12"}, "page": {"1"}, "sid": {""}, "csrf": {token}, "book_title": {"second"}, "book_content": {"body"}, "viewtype": {"0"}}
	r := httptest.NewRequest("POST", "http://example.invalid/bbs/book_view_add.html", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	return r
}

func TestNativeBookViewAddAttemptServiceOldTokenDeniedBeforeStore(t *testing.T) {
	service, source, store := nativeBookViewAddHTTPFixture(t, "02")
	get := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12", nil)
	form, err := service.LoadBookViewAddPage(context.Background(), get)
	if err != nil {
		t.Fatal(err)
	}
	old := form.View.Form.HiddenFields[4].Value
	attempt, err := nativeBookViewAddReserveAttempt(source.session, old, "first", false)
	if err != nil || !source.session.SetString("content", "first") {
		t.Fatal(err)
	}
	progress, result := nativeBookViewAddAttemptReturned(41, 1)
	if err := nativeBookViewAddConfirmAttempt(attempt, progress, result); err != nil {
		t.Fatal(err)
	}
	result, err = service.SubmitBookViewAddPage(context.Background(), nativeBookViewAddAttemptPOST(source.session, old))
	if err != nil || result.Status != 403 || result.View.Outcome != frontend.BookViewAddDenied || store.writes != 0 {
		t.Fatal("old POST replay reached store", err)
	}
	if content, _ := source.session.GetString("content"); content != "first" {
		t.Fatal("replay reset original title")
	}
}

func TestNativeBookViewAddAttemptServiceGETAndPendingPOSTNeverClearUnknownAttempt(t *testing.T) {
	service, source, store := nativeBookViewAddHTTPFixture(t, "02")
	get := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12", nil)
	form, err := service.LoadBookViewAddPage(context.Background(), get)
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := nativeBookViewAddReserveAttempt(source.session, form.View.Form.HiddenFields[4].Value, "first", false)
	if err != nil || !source.session.SetString("content", "first") {
		t.Fatal(err)
	}
	get = httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12", nil)
	get.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: source.session.ID()})
	form, err = service.LoadBookViewAddPage(context.Background(), get)
	if err != nil || form.View.Form.HiddenFields[4].Value != attempt.nextToken {
		t.Fatal("GET reset consumed intent", err)
	}
	result, err := service.SubmitBookViewAddPage(context.Background(), nativeBookViewAddAttemptPOST(source.session, attempt.nextToken))
	if err != nil || result.Status != 503 || result.View.Outcome != frontend.BookViewAddPending || store.writes != 0 {
		t.Fatal("unknown prefix reached store", err)
	}
	if current, _ := source.session.GetString(nativeBookViewAddAttempt); current != attempt.token {
		t.Fatal("GET/POST cleared unknown prefix")
	}
}
