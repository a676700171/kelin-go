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
	"time"

	"kelin-go/internal/legacy"
)

type bodyModelVector map[string]json.RawMessage
type bodyTestModel struct {
	Text   map[string]legacy.Text
	Number map[string]int64
}

func decodeBodyModel(t *testing.T, v bodyModelVector) *bodyTestModel {
	t.Helper()
	if v == nil {
		return nil
	}
	if len(v) != 9 {
		t.Fatal("incomplete original raw model")
	}
	m := &bodyTestModel{Text: map[string]legacy.Text{}, Number: map[string]int64{}}
	for name, raw := range v {
		if name == "userid" || name == "LockUser" || name == "SessionTimeout" {
			var value int64
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			m.Number[name] = value
		} else {
			var value legacy.Text
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			m.Text[name] = value
		}
	}
	return m
}

func bodyFields(s *WAPLoadBodyState) map[string]*legacy.Text {
	return map[string]*legacy.Text{"siteid": &s.SiteID, "userid": &s.UserID, "ver": &s.Ver, "cs": &s.CS, "lang": &s.Lang,
		"myua": &s.MyUA, "width": &s.Width, "TJ": &s.TJ, "sid": &s.SID, "sid1": &s.SID1, "sid2": &s.SID2,
		"sessionid": &s.SessionID, "nickname": &s.Nickname, "http_start": &s.HTTPStart, "r": &s.R, "IP": &s.IP, "UA": &s.UA}
}

type bodyOperation struct {
	Kind, Name string
	Text       legacy.Text
	Number     int64
	Reference  string
}

func TestOriginalContinuousWAPLoadBody(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_wap_load_body.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "0CDE4B30236EF744A489F9574E2142C48FDD19B89B2B0C6078E4BB9099919E72" {
		t.Fatal("original continuous body fixture changed")
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		Cases         []struct {
			Input struct {
				Fields                 map[string]legacy.Text
				Host, C, Open, Check   legacy.Text
				Versions               []legacy.Text
				NullSite               bool `json:"null_site"`
				NullPrevious           bool `json:"null_previous"`
				NullLookup             bool `json:"null_lookup"`
				NullBLL                bool `json:"null_bll"`
				NullCSS                bool `json:"null_css"`
				AliasCSS               bool `json:"alias_css"`
				AliasUser              bool `json:"alias_user"`
				AliasSite              bool `json:"alias_site"`
				NullResponseAt         int  `json:"null_response_at"`
				NullCookies            bool `json:"null_cookies"`
				NullCookie             bool `json:"null_cookie"`
				DateMin                bool `json:"date_min"`
				Failure                string
				Previous, Lookup, Site bodyModelVector
			}
			Exception     *string
			Events        []string
			Operations    []bodyOperation
			Result        map[string]legacy.Text
			UserReference string          `json:"user_reference"`
			SiteReference string          `json:"site_reference"`
			PreviousAfter bodyModelVector `json:"previous_after"`
			LookupAfter   bodyModelVector `json:"lookup_after"`
			SiteAfter     bodyModelVector `json:"site_after"`
			CSS           legacy.Text
			PreviousCSS   legacy.Text `json:"previous_css"`
			LookupCSS     legacy.Text `json:"lookup_css"`
			CSSReference  string      `json:"css_reference"`
			Cookie        struct {
				Value    legacy.Text
				Path     string
				HTTPOnly bool `json:"http_only"`
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 403 || fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("incomplete original body evidence")
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			text := legacy.TextFromString
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}, VersionValues: c.Input.Versions, OpenRedirect: c.Input.Open}
			if len(c.Input.Fields) != 17 || len(c.Result) != 17 {
				t.Fatal("incomplete shared page frame")
			}
			for name, p := range bodyFields(s) {
				*p = c.Input.Fields[name]
			}
			previous, site, lookup := decodeBodyModel(t, c.Input.Previous), decodeBodyModel(t, c.Input.Site), decodeBodyModel(t, c.Input.Lookup)
			if c.Input.NullLookup {
				lookup = nil
			} else if c.Input.AliasSite {
				lookup = site
			} else if c.Input.AliasUser {
				lookup = previous
			}
			if previous != nil {
				s.User = previous
			}
			if site != nil {
				s.Site = site
			}
			if !c.Input.NullBLL {
				s.BLL = &struct{}{}
			}
			previousCSS := &WAPCSSBuffer{Text: append(text("old:[width]"), 0xd800)}
			var lookupCSS *WAPCSSBuffer
			if !c.Input.NullCSS {
				lookupCSS = &WAPCSSBuffer{Text: append(text("css:[width]/[width]"), 0xd800)}
			}
			if !c.Input.NullCSS && c.Input.AliasCSS {
				lookupCSS = previousCSS
			}
			s.CSS = previousCSS
			ref := func(model any) string {
				if model == nil {
					return "null"
				}
				if site != nil && model == site {
					return "site"
				}
				if previous != nil && model == previous {
					return "previous"
				}
				if lookup != nil && model == lookup {
					return "lookup"
				}
				return "other"
			}
			events, operations := []string{}, []bodyOperation{}
			counts := map[string]int{}
			failure, termination := errors.New("probe:"+c.Input.Failure), errors.New("probe:end")
			event := func(name string) error {
				events = append(events, name)
				counts[name]++
				if c.Input.Failure == name || c.Input.Failure == fmt.Sprintf("%s:%d", name, counts[name]) {
					return failure
				}
				return nil
			}
			op := func(kind, name string, value legacy.Text, number int64, reference string) {
				operations = append(operations, bodyOperation{Kind: kind, Name: name, Text: value, Number: number, Reference: reference})
			}
			cookieValue := text("old-cookie")
			cookie := &WAPSiteGateCookie{SetValue: func(value legacy.Text) error {
				if err := event("cookie-value"); err != nil {
					return err
				}
				op("cookie", "value", value, 0, "")
				cookieValue = value
				return nil
			}}
			cookies := &WAPSiteGateCookies{Get: func(name legacy.Text) (*WAPSiteGateCookie, error) {
				if err := event("cookie"); err != nil {
					return nil, err
				}
				op("cookie", "name", name, 0, "")
				if c.Input.NullCookie {
					return nil, nil
				}
				return cookie, nil
			}}
			response := &WAPPageResponse{
				Set: func(p WAPResponseProperty) error {
					if err := event("response-set:" + p.Name); err != nil {
						return err
					}
					op("response", p.Name, p.Text, p.Number, "")
					return nil
				},
				Cookies: func() (*WAPSiteGateCookies, error) {
					if err := event("cookies"); err != nil {
						return nil, err
					}
					if c.Input.NullCookies {
						return nil, nil
					}
					return cookies, nil
				},
				Redirect: func(target legacy.Text) error {
					if err := event("redirect"); err != nil {
						return err
					}
					op("redirect", "target", target, 0, "")
					if c.Input.Failure == "redirect:end" {
						return termination
					}
					return nil
				},
			}
			responseReads := 0
			p := WAPLoadBodySteps{
				LookupCSS: func(site, style legacy.Text) (*WAPCSSBuffer, error) {
					if err := event("css"); err != nil {
						return nil, err
					}
					op("css", "site", site, 0, "")
					op("css", "style", style, 0, "")
					return lookupCSS, nil
				},
				Clock: func() (time.Time, error) {
					if err := event("now"); err != nil {
						return time.Time{}, err
					}
					if c.Input.DateMin {
						return time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), nil
					}
					return time.Date(2026, 10, 30, 10, 0, 0, 123456700, legacy.Shanghai()), nil
				},
				Response: func() (*WAPPageResponse, error) {
					if err := event("response"); err != nil {
						return nil, err
					}
					responseReads++
					if responseReads == c.Input.NullResponseAt {
						return nil, nil
					}
					return response, nil
				},
				RequestValue: func(name legacy.Text) (legacy.Text, error) {
					if !textEqual(name, "c") {
						t.Fatal("unexpected body request input")
					}
					return c.Input.C, event("value:c")
				},
				CheckSite: func(model any, ipUA, userID legacy.Text) (legacy.Text, error) {
					if err := event("site-check"); err != nil {
						return nil, err
					}
					op("check", "site", nil, 0, ref(model))
					op("check", "ip_ua", ipUA, 0, "")
					op("check", "user_id", userID, 0, "")
					return c.Input.Check, nil
				},
				ShowTip: func(message, url legacy.Text) error {
					if err := event("tip"); err != nil {
						return err
					}
					op("tip", "message", message, 0, "")
					op("tip", "url", url, 0, "")
					if c.Input.Failure == "tip:end" {
						return termination
					}
					return nil
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					if err := event("starts"); err != nil {
						return false, err
					}
					var expected *bodyOperation
					for i := range c.Operations {
						if c.Operations[i].Kind == "starts" && c.Operations[i].Name == "source" {
							expected = &c.Operations[i]
							break
						}
					}
					if expected == nil || !reflect.DeepEqual(source, expected.Text) || !textEqual(value, "http") {
						t.Fatal("original culture call changed")
					}
					op("starts", "source", source, expected.Number, "")
					op("starts", "value", value, 0, "")
					return expected.Number != 0, nil
				},
				User: WAPBodyUserSteps{
					LookupUser: func(bll any, userID, siteID legacy.Text) (any, error) {
						if bll != s.BLL || bll == nil {
							t.Fatal("BLL receiver changed")
						}
						if err := event("lookup-user"); err != nil {
							return nil, err
						}
						op("lookup", "user_id", userID, 0, "")
						op("lookup", "site_id", siteID, 0, "")
						if lookup == nil {
							return nil, nil
						}
						return lookup, nil
					},
					UserText: func(model any, name string) (legacy.Text, error) {
						if err := event("get:" + name); err != nil {
							return nil, err
						}
						m := model.(*bodyTestModel)
						value, ok := m.Text[name]
						if !ok {
							t.Fatal("unexpected body text getter", name)
						}
						if name == "nickname" {
							var err error
							value, err = ReadWAPNickname(&value)
							if err != nil {
								return nil, err
							}
							m.Text[name] = value
						}
						op("get", name, value, 0, ref(model))
						return value, nil
					},
					UserNumber: func(model any, name string) (int64, error) {
						if err := event("get:" + name); err != nil {
							return 0, err
						}
						value, ok := model.(*bodyTestModel).Number[name]
						if !ok {
							t.Fatal("unexpected body number getter", name)
						}
						op("get", name, nil, value, ref(model))
						return value, nil
					},
					SetText: func(model any, name string, value legacy.Text) error {
						if err := event("set:" + name); err != nil {
							return err
						}
						op("set", name, value, 0, ref(model))
						model.(*bodyTestModel).Text[name] = value
						return nil
					},
					SetNumber: func(model any, name string, value int64) error {
						if err := event("set:" + name); err != nil {
							return err
						}
						op("set", name, nil, value, ref(model))
						model.(*bodyTestModel).Number[name] = value
						return nil
					},
					GetLang: func(value legacy.Text) (legacy.Text, error) {
						if err := event("lang"); err != nil {
							return nil, err
						}
						op("lang", "input", value, 0, "")
						return text("guest&"), nil
					},
				},
			}
			err := LoadWAPBody(s, c.Input.Host, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, legacy.ErrCLRNullString), errors.Is(err, ErrWAPCSSNull):
					name = "System.NullReferenceException"
				case errors.Is(err, ErrWAPDateRange):
					name = "System.ArgumentOutOfRangeException"
				case errors.Is(err, ErrWAPSiteGateRange):
					name = "System.IndexOutOfRangeException"
				case err == failure:
					name = "System.InvalidOperationException"
				case err == termination:
					name = "System.OperationCanceledException"
				default:
					t.Fatal("unexpected continuous body error", err)
				}
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) {
				t.Fatalf("exception %v/%v; events %v/%v; operations %v/%v", exception, c.Exception, events, c.Events, operations, c.Operations)
			}
			for name, p := range bodyFields(s) {
				if !reflect.DeepEqual(*p, c.Result[name]) {
					t.Errorf("partial %s = %04X, want %04X", name, *p, c.Result[name])
				}
			}
			if ref(s.User) != c.UserReference || ref(s.Site) != c.SiteReference {
				t.Fatal("shared model identity changed")
			}
			for _, pair := range []struct {
				got  *bodyTestModel
				want bodyModelVector
			}{{previous, c.PreviousAfter}, {lookup, c.LookupAfter}, {site, c.SiteAfter}} {
				if !reflect.DeepEqual(pair.got, decodeBodyModel(t, pair.want)) {
					t.Fatal("raw model mutation differs")
				}
			}
			cssRef := "null"
			var cssText, lookupText legacy.Text
			if s.CSS != nil {
				cssText = s.CSS.Text
				cssRef = "lookup"
				if s.CSS == previousCSS {
					cssRef = "previous"
				}
			}
			if lookupCSS != nil {
				lookupText = lookupCSS.Text
			}
			if cssRef != c.CSSReference || !reflect.DeepEqual(cssText, c.CSS) || !reflect.DeepEqual(previousCSS.Text, c.PreviousCSS) || !reflect.DeepEqual(lookupText, c.LookupCSS) {
				t.Fatal("shared CSS buffer identity/mutation changed")
			}
			if !reflect.DeepEqual(cookieValue, c.Cookie.Value) || c.Cookie.Path != "/scope" || !c.Cookie.HTTPOnly {
				t.Fatal("response cookie state changed")
			}
		})
	}
}

func TestWAPBodyMissingDependencyDoesNotAdvance(t *testing.T) {
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: legacy.TextFromString("1")}, SID2: legacy.TextFromString("old-suffix")}
	if err := LoadWAPBody(s, nil, WAPLoadBodySteps{}); !errors.Is(err, ErrWAPLoadBodyPending) || !textEqual(s.SID2, "old-suffix") {
		t.Fatal("missing response passed or advanced page state", err)
	}
}

func TestWAPBodyTypedNullLookupFollowsMissingMemberFlow(t *testing.T) {
	for _, terminate := range []bool{false, true} {
		s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: legacy.TextFromString("1"), UserID: legacy.TextFromString("1000")}, BLL: &struct{}{}}
		cleared, readLock := false, false
		stop := errors.New("Response.End")
		p := WAPLoadBodySteps{
			Clock:        func() (time.Time, error) { return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil },
			RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("o"), nil },
			Response: func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Cookies: func() (*WAPSiteGateCookies, error) {
					return &WAPSiteGateCookies{Get: func(legacy.Text) (*WAPSiteGateCookie, error) {
						return &WAPSiteGateCookie{SetValue: func(legacy.Text) error { cleared = true; return nil }}, nil
					}}, nil
				}}, nil
			},
			ShowTip: func(legacy.Text, legacy.Text) error {
				if terminate {
					return stop
				}
				return nil
			},
			User: WAPBodyUserSteps{
				LookupUser: func(any, legacy.Text, legacy.Text) (any, error) { return (*bodyTestModel)(nil), nil },
				UserNumber: func(any, string) (int64, error) { readLock = true; return 0, nil },
			},
		}
		err := LoadWAPBody(s, nil, p)
		if !cleared || readLock || s.User != nil || terminate && err != stop || !terminate && !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("typed null lookup was treated as a member", err)
		}
	}
}
