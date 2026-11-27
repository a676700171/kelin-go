package httpapp

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceActionTokenValidateAndResetRealSessionRequest(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	steps := wapReferenceActionTokenSteps(session)
	action, object := x("bbs_reply_add"), x("568:1000:873")
	if !session.SetText(auth.WAPReferenceActionTokenKey(action, object).String(), x("abcdef00000000000000000123456789")) {
		t.Fatal("session fixture not stored")
	}
	token, err := auth.GetWAPReferenceActionToken(action, object, steps)
	if err != nil {
		t.Fatal(err)
	}
	request := func(form, query string) auth.WAPReferenceActionTokenRequestSteps {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "http://localhost/bbs/book_re.aspx?"+query, strings.NewReader(form))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return wapReferenceActionTokenRequest(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
	}
	for _, tc := range []struct {
		form, query string
		valid       bool
	}{
		{"actiontoken=" + token.String(), "actiontoken=wrong", true},
		{"actiontoken=", "actiontoken=" + token.String(), true},
		{"", "actiontoken=" + token.String(), true},
		{"actiontoken=" + token.String() + "&actiontoken=" + token.String(), "", false},
		{"actiontoken=" + strings.ToUpper(token.String()), "", false},
	} {
		if got, err := auth.IsValidWAPReferenceActionToken(action, object, steps, request(tc.form, tc.query)); err != nil || got != tc.valid {
			t.Fatal(got, err, tc.valid)
		}
	}
	if err := auth.ResetWAPReferenceActionToken(action, object, steps); err != nil {
		t.Fatal(err)
	}
	fresh, err := auth.GetWAPReferenceActionToken(action, object, steps)
	if err != nil || len(fresh) != 32 || slices.Equal(token, fresh) {
		t.Fatal(fresh, err)
	}
	if got, err := auth.IsValidWAPReferenceActionToken(action, object, steps, request("actiontoken="+token.String(), "")); got || err != nil {
		t.Fatal("stale token admitted", got, err)
	}
	if got, err := auth.IsValidWAPReferenceActionToken(action, object, steps, request("actiontoken="+fresh.String(), "")); !got || err != nil {
		t.Fatal(got, err)
	}
}

func TestWAPReferenceActionTokenNilSessionValueIsOriginalNull(t *testing.T) {
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	x := legacy.TextFromString
	action, object := x("bbs_reply_add"), x("568:1000:873")
	key := auth.WAPReferenceActionTokenKey(action, object).String()
	if !session.SetText(key, nil) {
		t.Fatal("nil Session fixture not saved")
	}
	reads := 0
	request := auth.WAPReferenceActionTokenRequestSteps{Form: func(legacy.Text) (legacy.Text, error) { reads++; return nil, nil }, Query: func(legacy.Text) (legacy.Text, error) { reads++; return x("candidate"), nil }}
	steps := wapReferenceActionTokenSteps(session)
	if valid, err := auth.IsValidWAPReferenceActionToken(action, object, steps, request); valid || err != nil || reads != 2 {
		t.Fatal(valid, err, reads)
	}
	token, err := auth.GetWAPReferenceActionToken(action, object, steps)
	if err != nil || len(token) != 32 {
		t.Fatal("null Session did not regenerate", err)
	}
	stored, found := session.GetText(key)
	if !found || !slices.Equal(stored, token) {
		t.Fatal("replacement not stored")
	}
}
