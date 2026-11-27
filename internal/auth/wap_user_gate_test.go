package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type gateModelVector struct {
	UserID         int64 `json:"userid"`
	Nickname       *string
	ManagerLevel   *string `json:"managerlvl"`
	SessionTimeout int64   `json:"session_timeout"`
	LockUser       int64   `json:"lock_user"`
	SIDTimeOut     *string `json:"sid_timeout"`
}

func gateVectorModel(t *testing.T, m *gateModelVector) *WAPUserGateData {
	t.Helper()
	if m == nil {
		return nil
	}
	return &WAPUserGateData{UserID: m.UserID, SessionTimeout: m.SessionTimeout, LockUser: m.LockUser,
		Nickname: unhexSIDText(t, m.Nickname), ManagerLevel: unhexSIDText(t, m.ManagerLevel), SIDTimeOut: unhexSIDText(t, m.SIDTimeOut)}
}

func gateFields(s *WAPUserGateState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"userid": &s.UserID, "siteid": &s.SiteID, "sessionid": &s.SessionID, "sid1": &s.SID1,
		"sid2": &s.SID2, "nickname": &s.Nickname, "http_start": &s.HTTPStart, "r": &s.R}
}

func TestWAPUserGateAgainstOriginalIL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_user_gate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "FE696BC8623CC24E3B0100BE629449BECD92C7E2E1E83A24E092140BD9D1DC6B" {
		t.Fatal("original gate fixture changed")
	}
	var fixture struct {
		Cases []struct {
			Initial, Result struct {
				Fields map[string]*string
				User   *gateModelVector
			}
			Lookup, Previous              *gateModelVector
			LookupAfter                   *gateModelVector `json:"lookup_after"`
			Host, Language, Mobile, Email *string
			NullSite                      bool `json:"null_site"`
			Alias                         bool
			ResultIsPrevious              bool `json:"result_is_previous"`
			ResultIsLookup                bool `json:"result_is_lookup"`
			Cookie                        struct {
				Name, Value *string
				Path        string
				HTTPOnly    bool `json:"http_only"`
			}
			Failure      string
			Next         WAPUserGateNext
			Error        *string
			ErrorMessage *string `json:"error_message"`
			Events       []string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 772 {
		t.Fatal("incomplete user gate coverage")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &WAPUserGateState{SIDReadState: &SIDReadState{}, User: gateVectorModel(t, c.Initial.User)}
			if len(c.Initial.Fields) != 8 || len(c.Result.Fields) != 8 {
				t.Fatal("incomplete state snapshot")
			}
			for name, field := range gateFields(s) {
				*field = unhexSIDText(t, c.Initial.Fields[name])
			}
			if !c.NullSite {
				s.Site = &WAPUserGateSite{Mobile: unhexSIDText(t, c.Mobile), Email: unhexSIDText(t, c.Email)}
			}
			previous, lookup := s.User, gateVectorModel(t, c.Lookup)
			if c.Alias {
				lookup = previous
			}
			host := unhexSIDText(t, c.Host)
			cookieName := concatWAPGateText(legacy.TextFromString("sid"), host)
			cookieValue := legacy.TextFromString("previous-cookie")
			events := []string{}
			event := func(kind, value string) error {
				events = append(events, kind+":"+value)
				if c.Failure == kind {
					return errors.New("probe:" + kind)
				}
				return nil
			}
			p := WAPUserGate{
				LookupUser: func(uid, sid legacy.Text) (*WAPUserGateData, error) {
					return lookup, event("lookup", responseProbeHex(uid)+":"+responseProbeHex(sid))
				},
				GetLang: func(text legacy.Text) (legacy.Text, error) {
					return unhexSIDText(t, c.Language), event("lang", responseProbeHex(text))
				},
				CookieValue: func(name, value legacy.Text) error {
					if err := event("cookie", responseProbeHex(name)); err != nil {
						return err
					}
					if !reflect.DeepEqual(name, cookieName) {
						t.Fatal("wrong cookie selected")
					}
					if err := event("value", responseProbeHex(name)+":"+responseProbeHex(value)); err != nil {
						return err
					}
					cookieValue = value
					return nil
				},
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip", responseProbeHex(message)+":"+responseProbeHex(url)); err != nil {
						return err
					}
					if c.Failure == "end" {
						return errors.New("probe:end")
					}
					return nil
				},
			}
			next, err := p.Apply(s, host)
			if next != c.Next {
				t.Errorf("next %d want %d", next, c.Next)
			}
			if c.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				switch *c.Error {
				case "System.NullReferenceException":
					if !errors.Is(err, ErrWAPUserGateNull) && !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("wrong null error", err)
					}
				case "System.InvalidOperationException", "System.OperationCanceledException":
					if err == nil || c.ErrorMessage == nil || err.Error() != *c.ErrorMessage {
						t.Fatal("wrong boundary error", err)
					}
				default:
					t.Fatal("unexpected original error", *c.Error)
				}
			}
			for name, field := range gateFields(s) {
				if !reflect.DeepEqual(*field, unhexSIDText(t, c.Result.Fields[name])) {
					t.Errorf("%s differs", name)
				}
			}
			for _, pair := range []struct {
				name string
				got  *WAPUserGateData
				want *gateModelVector
			}{
				{"page", s.User, c.Result.User}, {"previous", previous, c.Previous}, {"lookup", lookup, c.LookupAfter},
			} {
				if !reflect.DeepEqual(pair.got, gateVectorModel(t, pair.want)) {
					t.Errorf("%s model differs", pair.name)
				}
			}
			if (s.User == previous) != c.ResultIsPrevious || (s.User == lookup) != c.ResultIsLookup {
				t.Error("model identity/alias differs")
			}
			if !reflect.DeepEqual(cookieName, unhexSIDText(t, c.Cookie.Name)) || !reflect.DeepEqual(cookieValue, unhexSIDText(t, c.Cookie.Value)) || c.Cookie.Path != "/scope" || !c.Cookie.HTTPOnly {
				t.Error("cookie differs")
			}
			if !reflect.DeepEqual(events, c.Events) {
				t.Errorf("events got %q want %q", events, c.Events)
			}
		})
	}
}
