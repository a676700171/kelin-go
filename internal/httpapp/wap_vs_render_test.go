package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapVSRenderCase struct {
	wapCodeRenderCase
	Fields        map[string]legacy.Text
	VSProfile     int `json:"vs_profile"`
	FailAt        int `json:"fail_at"`
	Events        []string
	Before, After map[string]json.RawMessage
}

type wapVSModelFailure struct{}

func (*wapVSModelFailure) Error() string   { return "controlled VS model failure" }
func (*wapVSModelFailure) CLRType() string { return "System.InvalidOperationException" }

func loadWAPVSRenderCases(t *testing.T) []wapVSRenderCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_vs_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "9135843079DC9F9D788440481772144D9AC5DD49E56610EE928901EE9A0D3778" {
		t.Fatal("original full GetVS renderer evidence changed", err)
	}
	var fixture struct {
		Assembly string `json:"assembly_sha256"`
		UBB      string `json:"ubb_sha256"`
		Failures int    `json:"failure_cases"`
		Cases    []wapVSRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 2934 || fixture.Failures != 489 ||
		fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("incomplete original GetVS composition", err)
	}
	return fixture.Cases
}

func setWAPVSRenderField(t *testing.T, w *auth.WAPWMLContext, name string, text legacy.Text) {
	t.Helper()
	value := reflect.ValueOf(w).Elem()
	for n := 0; n < value.NumField(); n++ {
		if value.Type().Field(n).Tag.Get("legacy") == name && value.Field(n).Type() == reflect.TypeOf(legacy.Text{}) {
			value.Field(n).Set(reflect.ValueOf(text))
			return
		}
	}
	t.Fatal("unexpected original GetVS input field", name)
}

func snapshotWAPVSRender(t *testing.T, w *auth.WAPWMLContext, refs map[any]string) map[string]json.RawMessage {
	t.Helper()
	value := reflect.ValueOf(w).Elem()
	if value.NumField() != 36 {
		t.Fatal("GetVS composition requires all 36 canonical WML fields")
	}
	fields := map[string]json.RawMessage{}
	for n := 0; n < value.NumField(); n++ {
		name := value.Type().Field(n).Tag.Get("legacy")
		field := value.Field(n).Interface()
		if value.Field(n).Kind() == reflect.Interface && field != nil {
			identity, ok := refs[field]
			if !ok {
				t.Fatal("GetVS replaced an original shared model reference", name)
			}
			field = identity
		}
		raw, err := json.Marshal(field)
		if err != nil {
			t.Fatal(err)
		}
		fields[name] = raw
	}
	return fields
}

func observeWAPVSRender(t *testing.T, f LegacyFlow, c wapVSRenderCase, instrument bool) wapRenderObserved {
	t.Helper()
	refs := map[any]string{}
	events := []string{}
	var w *auth.WAPWMLContext
	initialize := func(input *auth.WAPWMLContext) {
		w = input
		for name, value := range c.Fields {
			setWAPVSRenderField(t, w, name, value)
		}
		for _, pair := range []struct {
			value any
			name  string
		}{{w.Site, "owner"}, {w.User, "owner"}, {w.Class, "class"}} {
			if pair.value != nil {
				refs[pair.value] = pair.name
			}
		}
		if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.Before) {
			t.Fatal("complete original WML input differs", c.Method, c.Fields)
		}
	}
	mutated := false
	failure := &wapVSModelFailure{}
	observe := func(kind, name string) error {
		events = append(events, kind+":"+name)
		if len(events) == c.FailAt {
			return failure
		}
		if !mutated && ((c.VSProfile == 1 && kind == "set") || (c.VSProfile == 2 && name == "strUrl") ||
			(c.VSProfile == 3 && name == "managerlvl") || (c.VSProfile == 4 && kind == "get" && name == "showlink")) {
			mutated = true
			text := legacy.TextFromString
			switch c.VSProfile {
			case 1:
				w.Ver, w.URL, w.SID = text("3"), text("changed?x=1&y=2"), text("changed SID")
			case 2:
				w.URL = text("changed?x=1&y=2")
			case 3:
				w.ManagerLevel, w.SID = text("02"), text("changed<&")
			case 4:
				w.ShowLink = text("4")
			}
		}
		return nil
	}
	configure := func(p *auth.WAPRenderSteps) {
		if instrument {
			// Control only the existing model observer boundaries. The helper,
			// surrounding orchestration, culture and output conversion stay real.
			p.Extend.VS = func(input *auth.WAPWMLContext) (legacy.Text, error) {
				return auth.GetWAPVS(input, auth.WAPVSSteps{IndexOf: p.Extend.IndexOf,
					ObserveRead: func(name string, value legacy.Text) error { return observe("get", name) },
					ObserveSet:  func(name string, value legacy.Text) error { return observe("set", name) }})
			}
		}
	}
	got, after := observeWMLRenderCase(t, f, c.wapCodeRenderCase, initialize, configure)
	if errors.Is(got.Err, auth.ErrWAPCultureValueNull) {
		got.Err = &wapVSArgumentNull{got.Err}
	}
	checkRenderCase(t, c.wapCodeRenderCase, got)
	if !reflect.DeepEqual(snapshotWAPVSRender(t, after, refs), c.After) || (instrument && !reflect.DeepEqual(events, c.Events)) {
		t.Fatalf("GetVS %s/ver=%v/fields=%v changed complete WML or read/write trace: events=%v/%v", c.Method, c.Ver, c.Fields, events, c.Events)
	}
	if c.FailAt != 0 && (!errors.Is(got.Err, failure) || len(events) != c.FailAt || got.Text != nil) {
		t.Fatal("original reached getter/setter failure was swallowed, retried or became partial output")
	}
	return got
}

type wapVSArgumentNull struct{ error }

func (*wapVSArgumentNull) CLRType() string { return "System.ArgumentNullException" }
func (e *wapVSArgumentNull) Unwrap() error { return e.error }

func TestWAPVSRenderOriginalCompositionAndModelBoundaries(t *testing.T) {
	f := runtimeWAPRender(t)
	failures, mutations := 0, 0
	for n, c := range loadWAPVSRenderCases(t) {
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPVSRender(t, f, c, true) })
		if c.FailAt != 0 {
			failures++
		}
		if c.VSProfile != 0 {
			mutations++
		}
	}
	if failures != 489 || mutations != 36 {
		t.Fatal("original composition model-boundary scope was narrowed", failures, mutations)
	}
	t.Log("2934 complete original GetVS compositions, 489 reachable model failures and 36 mutation cases matched all 36 WML fields, traces, output/errors and pipeline metadata; no HTTP or permission proof")
}

func TestWAPVSRenderBoundCompletePipeline(t *testing.T) {
	f := runtimeWAPRender(t)
	normal := 0
	for n, c := range loadWAPVSRenderCases(t) {
		if c.FailAt != 0 || c.VSProfile != 0 {
			continue
		}
		t.Run(fmt.Sprint(n), func(t *testing.T) { observeWAPVSRender(t, f, c, false) })
		normal++
	}
	if normal != 2409 {
		t.Fatal("actual production GetVS combinations were narrowed", normal)
	}
	t.Log("2409 original complete combinations reached the unmodified production Extend.VS binding; no model observer replacement, no HTTP/permissions claim")
}

func TestWAPVSRenderBeforeFieldInitDirectBinding(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("testdata/csharp_wap_vs_cold.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "4A67F59FD16862BE0F9BE141AF8F884A24BC4DB958539CC754ABCA05CFE2E074" {
		t.Fatal("original cold GetVS evidence changed", err)
	}
	var c struct {
		Assembly      string `json:"assembly_sha256"`
		CLR           string `json:"clr_sha256"`
		First, Second legacy.Text
		FirstInit     []string                   `json:"first_initialization"`
		FieldInit     []string                   `json:"after_field_initialization"`
		FinalInit     []string                   `json:"final_initialization"`
		FirstModel    map[string]json.RawMessage `json:"first_model"`
		SecondModel   map[string]json.RawMessage `json:"second_model"`
	}
	if err := json.Unmarshal(raw, &c); err != nil || c.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		c.CLR != "CBBA0B14D43901FF3D92CC44EFE6A79149BFCAA3006C08CA05E186B2A75B54B5" || len(c.FirstInit) != 0 || len(c.FieldInit) != 9 {
		t.Fatal("incomplete fresh direct GetVS initialization proof", err)
	}
	events := []string{}
	f.WAPCache = &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection:"+name.String())
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "initial-clock")
			return time.Date(2000, 1, 2, 3, 4, 5, 123000000, legacy.Shanghai()), nil
		},
	}
	f.Now = func() time.Time { t.Fatal("GetVS unexpectedly read the business clock"); return time.Time{} }
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{ShowLink: text(""), Ver: text("1"), Lang: text("0"), ManagerLevel: text("00"),
		URL: text("wapindex.aspx?siteid=1000&classid=7"), HTTPStart: text("http://site.test/"), SID: text("token"), SID1: text("sid1"), CS: text("cs"), MyUA: text("ua"), Width: text("240"), SiteID: text("1000")}
	p := f.wapRendering(context.Background())
	got, err := p.Extend.VS(w)
	if err != nil || !reflect.DeepEqual(got, c.First) || !reflect.DeepEqual(events, c.FirstInit) || !reflect.DeepEqual(snapshotWAPVSRender(t, w, nil), c.FirstModel) {
		t.Fatal("direct field-free GetVS forced initialization or changed the original result/model", err, events)
	}
	if _, err := f.WAPCache.InstanceName(); err != nil || !reflect.DeepEqual(events, c.FieldInit) {
		t.Fatal("subsequent static field access changed initialization order", err, events)
	}
	got, err = p.Extend.VS(w)
	if err != nil || !reflect.DeepEqual(got, c.Second) || !reflect.DeepEqual(events, c.FinalInit) || !reflect.DeepEqual(snapshotWAPVSRender(t, w, nil), c.SecondModel) {
		t.Fatal("warm direct GetVS repeated initialization or lost ShowLink mutation", err, events)
	}
}

func TestWAPVSRenderRetainsPendingPermissionAndLaterHelper(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	w := &auth.WAPWMLContext{ShowLink: text(""), ManagerLevel: text("00"), Ver: text("4"), Lang: text("0"), DefaultLang: text("0"), CSS: text(""), URL: text("wapindex.aspx?siteid=1000"), HTTPStart: text("http://site.test/"), SiteID: text("1000"), SID: text("token")}
	steps := f.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	got, err := steps.Page.Convert(text("[vs][nv]"), w)
	if got != nil || !errors.Is(err, auth.ErrWAPExtendPending) || !strings.Contains(err.Error(), "GetNavigation") || w.ShowLink.String() != "1" {
		t.Fatal("later missing Navigation was hidden or completed GetVS mutation rolled back", got, err, w.ShowLink)
	}
	if steps.Page.Visit != nil || steps.Page.Charge != nil || steps.Completion.Tail.CheckView != nil {
		t.Fatal("GetVS link rendering fabricated browser authorization, visits or charging")
	}
}
