package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type siteDefaultRenderNewEvent struct {
	Stage  string        `json:"stage"`
	Values []legacy.Text `json:"values"`
}

type siteDefaultRenderNewCase struct {
	Name      string                      `json:"name"`
	Input     map[string]legacy.Text      `json:"input"`
	Coin      legacy.Text                 `json:"coin"`
	NullSite  bool                        `json:"null_site"`
	Output    legacy.Text                 `json:"output"`
	Events    []siteDefaultRenderNewEvent `json:"events"`
	Exception string                      `json:"exception"`
	Ended     bool                        `json:"ended"`
}

func siteDefaultRenderNewCases(t *testing.T) []siteDefaultRenderNewCase {
	t.Helper()
	path := os.Getenv("KELIN_SITE_DEFAULT_TEMPLATE_CASES")
	if path == "" {
		t.Fatal("requires the first saved original-template fixture, not a replay")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "37ACDB9AD3A39EF87519A150D2B7D2808BA7D6F758B0491F3E1A4FB82C387737" {
		t.Fatal("new original-template fixture bytes changed")
	}
	var data struct {
		Cases []siteDefaultRenderNewCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil || len(data.Cases) != 33 {
		t.Fatalf("fixture accounting: %d / %v", len(data.Cases), err)
	}
	return data.Cases
}

type siteDefaultRenderNewFixture struct {
	s      *auth.WAPSiteSetDefaultState
	p      WAPSiteSetDefaultRenderSteps
	out    legacy.Text
	events []siteDefaultRenderNewEvent
}

func newSiteDefaultRenderNewFixture(t *testing.T, c siteDefaultRenderNewCase) *siteDefaultRenderNewFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := auth.NewWAPSiteSetDefaultState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Ver, s.HTTPStart, s.SiteID, s.SID, s.R = c.Input["ver"], c.Input["http_start"], c.Input["siteid"], c.Input["sid"], c.Input["r"]
	s.INFO, s.ERROR, s.IsCheckInfo, s.OpenRedirect = c.Input["INFO"], c.Input["ERROR"], c.Input["ischeckinfo"], c.Input["KL_Open_Redirect"]
	for i := range s.Params {
		s.Params[i] = slices.Clone(c.Input["par"+strconv.Itoa(i)])
	}
	s.Site = &struct{}{}
	if c.NullSite {
		s.Site = nil
	}
	f := &siteDefaultRenderNewFixture{s: s, out: x("response-prefix:"), events: []siteDefaultRenderNewEvent{}}
	event := func(stage string, values ...legacy.Text) {
		copyValues := make([]legacy.Text, len(values))
		for i, v := range values {
			copyValues[i] = slices.Clone(v)
		}
		f.events = append(f.events, siteDefaultRenderNewEvent{stage, copyValues})
	}
	wml := func(w *auth.WAPWMLContext) legacy.Text {
		if w == nil {
			return nil
		}
		return x("wml")
	}
	f.p = WAPSiteSetDefaultRenderSteps{
		WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{
			WAPBookLockRenderSteps: WAPBookLockRenderSteps{
				GetLang: func(v legacy.Text) (legacy.Text, error) {
					event("lang", v)
					return bookReplyRenderConcat(x("L["), v, x("]")), nil
				},
				Top: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					event("top", v, wml(w))
					return bookReplyRenderConcat(x("TOP["), v, x("]")), nil
				},
				Down: func(w *auth.WAPWMLContext) (legacy.Text, error) { event("down", wml(w)); return x("DOWN"), nil },
				Response: func() (func(legacy.Text) error, error) {
					event("response")
					return func(v legacy.Text) error { event("write", v); f.out = append(f.out, v...); return nil }, nil
				},
			},
			VS: func(w *auth.WAPWMLContext) (legacy.Text, error) { event("vs", wml(w)); return x("VS"), nil },
		},
		UserText: func(model any, property string) (legacy.Text, error) {
			if model == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			if model != s.Site || property != "sitemoneyname" {
				t.Fatal("site getter target/property changed")
			}
			event("site-text", x(property), c.Coin)
			return c.Coin, nil
		},
	}
	return f
}

func TestWAPSiteSetDefaultRenderNewOriginal33(t *testing.T) {
	for _, c := range siteDefaultRenderNewCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			f := newSiteDefaultRenderNewFixture(t, c)
			ended, err := RenderWAPSiteSetDefault(f.s, f.p)
			kind := ""
			if err != nil {
				var typed *WAPPersonalRenderError
				if !errors.As(err, &typed) {
					t.Fatal(err)
				}
				kind = typed.Kind
			}
			if ended != c.Ended || kind != c.Exception || !slices.Equal(f.out, c.Output) || !reflect.DeepEqual(f.events, c.Events) {
				t.Fatalf("original complete template differs: ended=%t kind=%q bytes=%t events=%t", ended, kind, slices.Equal(f.out, c.Output), reflect.DeepEqual(f.events, c.Events))
			}
		})
	}
}

func TestWAPSiteSetDefaultRenderNewOriginalFormsNoCSSOverrides(t *testing.T) {
	for _, c := range siteDefaultRenderNewCases(t) {
		if c.NullSite || c.Input["ver"] == nil {
			continue
		}
		f := newSiteDefaultRenderNewFixture(t, c)
		if _, err := RenderWAPSiteSetDefault(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		body := f.out.String()
		if strings.Contains(body, "<style") || strings.Contains(body, "style=") || strings.Contains(body, "width:100%") || strings.Contains(body, "type=\"password\"") {
			t.Fatal("site-default form gained CSS overrides or a new password control")
		}
		for i := 0; i < 33; i++ {
			name := "par" + strconv.Itoa(i)
			if c.Input["ver"].String() == "1" {
				if !strings.Contains(body, "name=\""+name+"R4\"") || !strings.Contains(body, "<postfield name=\""+name+"\" value=\"$("+name+"R4)\"/>") {
					t.Fatalf("WML original field %s absent", name)
				}
			} else if !regexp.MustCompile(`name="` + name + `"`).MatchString(body) {
				t.Fatalf("HTML original field %s absent", name)
			}
		}
		if !strings.Contains(body, "admin/SiteSetDefault.aspx") || !strings.Contains(body, "admin/basesitemodifywml.aspx?siteid=1000&amp;sid=") || !strings.HasSuffix(body, "DOWN\r\n\r\n\r\n") {
			t.Fatal("original transport/back link/trailing literal changed")
		}
	}
}

func TestWAPSiteSetDefaultRenderNewWriteFailurePreservesPrefix(t *testing.T) {
	c := siteDefaultRenderNewCases(t)[0]
	f := newSiteDefaultRenderNewFixture(t, c)
	probe := errors.New("write failed")
	response := f.p.Response
	writes := 0
	f.p.Response = func() (func(legacy.Text) error, error) {
		write, err := response()
		return func(v legacy.Text) error {
			writes++
			if writes == 7 {
				return probe
			}
			return write(v)
		}, err
	}
	ended, err := RenderWAPSiteSetDefault(f.s, f.p)
	if ended || err != probe || writes != 7 || !strings.HasPrefix(f.out.String(), "response-prefix:TOP[") || strings.Contains(f.out.String(), "DOWN") {
		t.Fatal("write error must retain prior output and stop later expressions", err)
	}
	for _, e := range f.events {
		if e.Stage == "site-text" || e.Stage == "down" || e.Stage == "vs" {
			t.Fatal("late getter/helper executed after writer failure")
		}
	}
}

func TestWAPSiteSetDefaultRenderNewDependencyBoundaries(t *testing.T) {
	c := siteDefaultRenderNewCases(t)[0]
	for _, remove := range []func(*WAPSiteSetDefaultRenderSteps){
		func(p *WAPSiteSetDefaultRenderSteps) { p.Top = nil },
		func(p *WAPSiteSetDefaultRenderSteps) { p.UserText = nil },
		func(p *WAPSiteSetDefaultRenderSteps) { p.VS = nil },
		func(p *WAPSiteSetDefaultRenderSteps) { p.Down = nil },
	} {
		f := newSiteDefaultRenderNewFixture(t, c)
		remove(&f.p)
		if ended, err := RenderWAPSiteSetDefault(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPSiteSetDefaultPending) {
			t.Fatal("missing dependency must remain explicit", err)
		}
	}
	f := newSiteDefaultRenderNewFixture(t, c)
	if _, err := RenderWAPSiteSetDefault(nil, f.p); err == nil {
		t.Fatal("nil page accepted")
	}
}
