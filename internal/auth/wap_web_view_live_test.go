package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type liveWEBViewWML struct {
	Timer, URL legacy.Text
	HTTPStart  legacy.Text `json:"http_start"`
	SID        legacy.Text
}

type liveWEBViewFrame struct {
	Ver       legacy.Text
	Site      legacy.Text `json:"siteid"`
	CSS       legacy.Text `json:"cs"`
	WML       *liveWEBViewWML
	Reference string
}

func liveWEBViewSnapshot(w *WAPWMLContext) *liveWEBViewWML {
	if w == nil {
		return nil
	}
	return &liveWEBViewWML{Timer: w.Timer, URL: w.URL, HTTPStart: w.HTTPStart, SID: w.SID}
}

func TestWAPLiveWEBViewCompleteOriginalMutationEvidence(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private KELIN_TEST_NLS_TABLE; not live culture verification")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := NewWAPCultureSteps(engine)
	raw, err := os.ReadFile("testdata/csharp_wap_web_view_live.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "AC3B0A62BECDA483A6F6EE595E09B0B36A016A6F580C358583A5DE6452EDFC56" {
		t.Fatal("original live view evidence changed", err)
	}
	var fixture struct {
		Website string `json:"website_sha256"`
		WWW     string `json:"www_sha256"`
		UBB     string `json:"ubb_sha256"`
		Audit   struct {
			Instructions int
			Handlers     int    `json:"exception_handlers"`
			Hash         string `json:"il_sha256"`
			IL           []string
		}
		Cases []struct {
			Input struct {
				Target, Action                      string
				Ver, Timer, URL, Site, Column, Open legacy.Text
				Null                                bool `json:"is_null"`
				Fail                                bool
				WMLNull                             bool `json:"wml_null"`
			}
			Result    legacy.Text
			Exception *string
			Events    []string
			Calls     []struct {
				Name          string
				Source, Value legacy.Text
				Frame         liveWEBViewFrame
			}
			Searches []struct {
				Kind          string
				Source, Value legacy.Text
				Index         int
				Starts        bool
			}
			Frame                          liveWEBViewFrame
			First, Second                  *liveWEBViewWML
			HTML3, HTML4, Config3, Config4 legacy.Text
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.WWW != "8C5700A731FBE72B7C82BEFD566988D209CE93DC4C5D690964B2826727E409C9" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || fixture.Audit.Instructions != 542 || fixture.Audit.Handlers != 0 || fixture.Audit.Hash != "926C6CCFCC60DAA4E077ABE2A2757B032D5B8028D3D6139BCA4B7D1A5AB0AAB2" || len(fixture.Audit.IL) != 542 || len(fixture.Cases) != 234 {
		t.Fatal("incomplete original base view metadata/source identities", err, fixture.WWW)
	}
	text := legacy.TextFromString
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			s := NewWAPHomepageState()
			s.Ver, s.SiteID, s.CS = c.Input.Ver, c.Input.Site, text("web")
			first := &WAPWMLContext{Timer: c.Input.Timer, URL: c.Input.URL, HTTPStart: text("http://site.test/"), SID: text("first-sid")}
			second := &WAPWMLContext{Timer: append(text("9"), 0xd800), URL: text("late.aspx?x=2"), HTTPStart: text("https://late/"), SID: append(text("late-sid"), 0xdc00)}
			if !c.Input.WMLNull {
				s.WML = first
			} else {
				s.WML = nil
			}
			model := NewWAPWebTemplateModel()
			model.HTML3View, model.Config3View = text("[view]-3_3"), text("<head>config-3_3</head><body>")
			model.HTML4View, model.Config4View = text("[view]-4_3"), text("<head>config-4_3</head><body>")
			frame := func() liveWEBViewFrame {
				ref := "null"
				if s.WML == first {
					ref = "first"
				} else if s.WML == second {
					ref = "second"
				}
				return liveWEBViewFrame{Ver: s.Ver, Site: s.SiteID, CSS: s.CS, WML: liveWEBViewSnapshot(s.WML), Reference: ref}
			}
			events, call, search := []string{}, 0, 0
			failure := errors.New("original live boundary failure")
			event := func(name string, source, value legacy.Text) error {
				events = append(events, name)
				if call >= len(c.Calls) {
					t.Fatal("unrecorded original live boundary", name)
				}
				want := c.Calls[call]
				call++
				if want.Name != name || !reflect.DeepEqual(want.Source, source) || !reflect.DeepEqual(want.Value, value) || !reflect.DeepEqual(want.Frame, frame()) {
					t.Fatal("original live call/frame/receiver differs", name, want.Name, frame(), want.Frame)
				}
				if strings.SplitN(name, ":", 2)[0] != c.Input.Target {
					return nil
				}
				mutated := func(value legacy.Text) legacy.Text {
					if c.Input.Null {
						return nil
					}
					return value
				}
				switch c.Input.Action {
				case "fields":
					s.SiteID, s.CS, s.Ver = mutated(text("2000")), mutated(text("late-css")), mutated(text("4"))
				case "version":
					s.Ver = mutated(text("4"))
				case "wml":
					s.WML = second
					if c.Input.Null {
						s.WML = nil
					}
				case "template":
					model.HTML3View, model.HTML4View = mutated(append(text("late3"), 0xd800)), mutated(append(text("late4"), 0xdc00))
					model.Config3View, model.Config4View = mutated(text("<head>late3</head>")), mutated(text("<head>late4</head>"))
				case "clear-timer":
					s.WML.Timer = mutated(text(""))
				}
				if c.Input.Fail {
					return failure
				}
				return nil
			}
			observeSearch := func(kind string, source, value legacy.Text, index int, starts bool) {
				if search >= len(c.Searches) {
					t.Fatal("unrecorded original culture result")
				}
				want := c.Searches[search]
				search++
				if want.Kind != kind || !reflect.DeepEqual(want.Source, source) || !reflect.DeepEqual(want.Value, value) || want.Index != index || want.Starts != starts {
					t.Fatal("real NLS comparison differs from original Framework", kind, index, starts, want)
				}
			}
			p := WAPLiveIndexWebSteps{
				OpenWeb: func() (legacy.Text, error) { return c.Input.Open, nil },
				Template: WAPWebTemplateSteps{
					Config: func(value legacy.Text) (legacy.Text, error) {
						return text("probe-instance"), event("config:"+value.String(), value, nil)
					},
					Factory: func(value legacy.Text) error { return event("factory:"+value.String(), value, nil) },
					Lookup: func(site, class int64) (*WAPWebTemplateModel, error) {
						return model, event(fmt.Sprintf("lookup:%d:%d", site, class), nil, nil)
					},
					CSS: func(site, css legacy.Text) (legacy.Text, error) {
						return text("<style>web-css</style>"), event("css:"+site.String()+":"+css.String(), site, css)
					},
					StartsWith: func(source, value legacy.Text) (bool, error) {
						if err := event("starts", source, value); err != nil {
							return false, err
						}
						result, err := culture.StartsWith(source, value)
						if err == nil {
							observeSearch("starts", source, value, 0, result)
						}
						return result, err
					},
					IndexOf: func(source, value legacy.Text) (int, error) {
						if err := event("index", source, value); err != nil {
							return 0, err
						}
						result, err := culture.IndexOf(source, value)
						if err == nil {
							observeSearch("index", source, value, result, false)
						}
						return result, err
					},
				},
			}
			result, err := ShowWAPLiveWEBView(s, c.Input.Column, p)
			exception := ""
			if err != nil {
				switch {
				case errors.Is(err, failure):
					exception = "System.InvalidOperationException"
				case errors.Is(err, ErrWAPWebTemplateNull), errors.Is(err, legacy.ErrCLRNullString):
					exception = "System.NullReferenceException"
				case errors.Is(err, ErrWAPWebTemplateArgumentNull):
					exception = "System.ArgumentNullException"
				case errors.Is(err, legacy.ErrCLRFormat):
					exception = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					exception = "System.OverflowException"
				default:
					t.Fatal("unclassified original live error", err)
				}
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			if exception != wantException || !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(events, c.Events) || call != len(c.Calls) || search != len(c.Searches) || !reflect.DeepEqual(frame(), c.Frame) || !reflect.DeepEqual(liveWEBViewSnapshot(first), c.First) || !reflect.DeepEqual(liveWEBViewSnapshot(second), c.Second) || !reflect.DeepEqual(model.HTML3View, c.HTML3) || !reflect.DeepEqual(model.HTML4View, c.HTML4) || !reflect.DeepEqual(model.Config3View, c.Config3) || !reflect.DeepEqual(model.Config4View, c.Config4) {
				t.Fatal("original live output/lifecycle differs", err, exception, wantException, events, c.Events, result, c.Result)
			}
		})
	}
}

func TestWAPLiveWEBViewReachedDependenciesAndCapturedColumn(t *testing.T) {
	text := legacy.TextFromString
	s := NewWAPHomepageState()
	s.Ver = text("1")
	if result, err := ShowWAPLiveWEBView(s, nil, WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }}); err != nil || len(result) != 0 {
		t.Fatal("WML demanded unreachable BLL/parse/WML dependencies", err)
	}
	s.Ver, s.SiteID = text("3"), text("1000")
	s.WML = nil
	s.ClassID = text("7")
	column := s.ClassID
	lookups := 0
	p := WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }, Template: WAPWebTemplateSteps{
		Config: func(legacy.Text) (legacy.Text, error) {
			s.SiteID, s.ClassID = text("2000"), text("99")
			return text("i"), nil
		},
		Factory: func(legacy.Text) error { return nil },
		Lookup: func(site, class int64) (*WAPWebTemplateModel, error) {
			lookups++
			if site != 2000 || class != 7 {
				t.Fatal("captured argument/live site differs", site, class)
			}
			return nil, nil
		},
	}}
	if value, err := ShowWAPLiveWEBView(s, column, p); err != nil || len(value) != 0 || lookups != 1 || s.WML != nil {
		t.Fatal("base view added context preparation or demanded unreachable WML", value, err, lookups)
	}
}

// This is only the unmutated value domain of the old frozen oracle. The
// separate 234-case original-method capture above proves live mutations.
func TestWAPLiveWEBViewFrozenValueDomain(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_web_template.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "2FC2CD09E53720F8BF3F183F93A3F9992426FC7D6A39959D3F4306E5F965F5E9" {
		t.Fatal("frozen original base templates changed", err)
	}
	var fixture struct {
		Cases []struct {
			Method, Failure                         string
			Open, Ver, Site, Column, Timer, URL, CS *string
			Profile                                 int
			WMLNull                                 bool `json:"wml_null"`
			Result                                  legacy.Text
			Exception                               *string
			Events                                  []string
			Searches                                []struct {
				Kind          string
				Source, Value legacy.Text
				Index         int
				Starts        bool
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 664 {
		t.Fatal("incomplete frozen template domain", err)
	}
	count := 0
	for i, c := range fixture.Cases {
		if c.Method != "ShowWEB_view" {
			continue
		}
		count++
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			s := NewWAPHomepageState()
			s.Ver, s.SiteID, s.CS = webTemplateText(c.Ver), webTemplateText(c.Site), webTemplateText(c.CS)
			s.WML = nil
			if !c.WMLNull {
				s.WML = &WAPWMLContext{Timer: webTemplateText(c.Timer), URL: webTemplateText(c.URL), HTTPStart: legacy.TextFromString("http://site.test/"), SID: legacy.TextFromString("token-4-0-0-0-390")}
			}
			events, search := []string{}, 0
			failure := errors.New("frozen boundary failure")
			event := func(value string) error {
				events = append(events, value)
				if strings.SplitN(value, ":", 2)[0] == c.Failure {
					return failure
				}
				return nil
			}
			checkSearch := func(kind string, source, value legacy.Text) {
				if search >= len(c.Searches) {
					t.Fatal("unobserved frozen culture input")
				}
				want := c.Searches[search]
				if want.Kind != kind || !reflect.DeepEqual(want.Source, source) || !reflect.DeepEqual(want.Value, value) {
					t.Fatal("frozen culture input differs")
				}
			}
			p := WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return webTemplateText(c.Open), nil }, Template: WAPWebTemplateSteps{
				Config: func(value legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString("probe-instance"), event("config:" + value.String())
				},
				Factory: func(value legacy.Text) error { return event("factory:" + value.String()) },
				Lookup: func(site, class int64) (*WAPWebTemplateModel, error) {
					return webTemplateProfile(c.Profile), event(fmt.Sprintf("lookup:%d:%d", site, class))
				},
				CSS: func(site, css legacy.Text) (legacy.Text, error) {
					value := legacy.TextFromString("<style>web-css</style>")
					if c.Profile == 13 {
						value = nil
					}
					return value, event("css:" + site.String() + ":" + css.String())
				},
				StartsWith: func(source, value legacy.Text) (bool, error) {
					if err := event("starts"); err != nil {
						return false, err
					}
					checkSearch("starts", source, value)
					result := c.Searches[search].Starts
					search++
					return result, nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					if err := event("index"); err != nil {
						return 0, err
					}
					checkSearch("index", source, value)
					result := c.Searches[search].Index
					search++
					return result, nil
				},
			}}
			result, err := ShowWAPLiveWEBView(s, webTemplateText(c.Column), p)
			exception := ""
			if err != nil {
				switch {
				case errors.Is(err, failure):
					exception = "System.InvalidOperationException"
				case errors.Is(err, ErrWAPWebTemplateNull), errors.Is(err, legacy.ErrCLRNullString):
					exception = "System.NullReferenceException"
				case errors.Is(err, ErrWAPWebTemplateArgumentNull):
					exception = "System.ArgumentNullException"
				case errors.Is(err, legacy.ErrCLRFormat):
					exception = "System.FormatException"
				case errors.Is(err, legacy.ErrCLROverflow):
					exception = "System.OverflowException"
				default:
					t.Fatal("unclassified frozen exception", err)
				}
			}
			want := ""
			if c.Exception != nil {
				want = *c.Exception
			}
			if exception != want || !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(events, c.Events) || search != len(c.Searches) {
				t.Fatal("frozen original view domain differs", err, events, c.Events, result, c.Result)
			}
		})
	}
	if count != 332 {
		t.Fatal("missing frozen view cases", count)
	}
}
