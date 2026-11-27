package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// These fixture paths only use the observed comma search. This is not a
// general current-culture IndexOf implementation for production HTTP.
func inputFixtureSource(values legacy.RequestValues, filter legacy.InputFilter, host, header legacy.Text) WAPLoadSourceSteps {
	cookies := parseSIDCookies(header)
	return WAPLoadSourceSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			return values.GetRequestValue(name.String(), filter, false)
		},
		Request: func() (*WAPLoadInputRequest, error) {
			return &WAPLoadInputRequest{
				ServerVariables: func() (*WAPLoadInputVariables, error) {
					return &WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return host, nil }}, nil
				},
				Cookies: func() (*WAPLoadTailCookies, error) {
					return &WAPLoadTailCookies{Get: func(name legacy.Text) (*WAPLoadTailCookie, error) {
						for _, cookie := range cookies {
							if equalCookieName(cookie.name, name) {
								return &WAPLoadTailCookie{Value: func() (legacy.Text, error) { return cookie.value, nil }}, nil
							}
						}
						return nil, nil
					}}, nil
				},
			}, nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			return strings.Index(source.String(), value.String()), nil
		},
	}
}

func inputFixtureSession(value legacy.Text) func() (*WAPLoadTailSession, error) {
	return func() (*WAPLoadTailSession, error) {
		return &WAPLoadTailSession{Get: func(legacy.Text) (*WAPLoadTailObject, error) {
			if value == nil {
				return nil, nil
			}
			return &WAPLoadTailObject{ToString: func() (legacy.Text, error) { return value, nil }}, nil
		}}, nil
	}
}

func inputFields(s *WAPLoadBodyState) map[string]*legacy.Text {
	fields := sidFieldMap(s.SIDReadState)
	fields["classid"], fields["r"] = &s.ClassID, &s.R
	return fields
}

func TestWAPLiveSourceAgainstOriginalRequestVectors(t *testing.T) {
	fixture := loadSIDSourceFixture(t)
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
			fields := sidFieldMap(s.SIDReadState)
			fields["classid"] = &s.ClassID
			for _, field := range fields {
				*field = legacy.Text{}
			}
			s.SID1Session = nil
			s.UserID, s.CS, s.MyUA = legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.TextFromString("0")
			values, err := legacy.ParseRequestValues(c.Query, []byte(c.Body), c.Charset)
			if err != nil {
				t.Fatal(err)
			}
			err = LoadWAPSource(s, inputFixtureSource(values, legacy.InputFilter{KLIn: c.KLIn, KLFilterAll: c.KLFilterAll},
				unhexSIDText(t, c.ServerHost), legacy.TextFromString(c.CookieHeader)))
			if c.SourceError == nil && err != nil || c.SourceError != nil && !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("source exception differs: %v", err)
			}
			check := func(want map[string]*string) {
				t.Helper()
				for name, field := range fields {
					if !reflect.DeepEqual(*field, unhexSIDText(t, want[name])) {
						t.Errorf("%s got %04X want %v", name, *field, want[name])
					}
				}
			}
			check(c.Selected)
			if c.SourceError == nil {
				err = ReadWAPSIDFields(s.SIDReadState, WAPSIDReadSteps{Session: inputFixtureSession(unhexSIDText(t, c.SessionSID1))})
				if err != nil {
					t.Fatal(err)
				}
			}
			check(c.Result)
		})
	}
}

func TestWAPLiveInputAgainstOriginalPreludeVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_sid_prelude.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []preludeCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 404 {
		t.Fatal("incomplete original prelude evidence", err)
	}
	for n, c := range fixture.Cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			initial, prelude, events := preparePreludeCase(t, c)
			s := &WAPLoadBodyState{SIDReadState: &initial.SIDReadState, ClassID: initial.ClassID, R: initial.R}
			s.Random = chromeTestRandom(func(min, max int) (int, error) {
				if min != 5000 || max != 99999 {
					t.Fatal("original nonce bounds changed")
				}
				return prelude.Nonce()
			})
			values, err := legacy.ParseRequestValues(c.Query, []byte(c.Body), "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			source := inputFixtureSource(values, legacy.InputFilter{}, unhexSIDText(t, c.ServerHost), legacy.TextFromString(c.CookieHeader))
			if c.RunSource {
				err = LoadWAPInput(s, WAPLoadInputSteps{Source: source, Prelude: prelude,
					SID: WAPSIDReadSteps{Session: inputFixtureSession(unhexSIDText(t, c.SessionSID1))}})
			} else {
				err = prelude.prepareFields(s.SIDReadState, &s.ClassID, &s.R, source.RequestValue, prelude.Nonce)
				if err == nil {
					err = ReadWAPSIDFields(s.SIDReadState, WAPSIDReadSteps{Session: inputFixtureSession(unhexSIDText(t, c.SessionSID1))})
				}
			}
			if c.Error == nil && err != nil || c.Error != nil && err == nil {
				t.Fatalf("original error differs: %v", err)
			}
			if err != nil && c.Error != nil {
				if *c.Error == "System.NullReferenceException" {
					if !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("source null error changed", err)
					}
				} else if c.ErrorMessage == nil || err.Error() != *c.ErrorMessage {
					t.Fatal("prelude adapter error changed", err)
				}
			}
			for name, field := range inputFields(s) {
				if !reflect.DeepEqual(*field, unhexSIDText(t, c.Result[name])) {
					t.Errorf("%s got %04X want %v", name, *field, c.Result[name])
				}
			}
			cache := SIDCacheState{Enabled: unhexSIDText(t, c.CacheResult.Enabled), Interval: unhexSIDText(t, c.CacheResult.Interval), LastHour: c.CacheResult.LastHour}
			if !reflect.DeepEqual(*prelude.Cache, cache) || !reflect.DeepEqual(*events, c.Events) {
				t.Fatalf("original cache/call partial effects differ: %q want %q", *events, c.Events)
			}
		})
	}
}

func TestWAPLiveInputReacquiresCookieAndSession(t *testing.T) {
	text := legacy.TextFromString
	values, err := legacy.ParseRequestValues("siteid=0&classid=0", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SID1: text(""), TJ: text(""), UserID: text("0")}}
	events := []string{}
	source := inputFixtureSource(values, legacy.InputFilter{}, text("wap.site.test"), nil)
	value := source.RequestValue
	source.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "value:"+name.String())
		return value(name)
	}
	requestReads, cookieReads, sessionReads := 0, 0, 0
	source.Request = func() (*WAPLoadInputRequest, error) {
		requestReads++
		events = append(events, "request")
		return &WAPLoadInputRequest{
			ServerVariables: func() (*WAPLoadInputVariables, error) {
				events = append(events, "variables")
				return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "server:"+name.String())
					return text("wap.site.test"), nil
				}}, nil
			},
			Cookies: func() (*WAPLoadTailCookies, error) {
				events = append(events, "cookies")
				return &WAPLoadTailCookies{Get: func(name legacy.Text) (*WAPLoadTailCookie, error) {
					cookieReads++
					events = append(events, "cookie:"+name.String())
					return &WAPLoadTailCookie{Value: func() (legacy.Text, error) {
						events = append(events, "cookie-value")
						if cookieReads != 2 || requestReads != 3 {
							t.Fatal("cookie was not reacquired before Value")
						}
						return text("-2-0-0-0-240,ignored"), nil
					}}, nil
				}}, nil
			},
		}, nil
	}
	s.Random = chromeTestRandom(func(min, max int) (int, error) { events = append(events, "random"); return 54321, nil })
	err = LoadWAPInput(s, WAPLoadInputSteps{Source: source, Prelude: SIDPrelude{Cache: &SIDCacheState{Enabled: text("0")}},
		SID: WAPSIDReadSteps{
			Session: func() (*WAPLoadTailSession, error) {
				sessionReads++
				events = append(events, "session")
				return &WAPLoadTailSession{Get: func(name legacy.Text) (*WAPLoadTailObject, error) {
					events = append(events, "session-item:"+name.String())
					return &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
						events = append(events, "to-string")
						if sessionReads != 2 {
							t.Fatal("session item was not reacquired before ToString")
						}
						return text("actual-token"), nil
					}}, nil
				}}, nil
			},
			Decode: func(token legacy.Text) (legacy.Text, error) {
				events = append(events, "decode")
				if !textEqual(token, "actual-token") {
					t.Fatal("decoded the stale session object")
				}
				return text("1000_54321_1001_0_hash"), nil
			},
		}})
	want := []string{"value:siteid", "value:classid", "value:sid", "request", "variables", "server:HTTP_HOST", "request", "cookies", "cookie:sidwap", "request", "cookies", "cookie:sidwap", "cookie-value", "random", "value:TJ", "session", "session-item:sid1", "session", "session-item:sid1", "to-string", "decode"}
	if err != nil || !reflect.DeepEqual(events, want) || !textEqual(s.SiteID, "1000") || !textEqual(s.UserID, "1001") || !textEqual(s.SID1, "") || !textEqual(s.SID1Session, "actual-token") || !textEqual(s.R, "54321") {
		t.Fatalf("live input state/calls differ: %v, %q", err, events)
	}
}

func TestWAPInputPreservesStateAndStopsOnPending(t *testing.T) {
	text := legacy.TextFromString
	values, err := legacy.ParseRequestValues("siteid=1000&classid=0&sid=-2-0-0-0-240", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{TJ: text(""), UserID: text("0")}, SID: text("not-ready")}
	s.Random = chromeTestRandom(func(int, int) (int, error) { return 54321, nil })
	called := false
	err = LoadWAPInputBody(s, WAPLoadInputSteps{Source: inputFixtureSource(values, legacy.InputFilter{}, text("127.0.0.1"), nil),
		Prelude: SIDPrelude{Cache: &SIDCacheState{Enabled: text("0")}}}, WAPLoadDefaultsSteps{
		LookupSite: func(any, legacy.Text) (any, error) { called = true; return nil, nil },
	}, WAPLoadBodySteps{})
	if !errors.Is(err, ErrWAPLoadInputPending) || called || !textEqual(s.Ver, "2") || !textEqual(s.Width, "240") || !textEqual(s.R, "54321") || !textEqual(s.SID, "not-ready") {
		t.Fatalf("missing session adapter was caught as successful input: %v", err)
	}
	// A real CLR/backend exception is caught by the original SID catch. This
	// permits only the next defaults stage, never a successful page/identity.
	failure := errors.New("session backend exception")
	err = ReadWAPSIDFields(s.SIDReadState, WAPSIDReadSteps{Session: func() (*WAPLoadTailSession, error) { return nil, failure }})
	if err != nil || !textEqual(s.SID1, "") || !textEqual(s.Width, "240") {
		t.Fatalf("original SID catch partial state changed: %v", err)
	}
}

func TestWAPInputPreludeClockFailureBeforeCacheCheckpoint(t *testing.T) {
	text := legacy.TextFromString
	for _, failAt := range []int{1, 2} {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			cache := &SIDCacheState{Enabled: text("1"), Interval: text("1"), LastHour: 9}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("x")}, ClassID: text("00"), R: text("old")}
			reads := 0
			failure := errors.New("clock failed")
			err := (SIDPrelude{Cache: cache, Clock: func() (time.Time, error) {
				reads++
				if reads == failAt {
					return time.Time{}, failure
				}
				return time.Date(2026, 10, 30, 2, 0, 0, 0, time.UTC), nil
			}}).prepareFields(s.SIDReadState, &s.ClassID, &s.R, nil, nil)
			if !errors.Is(err, failure) || cache.LastHour != 9 || !textEqual(s.SiteID, "0") || !textEqual(s.ClassID, "00") || !textEqual(s.R, "old") {
				t.Fatalf("clock failure overwrote checkpoint or earlier normalized state: %v", err)
			}
		})
	}
}

func TestWAPIssuedSIDThroughLiveInputDefaultsAndAccountGate(t *testing.T) {
	testWAPIssuedSIDThroughHomepage(t, func(p WAPHomepageSteps) WAPHomepageSteps { return p })
}

func testWAPIssuedSIDThroughHomepage(t *testing.T, bind func(WAPHomepageSteps) WAPHomepageSteps) {
	text := legacy.TextFromString
	for _, save := range []string{"0", "1"} {
		for _, stale := range []bool{false, true} {
			for _, licensed := range []bool{false, true} {
				for _, view := range []string{"pass", "pending", "deny"} {
					t.Run(fmt.Sprintf("save=%s/stale=%v/licensed=%v/view=%s", save, stale, licensed, view), func(t *testing.T) {
						var viewError error
						if view == "pending" {
							viewError = wapLoadTailPending("real view/fee checks")
						} else if view == "deny" {
							viewError = errors.New("terminal permission tip")
						}
						now := time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai())
						authority, _, _ := selfWAPFixture(t, "3", now)
						if !licensed {
							if err := authority.Deactivate(); err != nil {
								t.Fatal(err)
							}
						}
						deployment, err := ReadWAPSelfDeployment(authority, "wap.site.test", now)
						if err != nil {
							t.Fatal(err)
						}
						probe := &sessionProbe{}
						issued := &WAPUserState{MyUA: "0", Width: "240"}
						step := WAPSessionStep{Writer: probe, UA: probe, Nonce: func() int { return 54321 },
							Now: func() time.Time { return time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC) }}
						if err := step.CheckUser(context.Background(), WAPUserInput{Account: &Account{UserID: 1001, Password: "49BA59ABBE56E057"},
							Password: "123456", SiteID: "1000", Host: "wap.site.test", SaveSID: save, Ver: "2", CS: "0", Lang: "0"}, issued); err != nil {
							t.Fatal(err)
						}
						query, header := "siteid=0&classid=0&c=v&m=ignored", issued.Cookies[0].Name+"="+issued.Cookies[0].Value
						var session legacy.Text
						if save == "1" {
							query += "&sid=" + issued.SID
							session = text(*issued.SID1)
							header = "sidwap=stale-2-0-0-0-240"
						}
						values, err := legacy.ParseRequestValues(query, nil, "utf-8")
						if err != nil {
							t.Fatal(err)
						}
						s := NewWAPHomepageState()
						s.GlobalTop, s.GlobalDown = text(""), text("")
						s.NonVIPTop, s.NonVIPDown, s.InOpen, s.DeleteOnlineInterval = text(""), text(""), text("1"), text("180")
						root := populatedWAPClass(t)
						s.Class = root
						ranges := [][2]int{}
						s.Random = chromeTestRandom(func(min, max int) (int, error) { ranges = append(ranges, [2]int{min, max}); return 5678, nil })
						site := classFixtureSite()
						site.Text["Version"], site.Text["sitemoneyname"] = text("2|0|240"), text("coin")
						site.Text["username"], site.Text["siteVIP"] = text("owner"), text("1")
						site.Number["MaxPerPage_Default"] = 0
						member := &bodyTestModel{Text: map[string]legacy.Text{"SidTimeOut": text(issued.SessID), "nickname": text("member&name"), "MailServerUserName": text("Nokia")}, Number: map[string]int64{"LockUser": 0}}
						member.Text["managerlvl"] = text("03")
						member.Number["money"], member.Number["expr"] = 123, 456
						if stale {
							member.Text["SidTimeOut"] = text("stale")
						}
						models := defaultsModelSteps()
						getText := models.UserText
						models.UserText = func(model any, name string) (legacy.Text, error) {
							if name == "nickname" {
								nick := model.(*bodyTestModel).Text[name]
								value, err := ReadWAPNickname(&nick)
								model.(*bodyTestModel).Text[name] = nick
								return value, err
							}
							return getText(model, name)
						}
						lookedUp, cleared := false, false
						models.LookupUser = func(bll any, userID, siteID legacy.Text) (any, error) {
							lookedUp = true
							if bll != s.BLL || !textEqual(userID, "1001") || !textEqual(siteID, "1000") || !textEqual(s.SessionID, issued.SessID) {
								t.Fatal("actual issued SID did not reach the full-model account lookup")
							}
							return member, nil
						}
						ended := errors.New("terminal tip response")
						classSets, clockReads, views, maintenance, siteURLQueries, siteURLSessions := 0, 0, 0, 0, 0, 0
						pageLoads, pageVisits, pageContexts := 0, 0, 0
						liveSession := func() (*WAPLoadTailSession, error) {
							return &WAPLoadTailSession{Get: func(name legacy.Text) (*WAPLoadTailObject, error) {
								if textEqual(name, "siteurl") {
									siteURLSessions++
									return nil, nil
								}
								if session == nil {
									return nil, nil
								}
								if !textEqual(name, "sid1") {
									t.Fatal("unobserved live session item")
								}
								return &WAPLoadTailObject{ToString: func() (legacy.Text, error) { return session, nil }}, nil
							}}, nil
						}
						source := inputFixtureSource(values, legacy.InputFilter{}, text("wap.site.test"), text(header))
						reader := source.RequestValue
						source.RequestValue = func(name legacy.Text) (legacy.Text, error) {
							if textEqual(name, "siteurl") {
								siteURLQueries++
							}
							return reader(name)
						}
						request := source.Request
						source.Request = func() (*WAPLoadInputRequest, error) {
							r, err := request()
							if err != nil || r == nil {
								return r, err
							}
							variables := r.ServerVariables
							r.ServerVariables = func() (*WAPLoadInputVariables, error) {
								v, err := variables()
								if err != nil || v == nil {
									return v, err
								}
								get := v.Get
								v.Get = func(name legacy.Text) (legacy.Text, error) {
									if textEqual(name, "HTTP_USER_AGENT") {
										return text("live-agent"), nil
									}
									if textEqual(name, "REMOTE_ADDR") {
										return text("127.0.0.1"), nil
									}
									return get(name)
								}
								return v, nil
							}
							return r, nil
						}
						liveBLL := &struct{ ID int }{7}
						bootstrapCalls, randomConstructors := 0, 0
						liveRandom := s.Random
						err = bind(WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{
							CloseTip: func() (legacy.Text, error) { return text(""), nil },
							Config: func(name string) (legacy.Text, error) {
								if name != "InstanceName" {
									t.Fatal("bootstrap requested retired vendor configuration")
								}
								return text("mysql"), nil
							},
							NewBLL: func(instance legacy.Text) (any, error) {
								if !textEqual(instance, "mysql") {
									t.Fatal("bootstrap lost its instance argument")
								}
								bootstrapCalls++
								return liveBLL, nil
							},
						}, Input: WAPLoadInputSteps{Source: source, NewRandom: func() (WAPChromeRandom, error) {
							randomConstructors++
							if s.BLL != liveBLL || !textEqual(s.HostPrefix, "wap") {
								t.Fatal("Random was constructed before bootstrap/source")
							}
							return liveRandom, nil
						},
							Prelude: SIDPrelude{Cache: &SIDCacheState{Enabled: text("0")}}, SID: WAPSIDReadSteps{Session: liveSession}},
							Defaults: WAPLoadDefaultsSteps{DeploymentVersion: text("3"), DeploymentSiteID: text("6666"), LookupSite: func(bll any, siteID legacy.Text) (any, error) {
								if bll != s.BLL || !textEqual(siteID, "1000") {
									t.Fatal("defaults did not see the SID-derived site")
								}
								return site, nil
							}, Model: models, MoneyName: WAPSiteMoneyName}, Body: WAPLoadBodySteps{
								LookupCSS: func(legacy.Text, legacy.Text) (*WAPCSSBuffer, error) {
									return &WAPCSSBuffer{Text: text("width:[width]")}, nil
								},
								Clock: func() (time.Time, error) { clockReads++; return now, nil },
								Response: func() (*WAPPageResponse, error) {
									return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Cookies: func() (*WAPSiteGateCookies, error) {
										return &WAPSiteGateCookies{Get: func(name legacy.Text) (*WAPSiteGateCookie, error) {
											if !textEqual(name, "sidwap") {
												t.Fatal("account gate lost source host prefix")
											}
											return &WAPSiteGateCookie{SetValue: func(value legacy.Text) error { cleared = true; return nil }}, nil
										}}, nil
									}}, nil
								},
								RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
								CheckSite: func(model any, _, userID legacy.Text) (legacy.Text, error) {
									if model != site || !textEqual(userID, "1001") {
										t.Fatal("site/account stages lost the shared full model")
									}
									return text(""), nil
								},
								ShowTip: func(message, _ legacy.Text) error {
									if !stale || !strings.Contains(message.String(), "身份失效") {
										t.Fatal("unexpected account tip")
									}
									return ended
								}, User: models,
							}, Class: WAPLoadClassSteps{ObserveSet: func(model *WAPClassModel, property string, value any) error {
								classSets++
								if model != root {
									t.Fatal("final class stage replaced the full root model")
								}
								return nil
							}}, Completion: WAPLoadCompletionSteps{Deployment: deployment, Tail: WAPLoadTailSteps{
								URL:        func() (legacy.Text, error) { return text("wapindex.aspx?siteid=1000"), nil },
								KillNone:   func() (legacy.Text, error) { return text("1"), nil },
								ClassCount: func() error { return nil },
								CheckView: func() error {
									views++
									if s.SelfAuthorization.Active != licensed || s.WML.Site != site || s.WML.User != member || s.WML.Class != root {
										t.Fatal("completion did not use current self grant/full WML identity")
									}
									return viewError
								},
								DelOnline: func(bll any, id, interval legacy.Text) error {
									maintenance++
									if bll != s.BLL || !textEqual(id, "1000") || !textEqual(interval, "180") {
										t.Fatal("tail used a different BLL/site/maintenance interval")
									}
									return nil
								},
								Request: func() (*WAPLoadTailRequest, error) { t.Fatal("tail substituted another Request"); return nil, nil },
								RequestValue: func(legacy.Text) (legacy.Text, error) {
									t.Fatal("tail substituted another request helper")
									return nil, nil
								},
								Session: func() (*WAPLoadTailSession, error) { t.Fatal("tail substituted another Session"); return nil, nil },
								Now:     func() (time.Time, error) { t.Fatal("tail substituted another clock"); return time.Time{}, nil },
								UserText: func(any, string) (legacy.Text, error) {
									t.Fatal("tail substituted another model accessor")
									return nil, nil
								},
								UserNumber:  func(any, string) (int64, error) { t.Fatal("tail substituted another model accessor"); return 0, nil },
								ClassParent: func(any) (int64, error) { t.Fatal("tail substituted another class accessor"); return 0, nil },
							}}, Page: WAPLiveIndexSteps{
								OpenCache: func() (legacy.Text, error) { return text("0"), nil },
								Children: func(site, column int64) (*WAPClassList, error) {
									if site != 1000 || column != 0 {
										t.Fatal("homepage lost base Load IDs")
									}
									child := NewWAPClassModel()
									child.ClassID, child.Name, child.TypePath = 51, text("child"), text("bbs/index.aspx")
									return &WAPClassList{Rows: []*WAPClassModel{child}}, nil
								},
								Template: func() (legacy.Text, error) {
									pageLoads++
									if s.WML.Class != root || s.WML.User != member || s.WML.Site != site || views != 1 || viewError != nil {
										t.Fatal("Page_Load entered before complete base context/view permission")
									}
									return text(""), nil
								},
								Top: func(title legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
									pageContexts++
									if wml != s.WML || !reflect.DeepEqual(title, root.Name) {
										t.Fatal("homepage header did not use final context/title")
									}
									return concatWAPGateText(text("page-top("), title, text(")")), nil
								},
								Convert: func(value legacy.Text, wml *WAPWMLContext) (legacy.Text, error) {
									pageContexts++
									if wml != s.WML || !reflect.DeepEqual(wml.SID, s.SID) {
										t.Fatal("homepage conversion lost final SID/WML")
									}
									return concatWAPGateText(text("page-converted("), value, text(")")), nil
								},
								Down: func(wml *WAPWMLContext) (legacy.Text, error) {
									pageContexts++
									if wml != s.WML {
										t.Fatal("homepage footer lost WML")
									}
									return text("page-down"), nil
								},
								Query: func() (legacy.Text, error) { return text("wapindex.aspx?siteid=1000"), nil },
								Visit: func(value legacy.Text) error {
									pageVisits++
									if !strings.Contains(value.String(), root.Name.String()) {
										t.Fatal("homepage visit lost final column name")
									}
									return nil
								},
								Charge: func(legacy.Text, legacy.Text, legacy.Text) error {
									t.Fatal("nonempty root menu entered a fee branch")
									return nil
								},
								Model: WAPBodyUserSteps{UserText: func(any, string) (legacy.Text, error) {
									t.Fatal("homepage substituted its site getter")
									return nil, nil
								}},
								ObserveSet: func(*WAPClassModel, string, any) error { t.Fatal("homepage substituted its class setter"); return nil },
							}}).Load(s)
						if bootstrapCalls != 1 || randomConstructors != 1 || s.BLL != liveBLL || !textEqual(s.HTTPStart, "http://wap.site.test/") || !textEqual(s.UA, "live-agent") || !textEqual(s.IP, "127.0.0.1") {
							t.Fatal("bootstrap did not feed the original shared BLL/request fields to later stages")
						}
						if !lookedUp || s.Site != site || s.User != member || !textEqual(s.R, "5678") || !textEqual(s.FID, "54321") {
							t.Fatal("input/defaults/account partial fields or full-model identity changed")
						}
						if stale {
							if pageLoads != 0 || pageVisits != 0 || pageContexts != 0 || !textEqual(s.Output, "") {
								t.Fatal("stale SID entered homepage rendering/visits")
							}
							if !errors.Is(err, ended) || !cleared || !textEqual(member.Text["nickname"], "member&name") || classSets != 0 || root.ClassID != 42 || views != 0 || clockReads != 1 || maintenance != 0 || s.WML.Site != nil || s.SelfAuthorization.Host != "" {
								t.Fatalf("stale SID did not stop before UA/nickname mutation: %v", err)
							}
						} else if !errors.Is(err, viewError) || cleared || !reflect.DeepEqual(s.Nickname, text("member\uff06name")) || !textEqual(s.MyUA, "Nokia") || !textEqual(s.SID2, "-2-0-0-Nokia-240") {
							t.Fatalf("issued SID did not traverse live input/defaults/account/UA: %v; cleared=%v nickname=%04X myua=%04X sid2=%04X", err, cleared, s.Nickname, s.MyUA, s.SID2)
						} else {
							wantName, wantSets := text("site-home"), 14
							if !licensed {
								wantName, wantSets = concatWAPGateText(text("未激活site.example.invalid"), wantName), 15
							}
							if viewError == nil {
								wantSets += 8
							}
							if classSets != wantSets || s.Class != root || root.ClassID != 0 || root.SiteList != 2 || !reflect.DeepEqual(root.Name, wantName) || !textEqual(s.SID, s.SID1.String()+s.SID2.String()) {
								t.Fatal("final SID/class/self stage did not see live preceding state")
							}
							if views != 1 || maintenance != 1 || clockReads != 3 || !reflect.DeepEqual(ranges, [][2]int{{5000, 99999}, {6000, 99999}}) || s.WML.Money != 123 || s.WML.Experience != 456 || !textEqual(s.WML.ManagerLevel, "03") || !textEqual(s.WML.CSS, "width:240") || !reflect.DeepEqual(s.WML.SID, s.SID) || !reflect.DeepEqual(s.WML.Nickname, s.Nickname) {
								t.Fatal("input through final live context lost fields, order or Random identity")
							}
							wantSiteURL := 0
							if viewError == nil {
								wantSiteURL = 1
							}
							if siteURLQueries != wantSiteURL || siteURLSessions != wantSiteURL {
								t.Fatal("missing/denied view permission continued into siteurl session effects")
							}
							if pageLoads != wantSiteURL || pageVisits != wantSiteURL || pageContexts != 3*wantSiteURL {
								t.Fatal("denied/pending view entered derived Page_Load or normal output lost render stages")
							}
							if viewError == nil && (!strings.Contains(s.Output.String(), wantName.String()) || !strings.Contains(s.Output.String(), "&amp;sid="+s.SID.String()) || !strings.Contains(s.Output.String(), "page-down")) {
								t.Fatal("base context did not reach assembled homepage output")
							}
						}
					})
				}
			}
		}
	}
}
