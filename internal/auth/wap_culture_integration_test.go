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
	"time"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

func testRuntimeWAPCulture(t *testing.T) WAPCultureSteps {
	t.Helper()
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires the explicitly supplied private CLR culture resource")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return NewWAPCultureSteps(engine)
}

func TestWAPRuntimeCultureAtEveryHomepageEdge(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	path := os.Getenv("KELIN_TEST_CLR_PREFIX")
	if path == "" {
		t.Fatal("runtime test requires original prefix metadata")
	}
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "705AA1611D5E29A844B1E0F4E060B8E6193E67F1B887F7584D94E8283FF682DF" {
		t.Fatal("original prefix metadata missing or changed", err)
	}
	var evidence struct {
		Examples []struct {
			Source, Value *string
			Same          bool `json:"same_reference"`
			Starts        bool
			Exception     int
			Index         int
		}
	}
	if err := json.Unmarshal(raw, &evidence); err != nil || len(evidence.Examples) != 576 {
		t.Fatal("incomplete original CLR small matrix", err)
	}
	decode := func(raw *string) legacy.Text {
		if raw == nil {
			return nil
		}
		if len(*raw)%4 != 0 {
			t.Fatal("invalid original UTF-16 hex")
		}
		v := make(legacy.Text, len(*raw)/4)
		for n := range v {
			x, err := strconv.ParseUint((*raw)[4*n:4*n+4], 16, 16)
			if err != nil {
				t.Fatal(err)
			}
			v[n] = uint16(x)
		}
		return v
	}
	p := (WAPHomepageSteps{Page: WAPLiveIndexSteps{WebTemplate: &WAPLiveIndexWebSteps{}}}).WithCulture(culture)
	for n, c := range evidence.Examples {
		source, value := decode(c.Source), decode(c.Value)
		if c.Same && source != nil && value != nil {
			value = source
		}
		var wantError error
		if c.Exception == 1 {
			wantError = legacy.ErrCLRNullString
		} else if c.Exception == 2 {
			wantError = ErrWAPCultureValueNull
		}
		for _, f := range []WAPCultureIndexOf{p.Input.Source.IndexOf, p.Class.IndexOf, p.Completion.Tail.IndexOf, p.Page.WebTemplate.Template.IndexOf} {
			got, err := f(source, value)
			if !errors.Is(err, wantError) || (wantError == nil && got != c.Index) {
				t.Fatalf("edge IndexOf differs at original case %d: %d / %v", n, got, err)
			}
		}
		for _, f := range []WAPCultureStartsWith{p.Body.StartsWith, p.Completion.Tail.StartsWith, p.Page.StartsWith} {
			got, err := f(source, value)
			if !errors.Is(err, wantError) || (wantError == nil && got != c.Starts) {
				t.Fatalf("edge StartsWith differs at original case %d: %v / %v", n, got, err)
			}
		}
	}
	t.Log("576 original CLR states matched at 7 bound homepage edges")
}

func TestWAPRuntimeCultureThroughIssuedSIDHomepage(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	calls := 0
	index := culture.IndexOf
	culture.IndexOf = func(source, value legacy.Text) (int, error) {
		calls++
		return index(source, value)
	}
	testWAPIssuedSIDThroughHomepage(t, func(p WAPHomepageSteps) WAPHomepageSteps { return p.WithCulture(culture) })
	if calls != 24 {
		t.Fatalf("issued SID matrix did not execute real Source culture: %d", calls)
	}
}

func TestWAPRuntimeCultureReachedBranchEffects(t *testing.T) {
	p := (WAPHomepageSteps{}).WithCulture(testRuntimeWAPCulture(t))
	text := legacy.TextFromString
	t.Run("source-comma", func(t *testing.T) {
		values, err := legacy.ParseRequestValues("siteid=1000&classid=7&sid=abc%2Cdiscard", nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
		steps := inputFixtureSource(values, legacy.InputFilter{}, text("wap.site.test"), nil)
		steps.IndexOf = p.Input.Source.IndexOf
		if err := LoadWAPSource(s, steps); err != nil || !textEqual(s.SIDTemp, "abc") {
			t.Fatal("real Source comma branch did not retain original SID prefix", err)
		}
	})
	t.Run("body-redirect", func(t *testing.T) {
		versions := make([]legacy.Text, 22)
		versions[20] = text("\u00adhttp://site.test/?a=1&amp;b=2")
		s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text("3"), SID1: text("token"), Width: text("240")},
			OpenRedirect: text("1"), VersionValues: versions}
		stop := errors.New("terminal redirect")
		var redirected legacy.Text
		steps := p.Body
		steps.LookupCSS = func(legacy.Text, legacy.Text) (*WAPCSSBuffer, error) { return &WAPCSSBuffer{Text: text("")}, nil }
		steps.Clock = func() (time.Time, error) { return time.Date(2026, 10, 30, 10, 1, 0, 0, legacy.Shanghai()), nil }
		steps.RequestValue = func(legacy.Text) (legacy.Text, error) { return text("o"), nil }
		steps.Response = func() (*WAPPageResponse, error) {
			return &WAPPageResponse{Set: func(WAPResponseProperty) error { return nil }, Redirect: func(target legacy.Text) error {
				redirected = target
				return stop
			}}, nil
		}
		if err := LoadWAPBody(s, text("wap"), steps); !errors.Is(err, stop) || !reflect.DeepEqual(redirected, text("\u00adhttp://site.test/?a=1&b=2")) {
			t.Fatal("real StartsWith did not take terminal original body redirect", err, redirected)
		}
	})
	t.Run("class-missing-rizhi", func(t *testing.T) {
		s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: text("1000")}, ClassID: text("7"), Class: populatedWAPClass(t)}
		steps := p.Class
		steps.Lookup = func(legacy.Text, legacy.Text) (*WAPClassModel, error) { return nil, nil }
		steps.Request = func() (*WAPLoadInputRequest, error) {
			return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
				return &WAPLoadInputVariables{Get: func(legacy.Text) (legacy.Text, error) { return text("/r\u00adizhi/index.aspx"), nil }}, nil
			}}, nil
		}
		if err := LoadWAPClass(s, steps); err != nil || s.Class == nil || !textEqual(s.ClassID, "0") {
			t.Fatal("culture-aware rizhi fallback did not run", err)
		}
	})
	t.Run("page-intro-prefix", func(t *testing.T) {
		intro, body := text("\u00ad[div=box]intro[/div]"), text("")
		model := NewWAPClassModel()
		model.Introduce = intro
		s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text("1"), SiteID: text("1000")},
			ClassID: text("7"), Class: model, Body: &body, WML: &WAPWMLContext{}}
		steps := p.Page
		steps.OpenCache = func() (legacy.Text, error) { return text("0"), nil }
		steps.Children = func(int64, int64) (*WAPClassList, error) { return &WAPClassList{}, nil }
		steps.Template = func() (legacy.Text, error) { return text(""), nil }
		steps.Top = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return text(""), nil }
		steps.Convert = func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) { return v, nil }
		steps.Down = func(*WAPWMLContext) (legacy.Text, error) { return text(""), nil }
		steps.Query = func() (legacy.Text, error) { return text("wapindex.aspx"), nil }
		steps.Charge = func(legacy.Text, legacy.Text, legacy.Text) error { return nil }
		steps.Visit = func(legacy.Text) error { return nil }
		if err := LoadWAPLiveIndex(s, steps); err != nil || !strings.Contains(body.String(), intro.String()) || strings.Contains(body.String(), "<br/>"+intro.String()) {
			t.Fatal("real Page_Load prefix changed the introduction wrapper", err, body)
		}
	})
	for _, recovery := range []bool{false, true} {
		t.Run(fmt.Sprintf("tail-recovery=%v", recovery), func(t *testing.T) {
			versions := make([]legacy.Text, 44)
			for n := range versions {
				versions[n] = text("")
			}
			site := &bodyTestModel{Text: map[string]legacy.Text{"username": text("owner"), "siteVIP": text("1")}, Number: map[string]int64{}}
			user := &bodyTestModel{Text: map[string]legacy.Text{"managerlvl": text("02")}, Number: map[string]int64{}}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text("2")}, Site: site, User: user,
				Class: NewWAPClassModel(), BLL: &struct{}{}, WML: &WAPWMLContext{}, ClassID: text("0"),
				CSS: &WAPCSSBuffer{Text: text("")}, GlobalTop: text(""), GlobalDown: text(""),
				InOpen: text("1"), VersionValues: versions}
			stop := errors.New("terminal redirect")
			views := 0
			var target legacy.Text
			steps := p.Completion.Tail
			models := defaultsModelSteps()
			steps.UserText, steps.UserNumber = models.UserText, models.UserNumber
			steps.ClassParent = func(model any) (int64, error) { return model.(*WAPClassModel).ParentID, nil }
			steps.URL = func() (legacy.Text, error) { return text("wapindex.aspx"), nil }
			steps.Request = func() (*WAPLoadTailRequest, error) {
				return &WAPLoadTailRequest{Cookies: func() (*WAPLoadTailCookies, error) {
					return &WAPLoadTailCookies{Get: func(legacy.Text) (*WAPLoadTailCookie, error) { return nil, nil }}, nil
				}}, nil
			}
			steps.KillNone = func() (legacy.Text, error) { return text("0"), nil }
			steps.ClassCount = func() error {
				if recovery {
					return errors.New("maintenance exception")
				}
				return nil
			}
			steps.Now = func() (time.Time, error) { return time.Date(2026, 10, 30, 10, 1, 0, 0, legacy.Shanghai()), nil }
			steps.Config = func(legacy.Text) (legacy.Text, error) { return text("ke\u00adlin"), nil }
			steps.ExceptionText = func(error) (legacy.Text, error) { return text("error kelin"), nil }
			steps.CheckView = func() error { views++; return nil }
			steps.RequestValue = func(legacy.Text) (legacy.Text, error) { return text(""), nil }
			steps.Session = func() (*WAPLoadTailSession, error) {
				return &WAPLoadTailSession{Get: func(legacy.Text) (*WAPLoadTailObject, error) {
					return &WAPLoadTailObject{ToString: func() (legacy.Text, error) { return text("\u00adhttp://site.test/"), nil }}, nil
				}}, nil
			}
			steps.Response = func() (*WAPIndexRedirect, error) {
				return &WAPIndexRedirect{Redirect: func(value legacy.Text) error { target = value; return stop }}, nil
			}
			err := LoadWAPLiveTail(s, steps)
			if recovery {
				if !errors.Is(err, ErrWAPLoadTailPending) || views != 0 || target != nil {
					t.Fatal("real culture recovery must stay pending before permissions; no substitute MySQL SQL", err)
				}
			} else if !errors.Is(err, stop) || views != 1 || !reflect.DeepEqual(target, text("\u00adhttp://site.test/")) || s.WML.Site != site || s.WML.User != user || s.WML.Class != s.Class {
				t.Fatal("real Tail prefix changed redirect or full context identity", err)
			}
		})
	}
}
