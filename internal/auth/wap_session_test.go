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

var errSessionProbe = errors.New("test boundary failure")

type sessionFixture struct {
	SiteID          string  `json:"siteid"`
	UserID          int64   `json:"userid"`
	Host            string  `json:"host"`
	SaveSID         string  `json:"savesid"`
	Stored          string  `json:"stored"`
	Submitted       string  `json:"submitted"`
	Locked          int64   `json:"locked"`
	UAID            string  `json:"ua_id"`
	UAWidth         *int64  `json:"ua_width"`
	OldSession      *string `json:"old_session"`
	Ver, Width, Now string
	Nonce           int
	Missing         bool
	FailWrite       bool `json:"fail_write"`
	FailUA          bool `json:"fail_ua"`
	PriorInfo       Info `json:"prior_info"`
	Result          json.RawMessage
}

type sessionProbe struct {
	fixture sessionFixture
	events  []any
	written string
}

func (p *sessionProbe) SetUserSID(_ context.Context, site, user int64, sid string) error {
	p.events = append(p.events, map[string]any{"kind": "set_sid", "siteid": site, "userid": user, "sid": sid})
	if p.fixture.FailWrite {
		return errSessionProbe
	}
	p.written = sid
	return nil
}

func (p *sessionProbe) FindMobileUA(_ context.Context, id int64) (*MobileUA, error) {
	p.events = append(p.events, map[string]any{"kind": "get_ua", "id": id})
	if p.fixture.FailUA {
		return nil, errSessionProbe
	}
	if p.fixture.UAWidth == nil {
		return nil, nil
	}
	return &MobileUA{WidthPX: *p.fixture.UAWidth}, nil
}

func TestWAPSessionAgainstIsolatedOriginalDLL(t *testing.T) {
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
			now, err := time.Parse(time.RFC3339Nano, c.Now)
			if err != nil {
				t.Fatal(err)
			}
			p := &sessionProbe{fixture: c, events: []any{}}
			s := WAPSessionStep{Writer: p, UA: p, Nonce: func() int {
				p.events = append(p.events, map[string]any{"kind": "random", "min": 5000, "max": 99999})
				return c.Nonce
			}, Now: func() time.Time {
				p.events = append(p.events, map[string]any{"kind": "clock"})
				return now
			}}
			account := &Account{UserID: c.UserID, Password: c.Stored, LockUser: c.Locked, MailServerUserName: c.UAID}
			if c.Missing {
				account = nil
			}
			state := &WAPUserState{Info: c.PriorInfo, SID: "before-sid", SID2: "before-sid2", MyUA: "0", Width: c.Width, WMLSID: "before-wml", SID1: c.OldSession}
			err = s.CheckUser(context.Background(), WAPUserInput{Account: account, Password: c.Submitted, SiteID: c.SiteID,
				Host: c.Host, SaveSID: c.SaveSID, Ver: c.Ver, CS: "0", Lang: "1"}, state)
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
			cookies := []any{}
			for _, cookie := range state.Cookies {
				var expiry any
				if cookie.Expires != nil {
					// Match the oracle's DateTime.ToString("o") diagnostic format.
					expiry = cookie.Expires.Format("2006-01-02T15:04:05.0000000-07:00")
				}
				cookies = append(cookies, map[string]any{"name": cookie.Name, "value": cookie.Value, "expires": expiry,
					"header": cookie.Header(), "path": "/", "domain": nil, "http_only": false, "secure": false})
			}
			session := map[string]string{"unrelated": "keep"}
			if state.SID1 != nil {
				session["sid1"] = *state.SID1
			}
			result := map[string]any{"info": state.Info, "sid": state.SID, "sid2": state.SID2, "sessid": state.SessID,
				"myua": state.MyUA, "width": state.Width, "wml_sid": state.WMLSID, "cookies": cookies, "session": session, "exception": exception, "events": p.events}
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
			if c.FailUA && p.written != "" && (state.Info == OK || len(state.Cookies) != 0) {
				t.Fatal("UA failure must not complete login after the SID write")
			}
		})
	}
}

func TestWAPSessionDoesNotDefaultMissingDependencies(t *testing.T) {
	if err := (WAPSessionStep{}).CheckUser(context.Background(), WAPUserInput{}, &WAPUserState{}); err == nil {
		t.Fatal("missing dependencies silently accepted")
	}
}

func TestWAPSessionRejectsBrokenNonceSource(t *testing.T) {
	p := &sessionProbe{}
	s := WAPSessionStep{Writer: p, UA: p, Nonce: func() int { return 99999 }, Now: time.Now}
	state := &WAPUserState{}
	err := s.CheckUser(context.Background(), WAPUserInput{Account: &Account{Password: "abcdef"}, Password: "abcdef", SiteID: "1000"}, state)
	if err == nil || len(p.events) != 0 || state.SessID != "" {
		t.Fatal("invalid dependency wrote login state")
	}
}
