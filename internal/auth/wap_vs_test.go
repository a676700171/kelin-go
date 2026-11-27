package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type wapVSCase struct {
	Name      string                     `json:"name"`
	Fields    map[string]legacy.Text     `json:"fields"`
	Profile   int                        `json:"profile"`
	FailAt    int                        `json:"fail_at"`
	NullWML   bool                       `json:"null_wml"`
	Result    legacy.Text                `json:"result"`
	Exception *string                    `json:"exception"`
	Events    []string                   `json:"events"`
	Changes   map[string]json.RawMessage `json:"changes"`
}

type wapVSFixture struct {
	AssemblySHA256            string                 `json:"assembly_sha256"`
	WMLSHA256                 string                 `json:"wml_sha256"`
	Instructions              int                    `json:"instructions"`
	Properties                int                    `json:"properties"`
	IsolatedCctorInstructions int                    `json:"isolated_cctor_instructions"`
	FailureCases              int                    `json:"failure_cases"`
	Baseline                  map[string]legacy.Text `json:"baseline"`
	Cases                     []wapVSCase            `json:"cases"`
}

func loadWAPVSFixture(t *testing.T) wapVSFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_vs.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1DD658C3502F9BE7E099B72A13C5A9A86B04161367DAE0BA514934A784237DA5" {
		t.Fatal("original GetVS evidence changed", err)
	}
	var fixture wapVSFixture
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 227 || len(fixture.Baseline) != 12 || fixture.FailureCases != 52 ||
		fixture.Instructions != 1440 || fixture.Properties != 36 || fixture.IsolatedCctorInstructions != 56 ||
		fixture.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		fixture.WMLSHA256 != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" {
		t.Fatal("incomplete original GetVS evidence", err)
	}
	seen := map[string]bool{}
	scopes := map[string]int{}
	for _, c := range fixture.Cases {
		if seen[c.Name] || c.Profile < 0 || c.Profile > 4 {
			t.Fatal("invalid original GetVS case", c.Name)
		}
		seen[c.Name] = true
		for _, prefix := range []string{"version-", "language-", "role-", "field-", "url-", "mutation-", "failure-", "null-wml"} {
			if strings.HasPrefix(c.Name, prefix) {
				scopes[prefix]++
			}
		}
	}
	for prefix, count := range map[string]int{"version-": 64, "language-": 18, "role-": 54, "field-": 24, "url-": 10, "mutation-": 4, "failure-": 52, "null-wml": 1} {
		if scopes[prefix] != count {
			t.Fatal("original GetVS case scope changed", prefix, scopes[prefix])
		}
	}
	return fixture
}

func newWAPVSCase(t *testing.T, fixture wapVSFixture, c wapVSCase) *WAPWMLContext {
	t.Helper()
	if c.NullWML {
		return nil
	}
	w := &WAPWMLContext{}
	value := reflect.ValueOf(w).Elem()
	for _, inputs := range []map[string]legacy.Text{fixture.Baseline, c.Fields} {
		for name, text := range inputs {
			found := false
			for n := 0; n < value.NumField(); n++ {
				if value.Type().Field(n).Tag.Get("legacy") == name {
					value.Field(n).Set(reflect.ValueOf(text))
					found = true
					break
				}
			}
			if !found {
				t.Fatal("unexpected original GetVS input property", name)
			}
		}
	}
	return w
}

func snapshotWAPVS(t *testing.T, w *WAPWMLContext) map[string]json.RawMessage {
	t.Helper()
	if w == nil {
		return nil
	}
	value := reflect.ValueOf(w).Elem()
	if value.NumField() != 36 {
		t.Fatal("GetVS requires the complete canonical WML model")
	}
	fields := map[string]json.RawMessage{}
	for n := 0; n < value.NumField(); n++ {
		raw, err := json.Marshal(value.Field(n).Interface())
		if err != nil {
			t.Fatal(err)
		}
		fields[value.Type().Field(n).Tag.Get("legacy")] = raw
	}
	return fields
}

func TestWAPVSOriginalGettersSettersAndCulture(t *testing.T) {
	fixture := loadWAPVSFixture(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit private NLS resource for original GetVS culture; no ordinal fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := NewWAPCultureSteps(engine)
	modelFailure := errors.New("controlled model failure")
	for _, c := range fixture.Cases {
		w := newWAPVSCase(t, fixture, c)
		expected := snapshotWAPVS(t, w)
		for name, raw := range c.Changes {
			if _, ok := expected[name]; !ok {
				t.Fatal("unexpected original model change", c.Name, name)
			}
			expected[name] = raw
		}
		events := []string{}
		mutated, indexCalls := false, 0
		observe := func(kind, name string) error {
			events = append(events, kind+":"+name)
			if len(events) == c.FailAt {
				return modelFailure
			}
			if !mutated && ((c.Profile == 1 && kind == "set") || (c.Profile == 2 && name == "strUrl") ||
				(c.Profile == 3 && name == "managerlvl") || (c.Profile == 4 && kind == "get" && name == "showlink")) {
				mutated = true
				switch c.Profile {
				case 1:
					w.Ver, w.URL, w.SID = legacy.TextFromString("3"), legacy.TextFromString("changed?x=1&y=2"), legacy.TextFromString("changed SID")
				case 2:
					w.URL = legacy.TextFromString("changed?x=1&y=2")
				case 3:
					w.ManagerLevel, w.SID = legacy.TextFromString("02"), legacy.TextFromString("changed<&")
				case 4:
					w.ShowLink = legacy.TextFromString("4")
				}
			}
			return nil
		}
		p := WAPVSSteps{
			IndexOf: func(source, value legacy.Text) (int, error) {
				indexCalls++
				return culture.IndexOf(source, value)
			},
			ObserveRead: func(name string, value legacy.Text) error { return observe("get", name) },
			ObserveSet:  func(name string, value legacy.Text) error { return observe("set", name) },
		}
		got, err := GetWAPVS(w, p)
		var exception *string
		if err != nil {
			name := "unclassified:" + err.Error()
			switch {
			case errors.Is(err, legacy.ErrCLRNullString):
				name = "System.NullReferenceException"
			case errors.Is(err, ErrWAPCultureValueNull):
				name = "System.ArgumentNullException"
			case errors.Is(err, modelFailure):
				name = "System.InvalidOperationException"
			}
			exception = &name
		}
		if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(snapshotWAPVS(t, w), expected) {
			t.Fatalf("original GetVS %s differs: output=%v/%v exception=%v/%v events=%v/%v", c.Name, got, c.Result, exception, c.Exception, events, c.Events)
		}
		wantedIndexCalls := 0
		for n, event := range c.Events {
			if event == "get:managerlvl" && c.FailAt != n+1 {
				wantedIndexCalls++
			}
		}
		if indexCalls != wantedIndexCalls {
			t.Fatal("GetVS culture call was skipped or preflighted", c.Name, indexCalls, wantedIndexCalls)
		}
	}
}

func TestWAPVSReachedDependenciesAndPartialMutation(t *testing.T) {
	fixture := loadWAPVSFixture(t)
	found := false
	for _, c := range fixture.Cases {
		if c.Fields["showlink"].String() == "1" && c.Fields["ver"].String() == "0" {
			found = true
			got, err := GetWAPVS(newWAPVSCase(t, fixture, c), WAPVSSteps{})
			if err != nil || !reflect.DeepEqual(got, c.Result) {
				t.Fatal("unreached culture changed the original WEB alert", got, err)
			}
			break
		}
	}
	if !found {
		t.Fatal("original WEB alert witness missing")
	}
	w := &WAPWMLContext{ShowLink: legacy.TextFromString(""), Ver: legacy.TextFromString("0")}
	if got, err := GetWAPVS(w, WAPVSSteps{}); got != nil || !errors.Is(err, legacy.ErrCLRNullString) || w.ShowLink.String() != "1" {
		t.Fatal("null URL did not precede WEB alert, or ShowLink mutation rolled back", got, err, w.ShowLink)
	}
	w.ShowLink = legacy.TextFromString("0")
	if got, err := GetWAPVS(w, WAPVSSteps{}); got != nil || !errors.Is(err, ErrWAPExtendPending) {
		t.Fatal("reached missing culture became business success", got, err)
	}
	if got, err := GetWAPVS(nil, WAPVSSteps{}); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null WML error changed", got, err)
	}
	cultureFailure := errors.New("bounded culture failure")
	if got, err := GetWAPVS(w, WAPVSSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) { return 42, cultureFailure }}); got != nil || !errors.Is(err, cultureFailure) {
		t.Fatal("culture error became administrator-link success", got, err)
	}
}

func TestWAPVSUsesNativePreferenceHTMLRoutes(t *testing.T) {
	text := legacy.TextFromString
	w := &WAPWMLContext{ShowLink: text("1"), Ver: text("3"), Lang: text("1"),
		URL: text("/bbs/book_list.html?siteid=1000&page=03"), HTTPStart: text("/"), SID: text("member-3-29-1-804-360"),
		SID1: text("member"), CS: text("29"), MyUA: text("804"), Width: text("360"), SiteID: text("1000"), ManagerLevel: text("05")}
	got, err := GetWAPVS(w, WAPVSSteps{IndexOf: func(source, value legacy.Text) (int, error) {
		return strings.Index(source.String(), value.String()), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	output := got.String()
	for _, path := range []string{"/wapstyle/skin.html?", "/wapstyle/lang.html?"} {
		if !strings.Contains(output, path) {
			t.Fatalf("native preference route %q missing: %s", path, output)
		}
	}
	if strings.Contains(output, ".aspx") || !strings.Contains(output, "backurl=/bbs/book_list.html%3Fsiteid%3D1000%26page%3D03") {
		t.Fatalf("preference link changed the native return target: %s", output)
	}
}
