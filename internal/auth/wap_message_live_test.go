package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type liveTipTestModel struct {
	name, level legacy.Text
}

type liveTipTestResponse struct {
	write func(legacy.Text, string) error
	end   func() error
}

func (r liveTipTestResponse) WriteObject(b *WAPTextBuffer) error { return r.write(b.Text, "object") }
func (r liveTipTestResponse) WriteString(v legacy.Text) error    { return r.write(v, "string") }
func (r liveTipTestResponse) End() error                         { return r.end() }

type liveTipTestRun struct {
	events    []string
	output    []legacy.Text
	overloads []string
	ended     int
}

func liveTipTestState() *WAPLoadBodyState {
	text := legacy.TextFromString
	return &WAPLoadBodyState{
		SIDReadState: &SIDReadState{Ver: text("4"), Lang: text("2"), CS: text("cs"), MyUA: text("ua"), Width: text("width"), SiteID: text("1000"), UserID: text("user"), SID1: text("sid1")},
		Site:         &liveTipTestModel{name: text("site")},
		User:         &liveTipTestModel{level: text("00")},
		Class:        &WAPClassModel{},
		SID:          text("full-sid"), SID2: text("sid2"), ClassID: text("0"), Nickname: text("nickname"),
		HTTPStart: text("http://fixture/"), IP: text("ip"), UA: text("agent"),
		GlobalTop: text("global-top"), GlobalDown: text("global-down"), CSS: &WAPCSSBuffer{Text: text("css")},
	}
}

// These callbacks test the live boundary contract, not original render bytes,
// culture behavior, MySQL templates, or a CLR Exception.ToString replacement.
func liveTipTestSteps(s *WAPLoadBodyState, r *liveTipTestRun) WAPMessageSteps {
	text := legacy.TextFromString
	return WAPMessageSteps{
		URL: func() (legacy.Text, error) {
			r.events = append(r.events, "url")
			return text("page-url"), nil
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			r.events = append(r.events, "lang")
			parts := splitUnits(v, '|')
			return parts[len(parts)-1], nil
		},
		Top: func(_ legacy.Text, _ *WAPWMLContext) (*WAPTextBuffer, error) {
			r.events = append(r.events, "top")
			return &WAPTextBuffer{Text: text("top")}, nil
		},
		Down: func(_ *WAPWMLContext) (*WAPTextBuffer, error) {
			r.events = append(r.events, "down")
			return &WAPTextBuffer{Text: text("down")}, nil
		},
		ToWML: func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) {
			r.events = append(r.events, "wml")
			return v, nil
		},
		List: func(_ legacy.Text) (legacy.Text, error) {
			r.events = append(r.events, "list")
			return legacy.Text{}, nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			r.events = append(r.events, "index")
			for i := 0; i+len(value) <= len(source); i++ {
				if slices.Equal(source[i:i+len(value)], value) {
					return i, nil
				}
			}
			return -1, nil
		},
		Response: func() (WAPMessageResponse, error) {
			r.events = append(r.events, "response")
			return liveTipTestResponse{
				write: func(v legacy.Text, overload string) error {
					r.events = append(r.events, "write:"+overload)
					r.output = append(r.output, slices.Clone(v))
					r.overloads = append(r.overloads, overload)
					return nil
				},
				end: func() error {
					r.events = append(r.events, "end")
					r.ended++
					return nil
				},
			}, nil
		},
		SiteName: func(model any) (legacy.Text, error) {
			r.events = append(r.events, "site-name")
			return model.(*liveTipTestModel).name, nil
		},
		ManagerLevel: func(model any) (legacy.Text, error) {
			r.events = append(r.events, "manager")
			return model.(*liveTipTestModel).level, nil
		},
		ExceptionText: func(error) (legacy.Text, error) {
			r.events = append(r.events, "exception-text")
			return text("supplied-diagnostic-fixture"), nil
		},
		Diagnose: func(v legacy.Text) (legacy.Text, error) {
			r.events = append(r.events, "diagnose")
			return v, nil
		},
	}
}

func TestWAPLiveTipEmptyMessageKeepsDependenciesLazy(t *testing.T) {
	for _, message := range []legacy.Text{nil, {}} {
		for _, state := range []*WAPLoadBodyState{nil, {}, liveTipTestState()} {
			r := &liveTipTestRun{}
			p := liveTipTestSteps(state, r)
			var initial *WAPWMLContext
			if state != nil {
				initial = &WAPWMLContext{ID: 987}
				state.WML = initial
			}
			if err := ShowWAPLiveTipInfo(state, message, nil, p); err != nil {
				t.Fatal(err)
			}
			if len(r.events) != 0 || len(r.output) != 0 || r.ended != 0 {
				t.Fatalf("empty message touched callbacks: %#v", r)
			}
			if state != nil && state.WML != initial {
				t.Fatal("empty message replaced wmlVo")
			}
		}
	}
	for _, state := range []*WAPLoadBodyState{nil, {}} {
		if err := ShowWAPLiveTipInfo(state, legacy.TextFromString("message"), nil, WAPMessageSteps{}); !errors.Is(err, ErrWAPMessagePending) {
			t.Fatalf("nonempty message accepted absent live frame: %v", err)
		}
	}
}

func TestWAPLiveTipSharesNewAndReusedWMLAtEveryBoundary(t *testing.T) {
	for _, reuse := range []bool{false, true} {
		for _, template := range []string{"", "[classname]:[view]"} {
			t.Run(fmt.Sprintf("reuse=%t/template=%t", reuse, template != ""), func(t *testing.T) {
				s, r := liveTipTestState(), &liveTipTestRun{}
				if reuse {
					s.WML = &WAPWMLContext{ID: 987, Timer: legacy.TextFromString("old-timer"), Title: legacy.TextFromString("old-title")}
				}
				initial := s.WML
				p := liveTipTestSteps(s, r)
				var shared *WAPWMLContext
				boundaries := []string{}
				check := func(name string, w *WAPWMLContext) {
					t.Helper()
					if s.WML == nil || w != s.WML {
						t.Fatalf("%s did not see the live page WML", name)
					}
					if shared == nil {
						shared = w
					}
					if w != shared || reuse && w != initial {
						t.Fatalf("%s replaced shared WML identity", name)
					}
					if w.Site != s.Site || w.User != s.User || w.Class != s.Class {
						t.Fatalf("%s did not retain full model references", name)
					}
					boundaries = append(boundaries, name)
				}
				p.URL = func() (legacy.Text, error) {
					check("url", s.WML)
					if !reflect.DeepEqual(s.WML.SID, s.SID) || !reflect.DeepEqual(s.WML.CSS, s.CSS.Text) {
						t.Fatal("URL observed incomplete pre-URL context")
					}
					return legacy.TextFromString("url"), nil
				}
				top, down, convert, response := p.Top, p.Down, p.ToWML, p.Response
				p.Top = func(v legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) { check("top", w); return top(v, w) }
				p.Down = func(w *WAPWMLContext) (*WAPTextBuffer, error) { check("down", w); return down(w) }
				p.ToWML = func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) { check("wml", w); return convert(v, w) }
				p.List = func(legacy.Text) (legacy.Text, error) {
					check("template", s.WML)
					return legacy.TextFromString(template), nil
				}
				p.Response = func() (WAPMessageResponse, error) { check("response", s.WML); return response() }
				if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"url", "top", "wml", "template", "response"} {
					if !slices.Contains(boundaries, name) {
						t.Fatalf("boundary %s was not reached", name)
					}
				}
				if reuse && (s.WML.ID != 987 || s.WML.Timer.String() != "old-timer" || s.WML.Title.String() != "old-title") {
					t.Fatal("context preparation reset fields the original leaves untouched")
				}
				if r.ended != 1 || len(r.output) != 1 {
					t.Fatalf("unexpected response lifecycle: %#v", r)
				}
				want := "object"
				if template != "" {
					want = "string"
				}
				if !reflect.DeepEqual(r.overloads, []string{want}) {
					t.Fatalf("response overloads = %v, want %s", r.overloads, want)
				}
			})
		}
	}
}

func TestWAPLiveTipReadsLatePageAndModelFields(t *testing.T) {
	s, r := liveTipTestState(), &liveTipTestRun{}
	p := liveTipTestSteps(s, r)
	text := legacy.TextFromString
	oldUser := s.User
	lateUser := &liveTipTestModel{level: text("late-level")}
	lateSite := &liveTipTestModel{name: text("before-response")}
	p.URL = func() (legacy.Text, error) {
		s.SID1, s.SID2 = text("url-sid1"), text("url-sid2")
		s.GlobalTop, s.GlobalDown = text("url-top"), text("url-down")
		s.User = lateUser
		return text("url"), nil
	}
	p.Top = func(_ legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) {
		if w != s.WML || w.User != oldUser || w.ManagerLevel.String() != "late-level" || w.SID1.String() != "url-sid1" || w.SID2.String() != "url-sid2" || w.GlobalTop.String() != "url-top" || w.GlobalDown.String() != "url-down" {
			t.Fatal("post-URL setters/model getter read an early snapshot")
		}
		return &WAPTextBuffer{Text: text("top")}, nil
	}
	p.ManagerLevel = func(model any) (legacy.Text, error) {
		if model != lateUser {
			t.Fatal("manager getter received copied user reference")
		}
		return model.(*liveTipTestModel).level, nil
	}
	p.ToWML = func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML {
			t.Fatal("ToWML lost shared context")
		}
		s.SID1, s.SID2, s.HTTPStart, s.ClassID = text("render-sid1"), text("render-sid2"), text("https://late/"), text("late-class")
		return v, nil
	}
	p.List = func(classID legacy.Text) (legacy.Text, error) {
		if classID.String() != "late-class" {
			t.Fatal("List received an early class ID")
		}
		s.Site = lateSite
		return text("[classname]:[view]"), nil
	}
	response := p.Response
	p.Response = func() (WAPMessageResponse, error) {
		lateSite.name = text("after-response")
		return response()
	}
	p.SiteName = func(model any) (legacy.Text, error) {
		if model != lateSite {
			t.Fatal("template classname received an early site reference")
		}
		return model.(*liveTipTestModel).name, nil
	}
	if err := ShowWAPLiveTipInfo(s, text("message"), text("back.aspx"), p); err != nil {
		t.Fatal(err)
	}
	if len(r.output) != 1 {
		t.Fatalf("output count = %d", len(r.output))
	}
	output := r.output[0].String()
	for _, part := range []string{"after-response:", `href="https://late/back.aspx&amp;sid=render-sid1render-sid2"`, `href="https://late/wapindex.aspx?siteid=1000&amp;sid=render-sid1render-sid2"`} {
		if !strings.Contains(output, part) {
			t.Fatalf("late output missing %q: %s", part, output)
		}
	}
}

func TestWAPLiveTipTypedNilModelsUseCLRNullBranch(t *testing.T) {
	s, r := liveTipTestState(), &liveTipTestRun{}
	var model *liveTipTestModel
	s.Site, s.User, s.Class = model, model, nil
	p := liveTipTestSteps(s, r)
	p.ManagerLevel = func(any) (legacy.Text, error) { t.Fatal("typed nil user dereferenced"); return nil, nil }
	p.SiteName = func(any) (legacy.Text, error) { t.Fatal("empty template dereferenced site"); return nil, nil }
	p.Top = func(_ legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) {
		if w.Site != nil || w.User != nil || w.Class != nil || w.ManagerLevel.String() != "02" {
			t.Fatal("typed nil model was preserved as a non-null interface")
		}
		return &WAPTextBuffer{}, nil
	}
	if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); err != nil {
		t.Fatal(err)
	}
	if r.ended != 1 || len(r.output) != 1 {
		t.Fatalf("null-model empty-template path did not complete: %#v", r)
	}
}

func TestWAPLiveTipPendingEscapesBeforeWriteAndEnd(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, stage := range []string{"url", "top", "wml", "list", "down", "response"} {
			t.Run(fmt.Sprintf("custom=%t/%s", custom, stage), func(t *testing.T) {
				s, r := liveTipTestState(), &liveTipTestRun{}
				p := liveTipTestSteps(s, r)
				pending := fmt.Errorf("adapter gap: %w", ErrWAPMessagePending)
				if custom {
					pending = errors.New("owned-adapter-gap")
					p.IsPending = func(err error) bool { return errors.Is(err, pending) }
				}
				switch stage {
				case "url":
					p.URL = func() (legacy.Text, error) { return nil, pending }
				case "top":
					p.Top = func(legacy.Text, *WAPWMLContext) (*WAPTextBuffer, error) { return nil, pending }
				case "wml":
					p.ToWML = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return nil, pending }
				case "list":
					p.List = func(legacy.Text) (legacy.Text, error) { return nil, pending }
				case "down":
					p.Down = func(*WAPWMLContext) (*WAPTextBuffer, error) { return nil, pending }
				case "response":
					p.Response = func() (WAPMessageResponse, error) { return nil, pending }
				}
				if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); !errors.Is(err, pending) {
					t.Fatalf("pending error changed or swallowed: %v", err)
				}
				if len(r.output) != 0 || r.ended != 0 || slices.Contains(r.events, "exception-text") || slices.Contains(r.events, "diagnose") {
					t.Fatalf("pending error entered original diagnostic/terminal path: %#v", r)
				}
			})
		}
	}
}

func TestWAPLiveTipOrdinaryFailureUsesSuppliedDiagnosticThenEnds(t *testing.T) {
	s, r := liveTipTestState(), &liveTipTestRun{}
	p := liveTipTestSteps(s, r)
	failure, terminal := errors.New("renderer-failure"), errors.New("response-ended")
	p.ToWML = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return nil, failure }
	p.ExceptionText = func(err error) (legacy.Text, error) {
		if err != failure {
			t.Fatal("diagnostics did not receive original renderer error")
		}
		r.events = append(r.events, "exception-text")
		return legacy.TextFromString("externally-supplied-text"), nil
	}
	p.Diagnose = func(value legacy.Text) (legacy.Text, error) {
		if value.String() != "externally-supplied-text" {
			t.Fatal("diagnostics synthesized Go exception text")
		}
		r.events = append(r.events, "diagnose")
		return legacy.TextFromString("formatted-diagnostic"), nil
	}
	response := p.Response
	p.Response = func() (WAPMessageResponse, error) {
		base, err := response()
		return liveTipTestResponse{
			write: func(v legacy.Text, overload string) error { return base.WriteString(v) },
			end:   func() error { _ = base.End(); return terminal },
		}, err
	}
	if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); err != terminal {
		t.Fatalf("End nonlocal termination was swallowed/replaced: %v", err)
	}
	if r.ended != 1 || len(r.output) != 1 || r.output[0].String() != "\u53c2\u6570\u5f02\u5e38:formatted-diagnostic" || !reflect.DeepEqual(r.overloads, []string{"string"}) {
		t.Fatalf("ordinary catch lifecycle differs: %#v", r)
	}
	if got := r.events[len(r.events)-5:]; !reflect.DeepEqual(got, []string{"exception-text", "diagnose", "write:string", "response", "end"}) {
		t.Fatalf("diagnostic/End order differs: %v", r.events)
	}
}

func TestWAPLiveTipEndErrorIsNotCaughtAsRenderingFailure(t *testing.T) {
	s, r := liveTipTestState(), &liveTipTestRun{}
	p := liveTipTestSteps(s, r)
	terminal := errors.New("response-ended")
	response := p.Response
	p.Response = func() (WAPMessageResponse, error) {
		base, err := response()
		return liveTipTestResponse{
			write: func(v legacy.Text, overload string) error {
				if overload == "object" {
					return base.WriteObject(&WAPTextBuffer{Text: v})
				}
				return base.WriteString(v)
			},
			end: func() error { _ = base.End(); return terminal },
		}, err
	}
	if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); err != terminal {
		t.Fatalf("End result differs: %v", err)
	}
	if r.ended != 1 || len(r.output) != 1 || !reflect.DeepEqual(r.overloads, []string{"object"}) || slices.Contains(r.events, "exception-text") || slices.Contains(r.events, "diagnose") {
		t.Fatalf("terminal End was caught as a renderer error: %#v", r)
	}
}

func TestWAPLiveTipMissingExceptionTextDoesNotFabricateDiagnostic(t *testing.T) {
	s, r := liveTipTestState(), &liveTipTestRun{}
	p := liveTipTestSteps(s, r)
	p.ToWML = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) {
		return nil, errors.New("ordinary-renderer-error")
	}
	p.ExceptionText = func(error) (legacy.Text, error) { return nil, ErrWAPMessagePending }
	if err := ShowWAPLiveTipInfo(s, legacy.TextFromString("message"), legacy.Text{}, p); !errors.Is(err, ErrWAPMessagePending) {
		t.Fatalf("unavailable CLR diagnostic was swallowed: %v", err)
	}
	if len(r.output) != 0 || r.ended != 0 || slices.Contains(r.events, "diagnose") {
		t.Fatalf("missing diagnostic became fabricated output/End: %#v", r)
	}
}
