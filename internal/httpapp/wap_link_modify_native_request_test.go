package httpapp

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkModifyNativeValues(t *testing.T, query, form string) legacy.RequestValues {
	t.Helper()
	values, err := legacy.ParseRequestValues(query, []byte(form), "utf-8")
	if err != nil {
		t.Fatal("fixture request parse failed")
	}
	return values
}

func linkModifyNativeForm(token string) string {
	return url.Values{"siteid": {"1000"}, "classid": {"8"}, "id": {"73"}, "page": {"2"}, "action": {"gomod"}, "csrf": {token},
		"book_title": {"title"}, "book_author": {""}, "book_pub": {"https://site.test"}, "book_content": {"body"}, "redirectURL": {""},
		"toshare7": {"http://127.0.0.1:8080/link/gourl.html?id=1000_73"},
		"book_img": {"ignored.png"}, "book_file": {"ignored.png|next.png"}, "sid": {"canonical-member"}, "bt": {"modify"}}.Encode()
}

func linkModifyNativeFrame() *auth.WAPLoadBodyState {
	x := legacy.TextFromString
	frame := auth.NewWAPLinkModifyState(x("fixture")).WAPLoadBodyState
	frame.SiteID, frame.ClassID, frame.UserID, frame.SID1, frame.SID = x("1000"), x("8"), x("3"), x("sealed-member"), x("canonical-member")
	return frame
}

func TestNativeWAPLinkModifyRequestShapes(t *testing.T) {
	form := linkModifyNativeForm(strings.Repeat("a", 64))
	for _, tc := range []struct {
		name, method, query, form string
		ok, write                 bool
	}{
		{"read-default-page", "GET", "siteid=1000&classid=8&id=73", "", true, false},
		{"read-page", "GET", "siteid=1000&classid=0&id=73&page=1&action=go", "", true, false},
		{"password-read", "POST", "", "siteid=1000&classid=8&id=73&page=2&needpassword=fixture&go=confirm", true, false},
		{"write", "POST", "", form, true, true},
		{"other-method", "PUT", "", form, false, false},
		{"get-body", "GET", "", form, false, false},
		{"write-get", "GET", form, "", false, false},
		{"write-query", "POST", "unused=x", form, false, false},
		{"duplicate-form", "POST", "", form + "&id=73", false, false},
		{"duplicate-query", "GET", "siteid=1000&classid=8&id=73&id=73", "", false, false},
		{"case-duplicate", "POST", "", form + "&ID=73", false, false},
		{"cross-collection", "POST", "id=73", form, false, false},
		{"alias", "GET", "siteid=1000&classid=8&ID=73", "", false, false},
		{"password-query", "GET", "siteid=1000&classid=8&id=73&needpassword=fixture", "", false, false},
		{"password-query-post", "POST", "siteid=1000", "classid=8&id=73&needpassword=fixture", false, false},
		{"read-edit-field", "GET", "siteid=1000&classid=8&id=73&book_title=x", "", false, false},
		{"unknown-action", "GET", "siteid=1000&classid=8&id=73&action=delete", "", false, false},
		{"case-action", "POST", "", strings.Replace(form, "action=gomod", "action=GOMOD", 1), false, false},
		{"unknown-field", "POST", "", form + "&ishidden=0", false, false},
		{"password-on-write", "POST", "", form + "&needpassword=fixture", false, false},
		{"go-on-write", "POST", "", form + "&go=confirm", false, false},
		{"leading-zero-id", "POST", "", strings.Replace(form, "id=73", "id=073", 1), false, false},
		{"negative-site", "POST", "", strings.Replace(form, "siteid=1000", "siteid=-1", 1), false, false},
		{"negative-class", "POST", "", strings.Replace(form, "classid=8", "classid=-1", 1), false, false},
		{"zero-page", "POST", "", strings.Replace(form, "page=2", "page=0", 1), false, false},
		{"upper-token", "POST", "", strings.Replace(form, strings.Repeat("a", 64), strings.Repeat("A", 64), 1), false, false},
		{"short-token", "POST", "", strings.Replace(form, strings.Repeat("a", 64), "short", 1), false, false},
		{"share-alias", "POST", "", strings.Replace(form, "toshare7=", "toshareX=", 1), false, false},
		{"share-malicious-suffix", "POST", "", strings.Replace(form, "toshare7=", "toshare7x=", 1), false, false},
		{"duplicate-share-fields", "POST", "", form + "&toshare8=other", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write, err := nativeWAPLinkModifyRequest(tc.method, linkModifyNativeValues(t, tc.query, tc.form))
			if (err == nil) != tc.ok || err == nil && write != tc.write {
				t.Fatal("request shape admission differs")
			}
		})
	}
	for _, missing := range []string{"siteid", "classid", "id", "page", "csrf", "book_title", "book_author", "book_pub", "book_content", "redirectURL", "book_img", "book_file", "sid", "bt", "toshare7"} {
		t.Run("missing-"+missing, func(t *testing.T) {
			fields, err := url.ParseQuery(form)
			if err != nil {
				t.Fatal("fixture form parse failed")
			}
			fields.Del(missing)
			if _, err := nativeWAPLinkModifyRequest("POST", linkModifyNativeValues(t, "", fields.Encode())); err == nil {
				t.Fatal("missing required field accepted")
			}
		})
	}
	passwordWithGo := linkModifyNativeValues(t, "", "siteid=1000&classid=8&id=73&action=go&needpassword=attempt&go=submit")
	if write, err := nativeWAPLinkModifyRequest("POST", passwordWithGo); err != nil || write {
		t.Fatal("action=go password submit did not remain a read")
	}
	missingPasswordWithGo := linkModifyNativeValues(t, "", "siteid=1000&classid=8&id=73&go=confirm")
	if _, err := nativeWAPLinkModifyRequest("POST", missingPasswordWithGo); err == nil {
		t.Fatal("go button without password accepted")
	}
}

func TestNativeWAPLinkModifyTokenScope(t *testing.T) {
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal("session store unavailable")
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal("session unavailable")
	}
	frame := linkModifyNativeFrame()
	if _, err := nativeWAPLinkModifyToken(session, frame, 73, false); err == nil {
		t.Fatal("unissued form accepted")
	}
	token, err := nativeWAPLinkModifyToken(session, frame, 73, true)
	if err != nil || !nativeWAPLinkModifyHex(token) {
		t.Fatal("token issuance failed")
	}
	if got, err := nativeWAPLinkModifyToken(session, frame, 73, false); err != nil || got != token {
		t.Fatal("issued form unavailable")
	}
	for _, field := range []string{"site", "class", "user", "sid", "guest", "record"} {
		t.Run(field, func(t *testing.T) {
			changed := linkModifyNativeFrame()
			id := int64(73)
			x := legacy.TextFromString
			switch field {
			case "site":
				changed.SiteID = x("2000")
			case "class":
				changed.ClassID = x("9")
			case "user":
				changed.UserID = x("4")
			case "sid":
				changed.SID1 = x("another-member")
			case "guest":
				changed.UserID = x("0")
			case "record":
				id = 74
			}
			if _, err := nativeWAPLinkModifyToken(session, changed, id, false); err == nil {
				t.Fatal("form survived scope change")
			}
		})
	}
	if _, err := nativeLinkReviewToken(session, frame, nativeWAPLinkAdminListPath, false); err == nil {
		t.Fatal("modify form was reused as list review form")
	}
	next, err := nativeWAPLinkModifyToken(session, frame, 74, true)
	if err != nil || next == token {
		t.Fatal("record change did not rotate form")
	}
	if _, err := nativeWAPLinkModifyToken(session, frame, 73, false); err == nil {
		t.Fatal("previous record form remained active")
	}
	store.mu.Lock()
	session.entry.expires = time.Now().Add(-time.Second)
	store.mu.Unlock()
	if _, err := nativeWAPLinkModifyToken(session, frame, 74, true); err == nil {
		t.Fatal("expired session issued form")
	}
	if _, err := nativeWAPLinkModifyToken(nil, frame, 74, true); err == nil {
		t.Fatal("missing session issued form")
	}
}

func TestNativeWAPLinkModifyFormContext(t *testing.T) {
	token := strings.Repeat("a", 64)
	frame := linkModifyNativeFrame()
	form := linkModifyNativeForm(token)
	for _, tc := range []struct {
		name, form, expectedToken string
		id                        int64
		ok                        bool
	}{
		{"valid", form, token, 73, true},
		{"wrong-site", strings.Replace(form, "siteid=1000", "siteid=2000", 1), token, 73, false},
		{"wrong-class", strings.Replace(form, "classid=8", "classid=9", 1), token, 73, false},
		{"wrong-record", form, token, 74, false},
		{"wrong-token", form, strings.Repeat("b", 64), 73, false},
		{"bad-token-profile", form, strings.Repeat("A", 64), 73, false},
		{"wrong-canonical-sid", strings.Replace(form, "sid=canonical-member", "sid=other-member", 1), token, 73, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkNativeWAPLinkModifyForm("POST", linkModifyNativeValues(t, "", tc.form), frame, tc.id, tc.expectedToken); (err == nil) != tc.ok {
				t.Fatal("write context admission differs")
			}
		})
	}
	frame.UserID = legacy.TextFromString("0")
	if err := checkNativeWAPLinkModifyForm("POST", linkModifyNativeValues(t, "", form), frame, 73, token); err == nil {
		t.Fatal("guest submitted form")
	}
}
