package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type visitLiveOracleFrame struct {
	Fields       map[string]legacy.Text `json:"fields"`
	BLL          int                    `json:"bll"`
	Site         int                    `json:"site"`
	SiteUsername legacy.Text            `json:"site_username"`
	SiteRegular  legacy.Text            `json:"site_regular"`
}

type visitLiveOracleCase struct {
	Ticks                   int64
	Kind                    int32
	Present                 bool
	Elapsed, Rate           int64
	Profile, Initial        int
	Action, Referer         legacy.Text
	Mutation, Mode, Failure string
	InitialFrame            visitLiveOracleFrame `json:"initial_frame"`
	Events                  []string
	Returns                 map[string]string
	Caught                  *string
	Frame                   visitLiveOracleFrame
}

type visitLiveOracleModel struct {
	Text   map[string]legacy.Text
	Number map[string]int64
	Date   legacy.CLRDateTimeValue
}

type visitLiveOracleObject struct{ number int }

func visitLiveOracleFixture(t *testing.T) []visitLiveOracleCase {
	t.Helper()
	for path, expected := range map[string]string{
		"testdata/csharp_wap_visit_live.json":       "49c7eb1ce947aa9455b52dae1e5357abf2b5dde3dd2a745f4f42eeab4f9f61dd",
		"../legacy/testdata/csharp_wap_visit.json":  "30018b5d9cbaf692e85d5778862568679486aebbb1e64383a6e02d2ecf113a1d",
		"../legacy/testdata/csharp_visit_weeks.bin": "3cc25dbefe5799b9d7284d9193af5fc252eb5c5267ad1c9c0cac364a7fe15f6b",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		if hex.EncodeToString(hash[:]) != expected {
			t.Fatalf("immutable original evidence changed: %s", path)
		}
	}
	data, err := os.ReadFile("testdata/csharp_wap_visit_live.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Manager  string `json:"manager_sha256"`
		ILHash   string `json:"il_sha256"`
		IL       []string
		Handlers []struct {
			Type       string
			CatchType  string `json:"catch_type"`
			Start      int
			End        int
			Handler    int
			HandlerEnd int `json:"handler_end"`
		}
		Boundaries []string
		Cases      []visitLiveOracleCase
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		fixture.Manager != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.ILHash != "ADF2D43CA1F8444F9A96009CD6103B152E66196571E52031352AF1DB6347314F" ||
		len(fixture.IL) != 951 || len(fixture.Handlers) != 1 || len(fixture.Boundaries) != 49 || len(fixture.Cases) != 640 {
		t.Fatalf("full original VisiteCount evidence shape changed")
	}
	if fixture.Handlers[0].Type != "Catch" || fixture.Handlers[0].CatchType != "System.Exception" || fixture.Handlers[0].Start != 3 || fixture.Handlers[0].End != 3097 || fixture.Handlers[0].Handler != 3097 || fixture.Handlers[0].HandlerEnd != 3103 {
		t.Fatal("original Exception catch range changed")
	}
	return fixture.Cases
}

func TestOriginalWAPLiveVisit(t *testing.T) {
	for index, c := range visitLiveOracleFixture(t) {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			text := legacy.TextFromString
			unitText := func(value string, last uint16) legacy.Text { return append(text(value), last) }
			now := legacy.CLRDateTimeValue{Ticks: c.Ticks, Kind: c.Kind}
			date, err := wapVisitCivilDate(now)
			if err != nil {
				t.Fatal(err)
			}
			ids := map[any]int{}
			id := func(value any) int {
				if wapNullModelReference(value) {
					return 0
				}
				if ids[value] == 0 {
					ids[value] = len(ids) + 1
				}
				return ids[value]
			}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}, WML: &WAPWMLContext{}}
			wml := s.WML
			id(s)
			bll := &visitLiveOracleObject{2}
			id(bll)
			s.BLL = bll
			site := &visitLiveOracleModel{Text: map[string]legacy.Text{
				"username":   append(unitText("owner", 0xd800), '\''),
				"lvlRegular": unitText("rate", 0xdc00),
			}}
			id(site)
			s.Site = site
			s.UA, s.IP = unitText("ua", 0xd800), unitText("ip", 0xdc00)
			s.SiteID, s.UserID, s.ClassID = text("1000"), text("1001"), text("7")
			s.Nickname = unitText("nick'", 0xd800)
			if c.Initial == 1 {
				s.UA, s.UserID, s.IP, s.Nickname, site.Text["username"] = nil, nil, nil, nil, nil
			}
			if c.Initial == 2 {
				s.UserID = text("0")
			}
			if c.Initial == 3 {
				s.Site = nil
			}
			if c.Initial == 4 {
				s.BLL = nil
			}
			jan1 := time.Date(date.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
			week := (date.YearDay()-1+(int(jan1.Weekday())+6)%7)/7 + 1
			counter := &visitLiveOracleModel{Text: map[string]legacy.Text{
				"vmonth": text(strconv.Itoa(int(date.Month()))), "vyear": text(strconv.Itoa(date.Year())),
				"vweeknum": text(strconv.Itoa(week)), "vip": unitText("ip", 0xdc00),
			}, Number: map[string]int64{"vtoday": math.MinInt64, "vnowmonth": -13, "vtotal": 123}, Date: now}
			if c.Initial == 1 {
				counter.Text["vip"] = text("")
			}
			if c.Initial == 5 {
				counter.Date.Ticks -= 864000000000
				for _, name := range []string{"vmonth", "vyear", "vweeknum"} {
					counter.Text[name] = text("old")
				}
				counter.Number["vtotal"] = 0
			}
			id(counter)
			lookupCounter := counter
			if c.Initial == 6 {
				lookupCounter = nil
			}
			frame := func() visitLiveOracleFrame {
				f := visitLiveOracleFrame{Fields: map[string]legacy.Text{"UA": s.UA, "siteid": s.SiteID, "userid": s.UserID, "classid": s.ClassID, "IP": s.IP, "nickname": s.Nickname}, BLL: id(s.BLL), Site: id(s.Site)}
				if !wapNullModelReference(s.Site) {
					f.SiteUsername = s.Site.(*visitLiveOracleModel).Text["username"]
					f.SiteRegular = s.Site.(*visitLiveOracleModel).Text["lvlRegular"]
				}
				return f
			}
			if !reflect.DeepEqual(frame(), c.InitialFrame) {
				t.Fatal("oracle baseline mismatch")
			}
			value := func(v any) string {
				switch x := v.(type) {
				case nil:
					return "n"
				case legacy.Text:
					if x == nil {
						return "n"
					}
					parts := make([]string, len(x))
					for i, unit := range x {
						parts[i] = strconv.Itoa(int(unit))
					}
					return "t" + strings.Join(parts, ",")
				case int32:
					return "i" + strconv.FormatInt(int64(x), 10)
				case int64:
					return "l" + strconv.FormatInt(x, 10)
				case legacy.CLRDateTimeValue:
					return "d" + strconv.FormatInt(x.Ticks, 10) + ":" + strconv.FormatInt(int64(x.Kind), 10)
				default:
					return "o" + strconv.Itoa(id(v))
				}
			}
			events := []string{}
			counts := map[string]int{}
			probe := errors.New("visit-live probe")
			event := func(name string, args ...any) (string, error) {
				counts[name]++
				key := name + ":" + strconv.Itoa(counts[name])
				parts := make([]string, len(args))
				for i, arg := range args {
					parts[i] = value(arg)
				}
				events = append(events, key+"|"+strings.Join(parts, "|"))
				if c.Mutation == key {
					switch c.Mode {
					case "page":
						s.UA, s.IP = unitText("late-ua", 0xd800), unitText("late-ip", 0xdc00)
						s.SiteID, s.UserID, s.ClassID, s.Nickname = text("late-site"), text("late-user"), text("late-class"), text("late-nick'")
						lateSite := &visitLiveOracleModel{Text: map[string]legacy.Text{"username": text("late-owner'"), "lvlRegular": text("late-rate")}}
						id(lateSite)
						s.Site = lateSite
						lateBLL := &visitLiveOracleObject{len(ids) + 1}
						id(lateBLL)
						s.BLL = lateBLL
					case "null-site":
						s.Site = nil
					case "null-bll":
						s.BLL = nil
					case "counter":
						counter.Date = now
						counter.Date.Ticks -= 864000000000
						counter.Text["vmonth"], counter.Text["vyear"], counter.Text["vweeknum"], counter.Text["vip"] = nil, text(""), text("old"), nil
						counter.Number["vtoday"], counter.Number["vnowmonth"], counter.Number["vtotal"] = math.MinInt64, -13, 0
					case "culture":
						// Outputs come from the real Framework pass-through callbacks.
						// This replay does not implement or bless a default formatter.
					}
				}
				if c.Failure == key {
					return key, probe
				}
				return key, nil
			}
			result := func(key string) string {
				x, ok := c.Returns[key]
				if !ok {
					t.Fatalf("missing reached Framework return: %s", key)
				}
				return x
			}
			resultText := func(key string) legacy.Text {
				x := result(key)
				if x == "n" {
					return nil
				}
				if !strings.HasPrefix(x, "t") {
					t.Fatalf("non-text callback result: %s", x)
				}
				out := legacy.Text{}
				if len(x) > 1 {
					for _, part := range strings.Split(x[1:], ",") {
						unit, err := strconv.ParseUint(part, 10, 16)
						if err != nil {
							t.Fatal(err)
						}
						out = append(out, uint16(unit))
					}
				}
				return out
			}
			resultInt := func(key string) int32 {
				x := result(key)
				n, err := strconv.ParseInt(strings.TrimPrefix(x, "i"), 10, 32)
				if err != nil {
					t.Fatal(err)
				}
				return int32(n)
			}
			p := WAPLiveVisitSteps{
				Now: func() (legacy.CLRDateTimeValue, error) { _, err := event("now"); return now, err },
				DayOfWeekText: func(v int32, f legacy.Text) (legacy.Text, error) {
					key, err := event("weekday", v, f)
					if err != nil {
						return nil, err
					}
					return resultText(key), nil
				},
				ParseInt32: func(v legacy.Text) (int32, error) {
					key, err := event("parse", v)
					if err != nil {
						return 0, err
					}
					return resultInt(key), nil
				},
				DateFormat: func(f legacy.Text, v legacy.CLRDateTimeValue) (legacy.Text, error) {
					key, err := event("date", f, v)
					if err != nil {
						return nil, err
					}
					return resultText(key), nil
				},
				Int32Text: func(v int32) (legacy.Text, error) {
					key, err := event("int", v)
					if err != nil {
						return nil, err
					}
					return resultText(key), nil
				},
				BoxedConcat: func(v []any) (legacy.Text, error) {
					key, err := event("concat", v...)
					if err != nil {
						return nil, err
					}
					return resultText(key), nil
				},
				Week: func(v legacy.CLRDateTimeValue, rule, day int32) (int32, error) {
					key, err := event("week", v, rule, day)
					if err != nil {
						return 0, err
					}
					return resultInt(key), nil
				},
				IndexOf: func(source, needle legacy.Text) (int, error) {
					key, err := event("index", source, needle)
					if err != nil {
						return 0, err
					}
					return int(resultInt(key)), nil
				},
				Browser: func(ua legacy.Text) (legacy.Text, error) {
					_, err := event("browser", ua)
					return unitText("browser-probe", 0xd800), err
				},
				OS: func(ua legacy.Text) (legacy.Text, error) {
					_, err := event("os", ua)
					return unitText("os-probe", 0xdc00), err
				},
				Request: func() (*WAPVisitRequest, error) {
					if _, err := event("request", s); err != nil {
						return nil, err
					}
					request := &WAPVisitRequest{}
					id(request)
					request.ServerVariables = func() (*WAPVisitServerVariables, error) {
						if _, err := event("variables", request); err != nil {
							return nil, err
						}
						variables := &WAPVisitServerVariables{}
						id(variables)
						variables.Get = func(name legacy.Text) (legacy.Text, error) {
							_, err := event("item", variables, name)
							return c.Referer, err
						}
						return variables, nil
					}
					return request, nil
				},
				SiteText: func(m any, property string) (legacy.Text, error) {
					v := m.(*visitLiveOracleModel).Text[property]
					_, err := event("site:"+property, m, v)
					return v, err
				},
				IsOnline: func(b any, site, user, ip legacy.Text) (bool, error) {
					_, err := event("online", b, site, user, ip)
					return c.Present, err
				},
				Elapsed: func(b any, site, user, ip, unit legacy.Text) (int64, error) {
					_, err := event("elapsed", b, site, user, ip, unit)
					return c.Elapsed, err
				},
				Regular:   func(v legacy.Text, key int32) (int64, error) { _, err := event("regular", v, key); return c.Rate, err },
				UpdateSQL: func(b any, sql legacy.Text) (int64, error) { _, err := event("sql", b, sql); return 1, err },
				Config: func(key legacy.Text) (legacy.Text, error) {
					_, err := event("config", key)
					return unitText("instance", 0xd800), err
				},
				NewCounter: func(instance legacy.Text) (any, error) {
					if _, err := event("new-counter", instance); err != nil {
						return nil, err
					}
					bll := &visitLiveOracleObject{len(ids) + 1}
					id(bll)
					return bll, nil
				},
				NewCounterModel: func() (any, error) {
					if _, err := event("new-model"); err != nil {
						return nil, err
					}
					model := &visitLiveOracleModel{}
					id(model)
					return model, nil
				},
				LookupCounter: func(b any, owner legacy.Text) (any, error) {
					_, err := event("lookup", b, owner)
					return lookupCounter, err
				},
				CounterDate: func(m any, property string) (legacy.CLRDateTimeValue, error) {
					v := m.(*visitLiveOracleModel).Date
					_, err := event("counter:"+property, m, v)
					return v, err
				},
				CounterText: func(m any, property string) (legacy.Text, error) {
					v := m.(*visitLiveOracleModel).Text[property]
					_, err := event("counter:"+property, m, v)
					return v, err
				},
				CounterNumber: func(m any, property string) (int64, error) {
					v := m.(*visitLiveOracleModel).Number[property]
					_, err := event("counter:"+property, m, v)
					return v, err
				},
				IsPending: func(error) bool { return false },
			}
			var caught *string
			p.ObservedCatch = func(err error) {
				name := ""
				if errors.Is(err, probe) {
					name = "LegacyWAPVisitLiveOracle+ProbeException"
				} else if errors.Is(err, legacy.ErrCLRNullString) {
					name = "System.NullReferenceException"
				} else {
					t.Fatalf("unmapped real Exception: %v", err)
				}
				caught = &name
				events = append(events, "caught|"+name)
			}
			// Deliberately omit the entire unchosen branch's dependencies.
			if c.Present {
				p.Config, p.NewCounter, p.NewCounterModel, p.LookupCounter = nil, nil, nil, nil
				p.CounterDate, p.CounterText, p.CounterNumber = nil, nil, nil
				if c.Elapsed <= 0 || c.Elapsed > 30 {
					p.SiteText, p.Regular, p.BoxedConcat = nil, nil, nil
				}
			} else {
				p.Elapsed, p.Regular, p.IndexOf = nil, nil, nil
			}
			if c.Caught == nil {
				p.IsPending = nil
			}
			if err := RunWAPLiveVisit(s, c.Action, p); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(events, c.Events) {
				for i := 0; i < max(len(events), len(c.Events)); i++ {
					if i >= len(events) || i >= len(c.Events) || events[i] != c.Events[i] {
						t.Fatalf("event %d mismatch\ngot %v\nwant %v", i, events, c.Events)
					}
				}
			}
			if !reflect.DeepEqual(caught, c.Caught) || !reflect.DeepEqual(frame(), c.Frame) || s.WML != wml {
				t.Fatalf("live catch/frame/WML mismatch\ngot %+v\nwant %+v", frame(), c.Frame)
			}
		})
	}
}

func TestWAPLiveVisitLazyAndExceptionClassification(t *testing.T) {
	if err := RunWAPLiveVisit(nil, nil, WAPLiveVisitSteps{IsPending: func(error) bool { return false }}); err != nil {
		t.Fatalf("original action.Replace null must be caught before Now: %v", err)
	}
	if err := RunWAPLiveVisit(nil, nil, WAPLiveVisitSteps{}); !errors.Is(err, ErrWAPLiveVisitPending) {
		t.Fatalf("missing reached exception classifier silently succeeded: %v", err)
	}
	if err := RunWAPLiveVisit(nil, legacy.Text{}, WAPLiveVisitSteps{}); !errors.Is(err, ErrWAPLiveVisitPending) {
		t.Fatalf("empty action must reach missing Now: %v", err)
	}
	gap := errors.New("adapter migration gap")
	p := WAPLiveVisitSteps{Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, gap }, IsPending: func(err error) bool { return errors.Is(err, gap) }}
	if err := RunWAPLiveVisit(nil, legacy.Text{}, p); !errors.Is(err, gap) {
		t.Fatalf("adapter gap swallowed: %v", err)
	}
	p.IsPending = func(error) bool { return false }
	if err := RunWAPLiveVisit(nil, legacy.Text{}, p); err != nil {
		t.Fatalf("classified ordinary exception not swallowed: %v", err)
	}
	for _, pair := range [][2]legacy.Text{{nil, legacy.Text{}}, {legacy.Text{}, nil}} {
		if wapLiveVisitEqual(pair[0], pair[1]) {
			t.Fatal("CLR null string was conflated with empty string")
		}
	}
}

func TestWAPLiveVisitMissingIdentityFrameIsReachedPending(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{UA: text("first-UA")}
	events := []string{}
	mark := func(name string) { events = append(events, name) }
	p := WAPLiveVisitSteps{
		Now:           func() (legacy.CLRDateTimeValue, error) { mark("now"); return legacy.CLRDateTimeValue{}, nil },
		DayOfWeekText: func(int32, legacy.Text) (legacy.Text, error) { mark("weekday"); return text("1"), nil },
		ParseInt32:    func(legacy.Text) (int32, error) { mark("parse"); return 1, nil },
		DateFormat: func(legacy.Text, legacy.CLRDateTimeValue) (legacy.Text, error) {
			mark("date")
			return text("001-01-01 00:00:00"), nil
		},
		Browser: func(ua legacy.Text) (legacy.Text, error) {
			mark("browser")
			if !wapLiveVisitEqual(ua, text("first-UA")) {
				t.Fatal("Browser did not read current UA")
			}
			s.UA = text("second-UA")
			return nil, nil
		},
		OS: func(ua legacy.Text) (legacy.Text, error) {
			mark("os")
			if !wapLiveVisitEqual(ua, text("second-UA")) {
				t.Fatal("OS froze Browser UA")
			}
			return nil, nil
		},
		Request: func() (*WAPVisitRequest, error) {
			mark("request")
			return &WAPVisitRequest{ServerVariables: func() (*WAPVisitServerVariables, error) {
				mark("variables")
				return &WAPVisitServerVariables{Get: func(legacy.Text) (legacy.Text, error) { mark("item"); return nil, nil }}, nil
			}}, nil
		},
		Week:          func(legacy.CLRDateTimeValue, int32, int32) (int32, error) { mark("week"); return 1, nil },
		IsPending:     func(error) bool { t.Fatal("internal missing frame must not enter business classifier"); return false },
		ObservedCatch: func(error) { t.Fatal("internal missing frame was swallowed") },
	}
	if err := RunWAPLiveVisit(s, text(""), p); !errors.Is(err, ErrWAPLiveVisitPending) || !strings.Contains(err.Error(), "SID identity frame") {
		t.Fatalf("missing internal identity frame was not pending: %v", err)
	}
	want := []string{"now", "weekday", "parse", "date", "browser", "os", "request", "variables", "item", "week"}
	if !slices.Equal(events, want) || s.WML != nil {
		t.Fatalf("unrelated SID/WML context was required early: %v", events)
	}
	// A later internal-frame loss preserves the already reached write and must
	// stop before the next promoted SiteID/UserID read, rather than panic/catch.
	s.SIDReadState = &SIDReadState{}
	s.BLL = &visitLiveOracleObject{1}
	s.UA = text("first-UA")
	events = nil
	p.IsOnline = func(any, legacy.Text, legacy.Text, legacy.Text) (bool, error) { mark("online"); return true, nil }
	p.UpdateSQL = func(any, legacy.Text) (int64, error) { mark("sql"); s.SIDReadState = nil; return 1, nil }
	if err := RunWAPLiveVisit(s, text(""), p); !errors.Is(err, ErrWAPLiveVisitPending) {
		t.Fatalf("later missing identity frame was not pending: %v", err)
	}
	want = append(want, "online", "sql")
	if !slices.Equal(events, want) {
		t.Fatalf("later identity check lost original reached order: %v", events)
	}
}
