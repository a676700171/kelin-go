package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type wapExtendCall struct {
	Name           string
	Source, Result legacy.Text
	Args           []legacy.Text
	Number         int
	Date           string
}

type wapExtendOracleCase struct {
	Source, Result legacy.Text
	Profile, Clock int
	Failure        string
	Before, After  map[string]json.RawMessage
	Exception      *string
	Calls          []wapExtendCall
}

type wapExtendTestModel struct{ Name legacy.Text }

type wapExtendTestLunar struct {
	week func() (legacy.Text, error)
	date func(time.Time) (legacy.Text, error)
}

func (l *wapExtendTestLunar) Week() (legacy.Text, error)            { return l.week() }
func (l *wapExtendTestLunar) Date(t time.Time) (legacy.Text, error) { return l.date(t) }

type wapExtendTestRandom struct {
	random *legacy.FrameworkRandom
	next   func(int, int, int) error
}

func (r *wapExtendTestRandom) NextRange(min, max int) (int, error) {
	value, err := r.random.NextRange(min, max)
	if err != nil {
		return 0, err
	}
	return value, r.next(min, max, value)
}

func newWAPExtendTestContext(t *testing.T, snapshot map[string]json.RawMessage, profile int) *WAPWMLContext {
	t.Helper()
	if snapshot == nil {
		return nil
	}
	w := &WAPWMLContext{}
	v := reflect.ValueOf(w).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Kind() == reflect.Interface {
			continue
		}
		raw, exists := snapshot[v.Type().Field(i).Tag.Get("legacy")]
		if !exists {
			t.Fatal("missing original WML field", v.Type().Field(i).Name)
		}
		if err := json.Unmarshal(raw, field.Addr().Interface()); err != nil {
			t.Fatal(err)
		}
	}
	for _, model := range []struct {
		key, name string
		target    *any
	}{{"class_present", "class-name", &w.Class}, {"site_present", "site-name", &w.Site}} {
		if string(snapshot[model.key]) == "true" {
			value := legacy.TextFromString(model.name)
			if profile == 4 {
				value = nil
			}
			*model.target = &wapExtendTestModel{value}
		}
	}
	return w
}

func checkWAPExtendTestContext(t *testing.T, w *WAPWMLContext, snapshot map[string]json.RawMessage) {
	t.Helper()
	if w == nil || snapshot == nil {
		if (w == nil) != (snapshot == nil) {
			t.Fatal("original null WML identity differs")
		}
		return
	}
	v := reflect.ValueOf(w).Elem()
	fields := 2
	check := func(name string, value any) {
		raw, err := json.Marshal(value)
		if err != nil || !bytes.Equal(raw, snapshot[name]) {
			t.Fatalf("original WML %s differs: %s/%s (%v)", name, raw, snapshot[name], err)
		}
	}
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Kind() != reflect.Interface {
			check(v.Type().Field(i).Tag.Get("legacy"), v.Field(i).Interface())
			fields++
		}
	}
	check("class_present", w.Class != nil)
	check("site_present", w.Site != nil)
	if len(snapshot) != fields {
		t.Fatal("original WML snapshot has unmatched fields")
	}
}

func TestOriginalWAPExtend(t *testing.T) {
	testOriginalWAPExtend(t, "testdata/csharp_wap_extend.json", false)
}

func TestOriginalWAPExtendRealLunar(t *testing.T) {
	testOriginalWAPExtend(t, "testdata/csharp_wap_extend_lunar.json", true)
}

func testOriginalWAPExtend(t *testing.T, path string, realLunar bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Cases []wapExtendOracleCase }
	count := 327
	if realLunar {
		count = 336
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != count {
		t.Fatal("original Extend evidence incomplete", err)
	}
	probe := errors.New("original Extend boundary failure")
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			w := newWAPExtendTestContext(t, c.Before, c.Profile)
			class, site := any(nil), any(nil)
			if w != nil {
				class, site = w.Class, w.Site
			}
			checkWAPExtendTestContext(t, w, c.Before)
			position, clocks, replaces := 0, 0, 0
			iso := func(date time.Time) string { return date.Format("2006-01-02T15:04:05.0000000") }
			record := func(call wapExtendCall) error {
				if position >= len(c.Calls) {
					t.Fatal("unobserved Extend call", call.Name)
				}
				want := c.Calls[position]
				position++
				if !reflect.DeepEqual(call, want) {
					t.Fatalf("Extend call %d differs:\ngot %+v\nwant %+v", position, call, want)
				}
				if c.Failure == call.Name {
					return probe
				}
				return nil
			}
			value := func(name string, args []legacy.Text) (legacy.Text, error) {
				result := text("VALUE(" + name + ")")
				if c.Profile == 12 {
					result = nil
				}
				return result, record(wapExtendCall{Name: name, Args: args, Result: result})
			}
			modelRead := func(name string, current *WAPWMLContext, result any) (any, error) {
				if current != w {
					t.Fatal("model getter replaced WML identity")
				}
				number := 0
				if result != nil {
					number = 1
				}
				return result, record(wapExtendCall{Name: "model:" + name, Number: number})
			}
			messageArgs := func(in WAPExtendMessageInput) []legacy.Text {
				return []legacy.Text{in.Ver, in.UserID, in.SiteID, in.HTTPStart, in.SID, in.ClassID}
			}
			p := WAPExtendSteps{
				Now: func() (time.Time, error) {
					clocks++
					date := time.Date(2000, 1, 2, 3, 4, 5, 123000000, legacy.Shanghai())
					if c.Clock == 1 {
						date = time.Date(1999, 12, 31, 23, 59, 57, 0, legacy.Shanghai()).Add(time.Duration(clocks-1) * time.Second)
					} else if c.Clock == 2 {
						date = time.Date(2000, 2, 29, 12, 0, 0, 0, legacy.Shanghai()).AddDate(0, 0, clocks-1)
					} else if c.Clock == 3 {
						date = time.Date(1900, 1, 30, 0, 0, 0, 0, legacy.Shanghai())
					} else if c.Clock == 4 {
						date = time.Date(2051, 12, 31, 0, 0, 0, 0, legacy.Shanghai())
					} else if c.Clock == 5 {
						date = time.Date(2050, 12, 31, 11, 59, 57, 0, legacy.Shanghai()).Add(time.Duration(clocks-1) * time.Second)
					}
					return date, record(wapExtendCall{Name: "now:" + strconv.Itoa(clocks), Date: iso(date)})
				},
				NewLunar: func(date time.Time) (WAPExtendLunar, error) {
					if err := record(wapExtendCall{Name: "lunar:new", Date: iso(date)}); err != nil {
						return nil, err
					}
					if c.Profile == 6 {
						return nil, nil
					}
					var actual WAPExtendLunar
					if realLunar {
						var err error
						actual, err = NewWAPExtendLunar(date)
						if err != nil {
							return nil, err
						}
					}
					return &wapExtendTestLunar{
						week: func() (legacy.Text, error) {
							result := text("WEEK")
							if realLunar && c.Profile != 7 {
								var err error
								result, err = actual.Week()
								if err != nil {
									return nil, err
								}
							}
							if c.Profile == 7 {
								result = nil
							}
							return result, record(wapExtendCall{Name: "lunar:week", Result: result})
						},
						date: func(date time.Time) (legacy.Text, error) {
							result := text("LUNAR(" + iso(date) + ")")
							if realLunar {
								var err error
								result, err = actual.Date(date)
								if err != nil {
									return nil, err
								}
							}
							if c.Profile == 8 {
								result = text("[now][hello]")
							}
							return result, record(wapExtendCall{Name: "lunar:date", Result: result, Date: iso(date)})
						},
					}, nil
				},
				FormatDate: func(kind string, date time.Time) (legacy.Text, error) {
					result, err := FormatWAPExtendDateZhCN(kind, date)
					if err != nil {
						t.Fatal(err)
					}
					return result, record(wapExtendCall{Name: "format:" + kind, Result: result, Date: iso(date)})
				},
				NewRandom: func() (WAPChromeRandom, error) {
					if err := record(wapExtendCall{Name: "random:new", Number: 42}); err != nil {
						return nil, err
					}
					if c.Profile == 9 {
						return nil, nil
					}
					if c.Profile == 10 && w != nil {
						w.Ver, w.SID, w.UserID, w.Nickname = text("1"), text("random-sid"), text("random-user"), text("late-nickname")
					}
					return &wapExtendTestRandom{legacy.NewFrameworkRandom(42), func(min, max, result int) error {
						return record(wapExtendCall{Name: "random:next", Args: []legacy.Text{text(strconv.Itoa(min)), text(strconv.Itoa(max))}, Number: result})
					}}, nil
				},
				ObserveReplace: func(source, search, replacement, result legacy.Text) error {
					replaces++
					return record(wapExtendCall{Name: "replace:" + strconv.Itoa(replaces), Source: source, Args: []legacy.Text{search, replacement}, Result: result})
				},
				IndexOf: func(source, search legacy.Text) (int, error) {
					if position >= len(c.Calls) {
						t.Fatal("missing original culture search evidence")
					}
					// Culture search remains a named boundary, not an ordinal substitute.
					result := c.Calls[position].Number
					return result, record(wapExtendCall{Name: "index", Source: source, Args: []legacy.Text{search}, Number: result})
				},
				Class: func(current *WAPWMLContext) (any, error) { return modelRead("class", current, current.Class) },
				Site:  func(current *WAPWMLContext) (any, error) { return modelRead("site", current, current.Site) },
				ClassName: func(model any) (legacy.Text, error) {
					if model != class {
						t.Fatal("class getter replaced model identity")
					}
					result := model.(*wapExtendTestModel).Name
					return result, record(wapExtendCall{Name: "model:classname", Result: result})
				},
				SiteName: func(model any) (legacy.Text, error) {
					if model != site {
						t.Fatal("site getter replaced model identity")
					}
					result := model.(*wapExtendTestModel).Name
					if err := record(wapExtendCall{Name: "model:sitename", Result: result}); err != nil {
						return nil, err
					}
					if c.Profile == 11 {
						w.HTTPStart, w.UserID, w.SID, w.Money = text("https://changed.test/"), text("site-user"), text("site-sid"), -9223372036854775808
					}
					return result, nil
				},
				UA: func(ua, ver, lang, sid legacy.Text, kind int) (legacy.Text, error) {
					return value("ua:"+strconv.Itoa(kind), []legacy.Text{ua, ver, lang, sid})
				},
				VS: func(current *WAPWMLContext) (legacy.Text, error) {
					if current != w {
						t.Fatal("VS replaced WML identity")
					}
					result := text("VALUE(vs)")
					if c.Profile == 13 {
						result = text("[nv][hello][vtoday][message]")
					}
					if err := record(wapExtendCall{Name: "vs", Result: result}); err != nil {
						return nil, err
					}
					if c.Profile == 14 {
						w.SiteUsername, w.Ver, w.UserID, w.SID = text("vs-site"), text("2"), text("vs-user"), text("vs-sid")
					}
					return result, nil
				},
				Nav: func(current *WAPWMLContext) (legacy.Text, error) {
					if current != w {
						t.Fatal("navigation replaced WML identity")
					}
					result := text("VALUE(nv)")
					if c.Profile == 13 {
						result = text("[hello][ua]")
					}
					return result, record(wapExtendCall{Name: "nv", Result: result})
				},
				Hello: func() (legacy.Text, error) { return value("hello", nil) },
				Count: func(name string, site legacy.Text) (legacy.Text, error) {
					return value("count:"+name, []legacy.Text{site})
				},
				Online:   func(kind, site legacy.Text) (legacy.Text, error) { return value("online", []legacy.Text{kind, site}) },
				AllCount: func() (legacy.Text, error) { return value("allcount", nil) },
				Message: func(in WAPExtendMessageInput, kind legacy.Text) (legacy.Text, error) {
					return value("message", append(messageArgs(in), kind))
				},
				AutoMessage: func(in WAPExtendMessageInput) (legacy.Text, error) { return value("automsg", messageArgs(in)) },
			}
			result, err := ExtendWAP(c.Source, w, p)
			exception := ""
			if errors.Is(err, legacy.ErrCLRNullString) {
				exception = "System.NullReferenceException"
			} else if realLunar && errors.Is(err, legacy.ErrCLRLunarIndex) {
				exception = "System.IndexOutOfRangeException"
			} else if errors.Is(err, probe) {
				exception = "System.InvalidOperationException"
			} else if err != nil {
				t.Fatal("unclassified Extend error", err)
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			if exception != wantException || !reflect.DeepEqual(result, c.Result) || position != len(c.Calls) {
				t.Fatalf("Extend differs: exception %s/%s; result %v/%v; calls %d/%d", exception, wantException, result, c.Result, position, len(c.Calls))
			}
			checkWAPExtendTestContext(t, w, c.After)
		})
	}
}

func TestOriginalWAPExtendDateZhCN(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_extend.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Dates []struct {
			Date          string
			General, Time legacy.Text
			Short         legacy.Text `json:"short_date"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Dates) != 40 {
		t.Fatal("original date format evidence incomplete", err)
	}
	for _, c := range fixture.Dates {
		date, err := time.ParseInLocation("2006-01-02T15:04:05.0000000", c.Date, legacy.Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		for kind, want := range map[string]legacy.Text{"general": c.General, "short": c.Short, "time": c.Time} {
			// Also verify UTC inputs render as business time, not UTC/host local.
			for _, input := range []time.Time{date, date.UTC()} {
				got, err := FormatWAPExtendDateZhCN(kind, input)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("native zh-CN format differs at %s/%s: %v/%v (%v)", c.Date, kind, got, want, err)
				}
			}
		}
	}
}

func TestWAPExtendMissingDependencies(t *testing.T) {
	if _, err := ExtendWAP(legacy.Text{}, &WAPWMLContext{}, WAPExtendSteps{}); !errors.Is(err, ErrWAPExtendPending) {
		t.Fatal("unbound Extend must remain pending", err)
	}
	if _, err := ExtendWAP(nil, nil, WAPExtendSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null input must fail before dependencies", err)
	}
}

func TestWAPExtendLunarConstructorFailure(t *testing.T) {
	for _, date := range []time.Time{
		time.Date(1900, 1, 30, 0, 0, 0, 0, legacy.Shanghai()),
		time.Date(2051, 12, 31, 0, 0, 0, 0, legacy.Shanghai()),
	} {
		lunar, err := NewWAPExtendLunar(date)
		if lunar != nil || !errors.Is(err, legacy.ErrCLRLunarIndex) {
			t.Fatal("original constructor failure must not become a typed nil interface", date, lunar, err)
		}
	}
}
