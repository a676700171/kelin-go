package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func wapTailSnapshot(w *WAPWMLContext, ref func(any) string) map[string]any {
	if w == nil {
		return nil
	}
	result := map[string]any{}
	v := reflect.ValueOf(w).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		value := field.Interface()
		if field.Type() != reflect.TypeOf(legacy.Text{}) && field.Kind() != reflect.Int64 {
			value = ref(value)
		}
		result[v.Type().Field(i).Tag.Get("legacy")] = value
	}
	return result
}

func TestOriginalWAPLiveTailReplacement(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_load_tail_live.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "067FF0FE9DC20D92521FC872ACBFC87E2BE7B3BA2A1C9A7E4E8C01C45B80CFAE" {
		t.Fatal("original live tail evidence changed")
	}
	var evidence struct {
		Website string `json:"website_sha256"`
		Class   string `json:"class_sha256"`
		UBB     string `json:"ubb_sha256"`
		Cases   []struct {
			Mutation, Failure string
			Changes           int
			Original          struct {
				Exception  *string
				Events     []string
				Operations []wapTailOperation
				WML        json.RawMessage
			}
			Current     json.RawMessage `json:"current_wml"`
			Replacement json.RawMessage `json:"replacement_wml"`
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 28 || evidence.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || evidence.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || evidence.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("incomplete live tail fixture", err)
	}
	text := legacy.TextFromString
	probeError := errors.New("original tail probe exception")
	for _, c := range evidence.Cases {
		t.Run(c.Mutation+"/"+c.Failure, func(t *testing.T) {
			home := &wapTailUser{Username: append(text("owner"), 0xd800), VIP: text("0")}
			user := &wapTailUser{Money: -17, Experience: 9223372036854775807, Level: text("02")}
			member := &wapTailUser{Money: 29, Experience: 31, Level: text("03")}
			class, replacementClass := NewWAPClassModel(), NewWAPClassModel()
			class.ParentID, replacementClass.ParentID = -7, 41
			initial, replacement := &WAPWMLContext{}, &WAPWMLContext{}
			v := reflect.ValueOf(initial).Elem()
			for i := 0; i < v.NumField(); i++ {
				field := v.Field(i)
				if field.Type() == reflect.TypeOf(legacy.Text{}) {
					field.Set(reflect.ValueOf(text("seed:" + v.Type().Field(i).Tag.Get("legacy"))))
				} else if field.Kind() == reflect.Int64 {
					field.SetInt(42)
				}
			}
			versions := make([]legacy.Text, 44)
			for i := range versions {
				versions[i] = text("")
			}
			versions[1], versions[6] = text("1"), text("links")
			versions[10], versions[11] = append(text(" \t[top]"), 0xd800, ' '), text(" \r[down] ")
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{
				Ver: text("2"), Lang: text("0"), CS: text("8"), MyUA: text("Nokia"), Width: text("390"),
				SiteID: text("1000"), UserID: text("0"), SID1: text("token")},
				Site: home, User: user, Class: class, BLL: &struct{ ID int }{1}, ClassID: text("0"),
				Nickname: append(text("nick"), 0xd800), SID: text("token-2"), SID2: text("-2"),
				HTTPStart: text("http://LOCAL.test/"), IP: text("192.0.2.1"), UA: text("test-UA"),
				GlobalTop: text("top"), GlobalDown: text("down"), NonVIPTop: text("nt"), NonVIPDown: text("nd"),
				InOpen: text("0"), DeleteOnlineInterval: text("180"), WML: initial,
				CSS: &WAPCSSBuffer{Text: append(text(" \tCSS"), 0xd800, '\r', '\n')}, VersionValues: versions}
			if c.Mutation == "class-count" {
				s.ClassID = text("7")
			}
			changes := 0
			events, operations := []string{}, []wapTailOperation{}
			event := func(name string) error {
				events = append(events, name)
				if changes == 0 && name == c.Mutation {
					changes++
					switch c.Mutation {
					case "set:siteVo":
						s.Class, s.User = replacementClass, member
					case "set:ver":
						s.Lang, s.CS, s.MyUA, s.Width = text("new-lang"), text("new-cs"), text("new-ua"), text("new-width")
					case "set:sid":
						s.HTTPStart, s.IP, s.UA = text("new-http"), text("new-ip"), text("new-UA")
					case "class-count":
						s.ClassID, s.SiteID, s.DeleteOnlineInterval = text("0"), text("2000"), text("222")
						s.BLL = &struct{ ID int }{2}
					case "now":
						s.SiteID, s.DeleteOnlineInterval = text("3000"), text("333")
						s.BLL = &struct{ ID int }{3}
					default:
						s.WML = replacement
						if c.Failure == "null-wml" {
							s.WML = nil
						}
						if c.Mutation == "get:money" {
							s.User = member
						}
					}
				}
				if name == c.Failure {
					return probeError
				}
				return nil
			}
			ref := func(value any) string {
				if wapNullModelReference(value) {
					return "null"
				}
				switch value {
				case home:
					return "site"
				case user:
					return "user"
				case class:
					return "class"
				}
				return "other"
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
			random := legacy.NewFrameworkRandom(123)
			_, _ = random.NextRange(5000, 99999)
			s.Random = wapTailRandom{next: func(min, max int) (int, error) {
				if err := event("random-next"); err != nil {
					return 0, err
				}
				result, err := random.NextRange(min, max)
				operations = append(operations, wapTailOperation{Kind: "random", Name: "next", Minimum: min, Maximum: max, Result: result})
				return result, err
			}}
			p := WAPLoadTailSteps{
				UserText: func(model any, name string) (legacy.Text, error) {
					if err := event("get:" + name); err != nil {
						return nil, err
					}
					m := model.(*wapTailUser)
					values := map[string]legacy.Text{"username": m.Username, "managerlvl": m.Level, "siteVIP": m.VIP}
					value, exists := values[name]
					if !exists {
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
						t.Fatal("unobserved user getter", name)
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
							return &WAPLoadTailCookie{Value: func() (legacy.Text, error) {
								if err := event("cookie-value"); err != nil {
									return nil, err
								}
								observe("read", "TQ", text("001"))
								return text("001"), nil
							}}, nil
						}}, nil
					}}, nil
				},
				KillNone:   func() (legacy.Text, error) { return text("1"), event("kill-none") },
				CheckSQL:   func() error { return event("check-sql") },
				ClassCount: func() error { return event("class-count") },
				Now:        func() (time.Time, error) { return time.Date(2026, 10, 30, 9, 0, 0, 0, legacy.Shanghai()), event("now") },
				DelOnline: func(bll any, site, interval legacy.Text) error {
					if bll != s.BLL {
						t.Fatal("maintenance used a copied BLL")
					}
					if err := event("del-online"); err != nil {
						return err
					}
					observe("delete", "site", site)
					observe("delete", "interval", interval)
					return nil
				},
				UpdateSQL: func(bll any, sql legacy.Text) (int64, error) {
					if bll != s.BLL {
						t.Fatal("recovery used a copied BLL")
					}
					observe("update", "sql", sql)
					return 0, event("update-sql")
				},
				Config: func(name legacy.Text) (legacy.Text, error) { return text("kelin"), event("config:" + name.String()) },
				ExceptionText: func(err error) (legacy.Text, error) {
					if !errors.Is(err, probeError) {
						t.Fatal("unexpected caught error", err)
					}
					if err := event("exception-text"); err != nil {
						return nil, err
					}
					value := text("prefix kelin error")
					observe("diagnostic", "Exception.ToString", value)
					return value, nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					if err := event("index"); err != nil {
						return 0, err
					}
					for _, o := range c.Original.Operations {
						if o.Kind == "index" && reflect.DeepEqual(source, o.Source) && reflect.DeepEqual(value, o.Value) {
							operations = append(operations, o)
							return o.Result, nil
						}
					}
					t.Fatal("unobserved culture input")
					return 0, nil
				},
				CheckView:    func() error { return event("check-view") },
				RequestValue: func(name legacy.Text) (legacy.Text, error) { return text(""), event("value:" + name.String()) },
				Session: func() (*WAPLoadTailSession, error) {
					if err := event("session"); err != nil {
						return nil, err
					}
					return &WAPLoadTailSession{Get: func(name legacy.Text) (*WAPLoadTailObject, error) { return nil, event("session-get:" + name.String()) }}, nil
				},
			}
			err := LoadWAPLiveTail(s, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probeError):
					name = "LegacyWapLoadTailOracle+ProbeException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				default:
					t.Fatal("unexpected live tail error", err)
				}
				exception = &name
			}
			if changes != c.Changes || !reflect.DeepEqual(exception, c.Original.Exception) || !reflect.DeepEqual(events, c.Original.Events) || !reflect.DeepEqual(operations, c.Original.Operations) {
				t.Fatalf("original live tail differs: error=%v\nevents=%v\nwant=%v\noperations=%v\nwant=%v", err, events, c.Original.Events, operations, c.Original.Operations)
			}
			for _, snapshot := range []struct {
				name string
				w    *WAPWMLContext
				want json.RawMessage
			}{{"original", initial, c.Original.WML}, {"current", s.WML, c.Current}, {"replacement", replacement, c.Replacement}} {
				got, err := json.Marshal(wapTailSnapshot(snapshot.w, ref))
				if err != nil {
					t.Fatal(err)
				}
				var actual, expected any
				if json.Unmarshal(got, &actual) != nil || json.Unmarshal(snapshot.want, &expected) != nil || !reflect.DeepEqual(actual, expected) {
					t.Fatalf("partial %s WML differs:\ngot=%s\nwant=%s", snapshot.name, got, snapshot.want)
				}
			}
			if c.Mutation == "set:siteVo" && c.Failure == "" {
				t.Run("pending-stops-before-recovery-and-permissions", func(t *testing.T) {
					steps := p
					steps.ClassCount = func() error { return wapLoadTailPending("real ClassCount") }
					steps.Config = func(legacy.Text) (legacy.Text, error) {
						t.Fatal("missing DAL was caught as a CLR maintenance failure")
						return nil, nil
					}
					steps.CheckView = func() error {
						t.Fatal("missing DAL continued into access checks")
						return nil
					}
					if err := LoadWAPLiveTail(s, steps); !errors.Is(err, ErrWAPLoadTailPending) {
						t.Fatal("live pending did not stop", err)
					}
				})
				t.Run("typed-null-user", func(t *testing.T) {
					old := s.User
					defer func() { s.User = old }()
					s.User = (*wapTailUser)(nil)
					steps := p
					steps.UserNumber = func(any, string) (int64, error) {
						t.Fatal("typed-null user reached an accessor")
						return 0, nil
					}
					if err := LoadWAPLiveTail(s, steps); !errors.Is(err, legacy.ErrCLRNullString) || s.WML.User != nil {
						t.Fatal("typed-null user was not CLR null", err)
					}
				})
				t.Run("null-class", func(t *testing.T) {
					old := s.Class
					defer func() { s.Class = old }()
					s.Class = nil
					steps := p
					steps.ClassParent = func(any) (int64, error) {
						t.Fatal("null class reached an accessor")
						return 0, nil
					}
					if err := LoadWAPLiveTail(s, steps); !errors.Is(err, legacy.ErrCLRNullString) || s.WML.Class != nil {
						t.Fatal("null class identity changed", err)
					}
				})
			}
		})
	}
}
