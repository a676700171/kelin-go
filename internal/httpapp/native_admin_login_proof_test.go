package httpapp

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAdminProofFixture(t *testing.T) (*ASPNETSession, string) {
	t.Helper()
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	nativeAdminProofSetTuple(t, session)
	generation, err := nativeAdminBeginLoginAttempt(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeAdminPublishLoginProof(session, generation, 500, 501, "01", "fixture-sid"); err != nil {
		t.Fatal(err)
	}
	return session, generation
}

func nativeAdminProofSetTuple(t *testing.T, session *ASPNETSession) {
	t.Helper()
	if !setAdminSession(session, &auth.UserModel{SiteID: 500, UserID: 501, ManagerLevel: "01", Username: "fixture"}) || !session.SetString("Cache:SID", "fixture-sid") ||
		!session.SetAdminMenu(&auth.NativeAdminMenu{ID: 2, SiteID: 500, UserIDs: ",501,", Name: "fixture menu", AddedAt: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)}) {
		t.Fatal("fixture tuple unavailable")
	}
}

func TestNativeAdminLoginProofBindsEveryLoginFieldAndMenu(t *testing.T) {
	for _, key := range nativeAdminLoginTupleKeys {
		t.Run(key, func(t *testing.T) {
			session, _ := nativeAdminProofFixture(t)
			defer session.LockRequest()()
			if site, user, ok := nativeAdminLoginIdentity(session); !ok || site != 500 || user != 501 {
				t.Fatal("fixture proof incomplete")
			}
			session.SetString(key, "changed")
			if _, _, ok := nativeAdminLoginIdentity(session); ok {
				t.Fatal("proof did not bind field", key)
			}
		})
	}
	for _, scenario := range []string{"menu-changed", "menu-cleared", "field-missing", "raw-unpaired-unit"} {
		t.Run(scenario, func(t *testing.T) {
			session, _ := nativeAdminProofFixture(t)
			defer session.LockRequest()()
			switch scenario {
			case "menu-changed":
				menu, _ := session.GetAdminMenu()
				menu.Content = "different assignment"
				session.SetAdminMenu(menu)
			case "menu-cleared":
				session.SetAdminMenu(nil)
			case "field-missing":
				session.store.mu.Lock()
				delete(session.store.entries[session.id].values, aspnetSessionASCIIKey("Cache:NickName"))
				session.store.mu.Unlock()
			case "raw-unpaired-unit":
				session.SetText("Cache:NickName", legacy.Text{0xd800})
			}
			if site, user, ok := nativeAdminLoginIdentity(session); ok || site != 0 || user != 0 {
				t.Fatal("changed tuple retained authority", site, user, ok)
			}
		})
	}
}

func TestNativeAdminLoginProofGenerationRejectsStaleFinalizationAndReplay(t *testing.T) {
	session, previous := nativeAdminProofFixture(t)
	defer session.LockRequest()()
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	next, err := nativeAdminBeginLoginAttempt(session)
	if err != nil || next == previous {
		t.Fatal("attempt generation was reused", next, err)
	}
	if err := nativeAdminPublishLoginProof(session, previous, 500, 501, "01", "fixture-sid"); !errors.Is(err, errNativeAdminLoginProof) {
		t.Fatal("stale attempt finalized", err)
	}
	session.SetString(nativeAdminLoginProofKey, proof)
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("previous-generation proof was replayed")
	}
	if err := nativeAdminPublishLoginProof(session, next, 500, 501, "01", "fixture-sid"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := nativeAdminLoginIdentity(session); !ok {
		t.Fatal("current generation could not finalize")
	}
}

func TestNativeAdminLoginProofSessionIncarnationCannotReuseGeneration(t *testing.T) {
	session, previous := nativeAdminProofFixture(t)
	unlock := session.LockRequest()
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	id := session.ID()
	session.store.mu.Lock()
	session.store.entries[session.id] = &aspnetSessionEntry{values: make(map[string]legacy.Text)}
	session.store.mu.Unlock()
	unlock()
	if session.SetString("Cache:SID", "stale") {
		t.Fatal("old reference wrote replacement Session entry")
	}
	if _, err := nativeAdminBeginLoginAttempt(session); !errors.Is(err, errNativeAdminLoginProof) {
		t.Fatal("old reference began login against replacement", err)
	}
	fresh, emit, err := session.store.Open(&id)
	if err != nil || emit || fresh.entry == session.entry {
		t.Fatal("replacement Session was not reopened as a fresh reference", err)
	}
	defer fresh.LockRequest()()
	nativeAdminProofSetTuple(t, fresh)
	next, err := nativeAdminBeginLoginAttempt(fresh)
	if err != nil || next == previous {
		t.Fatal("replacement Session entry reused an in-flight generation")
	}
	if err := nativeAdminPublishLoginProof(fresh, previous, 500, 501, "01", "fixture-sid"); !errors.Is(err, errNativeAdminLoginProof) {
		t.Fatal("old entry attempt finalized against a replacement", err)
	}
	fresh.SetString(nativeAdminLoginProofKey, proof)
	if _, _, ok := nativeAdminLoginIdentity(fresh); ok {
		t.Fatal("replacement entry accepted a previous proof")
	}
	if err := nativeAdminPublishLoginProof(fresh, next, 500, 501, "01", "fixture-sid"); err != nil {
		t.Fatal("fresh reference could not finalize current proof", err)
	}
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("old reference inherited fresh administrator authority")
	}
	if err := nativeAdminPublishLoginProof(session, next, 500, 501, "01", "fixture-sid"); !errors.Is(err, errNativeAdminLoginProof) {
		t.Fatal("old reference finalized with a fresh generation", err)
	}
	nativeAdminClearLoginProof(session)
	if site, user, ok := nativeAdminLoginIdentity(fresh); !ok || site != 500 || user != 501 {
		t.Fatal("old reference cleared fresh completed authority")
	}
}

func TestNativeAdminLoginProofClearPreservesOriginalPartialSession(t *testing.T) {
	session, _ := nativeAdminProofFixture(t)
	defer session.LockRequest()()
	want := make(map[string]string)
	for _, key := range nativeAdminLoginTupleKeys {
		want[key], _ = session.GetString(key)
	}
	menu, _ := session.GetAdminMenu()
	nativeAdminClearLoginProof(session)
	if _, _, ok := nativeAdminLoginIdentity(session); ok {
		t.Fatal("clear retained proof")
	}
	for key, value := range want {
		if got, _ := session.GetString(key); got != value {
			t.Fatal("proof clear mutated original login state", key)
		}
	}
	gotMenu, _ := session.GetAdminMenu()
	if !reflect.DeepEqual(gotMenu, menu) {
		t.Fatal("proof clear mutated assigned menu")
	}
}

func TestNativeAdminLoginProofRejectsMissingMalformedAndMismatchedState(t *testing.T) {
	for _, proof := range []string{"", "1", "0|500|501|hash", "01|500|501|hash", "1|0500|501|hash", "1|500|-1|hash", "1|500|501|hash|extra"} {
		session, _ := nativeAdminProofFixture(t)
		unlock := session.LockRequest()
		session.SetString(nativeAdminLoginGenerationKey, "1")
		session.SetString(nativeAdminLoginProofKey, proof)
		if site, user, ok := nativeAdminLoginIdentity(session); ok || site != 0 || user != 0 {
			t.Fatal("malformed proof admitted", site, user, ok)
		}
		unlock()
	}
	for _, session := range []*ASPNETSession{nil, {}, {store: &ASPNETSessionStore{entries: make(map[string]*aspnetSessionEntry)}}} {
		if _, _, ok := nativeAdminLoginIdentity(session); ok {
			t.Fatal("unavailable Session admitted")
		}
		nativeAdminClearLoginProof(session)
		if _, err := nativeAdminBeginLoginAttempt(session); !errors.Is(err, errNativeAdminLoginProof) {
			t.Fatal("unavailable attempt accepted", err)
		}
	}
	for _, change := range []struct {
		site, user int64
		level, sid string
	}{{501, 501, "01", "fixture-sid"}, {500, 502, "01", "fixture-sid"}, {500, 501, "00", "fixture-sid"}, {500, 501, "01", "different"}} {
		session, _ := nativeAdminProofFixture(t)
		unlock := session.LockRequest()
		generation, _ := nativeAdminBeginLoginAttempt(session)
		if err := nativeAdminPublishLoginProof(session, generation, change.site, change.user, change.level, change.sid); !errors.Is(err, errNativeAdminLoginProof) {
			t.Fatal("different completed identity finalized", err)
		}
		unlock()
	}
}
