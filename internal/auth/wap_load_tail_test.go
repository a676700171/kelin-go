package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type wapTailOperation struct {
	Kind, Name, Reference    string
	Text, Source, Value      legacy.Text
	Number                   int64
	Minimum, Maximum, Result int
}

type wapTailUser struct {
	Username, VIP, Level legacy.Text
	Money, Experience    int64
}

type wapTailRandom struct{ next func(int, int) (int, error) }

func (r wapTailRandom) NextRange(min, max int) (int, error) { return r.next(min, max) }

func TestOriginalWAPLoadTail(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_load_tail_stable.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "1BE7062E8C06B4327E5ADD0F1A9549714AFD702AA4DE027999B252C9A2702F8C" {
		t.Fatal("original frozen Load tail evidence changed")
	}
	var evidence struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		UBBSHA256     string `json:"ubb_sha256"`
		Cases         []struct {
			Input struct {
				Column, VIP, Kill, Top, Down legacy.Text
				NotTop                       legacy.Text `json:"not_top"`
				NotDown                      legacy.Text `json:"not_down"`
				Versions                     []legacy.Text
				Minute                       int
				Open, Database               legacy.Text
				ErrorText                    legacy.Text   `json:"error_text"`
				SiteURLs                     []legacy.Text `json:"site_urls"`
				SessionText                  legacy.Text   `json:"session_text"`
				SessionExists                bool          `json:"session_exists"`
				Weather                      legacy.Text
				WeatherExists                bool `json:"weather_exists"`
				SiteNull                     bool `json:"site_null"`
				UserNull                     bool `json:"user_null"`
				ClassNull                    bool `json:"class_null"`
				WMLNull                      bool `json:"wml_null"`
				CSSNull                      bool `json:"css_null"`
				BLLNull                      bool `json:"bll_null"`
				RandomNull                   bool `json:"random_null"`
				CountError                   bool `json:"count_error"`
				DelError                     bool `json:"del_error"`
				Failure                      string
			}
			Exception    *string
			Events       []string
			Operations   []wapTailOperation
			WML          map[string]json.RawMessage
			SessionNull  bool        `json:"session_null"`
			SessionAfter legacy.Text `json:"session_after"`
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 379 || evidence.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || evidence.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || evidence.UBBSHA256 != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("original Load tail evidence incomplete or assemblies changed", err)
	}
	text := legacy.TextFromString
	probeError := errors.New("original tail probe exception")
	for i, c := range evidence.Cases {
		for _, live := range []bool{false, true} {
			t.Run(strconv.Itoa(i)+"/live="+strconv.FormatBool(live), func(t *testing.T) {
				x := c.Input
				events, operations := []string{}, []wapTailOperation{}
				event := func(name string) error {
					events = append(events, name)
					if name == x.Failure {
						return probeError
					}
					return nil
				}
				home := &wapTailUser{Username: append(text("owner"), 0xd800), VIP: x.VIP}
				user := &wapTailUser{Money: -17, Experience: 9223372036854775807, Level: text("02")}
				class := NewWAPClassModel()
				class.ParentID = -7
				ref := func(value any) string {
					if value == nil {
						return "null"
					}
					switch value {
					case home:
						return "site"
					case user:
						return "user"
					case class:
						return "class"
					default:
						return "other"
					}
				}
				observe := func(kind, name string, value any) {
					o := wapTailOperation{Kind: kind, Name: name}
					switch v := value.(type) {
					case legacy.Text:
						o.Text = v
					case int64:
						o.Number = v
					default:
						o.Reference = ref(value)
					}
					operations = append(operations, o)
				}
				s := WAPLoadTailState{
					WAPMessageState: WAPMessageState{Site: home, User: user, Class: class, Ver: text("2"), Lang: text("0"), CS: text("8"), MyUA: text("Nokia"), Width: text("390"),
						SiteID: text("1000"), ClassID: x.Column, Nickname: append(text("nick"), 0xd800), UserID: text("0"), SID: text("token-2"), SID1: text("token"), SID2: text("-2"),
						HTTPStart: text("http://LOCAL.test/"), IP: text("192.0.2.1"), UA: text("test-UA"), GlobalTop: x.Top, GlobalDown: x.Down},
					VersionValues: x.Versions, NonVIPTop: x.NotTop, NonVIPDown: x.NotDown, InOpen: x.Open, DeleteOnlineInterval: text("180"),
				}
				if x.SiteNull {
					s.Site = nil
				}
				if x.UserNull {
					s.User = nil
				}
				if x.ClassNull {
					s.Class = nil
				}
				if !x.WMLNull {
					s.WML = &WAPWMLContext{}
					value := reflect.ValueOf(s.WML).Elem()
					for n := 0; n < value.NumField(); n++ {
						field := value.Field(n)
						name := value.Type().Field(n).Tag.Get("legacy")
						if field.Type() == reflect.TypeOf(legacy.Text{}) {
							field.Set(reflect.ValueOf(text("seed:" + name)))
						} else if field.Kind() == reflect.Int64 {
							field.SetInt(42)
						}
					}
				}
				if !x.CSSNull {
					s.CSS = &WAPCSSBuffer{Text: append(append(text(" \tCSS"), 0xd800), '\r', '\n')}
				}
				stored, storedExists, boxed := x.SessionText, x.SessionExists, true
				if !storedExists {
					stored = nil
				}
				readCount, cultureCount := 0, 0
				culture := func(kind string, source, value legacy.Text) (int, error) {
					if source == nil {
						return 0, legacy.ErrCLRNullString
					}
					if err := event(kind); err != nil {
						return 0, err
					}
					if value == nil {
						return 0, ErrWAPLoadTailArgumentNull
					}
					var want *wapTailOperation
					count := 0
					for n := range c.Operations {
						o := &c.Operations[n]
						if o.Kind == "index" || o.Kind == "starts" {
							if count == cultureCount {
								want = o
								break
							}
							count++
						}
					}
					if want == nil || want.Kind != kind || !reflect.DeepEqual(source, want.Source) || !reflect.DeepEqual(value, want.Value) {
						t.Fatal("unobserved or different tail culture inputs", kind, source, value, want)
					}
					cultureCount++
					operations = append(operations, *want)
					return want.Result, nil
				}
				if !x.RandomNull {
					random := legacy.NewFrameworkRandom(123)
					_, _ = random.NextRange(5000, 99999)
					s.Random = wapTailRandom{next: func(min, max int) (int, error) {
						if err := event("random-next"); err != nil {
							return 0, err
						}
						value, err := random.NextRange(min, max)
						operations = append(operations, wapTailOperation{Kind: "random", Name: "next", Minimum: min, Maximum: max, Result: value})
						return value, err
					}}
				}
				if !x.BLLNull {
					s.BLL = &WAPLoadTailBLL{
						DelOnline: func(site, interval legacy.Text) error {
							if err := event("del-online"); err != nil {
								return err
							}
							observe("delete", "site", site)
							observe("delete", "interval", interval)
							if x.DelError {
								return probeError
							}
							return nil
						},
						UpdateSQL: func(sql legacy.Text) (int64, error) {
							if err := event("update-sql"); err != nil {
								return 0, err
							}
							observe("update", "sql", sql)
							return 0, nil
						},
					}
				}
				p := WAPLoadTailSteps{
					UserText: func(model any, name string) (legacy.Text, error) {
						if err := event("get:" + name); err != nil {
							return nil, err
						}
						value := legacy.Text(nil)
						m := model.(*wapTailUser)
						switch name {
						case "username":
							value = m.Username
						case "siteVIP":
							value = m.VIP
						case "managerlvl":
							value = m.Level
						default:
							t.Fatal("unobserved user getter", name)
						}
						observe("get", name, value)
						return value, nil
					},
					UserNumber: func(model any, name string) (int64, error) {
						if err := event("get:" + name); err != nil {
							return 0, err
						}
						m := model.(*wapTailUser)
						value := m.Money
						if name == "expr" {
							value = m.Experience
						} else if name != "money" {
							t.Fatal("unobserved user number getter", name)
						}
						observe("get", name, value)
						return value, nil
					},
					ClassParent: func(model any) (int64, error) {
						if err := event("get:childid"); err != nil {
							return 0, err
						}
						value := model.(*WAPClassModel).ParentID
						observe("get", "childid", value)
						return value, nil
					},
					ObserveContext: func(name string, value any) error {
						if err := event("set:" + name); err != nil {
							return err
						}
						observe("set", name, value)
						return nil
					},
					URL: func() (legacy.Text, error) {
						return append(text("wapindex.aspx?siteid=1000&x="), 0xd800), event("query")
					},
					Request: func() (*WAPLoadTailRequest, error) {
						if err := event("request"); err != nil {
							return nil, err
						}
						return &WAPLoadTailRequest{Cookies: func() (*WAPLoadTailCookies, error) {
							if err := event("cookies"); err != nil {
								return nil, err
							}
							return &WAPLoadTailCookies{Get: func(name legacy.Text) (*WAPLoadTailCookie, error) {
								if err := event("cookie:" + name.String()); err != nil {
									return nil, err
								}
								if !x.WeatherExists {
									return nil, nil
								}
								return &WAPLoadTailCookie{Value: func() (legacy.Text, error) {
									if err := event("cookie-value"); err != nil {
										return nil, err
									}
									value := x.Weather
									if value == nil {
										value = legacy.Text{}
									}
									observe("read", "TQ", value)
									return value, nil
								}}, nil
							}}, nil
						}}, nil
					},
					KillNone: func() (legacy.Text, error) { return x.Kill, event("kill-none") },
					CheckSQL: func() error { return event("check-sql") },
					ClassCount: func() error {
						if err := event("class-count"); err != nil {
							return err
						}
						if x.CountError {
							return probeError
						}
						return nil
					},
					Now: func() (time.Time, error) {
						return time.Date(2026, 10, 30, 9, x.Minute, 0, 0, legacy.Shanghai()), event("now")
					},
					Config: func(name legacy.Text) (legacy.Text, error) { return x.Database, event("config:" + name.String()) },
					ExceptionText: func(err error) (legacy.Text, error) {
						if !errors.Is(err, probeError) && !errors.Is(err, legacy.ErrCLRNullString) {
							t.Fatal("unobserved caught tail exception", err)
						}
						if errors.Is(err, probeError) {
							if err := event("exception-text"); err != nil {
								return nil, err
							}
						}
						for _, o := range c.Operations {
							if o.Kind == "diagnostic" {
								operations = append(operations, o)
								return o.Text, nil
							}
						}
						t.Fatal("original CLR exception text was not captured")
						return nil, nil
					},
					IndexOf: func(source, value legacy.Text) (int, error) { return culture("index", source, value) },
					StartsWith: func(source, value legacy.Text) (bool, error) {
						result, err := culture("starts", source, value)
						return result != 0, err
					},
					CheckView: func() error { return event("check-view") },
					RequestValue: func(name legacy.Text) (legacy.Text, error) {
						if err := event("value:" + name.String()); err != nil {
							return nil, err
						}
						if readCount >= len(x.SiteURLs) {
							t.Fatal("too many request field reads")
						}
						value := x.SiteURLs[readCount]
						readCount++
						return value, nil
					},
					Session: func() (*WAPLoadTailSession, error) {
						if err := event("session"); err != nil {
							return nil, err
						}
						return &WAPLoadTailSession{
							Set: func(name, value legacy.Text) error {
								if err := event("session-set:" + name.String()); err != nil {
									return err
								}
								observe("session", name.String(), value)
								stored, storedExists, boxed = value, value != nil, false
								return nil
							},
							Get: func(name legacy.Text) (*WAPLoadTailObject, error) {
								if err := event("session-get:" + name.String()); err != nil {
									return nil, err
								}
								if !storedExists {
									return nil, nil
								}
								return &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
									if boxed {
										return stored, event("session-text")
									}
									return stored, nil
								}}, nil
							},
						}, nil
					},
					Response: func() (*WAPIndexRedirect, error) {
						if err := event("response"); err != nil {
							return nil, err
						}
						return &WAPIndexRedirect{Redirect: func(target legacy.Text) error {
							if err := event("redirect"); err != nil {
								return err
							}
							observe("redirect", "target", target)
							return nil
						}}, nil
					},
				}
				var err error
				if live {
					// Fixture setup may copy initial values; production adapters must
					// use the live frame, never copy a prepared Tail state.
					full := &WAPLoadBodyState{SIDReadState: &SIDReadState{
						Ver: s.Ver, Lang: s.Lang, CS: s.CS, MyUA: s.MyUA, Width: s.Width,
						SiteID: s.SiteID, UserID: s.UserID, SID1: s.SID1},
						Site: s.Site, User: s.User, BLL: s.BLL, ClassID: s.ClassID,
						Nickname: s.Nickname, SID: s.SID, SID2: s.SID2, HTTPStart: s.HTTPStart, IP: s.IP, UA: s.UA,
						GlobalTop: s.GlobalTop, GlobalDown: s.GlobalDown, NonVIPTop: s.NonVIPTop, NonVIPDown: s.NonVIPDown,
						InOpen: s.InOpen, DeleteOnlineInterval: s.DeleteOnlineInterval,
						CSS: s.CSS, WML: s.WML, Random: s.Random, VersionValues: s.VersionValues}
					if !x.ClassNull {
						full.Class = class
					}
					p.DelOnline = func(bll any, site, interval legacy.Text) error {
						return bll.(*WAPLoadTailBLL).DelOnline(site, interval)
					}
					p.UpdateSQL = func(bll any, sql legacy.Text) (int64, error) { return bll.(*WAPLoadTailBLL).UpdateSQL(sql) }
					err = LoadWAPLiveTail(full, p)
				} else {
					err = LoadWAPTail(&s, p)
				}
				var exception *string
				if err != nil {
					name := ""
					switch {
					case errors.Is(err, probeError):
						name = "LegacyWapLoadTailOracle+ProbeException"
					case errors.Is(err, legacy.ErrCLRNullString):
						name = "System.NullReferenceException"
					case errors.Is(err, ErrWAPLoadTailRange):
						name = "System.IndexOutOfRangeException"
					case errors.Is(err, ErrWAPLoadTailArgumentNull):
						name = "System.ArgumentNullException"
					default:
						t.Fatal("unexpected tail error", err)
					}
					exception = &name
				}
				if !reflect.DeepEqual(exception, c.Exception) {
					t.Fatalf("tail exception differs: got=%v; original=%v", exception, c.Exception)
				}
				if !reflect.DeepEqual(events, c.Events) {
					t.Fatalf("tail events differ: got=%v; original=%v", events, c.Events)
				}
				if !reflect.DeepEqual(operations, c.Operations) {
					for n, o := range operations {
						if n >= len(c.Operations) || !reflect.DeepEqual(o, c.Operations[n]) {
							t.Fatalf("tail operation %d differs: %v", n, o)
						}
					}
					t.Fatalf("tail operation count differs: %d vs %d", len(operations), len(c.Operations))
				}
				if !storedExists != c.SessionNull || !reflect.DeepEqual(stored, c.SessionAfter) {
					t.Fatalf("tail Session state differs: exists=%t value=%v; original null=%t value=%v", storedExists, stored, c.SessionNull, c.SessionAfter)
				}
				if (s.WML == nil) != (c.WML == nil) {
					t.Fatal("WML object null identity changed")
				}
				if s.WML != nil {
					v := reflect.ValueOf(s.WML).Elem()
					if v.NumField() != len(c.WML) {
						t.Fatal("WML snapshot shape differs")
					}
					for n := 0; n < v.NumField(); n++ {
						name := v.Type().Field(n).Tag.Get("legacy")
						field := v.Field(n)
						var want, got any
						if field.Type() == reflect.TypeOf(legacy.Text{}) {
							var value legacy.Text
							if err = json.Unmarshal(c.WML[name], &value); err != nil {
								t.Fatal(err)
							}
							want, got = value, field.Interface()
						} else if field.Kind() == reflect.Int64 {
							var value int64
							if err = json.Unmarshal(c.WML[name], &value); err != nil {
								t.Fatal(err)
							}
							want, got = value, field.Int()
						} else {
							var value string
							if err = json.Unmarshal(c.WML[name], &value); err != nil {
								t.Fatal(err)
							}
							want, got = value, ref(field.Interface())
						}
						if !reflect.DeepEqual(got, want) {
							t.Fatal("original partial WML field differs", name, got, want)
						}
					}
				}
				if i == 0 && !live {
					t.Run("setter-receiver-precedes-query", func(t *testing.T) {
						old, replacement := s.WML, &WAPWMLContext{}
						query := text("replacement-query")
						steps := p
						steps.URL = func() (legacy.Text, error) {
							s.WML = replacement
							return query, nil
						}
						if err := LoadWAPTail(&s, steps); err != nil || s.WML != replacement || !reflect.DeepEqual(old.URL, query) || replacement.URL != nil {
							t.Fatal("setter receiver was loaded after query argument", err)
						}
					})
					t.Run("pending-is-not-maintenance-exception", func(t *testing.T) {
						steps := p
						steps.ClassCount = func() error { return wapLoadTailPending("real ClassCount DAL") }
						steps.Config = func(legacy.Text) (legacy.Text, error) {
							t.Fatal("pending triggered original SQL recovery catch")
							return nil, nil
						}
						steps.CheckView = func() error {
							t.Fatal("permissions continued after pending DAL")
							return nil
						}
						if err := LoadWAPTail(&s, steps); !errors.Is(err, ErrWAPLoadTailPending) {
							t.Fatal("pending Load tail did not stop", err)
						}
					})
				}
			})
		}
	}
}
