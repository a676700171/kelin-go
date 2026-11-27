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

	"kelin-go/internal/legacy"
)

func passwordFixtureContext(prefix string, number int64) *WAPWMLContext {
	w := &WAPWMLContext{}
	v := reflect.ValueOf(w).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		if field.Type() == reflect.TypeOf(legacy.Text{}) {
			field.Set(reflect.ValueOf(legacy.TextFromString(prefix + v.Type().Field(i).Tag.Get("legacy"))))
		} else if field.Kind() == reflect.Int64 {
			field.SetInt(number)
		}
	}
	return w
}

func TestWAPLiveNeedPasswordAgainstCompleteOriginalIL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_needpassword_live.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "5234C339A06194474C39A3AA8D96115946BE613200F05FE3F9B6CAE822AD9D14" {
		t.Fatal("complete original live password evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		Manager  string `json:"manager_sha256"`
		UBB      string `json:"ubb_sha256"`
		ILHash   string `json:"il_sha256"`
		IL       []string
		Handlers []struct {
			Type       string
			Start, End int
			HandlerEnd int `json:"handler_end"`
		}
		Cases []struct {
			Mutation string
			Sample   messageOracleCase
			Frame    map[string]legacy.Text
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || fixture.Assembly != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Manager != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || fixture.ILHash != "971B5E1A33FF68709C47F4764171A43FA3802330F73427C6FBA090C83D322CD9" || len(fixture.IL) != 475 || len(fixture.Handlers) != 1 || fixture.Handlers[0].Type != "Catch" || fixture.Handlers[0].Start != 1124 || fixture.Handlers[0].End != 1354 || fixture.Handlers[0].HandlerEnd != 1363 || len(fixture.Cases) != 350 {
		t.Fatal("incomplete original password body/EH/source identities", err)
	}
	for i, run := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			c, text := run.Sample, legacy.TextFromString
			s := liveTipTestState()
			s.Ver, s.Lang, s.SiteID, s.ClassID = c.Ver, c.Lang, c.Site, text("7")
			s.HTTPStart, s.SID, s.SID1, s.SID2 = text("http://site.test/"), text("token-4-0-0-0-390"), text("token"), text("-4-0-0-0-390")
			if c.Reuse {
				s.WML = passwordFixtureContext("old:", 987)
			}
			initial := s.WML
			frame := func() map[string]legacy.Text {
				return map[string]legacy.Text{"ver": s.Ver, "lang": s.Lang, "siteid": s.SiteID, "classid": s.ClassID, "http_start": s.HTTPStart, "sid": s.SID, "sid1": s.SID1, "sid2": s.SID2}
			}
			snapshot := func(w *WAPWMLContext) *messageSnapshot {
				return snapshotWAPMessage(&WAPMessageState{WML: w, Site: s.Site, User: s.User, Class: s.Class})
			}
			events := []string{}
			position := 0
			counts := map[string]int{}
			failure, terminal := errors.New("original password reached failure"), errors.New("original response End")
			number := func(name string) string { counts[name]++; return name + ":" + strconv.Itoa(counts[name]) }
			event := func(name string) error {
				events = append(events, name)
				if run.Mutation == name || run.Mutation == name+":null-wml" {
					if textEqual(s.Ver, "1") {
						s.Ver = text("4")
					} else {
						s.Ver = text("1")
					}
					s.Lang, s.SiteID, s.ClassID = text("1"), text("late-site"), text("late-class")
					s.HTTPStart, s.SID, s.SID1, s.SID2 = text("https://late/"), text("late-sid"), text("late-sid1"), text("late-sid2")
					if strings.HasSuffix(run.Mutation, ":null-wml") {
						s.WML = nil
					} else {
						s.WML = passwordFixtureContext("late:", 777)
					}
				}
				if c.Failure == name {
					return failure
				}
				return nil
			}
			record := func(name string, value legacy.Text, w *WAPWMLContext, hasArgument bool, owner int) json.RawMessage {
				if position >= len(c.Calls) {
					t.Fatalf("unexpected live boundary %s", name)
				}
				call := c.Calls[position]
				position++
				if call.Name != name || !reflect.DeepEqual(call.Text, value) {
					t.Fatal("original call inputs/order differ", name, call.Name, value, call.Text)
				}
				if name == "index-result" {
					return call.Context
				}
				var expected struct {
					Frame               map[string]legacy.Text
					WML, Argument       *messageSnapshot
					HasArgument         bool `json:"has_argument"`
					ArgumentSamePage    bool `json:"argument_same_page"`
					ArgumentSameInitial bool `json:"argument_same_initial"`
					Owner               int  `json:"response_owner"`
				}
				if err := json.Unmarshal(call.Context, &expected); err != nil {
					t.Fatal(err)
				}
				var argument *messageSnapshot
				if hasArgument {
					argument = snapshot(w)
				}
				if !reflect.DeepEqual(frame(), expected.Frame) || !reflect.DeepEqual(snapshot(s.WML), expected.WML) || !reflect.DeepEqual(argument, expected.Argument) || hasArgument != expected.HasArgument || hasArgument && (w == s.WML) != expected.ArgumentSamePage || hasArgument && (w == initial) != expected.ArgumentSameInitial || owner != expected.Owner {
					t.Fatalf("original live WML/frame/response owner at %s differs: %#v", name, expected)
				}
				return call.Context
			}
			p := WAPMessageSteps{
				URLtoWAP: func(v legacy.Text) (legacy.Text, error) {
					record("urlwap", v, nil, false, 0)
					if err := event("urlwap"); err != nil {
						return nil, err
					}
					return v.Replace("&amp;", "\uff3e").Replace("&", "\uff3e").Replace("\uff3e", "&amp;"), nil
				},
				GetLang: func(v legacy.Text) (legacy.Text, error) {
					name := number("lang")
					record(name, v, nil, false, 0)
					if err := event(name); err != nil {
						return nil, err
					}
					return GetWAPLang(v, s.Lang)
				},
				Top: func(v legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) {
					record("top", v, w, true, 0)
					return &WAPTextBuffer{Text: c.Top}, event("top")
				},
				Down: func(w *WAPWMLContext) (*WAPTextBuffer, error) {
					record("down", nil, w, true, 0)
					return &WAPTextBuffer{Text: c.Down}, event("down")
				},
				View: func(v legacy.Text) (legacy.Text, error) {
					record("view", v, nil, false, 0)
					return c.Template, event("view")
				},
				IndexOf: func(source, value legacy.Text) (int, error) {
					record("index", source, nil, false, 0)
					if err := event("index"); err != nil {
						return 0, err
					}
					var index int
					if err := json.Unmarshal(record("index-result", value, nil, false, 0), &index); err != nil {
						t.Fatal(err)
					}
					return index, nil
				},
				ToWML: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
					name := number("wml")
					record(name, v, w, true, 0)
					return concatWAPGateText(text("[WML:"), v, text("]")), event(name)
				},
				Response: func() (WAPMessageResponse, error) {
					name := number("response")
					owner := counts["response"]
					record(name, nil, nil, false, owner)
					err := event(name)
					return messageTestResponse{
						write: func(v legacy.Text, overload string) error {
							name := number("write")
							record(name+":"+overload, v, nil, false, owner)
							return event(name)
						},
						end: func() error {
							record("end", nil, nil, false, owner)
							if err := event("end"); err != nil {
								return err
							}
							if !c.EndReturns {
								return terminal
							}
							return nil
						},
					}, err
				},
			}
			err := ShowWAPLiveNeedPassword(s, c.Error, c.Back, p)
			result, exception := "returned", ""
			if errors.Is(err, terminal) {
				result = "ended"
			} else if err != nil {
				result = "error"
				switch {
				case err == failure:
					exception = "System.InvalidOperationException"
				case err == legacy.ErrCLRNullString:
					exception = "System.NullReferenceException"
				case err == ErrWAPMessageRange:
					exception = "System.ArgumentOutOfRangeException"
				case err == ErrWAPMessageQuery:
					exception = "System.IndexOutOfRangeException"
				default:
					t.Fatal("unclassified original boundary error", err)
				}
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			if result != c.Result || exception != wantException || !reflect.DeepEqual(events, c.Events) || position != len(c.Calls) || !reflect.DeepEqual(frame(), run.Frame) || !reflect.DeepEqual(snapshot(s.WML), c.Context) || (initial == s.WML) != c.WMLSame {
				t.Fatal("original complete password lifecycle/final mutation differs", result, c.Result, exception, wantException, events, c.Events, position, len(c.Calls))
			}
		})
	}
}

func TestWAPLiveNeedPasswordDependenciesAreReachedAndContextIsNotPrepared(t *testing.T) {
	text := legacy.TextFromString
	for _, template := range []string{"", "[view]"} {
		s, run := liveTipTestState(), &liveTipTestRun{}
		p := liveTipTestSteps(s, run)
		p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) { run.events = append(run.events, "urlwap"); return v, nil }
		p.View = func(legacy.Text) (legacy.Text, error) {
			run.events = append(run.events, "view")
			return text(template), nil
		}
		p.URL, p.List, p.SiteName, p.ManagerLevel, p.ExceptionText, p.Diagnose = nil, nil, nil, nil, nil, nil
		if template == "" {
			p.IndexOf, p.ToWML = nil, nil
		} else {
			p.Down = nil
		}
		if err := ShowWAPLiveNeedPassword(s, nil, text("return.aspx?x=1"), p); err != nil || s.WML != nil || run.ended != 1 || len(run.output) != 1 {
			t.Fatal("unreached dependency preflight/context preparation/empty TIP shortcut", template, err, run)
		}
		want := "object"
		if template != "" {
			want = "string"
		}
		if !reflect.DeepEqual(run.overloads, []string{want}) {
			t.Fatal("original password overload differs", run.overloads)
		}
	}
	for _, missing := range []string{"urlwap", "lang", "top", "view", "down", "response"} {
		t.Run(missing, func(t *testing.T) {
			s, run := liveTipTestState(), &liveTipTestRun{}
			p := liveTipTestSteps(s, run)
			p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) { run.events = append(run.events, "urlwap"); return v, nil }
			p.View = func(legacy.Text) (legacy.Text, error) { run.events = append(run.events, "view"); return text(""), nil }
			switch missing {
			case "urlwap":
				p.URLtoWAP = nil
			case "lang":
				p.GetLang = nil
			case "top":
				p.Top = nil
			case "view":
				p.View = nil
			case "down":
				p.Down = nil
			case "response":
				p.Response = nil
			}
			err := ShowWAPLiveNeedPassword(s, text("TIP"), text("return.aspx?x=1"), p)
			if !errors.Is(err, ErrWAPMessagePending) || s.WML != nil || run.ended != 0 || len(run.output) != 0 {
				t.Fatal("missing reached dependency became success/write/End", missing, err, run)
			}
			if missing != "urlwap" && (len(run.events) == 0 || run.events[0] != "urlwap") {
				t.Fatal("later gap preempted original URL transform", missing, run.events)
			}
			if missing == "top" && !reflect.DeepEqual(run.events, []string{"urlwap", "lang"}) {
				t.Fatal("Top gap preempted GetLang", run.events)
			}
		})
	}
	if err := ShowWAPLiveNeedPassword(liveTipTestState(), nil, nil, WAPMessageSteps{}); err != legacy.ErrCLRNullString {
		t.Fatal("null back must fail at Replace before dependencies", err)
	}
	for _, state := range []*WAPLoadBodyState{nil, {}} {
		if err := ShowWAPLiveNeedPassword(state, nil, text("return.aspx?x=1"), WAPMessageSteps{}); !errors.Is(err, ErrWAPMessagePending) {
			t.Fatal("missing live frame accepted", err)
		}
	}
}
