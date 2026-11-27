package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkModifyPreflightFixture struct {
	store   *ASPNETSessionStore
	session *ASPNETSession
	frame   *auth.WAPLoadBodyState
	form    url.Values
	now     *time.Time
}

func newLinkModifyPreflightFixture(t *testing.T) linkModifyPreflightFixture {
	t.Helper()
	now := time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	created := 0
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { created++; return strings.Repeat(string(rune('a'+created-1)), 24), nil })
	if err != nil {
		t.Fatal("session fixture unavailable")
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal("session fixture Open failed")
	}
	frame := linkModifyNativeFrame()
	unlock := session.LockRequest()
	token, err := nativeWAPLinkModifyToken(session, frame, 73, true)
	unlock()
	if err != nil {
		t.Fatal("fixture issuance failed")
	}
	form, err := url.ParseQuery(linkModifyNativeForm(token))
	if err != nil {
		t.Fatal("fixture form failed")
	}
	return linkModifyPreflightFixture{store: store, session: session, frame: frame, form: form, now: &now}
}

// Call the production Open+LockRequest adapter, not the helper in isolation.
// The counter spy is inside the lifecycle load callback, which must remain
// unreachable for rejected writes. It does not stand in for a real SQL counter.
func runLinkModifyPreflightHTTP(t *testing.T, f linkModifyPreflightFixture, cookie *string) (error, int, int, int) {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, nativeWAPLinkModifyPath, strings.NewReader(f.form.Encode()))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		c.Request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: *cookie})
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	loads, counters, draws := 0, 0, 0
	stop := errors.New("intentional stop after admitted preflight")
	flow := LegacyFlow{Sessions: f.store}
	s := auth.NewWAPLinkModifyState(legacy.TextFromString("fixture"))
	err := flow.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(auth.WAPHomepageSteps) error {
		loads++
		if h.referenceSession == nil || h.referenceSession.entry.request.TryLock() {
			if h.referenceSession != nil {
				h.referenceSession.entry.request.Unlock()
			}
			t.Fatal("lifecycle callback entered outside acquired session request lock")
		}
		counterSpy := func() { counters++ }
		counterSpy()
		return stop
	}, func(auth.WAPHomepageSteps) (bool, error) { draws++; return false, nil })
	return err, loads, counters, draws
}

func TestNativeWAPLinkModifyPreflightRejectsBeforeLifecycle(t *testing.T) {
	for _, kind := range []string{"bad-token", "malformed-shape", "wrong-site", "wrong-class", "wrong-record", "wrong-sid", "request-userid", "missing-cookie", "other-session", "expired-session", "replaced-session-entry", "reissued-record", "missing-issuance", "stale-proof", "changed-session-member"} {
		t.Run(kind, func(t *testing.T) {
			f := newLinkModifyPreflightFixture(t)
			id := f.session.ID()
			cookie := &id
			switch kind {
			case "bad-token":
				token := f.form.Get("csrf")
				if token[0] == '0' {
					f.form.Set("csrf", "1"+token[1:])
				} else {
					f.form.Set("csrf", "0"+token[1:])
				}
			case "malformed-shape":
				f.form.Add("id", "73")
			case "wrong-site":
				f.form.Set("siteid", "2000")
			case "wrong-class":
				f.form.Set("classid", "9")
			case "wrong-record":
				f.form.Set("id", "74")
			case "wrong-sid":
				f.form.Set("sid", "another-canonical-member")
			case "request-userid":
				f.form.Set("userid", "3")
			case "missing-cookie":
				cookie = nil
			case "other-session":
				other := strings.Repeat("b", 24)
				cookie = &other
			case "expired-session":
				*f.now = f.now.Add(21 * time.Minute)
			case "replaced-session-entry":
				f.store.mu.Lock()
				f.store.entries[id] = &aspnetSessionEntry{values: make(map[string]legacy.Text), expires: f.now.Add(time.Minute)}
				f.store.mu.Unlock()
			case "reissued-record":
				unlock := f.session.LockRequest()
				_, err := nativeWAPLinkModifyToken(f.session, f.frame, 74, true)
				unlock()
				if err != nil {
					t.Fatal("fixture rotation failed")
				}
			case "missing-issuance":
				f.session.SetString(nativeWAPLinkModifyIssuanceKey, "")
			case "stale-proof":
				f.session.SetString(nativeWAPLinkModifyProofKey, strings.Repeat("0", 64)+":"+strings.Repeat("0", 64))
			case "changed-session-member":
				f.session.SetString("sid1", "changed-server-member")
			}
			err, loads, counters, draws := runLinkModifyPreflightHTTP(t, f, cookie)
			if !errors.Is(err, errWAPLinkModifyNativeDenied) || loads != 0 || counters != 0 || draws != 0 {
				t.Fatal("invalid issued-form proof reached lifecycle/counter/draw")
			}
		})
	}
}

func TestNativeWAPLinkModifyPreflightValidIssuedFormContinuesUnderSessionLock(t *testing.T) {
	f := newLinkModifyPreflightFixture(t)
	id := f.session.ID()
	err, loads, counters, draws := runLinkModifyPreflightHTTP(t, f, &id)
	if err == nil || errors.Is(err, errWAPLinkModifyNativeDenied) || loads != 1 || counters != 1 || draws != 0 {
		t.Fatal("valid form did not continue to the normal lifecycle callback")
	}
	// Early issuance proof is not authorization: a later hydrated actor change
	// is still rejected by the retained production proof lookup.
	f.frame.UserID = legacy.TextFromString("44")
	unlock := f.session.LockRequest()
	_, lateErr := nativeWAPLinkModifyToken(f.session, f.frame, 73, false)
	unlock()
	if lateErr == nil {
		t.Fatal("early preflight replaced late actor authorization proof")
	}
}

func TestNativeWAPLinkModifyPreflightCopiedSessionValuesCannotCrossSession(t *testing.T) {
	f := newLinkModifyPreflightFixture(t)
	id := strings.Repeat("b", 24)
	other, _, err := f.store.Open(&id)
	if err != nil {
		t.Fatal("other session fixture failed")
	}
	for _, key := range []string{nativeWAPLinkModifyProofKey, nativeWAPLinkModifyIssuanceKey} {
		value, _ := f.session.GetString(key)
		other.SetString(key, value)
	}
	err, loads, counters, draws := runLinkModifyPreflightHTTP(t, f, &id)
	if !errors.Is(err, errWAPLinkModifyNativeDenied) || loads != 0 || counters != 0 || draws != 0 {
		t.Fatal("copied server values bypassed session identity binding")
	}
}

func TestNativeWAPLinkModifySessionSIDReadSupportsRealNormalSessionIdentity(t *testing.T) {
	f := newLinkModifyPreflightFixture(t)
	encoded, err := legacy.EncodeSIDPayload("1000_54321_42_0_hash")
	if err != nil {
		t.Fatal("SID fixture encoding failed")
	}
	if !f.session.SetString("sid1", encoded) {
		t.Fatal("SID fixture session seed failed")
	}
	state := auth.NewWAPLinkModifyState(legacy.TextFromString("fixture"))
	state.SiteID, state.ClassID, state.SID = legacy.TextFromString("1000"), legacy.TextFromString("8"), legacy.TextFromString("canonical-member")
	base := BindWAPHomepageSession(auth.WAPHomepageSteps{}, f.session)
	if err := auth.ReadWAPSIDFields(state.SIDReadState, base.Input.SID); err != nil || len(state.SID1) != 0 || state.SID1Session.String() != encoded || state.UserID.String() != "42" {
		t.Fatal("real session SID read contract differs")
	}
	unlock := f.session.LockRequest()
	token, err := nativeWAPLinkModifyToken(f.session, state.WAPLoadBodyState, 73, true)
	unlock()
	if err != nil {
		t.Fatal("normal session-held SID could not issue modify form")
	}
	f.form.Set("csrf", token)
	id := f.session.ID()
	err, loads, counters, _ := runLinkModifyPreflightHTTP(t, f, &id)
	if err == nil || errors.Is(err, errWAPLinkModifyNativeDenied) || loads != 1 || counters != 1 {
		t.Fatal("normal session-held SID form failed preflight")
	}
	unlock = f.session.LockRequest()
	_, err = nativeWAPLinkModifyToken(f.session, state.WAPLoadBodyState, 73, false)
	unlock()
	if err != nil {
		t.Fatal("normal session-held SID failed retained late proof")
	}
	f.session.SetString("sid1", "changed-server-member")
	unlock = f.session.LockRequest()
	_, lateErr := nativeWAPLinkModifyToken(f.session, state.WAPLoadBodyState, 73, false)
	unlock()
	if lateErr == nil {
		t.Fatal("stale SID1Session detached from genuine session was accepted")
	}
	err, loads, counters, draws := runLinkModifyPreflightHTTP(t, f, &id)
	if !errors.Is(err, errWAPLinkModifyNativeDenied) || loads != 0 || counters != 0 || draws != 0 {
		t.Fatal("changed session membership retained early issuance proof")
	}
}

func TestNativeWAPLinkModifyPreflightReadPasswordAndOtherPagesUnchanged(t *testing.T) {
	for _, tc := range []struct{ method, target, body string }{
		{http.MethodGet, nativeWAPLinkModifyPath + "?siteid=1000&classid=8&id=73&page=2", ""},
		{http.MethodPost, nativeWAPLinkModifyPath, "siteid=1000&classid=8&id=73&page=2&action=go&needpassword=fixture"},
		{http.MethodPost, nativeWAPLinkAdminListPath, "action=unrelated"},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
		if tc.method == http.MethodPost {
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if err := nativeWAPLinkModifyPreflight(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), nil); err != nil {
			t.Fatal("preflight changed a read/password/other-page flow")
		}
	}
}
