package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func populatedWAPClass(t *testing.T) *WAPClassModel {
	t.Helper()
	m := NewWAPClassModel()
	v, typ := reflect.ValueOf(m).Elem(), reflect.TypeOf(*m)
	for i := 0; i < v.NumField(); i++ {
		switch v.Field(i).Interface().(type) {
		case int64:
			v.Field(i).SetInt(42)
		case legacy.Text:
			v.Field(i).Set(reflect.ValueOf(legacy.TextFromString("old-" + typ.Field(i).Tag.Get("legacy"))))
		case time.Time:
			v.Field(i).Set(reflect.ValueOf(time.Date(2024, 2, 29, 12, 34, 56, 0, legacy.Shanghai())))
		default:
			t.Fatal("unmapped class property")
		}
	}
	return m
}

func wapClassValues(t *testing.T, m *WAPClassModel) map[string]*string {
	t.Helper()
	if m == nil {
		return nil
	}
	result := make(map[string]*string)
	v, typ := reflect.ValueOf(*m), reflect.TypeOf(*m)
	if v.NumField() != 30 {
		t.Fatal("original full class model property count changed")
	}
	for i := 0; i < v.NumField(); i++ {
		var value *string
		var text string
		switch f := v.Field(i).Interface().(type) {
		case int64:
			text = strconv.FormatInt(f, 10)
			value = &text
		case legacy.Text:
			if f != nil {
				text = f.String()
				value = &text
			}
		case time.Time:
			text = f.Format("2006-01-02T15:04:05.0000000")
			value = &text
		default:
			t.Fatal("unmapped class property")
		}
		result[typ.Field(i).Tag.Get("legacy")] = value
	}
	return result
}

func TestOriginalWAPClassContext(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_class_context.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			ClassID, SID, Failure string
			Path                  *string
			Profile, Initial      int
			TipReturns            bool `json:"tip_returns"`
			SiteNull              bool `json:"site_null"`
			Result                map[string]*string
			SameInitial           bool   `json:"same_initial"`
			SameLookup            bool   `json:"same_lookup"`
			ClassIDAfter          string `json:"classid_after"`
			Exception             *string
			Events                []string
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 254 {
		t.Fatal("original class context evidence incomplete", err)
	}
	probeError := errors.New("probe boundary failure")
	for i, c := range oracle.Cases {
		initial := NewWAPClassModel()
		if c.Initial == 1 {
			initial = populatedWAPClass(t)
		} else if c.Initial == 2 {
			initial = nil
		}
		var lookup *WAPClassModel
		if c.Profile == 1 {
			lookup = populatedWAPClass(t)
		}
		s := WAPClassPageState{Model: initial, SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString(c.ClassID), SID1: legacy.TextFromString("token"), SID2: legacy.TextFromString("-5-0-0-0-390")}
		if !c.SiteNull {
			s.Site = &WAPClassSite{Name: legacy.TextFromString("site-home"), Position: legacy.TextFromString("right"), SiteImg: legacy.TextFromString("site.gif"), UpTip: legacy.TextFromString("top"), DownTip: legacy.TextFromString("down"), RowRemark: legacy.TextFromString("row"), ListFlag: 2}
		}
		events := []string{}
		event := func(value string) error {
			events = append(events, value)
			if c.Failure == strings.SplitN(value, ":", 2)[0] {
				return probeError
			}
			return nil
		}
		err := ApplyWAPClassPage(&s, WAPClassPageSteps{
			Lookup: func(site, column legacy.Text) (*WAPClassModel, error) {
				if err := event("lookup:" + site.String() + ":" + column.String()); err != nil {
					return nil, err
				}
				return lookup, nil
			},
			Request: func() error { return event("request") },
			PathInfo: func() (legacy.Text, error) {
				if err := event("path:Path_Info"); err != nil {
					return nil, err
				}
				if c.Path == nil {
					return nil, nil
				}
				return legacy.TextFromString(*c.Path), nil
			},
			IndexOf: func(path, value legacy.Text) (int, error) {
				// These are the four fixed oracle paths, not a general culture search.
				return strings.Index(path.String(), value.String()), nil
			},
			ShowTip: func(message, url legacy.Text) error {
				if err := event("tip:" + message.String() + ":" + url.String()); err != nil {
					return err
				}
				if !c.TipReturns {
					return probeError
				}
				return nil
			},
		})
		var exception *string
		if err != nil {
			name := "System.InvalidOperationException"
			if errors.Is(err, ErrWAPClassContextNull) {
				name = "System.NullReferenceException"
			} else if !errors.Is(err, probeError) {
				t.Fatal("unexpected class context error", err)
			}
			exception = &name
		}
		if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || s.ClassID.String() != c.ClassIDAfter || s.SID.String() != c.SID || (s.Model == initial) != c.SameInitial || (s.Model == lookup) != c.SameLookup {
			t.Fatalf("class context state %d sequence/identity differs: %+v, events=%v, err=%v", i, s, events, err)
		}
		if got := wapClassValues(t, s.Model); !reflect.DeepEqual(got, c.Result) {
			t.Fatalf("class context state %d model differs\ngot %#v\nwant %#v", i, got, c.Result)
		}
	}
}

func TestWAPClassContextStopsAtCultureBoundary(t *testing.T) {
	pending := errors.New("culture search pending")
	s := WAPClassPageState{Model: NewWAPClassModel(), ClassID: legacy.TextFromString("7")}
	err := ApplyWAPClassPage(&s, WAPClassPageSteps{
		Lookup:   func(legacy.Text, legacy.Text) (*WAPClassModel, error) { return nil, nil },
		Request:  func() error { return nil },
		PathInfo: func() (legacy.Text, error) { return legacy.TextFromString("/ri\u00adzhi/view.aspx"), nil },
		IndexOf:  func(legacy.Text, legacy.Text) (int, error) { return 0, pending },
		ShowTip:  func(legacy.Text, legacy.Text) error { t.Fatal("tip after unresolved search"); return nil },
	})
	if !errors.Is(err, pending) || s.Model != nil || s.ClassID.String() != "7" {
		t.Fatal("unverified path was silently converted to root", s, err)
	}
}
