package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type sidSourceFixture struct {
	Cases []struct {
		Query, Body, Host, Charset string
		CookieHeader               string  `json:"cookie_header"`
		ServerHost                 *string `json:"server_host"`
		KLIn                       string  `json:"kl_in"`
		KLFilterAll                string  `json:"kl_filter_all"`
		SessionSID1                *string `json:"session_sid1"`
		Cookies                    []struct{ Name, Value *string }
		Selected, Result           map[string]*string
		SourceError                *string `json:"source_error"`
		ReadError                  *string `json:"read_error"`
	}
	OrdinalPairs []struct {
		Left, Right *string
		Equal       bool
	} `json:"ordinal_pairs"`
}

func loadSIDSourceFixture(t *testing.T) sidSourceFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_sid_source.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture sidSourceFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 508 {
		t.Fatal("incomplete SID source fixture")
	}
	return fixture
}

func TestSIDSourceAgainstOriginalRequestCookieAndRead(t *testing.T) {
	fixture := loadSIDSourceFixture(t)
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			cookies := parseSIDCookies(legacy.TextFromString(c.CookieHeader))
			if len(cookies) != len(c.Cookies) {
				t.Fatalf("cookie count got %d want %d", len(cookies), len(c.Cookies))
			}
			for i, cookie := range cookies {
				if !reflect.DeepEqual(cookie.name, unhexSIDText(t, c.Cookies[i].Name)) || !reflect.DeepEqual(cookie.value, unhexSIDText(t, c.Cookies[i].Value)) {
					t.Fatalf("cookie %d differs: name=%04X value=%04X; want name=%v value=%v", i, cookie.name, cookie.value, c.Cookies[i].Name, c.Cookies[i].Value)
				}
			}
			state := &SIDRequestState{ClassID: legacy.Text{}}
			fields := sidFieldMap(&state.SIDReadState)
			fields["classid"] = &state.ClassID
			for _, field := range fields {
				*field = legacy.Text{}
			}
			state.SID1Session = nil
			state.UserID, state.CS, state.MyUA = legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.TextFromString("0")
			values, err := legacy.ParseRequestValues(c.Query, []byte(c.Body), c.Charset)
			if err != nil {
				t.Fatal(err)
			}
			err = SelectRequestSID(values, legacy.InputFilter{KLIn: c.KLIn, KLFilterAll: c.KLFilterAll}, unhexSIDText(t, c.ServerHost), legacy.TextFromString(c.CookieHeader), state)
			if c.SourceError == nil && err != nil || c.SourceError != nil && (*c.SourceError != "System.NullReferenceException" || !errors.Is(err, ErrSIDSourceNull)) {
				t.Fatalf("source exception differs: %v", err)
			}
			check := func(want map[string]*string) {
				t.Helper()
				if len(want) != len(fields) {
					t.Fatal("missing original state field")
				}
				for name, field := range fields {
					if !reflect.DeepEqual(*field, unhexSIDText(t, want[name])) {
						t.Errorf("%s differs: got %04X want %04X", name, *field, unhexSIDText(t, want[name]))
					}
				}
			}
			check(c.Selected)
			if c.SourceError == nil {
				// This composes isolated stages with explicit site state; it does
				// not skip real PageWap site normalization/lookup in production.
				ReadSIDFields(&state.SIDReadState, unhexSIDText(t, c.SessionSID1))
			}
			if c.ReadError != nil {
				t.Fatalf("unexpected original read exception: %s", *c.ReadError)
			}
			check(c.Result)
		})
	}
}

func TestCookieNameOrdinalComparisonMatchesCLR(t *testing.T) {
	if len(ordinalCookieNames) != 65536*2 {
		t.Fatal("incomplete original UTF-16 ordinal equivalence classes")
	}
	if fmt.Sprintf("%X", sha256.Sum256(ordinalCookieNames)) != "7412B7E12542F13034BBE27BD7468A6AA5ADCE4641F8D5F1D73D5C3275EC44A0" {
		t.Fatal("original ordinal equivalence table changed; replay the CLR oracle before reviewing any vector change")
	}
	fixture := loadSIDSourceFixture(t)
	if len(fixture.OrdinalPairs) != 1508 {
		t.Fatalf("incomplete compound ordinal vectors: %d", len(fixture.OrdinalPairs))
	}
	for i, pair := range fixture.OrdinalPairs {
		if equalCookieName(unhexSIDText(t, pair.Left), unhexSIDText(t, pair.Right)) != pair.Equal {
			t.Errorf("original ordinal pair %d differs", i)
		}
	}
}

func TestIssuedWAPSIDSurvivesRequestSourceSelection(t *testing.T) {
	for _, save := range []string{"0", "1"} {
		t.Run(save, func(t *testing.T) {
			probe := &sessionProbe{}
			step := WAPSessionStep{Writer: probe, UA: probe, Nonce: func() int { return 54321 }, Now: func() time.Time {
				return time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
			}}
			issued := &WAPUserState{MyUA: "0", Width: "240"}
			if err := step.CheckUser(context.Background(), WAPUserInput{Account: &Account{UserID: 1001, Password: "49BA59ABBE56E057"},
				Password: "123456", SiteID: "1000", Host: "wap.example.test", SaveSID: save, Ver: "2", CS: "0", Lang: "0"}, issued); err != nil {
				t.Fatal(err)
			}
			query, header := "siteid=0", issued.Cookies[0].Name+"="+issued.Cookies[0].Value
			var session legacy.Text
			if save == "1" {
				query += "&sid=" + issued.SID
				session = legacy.TextFromString(*issued.SID1)
				// An explicit guest SID must suppress a stale automatic-login cookie.
				header = "sidwap=stale-2-0-0-0-240; " + header
			}
			values, err := legacy.ParseRequestValues(query, nil, "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			state := &SIDRequestState{SIDReadState: SIDReadState{SID1: legacy.Text{}, TJ: legacy.Text{}}}
			if err := SelectRequestSID(values, legacy.InputFilter{}, legacy.TextFromString("wap.example.test"), legacy.TextFromString(header), state); err != nil {
				t.Fatal(err)
			}
			ReadSIDFields(&state.SIDReadState, session)
			if state.SiteID.String() != "1000" || state.UserID.String() != "1001" || state.SessionID.String() != issued.SessID || state.Width.String() != "240" {
				t.Fatal("issued SID did not survive request/cookie/session source selection")
			}
			if save == "1" && len(state.SID1) != 0 {
				t.Fatal("session token leaked into page SID1")
			}
			// These are untrusted decoded fields. The stored SID, account lock,
			// site and permission checks must still run before any authentication.
		})
	}
}
