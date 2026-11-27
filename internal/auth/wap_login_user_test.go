package auth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestWAPLoginUserOriginal543SessionVectors(t *testing.T) {
	data, err := os.ReadFile("../legacy/testdata/csharp_session_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []sessionFixture }
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 543 {
		t.Fatalf("unexpected original vector count: %d", len(fixture.Cases))
	}
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			now, err := time.Parse(time.RFC3339Nano, c.Now)
			if err != nil {
				t.Fatal(err)
			}
			probe := &sessionProbe{fixture: c, events: []any{}}
			s := &WAPLoginState{WAPLoadBodyState: newWAPBaseState(), LoginInstanceName: text("owner"), LoginPass: text(c.Submitted), SaveSID: text(c.SaveSID), INFO: text(string(c.PriorInfo)), SessID: text("")}
			s.LoginUser = &Account{UserID: c.UserID, Password: c.Stored, LockUser: c.Locked, MailServerUserName: c.UAID}
			if c.Missing {
				s.LoginUser = nil
			}
			s.SiteID, s.Ver, s.CS, s.Lang, s.MyUA, s.Width = text(c.SiteID), text(c.Ver), text("0"), text("1"), text("0"), text(c.Width)
			s.SID, s.SID2, s.WML.SID = text("before-sid"), text("before-sid2"), text("before-wml")
			baseUser := s.User
			loginOwner, uaOwner := &struct{ label string }{"login"}, &struct{ label string }{"ua"}
			s.LoginBLL = loginOwner
			cookies := []legacy.SIDCookie{}
			session := map[string]string{"unrelated": "keep"}
			if c.OldSession != nil {
				session["sid1"] = *c.OldSession
			}
			p := WAPLoginUserSteps{
				NewRandom: func() (WAPChromeRandom, error) {
					return chromeTestRandom(func(min, max int) (int, error) {
						probe.events = append(probe.events, map[string]any{"kind": "random", "min": min, "max": max})
						return c.Nonce, nil
					}), nil
				},
				SetSID: func(owner any, site, user int64, digest legacy.Text) error {
					if owner != loginOwner {
						t.Fatal("saved login owner changed")
					}
					return probe.SetUserSID(context.Background(), site, user, digest.String())
				},
				NewUA: func(v legacy.Text) (any, error) {
					if v.String() != "owner" {
						t.Fatal("UA instance changed")
					}
					return uaOwner, nil
				},
				FindUA: func(owner any, id int64) (*MobileUA, error) {
					if owner != uaOwner {
						t.Fatal("UA query reused login owner")
					}
					return probe.FindMobileUA(context.Background(), id)
				},
				Host: func() (legacy.Text, error) { return text(c.Host), nil },
				Now: func() (time.Time, error) {
					probe.events = append(probe.events, map[string]any{"kind": "clock"})
					return now, nil
				},
				CookieExpires: func(name legacy.Text, value time.Time) error {
					expiry := value
					cookies = append(cookies, legacy.SIDCookie{Name: name.String(), Expires: &expiry})
					return nil
				},
				CookieValue: func(name, value legacy.Text) error {
					for i := range cookies {
						if cookies[i].Name == name.String() {
							cookies[i].Value = value.String()
							return nil
						}
					}
					cookies = append(cookies, legacy.SIDCookie{Name: name.String(), Value: value.String()})
					return nil
				},
				SessionSID1: func(value legacy.Text) error { session["sid1"] = value.String(); return nil },
			}
			err = LoadWAPLoginUser(s, p)
			var exception any
			switch {
			case err == nil:
			case errors.Is(err, legacy.ErrLegacySubstring):
				exception = "System.ArgumentOutOfRangeException"
			case errors.Is(err, errSessionProbe):
				exception = "System.InvalidOperationException"
			default:
				t.Fatalf("unmapped Go error: %v", err)
			}
			cookieResult := []any{}
			for _, cookie := range cookies {
				var expiry any
				if cookie.Expires != nil {
					expiry = cookie.Expires.Format("2006-01-02T15:04:05.0000000-07:00")
				}
				cookieResult = append(cookieResult, map[string]any{"name": cookie.Name, "value": cookie.Value, "expires": expiry, "header": cookie.Header(), "path": "/", "domain": nil, "http_only": false, "secure": false})
			}
			result := map[string]any{"info": s.INFO.String(), "sid": s.SID.String(), "sid2": s.SID2.String(), "sessid": s.SessID.String(), "myua": s.MyUA.String(), "width": s.Width.String(), "wml_sid": s.WML.SID.String(), "cookies": cookieResult, "session": session, "exception": exception, "events": probe.events}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(c.Result, &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("original: %s\nGo: %s", c.Result, encoded)
			}
			if s.User != baseUser || s.UserID.String() != "0" {
				t.Fatal("derived login replaced base identity")
			}
		})
	}
}

type wapLoginUserFixture struct {
	s         *WAPLoginState
	p         WAPLoginUserSteps
	events    []string
	login, ua any
	session   string
	cookies   map[string]legacy.SIDCookie
}

func newWAPLoginUserFixture(t *testing.T, save string) *wapLoginUserFixture {
	t.Helper()
	text := legacy.TextFromString
	f := &wapLoginUserFixture{s: &WAPLoginState{WAPLoadBodyState: newWAPBaseState(), LoginInstanceName: text("owner"), LoginUser: &Account{UserID: 123, Password: legacy.MD5("pass"), MailServerUserName: "9"}, LoginPass: text("pass"), SaveSID: text(save), INFO: text(""), SessID: text("before-sess")},
		login: &struct{ label string }{"login"}, ua: &struct{ label string }{"ua"}, session: "old-session", cookies: map[string]legacy.SIDCookie{}}
	f.s.LoginBLL = f.login
	f.s.SiteID, f.s.Ver, f.s.CS, f.s.Lang, f.s.MyUA, f.s.Width = text("01000"), text("4"), text("0"), text("1"), text("0"), text("320")
	f.s.SID, f.s.SID2, f.s.WML.SID = text("before-sid"), text("before-sid2"), text("before-wml")
	f.p = WAPLoginUserSteps{
		NewRandom: func() (WAPChromeRandom, error) {
			f.events = append(f.events, "new-random")
			return chromeTestRandom(func(min, max int) (int, error) {
				f.events = append(f.events, "next")
				if min != 5000 || max != 99999 {
					t.Fatal("random range changed")
				}
				return 54321, nil
			}), nil
		},
		SetSID: func(owner any, site, user int64, digest legacy.Text) error {
			f.events = append(f.events, "set")
			if owner != f.login || site != 1000 || user != 123 {
				t.Fatal("SID writer owner/args changed")
			}
			if digest.String() == "before-sess" || digest.String() == "" {
				t.Fatal("SID write before digest")
			}
			return nil
		},
		NewUA: func(v legacy.Text) (any, error) {
			f.events = append(f.events, "new-ua")
			if v.String() != "owner" {
				t.Fatal("UA instance changed")
			}
			return f.ua, nil
		},
		FindUA: func(owner any, id int64) (*MobileUA, error) {
			f.events = append(f.events, "ua")
			if owner != f.ua || id != 9 {
				t.Fatal("UA owner/args changed")
			}
			return &MobileUA{WidthPX: 240}, nil
		},
		Host: func() (legacy.Text, error) {
			f.events = append(f.events, "host")
			return text("wap.example.test:8080"), nil
		},
		Now: func() (time.Time, error) {
			f.events = append(f.events, "now")
			return time.Date(2024, 2, 29, 12, 0, 0, 0, legacy.Shanghai()), nil
		},
		CookieExpires: func(name legacy.Text, value time.Time) error {
			f.events = append(f.events, "expires:"+name.String())
			expiry := value
			f.cookies[name.String()] = legacy.SIDCookie{Name: name.String(), Expires: &expiry}
			return nil
		},
		CookieValue: func(name, value legacy.Text) error {
			f.events = append(f.events, "value:"+name.String())
			c := f.cookies[name.String()]
			c.Name, c.Value = name.String(), value.String()
			f.cookies[name.String()] = c
			return nil
		},
		SessionSID1: func(value legacy.Text) error {
			f.events = append(f.events, "session")
			f.session = value.String()
			return nil
		},
	}
	return f
}

func TestWAPLoginUserSaveSIDOrderAndPreservesBase(t *testing.T) {
	for _, save := range []string{"0", "1"} {
		t.Run(save, func(t *testing.T) {
			f := newWAPLoginUserFixture(t, save)
			baseUser := f.s.User
			f.s.SIDTemp, f.s.SessionID, f.s.Nickname = legacy.TextFromString("old-temp"), legacy.TextFromString("old-sessionid"), legacy.TextFromString("guest")
			if err := LoadWAPLoginUser(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := []string{"new-random", "next", "set", "new-ua", "ua", "host"}
			if save == "0" {
				want = append(want, "now", "expires:sidwap", "value:sidwap")
				cookie := f.cookies["sidwap"]
				if cookie.Value != f.s.SID.String() || cookie.Expires == nil || cookie.Expires.Year() != 2025 || cookie.Expires.Month() != 2 || cookie.Expires.Day() != 28 || f.session != "old-session" {
					t.Fatal("persistent cookie or old session changed")
				}
			} else {
				want = append(want, "value:sid01000", "session")
				if f.cookies["sid01000"].Value != "" || f.s.SID.String() != f.s.SID2.String() || f.session == "old-session" {
					t.Fatal("session branch changed")
				}
			}
			if !reflect.DeepEqual(f.events, want) {
				t.Fatal(f.events)
			}
			if f.s.INFO.String() != "OK" || f.s.SID2.String() != "-4-0-1-9-240" || f.s.WML.SID.String() != f.s.SID.String() {
				t.Fatal("final login output changed")
			}
			if f.s.User != baseUser || f.s.UserID.String() != "0" || f.s.Nickname.String() != "guest" || f.s.SIDTemp.String() != "old-temp" || f.s.SessionID.String() != "old-sessionid" {
				t.Fatal("login rewrote base request identity")
			}
		})
	}
}

func TestWAPLoginUserRejectedAccountNeverRandomOrWrites(t *testing.T) {
	for _, c := range []struct {
		name, pass, prior, info string
		missing                 bool
		lock                    int64
	}{
		{"missing", "pass", "", "NOTEXIST", true, 0},
		{"password", "wrong", "", "PASSERR", false, 0},
		{"locked overrides password", "wrong", "", "USERLOCK", false, 1},
		{"locked", "pass", "", "USERLOCK", false, 1},
		{"prior failure", "pass", "MAXLOGIN", "MAXLOGIN", false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newWAPLoginUserFixture(t, "0")
			f.s.LoginPass, f.s.INFO = legacy.TextFromString(c.pass), legacy.TextFromString(c.prior)
			if c.missing {
				f.s.LoginUser = nil
			} else {
				f.s.LoginUser.LockUser = c.lock
			}
			if err := LoadWAPLoginUser(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if f.s.INFO.String() != c.info || len(f.events) != 0 || f.s.SessID.String() != "before-sess" || f.s.SID.String() != "before-sid" || f.s.WML.SID.String() != "before-wml" {
				t.Fatal("rejected account reached success side effects", f.events)
			}
		})
	}
}

func TestWAPLoginUserReachedFailuresKeepPartialState(t *testing.T) {
	boom := errors.New("controlled user boundary failure")
	for _, step := range []string{"new-random", "next", "set", "new-ua", "ua", "host", "now", "expires", "value", "session"} {
		t.Run(step, func(t *testing.T) {
			save := "0"
			if step == "session" {
				save = "1"
			}
			f := newWAPLoginUserFixture(t, save)
			switch step {
			case "new-random":
				f.p.NewRandom = func() (WAPChromeRandom, error) { return nil, boom }
			case "next":
				f.p.NewRandom = func() (WAPChromeRandom, error) {
					return chromeTestRandom(func(int, int) (int, error) { return 0, boom }), nil
				}
			case "set":
				f.p.SetSID = func(any, int64, int64, legacy.Text) error { return boom }
			case "new-ua":
				f.p.NewUA = func(legacy.Text) (any, error) { return nil, boom }
			case "ua":
				f.p.FindUA = func(any, int64) (*MobileUA, error) { return nil, boom }
			case "host":
				f.p.Host = func() (legacy.Text, error) { return nil, boom }
			case "now":
				f.p.Now = func() (time.Time, error) { return time.Time{}, boom }
			case "expires":
				f.p.CookieExpires = func(legacy.Text, time.Time) error { return boom }
			case "value":
				f.p.CookieValue = func(legacy.Text, legacy.Text) error { return boom }
			case "session":
				f.p.SessionSID1 = func(legacy.Text) error { return boom }
			}
			if err := LoadWAPLoginUser(f.s, f.p); err != boom {
				t.Fatal("failed helper error lost", err)
			}
			if f.s.WML.SID.String() != "before-wml" || f.session != "old-session" {
				t.Fatal("failed helper prematurely completed WML/session", f.events)
			}
			if step == "new-random" || step == "next" {
				if f.s.SessID.String() != "before-sess" {
					t.Fatal("failed random changed digest")
				}
			} else if f.s.SessID.String() == "before-sess" {
				t.Fatal("completed digest assignment was rolled back")
			}
			if step == "new-ua" || step == "ua" {
				if !reflect.DeepEqual(f.events[:3], []string{"new-random", "next", "set"}) || f.s.INFO.String() != "" || f.s.SID.String() != "before-sid" || len(f.cookies) != 0 {
					t.Fatal("UA failure lost completed write or completed later login", f.events)
				}
			}
			if step == "session" && f.s.SID.String() == f.s.SID2.String() {
				t.Fatal("session failure prematurely stripped token")
			}
			if step == "value" && f.cookies["sidwap"].Expires == nil {
				t.Fatal("cookie value failure rolled back expiry")
			}
		})
	}
}
