package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestASPNETSessionStoreAgainstHostedFramework(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "csharp_admin_session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Hosted struct {
			CookieHeader               string  `json:"cookie_header"`
			SecondSetCookie            *string `json:"second_set_cookie"`
			UnknownValidBeforeNull     bool    `json:"unknown_valid_before_null"`
			UnknownValidSameID         bool    `json:"unknown_valid_same_id"`
			UnknownValidSetCookie      *string `json:"unknown_valid_set_cookie"`
			InvalidNormalizedToUnknown bool    `json:"invalid_normalized_to_unknown"`
			BadBeforeNull              bool    `json:"bad_before_null"`
			BadReplaced                bool    `json:"bad_replaced"`
			BadCookieHeader            string  `json:"bad_cookie_header"`
		} `json:"hosted_session"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Hosted.CookieHeader != "ASP.NET_SessionId=<id>; path=/; HttpOnly; SameSite=Lax" ||
		fixture.Hosted.SecondSetCookie != nil || !fixture.Hosted.UnknownValidBeforeNull || !fixture.Hosted.UnknownValidSameID ||
		fixture.Hosted.UnknownValidSetCookie != nil || !fixture.Hosted.InvalidNormalizedToUnknown ||
		!fixture.Hosted.BadBeforeNull || !fixture.Hosted.BadReplaced || fixture.Hosted.BadCookieHeader != fixture.Hosted.CookieHeader {
		t.Fatal("hosted Framework session profile changed")
	}

	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	ids := []string{"bbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccc"}
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		if len(ids) == 0 {
			return "", errors.New("unexpected ID request")
		}
		id := ids[0]
		ids = ids[1:]
		return id, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	first, emit, err := store.Open(nil)
	if err != nil || !emit || first.ID() != "bbbbbbbbbbbbbbbbbbbbbbbb" || !first.SetString("CheckCode", "1234") {
		t.Fatal("missing Cookie did not create the hosted profile")
	}
	upper := strings.ToUpper(first.ID())
	reused, emit, err := store.Open(&upper)
	if err != nil || emit || reused.ID() != first.ID() {
		t.Fatal("uppercase Session ID was not normalized and reused")
	}
	if value, ok := reused.GetString("CheckCode"); !ok || value != "1234" {
		t.Fatal("InProc value did not survive reuse")
	}

	unknownID := "aaaaaaaaaaaaaaaaaaaaaaaa"
	unknown, emit, err := store.Open(&unknownID)
	if err != nil || emit || unknown.ID() != unknownID {
		t.Fatal("unknown valid Session ID was replaced")
	}
	if _, ok := unknown.GetString("CheckCode"); ok {
		t.Fatal("unknown valid Session inherited another session")
	}

	badID := "666666666666666666666666"
	replaced, emit, err := store.Open(&badID)
	if err != nil || !emit || replaced.ID() != "cccccccccccccccccccccccc" {
		t.Fatal("invalid Session ID was not replaced")
	}
	header, err := ASPNETSessionCookieHeader(replaced.ID())
	if err != nil || strings.Replace(header, replaced.ID(), "<id>", 1) != fixture.Hosted.CookieHeader {
		t.Fatal("Session Cookie header differs from hosted Framework")
	}

	now = now.Add(21 * time.Minute)
	expired, emit, err := store.Open(&unknownID)
	if err != nil || emit || expired.ID() != unknownID {
		t.Fatal("expired valid Session ID was replaced instead of renewed empty")
	}
	if _, ok := expired.GetString("CheckCode"); ok {
		t.Fatal("expired InProc value survived")
	}
}

func TestASPNETSessionStoreRejectsMissingDependencies(t *testing.T) {
	if _, err := NewASPNETSessionStore(0, time.Now, func() (string, error) { return "", nil }); !errors.Is(err, ErrSessionStoreDependencies) {
		t.Fatal("zero timeout accepted")
	}
	store, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) { return "invalid", nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(nil); !errors.Is(err, ErrSessionStoreDependencies) {
		t.Fatal("invalid generated Session ID accepted")
	}
}
