package httpapp

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceActionTokenRealSessionBinding(t *testing.T) {
	store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	x := legacy.TextFromString
	s := &auth.WAPBookViewState{WAPLoadBodyState: &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{}}, ID: x("568")}
	s.SiteID, s.ClassID = x("1000"), x("873")
	first, err := referenceBookReplyActionToken(s, session)
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{12}4[0-9a-f]{3}[89ab][0-9a-f]{15}$`).MatchString(first.String()) {
		t.Fatal("actual Guid N token shape", err)
	}
	second, err := referenceBookReplyActionToken(s, session)
	if err != nil || !slices.Equal(first, second) {
		t.Fatal("same page/session token regenerated", err)
	}
	stored, found := session.GetText("ActionToken:bbs_reply_add:568:1000:873")
	if !found || !slices.Equal(first, stored) {
		t.Fatal("token was not stored in real Session")
	}
	s.ID = x("569")
	other, err := referenceBookReplyActionToken(s, session)
	if err != nil || slices.Equal(first, other) {
		t.Fatal("different object shared token", err)
	}
	s.ID = legacy.Text{0xd800}
	if _, err := referenceBookReplyActionToken(s, session); err == nil {
		t.Fatal("lossy non-ASCII session key admitted")
	}
}
