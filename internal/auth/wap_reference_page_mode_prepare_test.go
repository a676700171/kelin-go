package auth

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestWAPReferencePageModePreparationSharesPMAndIncludesBeforeCSS(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPHomepageState()
	s.SiteID, s.ClassID, s.Ver, s.Width = x("1000"), x("42"), x("2"), x("0")
	s.Site, s.User, s.Class = NewWAPUserModel(), NewWAPUserModel(), NewWAPClassModel()
	s.WML = &WAPWMLContext{}
	s.VersionValues = make([]legacy.Text, 12)
	row := referencePageModeRow("1", "2", "", "bbs;", "[classname]:[include]header[/include]")
	fragment := referencePageModeRow("0", "2", "", "", "<h1>Header</h1>")
	fragment.PageName = x("header")
	rows := []*WAPReferencePageModel{row, fragment}
	mode, page := referencePageModeFixture(rows)
	var cached any
	var trace []string
	pm := WAPReferencePageModelCacheSteps{
		ApplicationGet: func(legacy.Text) (any, error) { trace = append(trace, "app-get"); return cached, nil },
		ApplicationSet: func(_ legacy.Text, v any) error { cached = v; trace = append(trace, "app-set"); return nil },
		Instance:       func() (legacy.Text, error) { return x("original"), nil },
		NewBLL:         func(legacy.Text) (any, error) { return new(int), nil },
		GetList: func(any, legacy.Text) ([]*WAPReferencePageModel, error) {
			trace = append(trace, "query")
			return rows, nil
		},
	}
	page.Models = func(site legacy.Text) ([]*WAPReferencePageModel, error) { return LoadWAPReferencePageModels(site, pm) }
	include := WAPReferenceIncludeSteps{
		IndexOf: page.Culture.IndexOf,
		ClassText: func(model any, field string) (legacy.Text, error) {
			if model != s.Class {
				t.Fatal("wrong class")
			}
			if field == "classname" {
				return x("Board"), nil
			}
			return nil, nil
		},
		ClassDate:   func(any, string) (time.Time, error) { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), nil },
		ClassNumber: func(any, string) (int64, error) { return 0, nil },
		SiteText: func(model any, _ string) (legacy.Text, error) {
			if model != s.Site {
				t.Fatal("wrong site")
			}
			return nil, nil
		},
		Lookup: func(file, ver, site legacy.Text, typeID int64) (legacy.Text, error) {
			return LookupWAPReferenceInclude(file, ver, site, typeID, WAPReferenceIncludeLookupSteps{
				CacheGet: func(legacy.Text) (any, error) { trace = append(trace, "include-get"); return nil, nil },
				Models:   page.Models,
				Now:      func() (time.Time, error) { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), nil },
				CacheInsert: func(_, value legacy.Text, expires time.Time) error {
					if value.String() != "<h1>Header</h1>" || expires.Minute() != 5 {
						t.Fatal(value, expires)
					}
					trace = append(trace, "include-set")
					return nil
				},
			})
		},
	}
	page.Include = func(source, ver, site legacy.Text, typ int64, w *WAPWMLContext) (legacy.Text, error) {
		if w != s.WML || w.User != s.User || w.Class != s.Class || w.Site != s.Site {
			t.Fatal("detached WML models")
		}
		return GetWAPReferenceInclude(source, ver, site, typ, w, include)
	}
	css := 0
	p := WAPReferencePageModePrepareSteps{
		Page: page, URL: func() (legacy.Text, error) { return x("bbs/book_view.aspx?id=568"), nil },
		LookupCSS: func(legacy.Text, legacy.Text) (*WAPCSSBuffer, error) {
			css++
			return nil, errors.New("custom head must skip CSS")
		},
	}
	if err := PrepareWAPReferencePageMode(s, mode, p); err != nil || s.VersionValues[10].String() != "Board:<h1>Header</h1>" || css != 0 {
		t.Fatal(err, s.VersionValues, css)
	}
	if !reflect.DeepEqual(trace, []string{"app-get", "query", "app-set", "include-get", "app-get", "app-get", "include-set"}) {
		t.Fatal(trace)
	}
}

func TestWAPReferencePageModePreparationDefaultCSSAndPartialStore(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		s := NewWAPHomepageState()
		s.SiteID, s.ClassID, s.Ver, s.Width = x("1000"), x("42"), x(ver), x("0")
		s.Class, s.WML = NewWAPClassModel(), &WAPWMLContext{}
		beforeCSS := s.CSS
		mode, page := referencePageModeFixture(nil)
		calls := 0
		p := WAPReferencePageModePrepareSteps{Page: page, URL: func() (legacy.Text, error) { return x("bbs/x"), nil }, LookupCSS: func(legacy.Text, legacy.Text) (*WAPCSSBuffer, error) {
			calls++
			return &WAPCSSBuffer{Text: x("width:[width]")}, nil
		}}
		if err := PrepareWAPReferencePageMode(s, mode, p); err != nil {
			t.Fatal(err)
		}
		if ver == "1" && (calls != 0 || s.CSS != beforeCSS) || ver == "2" && (calls != 1 || s.CSS.Text.String() != "width:100%") {
			t.Fatal(ver, calls, s.CSS)
		}
	}
	s := NewWAPHomepageState()
	s.Class, s.WML = NewWAPClassModel(), &WAPWMLContext{}
	s.Ver = x("2")
	s.VersionValues = make([]legacy.Text, 11)
	mode, page := referencePageModeFixture(nil)
	mode.Top, mode.Down = x("TOP"), x("DOWN")
	err := PrepareWAPReferencePageMode(s, mode, WAPReferencePageModePrepareSteps{Page: page, URL: func() (legacy.Text, error) { return x("bbs/x"), nil }})
	if !errors.Is(err, ErrWAPLoadTailRange) || s.VersionValues[10].String() != "TOP" {
		t.Fatal("earlier version assignment was rolled back", err, s.VersionValues)
	}
}
