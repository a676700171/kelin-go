package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPNavigationBoundedParentsAndRoot(t *testing.T) {
	text := legacy.TextFromString
	for _, column := range []legacy.Text{text(""), text("0")} {
		w := &WAPWMLContext{ClassID: column}
		got, err := GetWAPNavigation(w, WAPNavigationSteps{})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("root = %#v, %v", got, err)
		}
	}
	w := &WAPWMLContext{Ver: text("0"), ClassID: text("8"), SiteID: text("42"), HTTPStart: text("../"), SID: text("S<&"), Lang: text("2")}
	c := &WAPClassModel{ClassID: -8, ParentID: 8, Name: text("N<&"), TypePath: text("P<&")}
	calls := 0
	got, err := GetWAPNavigation(w, WAPNavigationSteps{Lookup: func(site, column legacy.Text) (*WAPClassModel, error) { calls++; return c, nil }})
	if err != nil || calls != 5 {
		t.Fatalf("cycle calls=%d err=%v", calls, err)
	}
	if strings.Count(got.String(), "classid=-8") != 5 || !strings.Contains(got.String(), "</a>&gt;&gt;local") || !strings.HasPrefix(got.String(), "<a href=\"../admin/wapindexedit.aspx?siteid=42&amp;classid=0&amp;sid=S<&\">Index</a>") {
		t.Fatalf("bounded original output = %q", got.String())
	}
	w.ClassID = nil
	got, err = GetWAPNavigation(w, WAPNavigationSteps{Lookup: func(site, column legacy.Text) (*WAPClassModel, error) {
		if column != nil {
			t.Fatal("null was collapsed to root")
		}
		return nil, nil
	}})
	if err != nil || !strings.HasSuffix(got.String(), "Index</a><br/>") {
		t.Fatalf("missing column = %q, %v", got.String(), err)
	}
}

func TestWAPLangFallbackAndUTF16(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct{ title, lang, want legacy.Text }{
		{text("a|b|c"), text("0"), text("a")}, {text("a|b|c"), text("3"), text("c")},
		{text("a|b"), text("2"), text("a")}, {text("a||"), nil, text("")},
		{legacy.Text{0xd800, '|', 0xdc00, '|', 0}, text("1"), legacy.Text{0xdc00}},
		{text("a|b|c|d"), text("2147483648"), text("c")}, {text("a|b|c"), text(" +2\x00"), text("c")},
	} {
		got, err := GetWAPLang(tc.title, tc.lang)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("GetLang(%#v,%#v)=%#v,%v want %#v", tc.title, tc.lang, got, err, tc.want)
		}
	}
	if _, err := GetWAPLang(nil, text("0")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("null title: %v", err)
	}
}

func TestWAPClassInfoNamedConstructorBeforeParse(t *testing.T) {
	text := legacy.TextFromString
	for _, site := range []legacy.Text{nil, text("bad"), text("9223372036854775808")} {
		var stages []string
		_, err := GetWAPClassInfo(site, text("7"), WAPClassInfoSteps{
			InstanceName: func() (legacy.Text, error) { stages = append(stages, "instance"); return text("owner"), nil },
			NewDAL: func(instance legacy.Text) (any, error) {
				stages = append(stages, "constructor")
				if instance.String() != "owner" {
					t.Fatal("owner changed")
				}
				return &struct{}{}, nil
			},
			ObserveParse: func(name string, n int64) error { stages = append(stages, name); return nil },
		})
		if err == nil || !reflect.DeepEqual(stages, []string{"instance", "constructor"}) {
			t.Fatalf("parse order: %v, %v", stages, err)
		}
	}
	stop := errors.New("named connection failed")
	_, err := GetWAPClassInfo(nil, nil, WAPClassInfoSteps{InstanceName: func() (legacy.Text, error) { return text("owner"), nil }, NewDAL: func(legacy.Text) (any, error) { return nil, stop }})
	if !errors.Is(err, stop) {
		t.Fatalf("constructor failure masked: %v", err)
	}
}

// Set only after a real original replay and an independently checked hash.
// No fixture or generated expectation is invented by this test source.
const wapNavigationFixtureSHA256 = "A993B5F730AF2183E165145244DFE39AB96CC8BC6638D0EED1D181286F940240"

type wapNavigationEvent struct {
	Stage string            `json:"stage"`
	Owner int               `json:"owner"`
	Args  []json.RawMessage `json:"args"`
}
type wapNavigationModelVector struct {
	ID      int         `json:"id"`
	ClassID string      `json:"classid"`
	ChildID string      `json:"childid"`
	Name    legacy.Text `json:"classname"`
	Path    legacy.Text `json:"typePath"`
}
type wapNavigationVector struct {
	Name        string                     `json:"name"`
	Fields      map[string]legacy.Text     `json:"fields"`
	Models      []wapNavigationModelVector `json:"models"`
	Depth       int                        `json:"depth"`
	Cycle       bool                       `json:"cycle"`
	Profile     int                        `json:"profile"`
	FailAt      int                        `json:"fail_at"`
	NullWML     bool                       `json:"null_wml"`
	Result      legacy.Text                `json:"result"`
	Exception   string                     `json:"exception"`
	Events      []wapNavigationEvent       `json:"events"`
	AfterFields map[string]legacy.Text     `json:"after_fields"`
	AfterModels []wapNavigationModelVector `json:"after_models"`
}
type wapLanguageVector struct {
	Title, Lang, Result legacy.Text
	Exception           string
}

func TestWAPNavigationOriginalLeaves(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_navigation.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if strings.ToUpper(hex.EncodeToString(sum[:])) != wapNavigationFixtureSHA256 {
		t.Fatal("original navigation fixture hash changed")
	}
	var fixture struct {
		Source        string                `json:"source_sha256"`
		WML           string                `json:"wml_sha256"`
		NavigationIL  int                   `json:"navigation_il"`
		LangIL        int                   `json:"lang_il"`
		LookupIL      int                   `json:"lookup_il"`
		ConstructorIL int                   `json:"constructor_il"`
		Navigation    []wapNavigationVector `json:"navigation"`
		Language      []wapLanguageVector   `json:"language"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Source != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.WML != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" ||
		fixture.NavigationIL != 651 || fixture.LangIL != 60 || fixture.LookupIL != 19 || fixture.ConstructorIL != 20 || len(fixture.Navigation) < 500 || len(fixture.Language) != 135 {
		t.Fatal("original fixture shape changed")
	}
	for n, v := range fixture.Language {
		got, err := GetWAPLang(v.Title, v.Lang)
		kind := ""
		if errors.Is(err, legacy.ErrCLRNullString) {
			kind = "System.NullReferenceException"
		} else if err != nil {
			t.Fatal(err)
		}
		if kind != v.Exception || !reflect.DeepEqual(got, v.Result) {
			t.Fatalf("language %d: %#v,%v want %#v,%s", n, got, err, v.Result, v.Exception)
		}
	}
	for _, v := range fixture.Navigation {
		t.Run(v.Name, func(t *testing.T) { replayWAPNavigationVector(t, v) })
	}
}

func replayWAPNavigationVector(t *testing.T, v wapNavigationVector) {
	t.Helper()
	clone := func(value legacy.Text) legacy.Text {
		if value == nil {
			return nil
		}
		return append(legacy.Text{}, value...)
	}
	w := &WAPWMLContext{Ver: clone(v.Fields["ver"]), ClassID: clone(v.Fields["classid"]), SiteID: clone(v.Fields["siteid"]), HTTPStart: clone(v.Fields["http_start"]), SID: clone(v.Fields["sid"]), Lang: clone(v.Fields["lang"])}
	models := make([]*WAPClassModel, len(v.Models))
	for i, m := range v.Models {
		id, err := strconv.ParseInt(m.ClassID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		parent, err := strconv.ParseInt(m.ChildID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		models[i] = &WAPClassModel{ClassID: id, ParentID: parent, Name: clone(m.Name), TypePath: clone(m.Path)}
	}
	owner := func(reference any) int {
		if reference == w {
			return 0
		}
		for i, m := range models {
			if reference == m {
				return i + 1
			}
		}
		return -1
	}
	stop := errors.New("controlled navigation boundary failure")
	events := make([]wapNavigationEvent, 0)
	record := func(stage string, identity int, args ...any) error {
		e := wapNavigationEvent{Stage: stage, Owner: identity, Args: make([]json.RawMessage, len(args))}
		for i, value := range args {
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			e.Args[i] = raw
		}
		events = append(events, e)
		if len(events) == v.FailAt {
			return stop
		}
		return nil
	}
	lookups, mutated := 0, false
	dal := &struct{}{}
	steps := WAPNavigationSteps{ObserveRead: func(reference any, name string, value any) error {
		arg := value
		if number, ok := value.(int64); ok {
			arg = strconv.FormatInt(number, 10)
		}
		if err := record("get:"+name, owner(reference), arg); err != nil {
			return err
		}
		if !mutated && v.Profile == 1 && reference == w && name == "classid" {
			mutated = true
			w.ClassID = legacy.TextFromString("0")
		} else if !mutated && v.Profile == 2 && name == "typePath" {
			mutated = true
			models[0].TypePath = legacy.Text{'c', 'h', 'a', 'n', 'g', 'e', 'd', '<', '&', 0xd800}
			w.SID = legacy.TextFromString("changed<&")
		} else if !mutated && v.Profile == 3 && name == "lang" {
			mutated = true
			w.Lang = legacy.TextFromString("2")
			w.SiteID = legacy.TextFromString("-9")
		} else if !mutated && v.Profile == 4 && reference != w && name == "classid" {
			mutated = true
			models[0].ClassID = -77
			models[0].ParentID = -9223372036854775808
		}
		return nil
	}}
	steps.Lookup = func(site, column legacy.Text) (*WAPClassModel, error) {
		if err := record("lookup", -1, site, column); err != nil {
			return nil, err
		}
		got, err := GetWAPClassInfo(site, column, WAPClassInfoSteps{
			InstanceName: func() (legacy.Text, error) {
				value := legacy.TextFromString("fixture-owner")
				return value, record("instance", -1, value)
			},
			NewDAL: func(instance legacy.Text) (any, error) {
				if err := record("constructor-begin", -1, instance); err != nil {
					return nil, err
				}
				if err := record("resolve", -1, instance); err != nil {
					return nil, err
				}
				return dal, record("constructor-end", -1)
			},
			ObserveParse: func(name string, value int64) error { return record("parse:"+name, -1, strconv.FormatInt(value, 10)) },
			GetModel: func(reference any, siteID, columnID int64) (*WAPClassModel, error) {
				if reference != dal {
					t.Fatal("named DAL identity changed")
				}
				if err := record("model", -1, legacy.TextFromString("fixture-owner"), legacy.TextFromString("fixture-connection"), strconv.FormatInt(siteID, 10), strconv.FormatInt(columnID, 10)); err != nil {
					return nil, err
				}
				index := lookups
				if v.Cycle {
					index = 0
				}
				lookups++
				if index < v.Depth {
					return models[index], nil
				}
				return nil, nil
			},
		})
		if err != nil {
			return nil, err
		}
		return got, record("lookup-return", owner(got))
	}
	input := w
	if v.NullWML {
		input = nil
	}
	got, err := GetWAPNavigation(input, steps)
	kind := ""
	switch {
	case err == nil:
	case errors.Is(err, stop):
		kind = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRNullString):
		kind = "System.NullReferenceException"
	case errors.Is(err, ErrWAPClassInfoArgumentNull):
		kind = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		kind = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		kind = "System.OverflowException"
	default:
		t.Fatalf("unexpected error %v", err)
	}
	if kind != v.Exception || !reflect.DeepEqual(got, v.Result) {
		t.Fatalf("output=%#v,%v want %#v,%s", got, err, v.Result, v.Exception)
	}
	if !reflect.DeepEqual(events, v.Events) {
		actual, _ := json.Marshal(events)
		expected, _ := json.Marshal(v.Events)
		t.Fatalf("events=%s want %s", actual, expected)
	}
	after := map[string]legacy.Text{"ver": w.Ver, "classid": w.ClassID, "siteid": w.SiteID, "http_start": w.HTTPStart, "sid": w.SID, "lang": w.Lang}
	if !reflect.DeepEqual(after, v.AfterFields) {
		t.Fatalf("WML changes=%#v want %#v", after, v.AfterFields)
	}
	for i, m := range models {
		actual := wapNavigationModelVector{ID: i + 1, ClassID: strconv.FormatInt(m.ClassID, 10), ChildID: strconv.FormatInt(m.ParentID, 10), Name: m.Name, Path: m.TypePath}
		if !reflect.DeepEqual(actual, v.AfterModels[i]) {
			t.Fatalf("model %d changes=%#v want %#v", i, actual, v.AfterModels[i])
		}
	}
}
