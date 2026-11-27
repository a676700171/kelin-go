package httpapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMemberSessionIncarnationPair(t *testing.T) (*ASPNETSession, *ASPNETSession, *ASPNETSession) {
	t.Helper()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	store, err := NewASPNETSessionStore(time.Minute, func() time.Time { return now }, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	id := first.ID()
	other, emit, err := store.Open(&id)
	if err != nil || emit || other.entry != first.entry {
		t.Fatal("fixture did not share the original incarnation", err)
	}
	unlock := first.LockRequest()
	abandoned := first.Abandon()
	unlock()
	if !abandoned {
		t.Fatal("fixture did not abandon the original incarnation")
	}
	fresh, emit, err := store.Open(&id)
	if err != nil || emit || fresh.ID() != id || fresh.entry == first.entry {
		t.Fatal("real Open did not create a new same-ID incarnation", err)
	}
	for key, value := range map[string]string{"sid1": "fresh-sid", "check_userid": "fresh-user", "KL_LOGIN_IS_ADMIN01001": "fresh-admin", "unrelated": "keep"} {
		if !fresh.SetString(key, value) {
			t.Fatal("fresh fixture state unavailable")
		}
	}
	return first, other, fresh
}

func TestNativeMemberSessionIncarnationHelpersRejectEveryOldHandleAndBorrowedFreshEntry(t *testing.T) {
	first, other, fresh := nativeMemberSessionIncarnationPair(t)
	expected := fresh.nativeLogoutSessionEntry()
	if expected != fresh.entry || !nativeMemberLoginSessionPresent(fresh) {
		t.Fatal("current incarnation was not admitted")
	}
	for _, stale := range []*ASPNETSession{first, other} {
		if stale.nativeLogoutSessionEntry() != nil || nativeMemberLoginSessionPresent(stale) ||
			stale.clearNativeMemberLogout(expected, "01001") || stale.clearNativeMemberLogout(stale.entry, "01001") {
			t.Fatal("old handle read, wrote or admitted a later same-ID incarnation")
		}
	}
	for _, missing := range []*ASPNETSession{nil, {}, {store: fresh.store, id: fresh.ID()}} {
		if missing.nativeLogoutSessionEntry() != nil || nativeMemberLoginSessionPresent(missing) || missing.clearNativeMemberLogout(expected, "01001") {
			t.Fatal("handle without incarnation borrowed current entry authority")
		}
	}
	for key, want := range map[string]string{"sid1": "fresh-sid", "check_userid": "fresh-user", "KL_LOGIN_IS_ADMIN01001": "fresh-admin", "unrelated": "keep"} {
		if value, ok := fresh.GetString(key); !ok || value != want {
			t.Fatal("old request changed new state", key, value, ok)
		}
	}
}

func TestNativeMemberLogoutCurrentIncarnationRetainsOriginalNullEmptyAndUnrelatedRules(t *testing.T) {
	_, _, fresh := nativeMemberSessionIncarnationPair(t)
	defer fresh.LockRequest()()
	if !fresh.SetAdminMenu(&auth.NativeAdminMenu{}) {
		t.Fatal("menu fixture unavailable")
	}
	id, entry, expires := fresh.ID(), fresh.entry, fresh.entry.expires
	if !fresh.clearNativeMemberLogout(fresh.nativeLogoutSessionEntry(), "01001") {
		t.Fatal("current incarnation cleanup rejected")
	}
	for _, key := range []string{"sid1", "check_userid", "KL_LOGIN_IS_ADMIN01001"} {
		value, ok := fresh.GetText(key)
		if !ok || len(value) != 0 || (key == "sid1") != (value != nil) {
			t.Fatal("original empty-versus-null rule changed", key, value, ok)
		}
	}
	if value, ok := fresh.GetString("unrelated"); !ok || value != "keep" {
		t.Fatal("unrelated current state changed")
	}
	if menu, ok := fresh.GetAdminMenu(); !ok || menu == nil {
		t.Fatal("member logout abandoned admin menu")
	}
	if fresh.entry != entry || !fresh.entry.expires.Equal(expires) || fresh.ID() != id || !nativeMemberLoginSessionPresent(fresh) {
		t.Fatal("member cleanup changed incarnation, lifetime or ID")
	}
	reopened, emit, err := fresh.store.Open(&id)
	if err != nil || emit || reopened.entry != entry || reopened.nativeLogoutSessionEntry() != entry {
		t.Fatal("current member cleanup unexpectedly abandoned Session", err)
	}
}

func TestNativeMemberLoginVisitPreparerRejectsAbandonedFrameWhenSameIDWasReopened(t *testing.T) {
	service, page, adapter, effects, request := nativeMemberLoginVisitTestService(t)
	session, _, err := service.Sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := nativeMemberLoginRequestFrame(page.page, request, session)
	if err != nil {
		t.Fatal(err)
	}
	id := session.ID()
	unlock := session.LockRequest()
	abandoned := session.Abandon()
	unlock()
	if !abandoned {
		t.Fatal("fixture did not abandon incoming frame incarnation")
	}
	fresh, emit, err := service.Sessions.Open(&id)
	if err != nil || emit || fresh.entry == session.entry || !nativeMemberLoginSessionPresent(fresh) {
		t.Fatal("real fresh Session fixture unavailable", err)
	}
	if !fresh.SetText("marker", legacy.TextFromString("fresh")) {
		t.Fatal("fresh marker unavailable")
	}
	visit, err := adapter.PrepareNativeMemberLoginVisit(context.Background(), NativeMemberLoginVisit{
		Key:     NativeMemberLoginKey{SiteID: page.page.SiteID, UserID: page.page.CurrentUserID, IP: page.page.ClientIP},
		ClassID: page.page.ClassID, Owner: frame.Owner, Nickname: page.page.CurrentNickname, Rule: frame.Rule, Action: frame.Action,
		Referer: frame.Referer, UserAgent: request.UserAgent(), RequestTime: time.Now(), Frame: frame,
	})
	if !errors.Is(err, ErrNativeMemberVisitUnavailable) || visit.prepared != nil || len(effects.countFrames) != 0 || len(effects.onlineFrames) != 0 {
		t.Fatal("obsolete frame was admitted as a new Session or acquired Visit effects", err)
	}
	if value, ok := fresh.GetString("marker"); !ok || value != "fresh" {
		t.Fatal("stale Visit preflight changed fresh state")
	}
}
