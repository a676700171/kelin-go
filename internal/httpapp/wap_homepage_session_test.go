package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func homepageTestSession(t *testing.T) *ASPNETSession {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestWAPHomepageSessionAgainstSystemWebItems(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_homepage_session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "673F7FC5B1B56944682F60E2D6C1E0B956485E2C5FED1950D77DD2FB2F320F64" {
		t.Fatal("System.Web session evidence changed")
	}
	var fixture struct {
		Cases []struct {
			SeedKey                                string `json:"seed_key"`
			ReadKey                                string `json:"read_key"`
			Initial, Replacement, Retained, Second legacy.Text
			Missing                                bool
			Unrelated                              string
			Count                                  int
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 384 {
		t.Fatalf("incomplete original items: %v", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			session := homepageTestSession(t)
			adapter := NewWAPHomepageSession(session)
			session.SetString("unrelated", "keep")
			readKey := legacy.TextFromString(c.ReadKey)
			missing, err := adapter.Get(readKey)
			if err != nil || (missing == nil) != c.Missing {
				t.Fatal("missing item differs", err)
			}
			if err := adapter.Set(legacy.TextFromString(c.SeedKey), c.Initial); err != nil {
				t.Fatal(err)
			}
			retained, err := adapter.Get(readKey)
			if err != nil {
				t.Fatal(err)
			}
			if err := adapter.Set(legacy.TextFromString(c.SeedKey), c.Replacement); err != nil {
				t.Fatal(err)
			}
			second, err := adapter.Get(readKey)
			if err != nil {
				t.Fatal(err)
			}
			stringify := func(v *auth.WAPLoadTailObject) legacy.Text {
				if v == nil {
					return nil
				}
				result, err := v.ToString()
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			if !reflect.DeepEqual(stringify(retained), c.Retained) || !reflect.DeepEqual(stringify(second), c.Second) {
				t.Fatal("retained String object / replacement / UTF16 differs")
			}
			if value, ok := session.GetString("unrelated"); !ok || value != c.Unrelated {
				t.Fatal("unrelated session item changed")
			}
			if len(session.store.entries[session.id].values) != c.Count {
				t.Fatal("null assignment removed or duplicated a Session item")
			}
		})
	}
}

func TestWAPHomepageSessionRealBindingAgainstOriginalSIDStates(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "auth", "testdata", "csharp_wap_sid_session.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "82E3ABF07386F4FB54BBFE5B3D18FA67AA0602F712774E74247B95140853FA9F" {
		t.Fatal("original SID corpus changed")
	}
	var fixture struct {
		Cases []struct {
			Input struct {
				Fields         map[string]legacy.Text
				Value, Decoded legacy.Text
				Failure        string
				NullSessionAt  int `json:"null_session_at"`
				NullItemAt     int `json:"null_item_at"`
			}
			Result map[string]legacy.Text
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 112 {
		t.Fatal("SID evidence", err)
	}
	matched := 0
	for n, c := range fixture.Cases {
		// Controlled missing receivers, getter failures and non-string objects
		// remain in the unchanged original complete 112-case test.
		if c.Input.Failure != "" || c.Input.NullSessionAt != 0 || c.Input.NullItemAt != 0 || c.Input.Value == nil {
			continue
		}
		matched++
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &auth.SIDReadState{}
			fields := map[string]*legacy.Text{"sidtemp": &s.SIDTemp, "siteid": &s.SiteID,
				"sid1": &s.SID1, "sid1Session": &s.SID1Session, "ver": &s.Ver, "cs": &s.CS,
				"lang": &s.Lang, "myua": &s.MyUA, "width": &s.Width, "TJ": &s.TJ,
				"fid": &s.FID, "userid": &s.UserID, "sessionid": &s.SessionID}
			for key, out := range fields {
				*out = cloneSessionText(c.Input.Fields[key])
			}
			session := homepageTestSession(t)
			if !session.SetText("sid1", c.Input.Value) {
				t.Fatal("store")
			}
			p := BindWAPHomepageSession(auth.WAPHomepageSteps{}, session)
			// Decode is the original oracle's controlled edge, not production
			// crypto evidence; the following test separately runs the real codec.
			p.Input.SID.Decode = func(legacy.Text) (legacy.Text, error) { return c.Input.Decoded, nil }
			if err := auth.ReadWAPSIDFields(s, p.Input.SID); err != nil {
				t.Fatal(err)
			}
			for key, out := range fields {
				if !reflect.DeepEqual(*out, c.Result[key]) {
					t.Errorf("%s got %04X want %04X", key, *out, c.Result[key])
				}
			}
		})
	}
	if matched != 66 {
		t.Fatalf("production Session coverage changed: %d", matched)
	}
}

func TestWAPHomepageSessionSIDDecodeAndIdentityIsolation(t *testing.T) {
	session := homepageTestSession(t)
	encoded, err := legacy.EncodeSIDPayload("1000_54321_1001_0_hash")
	if err != nil {
		t.Fatal(err)
	}
	if !session.SetString("sid1", encoded) {
		t.Fatal("store")
	}
	p := BindWAPHomepageSession(auth.WAPHomepageSteps{}, session)
	s := auth.NewWAPHomepageState()
	s.SiteID = legacy.TextFromString("0")
	if err := auth.ReadWAPSIDFields(s.SIDReadState, p.Input.SID); err != nil {
		t.Fatal(err)
	}
	if s.SiteID.String() != "1000" || s.UserID.String() != "1001" || s.FID.String() != "54321" || s.SessionID.String() != "hash" || len(s.SID1) != 0 || s.SID1Session.String() != encoded {
		t.Fatal("real stored SID did not pass existing codec/read chain", s.SIDReadState)
	}
	if s.SelfAuthorization.Active || p.Body.CheckSite != nil || p.Page.Charge != nil || p.Page.Visit != nil {
		t.Fatal("untrusted SID granted deployment/permission or side effects")
	}
	otherID := "bbbbbbbbbbbbbbbbbbbbbbbb"
	other, _, err := session.store.Open(&otherID)
	if err != nil {
		t.Fatal(err)
	}
	guest := auth.NewWAPHomepageState()
	if err := auth.ReadWAPSIDFields(guest.SIDReadState, BindWAPHomepageSession(auth.WAPHomepageSteps{}, other).Input.SID); err != nil {
		t.Fatal(err)
	}
	if guest.UserID.String() != "0" || guest.SID1Session != nil {
		t.Fatal("other Session inherited member fields")
	}
}

func TestWAPHomepageSessionPreservesImmutableStringUnits(t *testing.T) {
	session := homepageTestSession(t)
	value := legacy.Text{0xd800, 0, 0xdfff}
	if !session.SetText("sid1", value) {
		t.Fatal("SetText")
	}
	value[0] = 'X'
	adapter := NewWAPHomepageSession(session)
	object, err := adapter.Get(legacy.TextFromString("sid1"))
	if err != nil {
		t.Fatal(err)
	}
	first, _ := object.ToString()
	first[0] = 'Y'
	second, _ := object.ToString()
	stored, _ := session.GetText("sid1")
	if !reflect.DeepEqual(second, legacy.Text{0xd800, 0, 0xdfff}) || !reflect.DeepEqual(stored, second) {
		t.Fatal("caller mutated stored or captured System.String")
	}
}

func TestWAPHomepageSessionBindingNoAcquisitionAndUnsupportedItems(t *testing.T) {
	if NewWAPHomepageSession(nil) != nil {
		t.Fatal("nil acquired Session replaced")
	}
	p := BindWAPHomepageSession(auth.WAPHomepageSteps{}, nil)
	if store, err := p.Input.SID.Session(); store != nil || err != nil {
		t.Fatal("nil Session differs")
	}
	adapter := NewWAPHomepageSession(homepageTestSession(t))
	for _, key := range []legacy.Text{nil, {0x4e2d}} {
		if _, err := adapter.Get(key); !errors.Is(err, auth.ErrWAPLoadInputPending) {
			t.Fatal("unsupported comparer swallowed", err)
		}
		if err := adapter.Set(key, nil); !errors.Is(err, auth.ErrWAPLoadInputPending) {
			t.Fatal("unsupported setter accepted", err)
		}
	}
	invalid := NewWAPHomepageSession(&ASPNETSession{})
	if _, err := invalid.Get(legacy.TextFromString("sid1")); !errors.Is(err, auth.ErrWAPLoadInputPending) {
		t.Fatal("missing backend appeared to be a guest item", err)
	}
	if err := invalid.Set(legacy.TextFromString("sid1"), nil); !errors.Is(err, auth.ErrWAPLoadInputPending) {
		t.Fatal("missing backend write accepted", err)
	}
}
