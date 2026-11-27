package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referencePageModeRow(part, version, keys, functions, html string) *WAPReferencePageModel {
	x := legacy.TextFromString
	return &WAPReferencePageModel{Part: x(part), Ver: x(version), KeyClassID: x(keys), KeyFunction: x(functions), HTMLCode: x(html), PageName: x("/layout"), TypeID: 7}
}

// ASCII callbacks isolate orchestration. Native culture primitives have their
// own existing tests; these callbacks are not claims of culture equivalence.
func referencePageModeFixture(rows []*WAPReferencePageModel) (*WAPReferencePageModeState, WAPReferencePageModeSteps) {
	x := legacy.TextFromString
	s := &WAPReferencePageModeState{SiteID: x("1000"), ClassID: x("42"), Top: x(""), Down: x(""), Center: x(""), WML: &WAPWMLContext{}}
	p := WAPReferencePageModeSteps{
		Models:       func(legacy.Text) ([]*WAPReferencePageModel, error) { return rows, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return x("1"), nil },
		Lower:        func(v legacy.Text) (legacy.Text, error) { return x(strings.ToLower(v.String())), nil },
		Culture: WAPCultureSteps{
			StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil },
			EndsWith:   func(a, b legacy.Text) (bool, error) { return strings.HasSuffix(a.String(), b.String()), nil },
			IndexOf:    func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		},
		Include: func(source, _, _ legacy.Text, _ int64, _ *WAPWMLContext) (legacy.Text, error) { return source, nil },
	}
	return s, p
}

func TestWAPReferencePageModeAllSixPartsAndFallbackPrecedence(t *testing.T) {
	x := legacy.TextFromString
	for _, part := range []string{"1", "2", "3", "4", "5", "6"} {
		for _, function := range []string{"wapindex.aspx?x=1", "bbs", "WAPINDEX.aspx"} {
			rows := []*WAPReferencePageModel{
				referencePageModeRow("1", "0", "", "", "global-top"), referencePageModeRow("3", "0", "", "", "global-down"),
				referencePageModeRow(part, "2", "42", "bbs;", "selected"),
				referencePageModeRow(part, "5", "42", "bbs;", "wrong-version"),
			}
			s, p := referencePageModeFixture(rows)
			if err := GetWAPReferenceTopDownCenter(s, x(function), x("42"), x("7"), x("2"), p); err != nil {
				t.Fatal(part, function, err)
			}
			want := ""
			switch part {
			case "1":
				want = "global-top"
				if function != "WAPINDEX.aspx" {
					want = "selected"
				}
			case "3":
				want = "global-down"
				if function != "WAPINDEX.aspx" {
					want = "selected"
				}
			case "2":
				if function == "wapindex.aspx?x=1" {
					want = "selected"
				}
			case "4", "5", "6":
				if part == "4" {
					want = "global-top"
				}
				if part == "6" {
					want = "global-down"
				}
				if function == "bbs" {
					want = "selected"
				}
			}
			got := s.Center.String()
			if part == "1" || part == "4" {
				got = s.Top.String()
			}
			if part == "3" || part == "6" {
				got = s.Down.String()
			}
			if got != want {
				t.Fatal(part, function, got, want)
			}
		}
	}
	rows := []*WAPReferencePageModel{
		referencePageModeRow("1", "2", "", "", "fallback-one"),
		referencePageModeRow("1", "2", "42", "", "first"),
		referencePageModeRow("1", "0", "42", "", "last"),
		referencePageModeRow("1", "0", "", "", "fallback-two"),
	}
	s, p := referencePageModeFixture(rows)
	if err := GetWAPReferenceTopDownCenter(s, x("wapindex"), x("42"), nil, x("2"), p); err != nil || s.Top.String() != "last" {
		t.Fatal("later matches overwrite without global fallback overwrite", s.Top, err)
	}
}

func TestWAPReferencePageModePartFourNoBreakAndWildcardArguments(t *testing.T) {
	x := legacy.TextFromString
	for _, part := range []string{"4", "5", "6"} {
		s, p := referencePageModeFixture([]*WAPReferencePageModel{referencePageModeRow(part, "2", "42,42,42", "", "same")})
		calls := 0
		p.Include = func(source, ver, site legacy.Text, typ int64, w *WAPWMLContext) (legacy.Text, error) {
			calls++
			if ver.String() != "2" || site.String() != "1000" || typ != 7 || w != s.WML {
				t.Fatal("include arguments changed")
			}
			return source, nil
		}
		if err := GetWAPReferenceTopDownCenter(s, x("bbs"), x("42"), x("7"), x("2"), p); err != nil {
			t.Fatal(err)
		}
		want := 1
		if part == "4" {
			want = 3
		}
		if calls != want {
			t.Fatal(part, calls)
		}
	}
	s, p := referencePageModeFixture([]*WAPReferencePageModel{referencePageModeRow("6", "2", "7**", "", "wild")})
	p.CountStars = func(key legacy.Text) (int32, error) {
		if key.String() != "7**" {
			t.Fatal(key)
		}
		return 2, nil
	}
	p.Ancestors = func(site legacy.Text, count int32, class, parent legacy.Text) (legacy.Text, error) {
		if site.String() != "1000" || count != 2 || class.String() != "0" || parent.String() != "-1" {
			t.Fatal(site, count, class, parent)
		}
		return x("7;"), nil
	}
	if err := GetWAPReferenceTopDownCenter(s, x("bbs"), x("0"), x("before"), x("2"), p); err != nil || s.Down.String() != "wild" {
		t.Fatal(s.Down, err)
	}
}

func TestWAPReferencePageModeTransferUsesActualCollectionAndReturns(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{"GET", "POST", "HEAD"} {
		row := referencePageModeRow("1", "2", "", "", "/custom.aspx")
		row.PageName = x("/bbs/book_view.aspx")
		s, p := referencePageModeFixture([]*WAPReferencePageModel{row})
		var trace []string
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if name.String() != "KL_route" {
				t.Fatal(name)
			}
			return x(""), nil
		}
		p.ServerURL = func() (legacy.Text, error) { return x("/bbs/book_view.aspx"), nil }
		p.RequestType = func() (legacy.Text, error) { return x(method), nil }
		p.AllKeys = func(collection string) ([]legacy.Text, error) {
			trace = append(trace, collection)
			return []legacy.Text{nil, x("empty"), x("title"), x("null")}, nil
		}
		p.Value = func(collection string, key legacy.Text) (legacy.Text, error) {
			trace = append(trace, key.String())
			if key.String() == "title" {
				return x("a & b"), nil
			}
			if key.String() == "null" {
				return nil, nil
			}
			return x(""), nil
		}
		transfers := 0
		p.Transfer = func(target legacy.Text) error {
			transfers++
			want := "/custom.aspx?KL_route=1"
			if method != "HEAD" {
				want += "&title=a+%26+b&null="
			}
			if target.String() != want {
				t.Fatal(target, want)
			}
			return nil
		}
		p.Include = func(legacy.Text, legacy.Text, legacy.Text, int64, *WAPWMLContext) (legacy.Text, error) {
			t.Fatal("continued after returning Transfer")
			return nil, nil
		}
		if err := GetWAPReferenceTopDownCenter(s, x("bbs"), x("42"), x("7"), x("2"), p); err != nil || transfers != 1 || s.Top.String() != "" {
			t.Fatal(err, transfers, s.Top)
		}
		if method != "HEAD" {
			collection := "QueryString"
			if method == "POST" {
				collection = "Form"
			}
			if !reflect.DeepEqual(trace, []string{collection, "empty", "title", "title", "null", "null"}) {
				t.Fatal(trace)
			}
		} else if len(trace) != 0 {
			t.Fatal(trace)
		}
	}
}

func TestWAPReferencePageModeRouteSuppressionAliasAndSelfTarget(t *testing.T) {
	x := legacy.TextFromString
	for _, key := range []string{"KL_route", "kl_route"} {
		row := referencePageModeRow("1", "0", "", "", "/default-target")
		row.PageName = x("/DEFAULT.aspx")
		s, p := referencePageModeFixture([]*WAPReferencePageModel{row})
		s.ClassID = x("0")
		p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x("2"), nil }
		p.ServerURL = func() (legacy.Text, error) { return x("/WAPINDEX.aspx"), nil }
		p.RequestType = func() (legacy.Text, error) { return x("GET"), nil }
		p.AllKeys = func(string) ([]legacy.Text, error) { return []legacy.Text{x(key)}, nil }
		p.Value = func(string, legacy.Text) (legacy.Text, error) { return x("2"), nil }
		transfers := 0
		p.Transfer = func(legacy.Text) error { transfers++; return nil }
		if err := GetWAPReferenceTopDownCenter(s, x("wapindex.aspx"), x("0"), x("0"), x("2"), p); err != nil {
			t.Fatal(err)
		}
		if key == "KL_route" && (transfers != 0 || s.Top.String() != "/default-target") || key == "kl_route" && transfers != 1 {
			t.Fatal(key, transfers, s.Top)
		}
	}
	row := referencePageModeRow("1", "2", "", "", "/bbs/book_view.aspx")
	row.PageName = x("/bbs/book_view.aspx")
	s, p := referencePageModeFixture([]*WAPReferencePageModel{row})
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
	p.ServerURL = func() (legacy.Text, error) { return x("/bbs/book_view.aspx"), nil }
	if err := GetWAPReferenceTopDownCenter(s, x("bbs"), x("42"), x("7"), x("2"), p); err != nil || s.Top.String() != "/bbs/book_view.aspx" {
		t.Fatal(err, s.Top)
	}
}

func TestWAPReferencePageModeNullShortCircuitAndPartialFailure(t *testing.T) {
	x := legacy.TextFromString
	s, p := referencePageModeFixture(nil)
	p.Culture.StartsWith = nil
	if err := GetWAPReferenceTopDownCenter(s, nil, nil, nil, nil, p); err != nil {
		t.Fatal("nil list should return before func", err)
	}
	s, p = referencePageModeFixture([]*WAPReferencePageModel{})
	if err := GetWAPReferenceTopDownCenter(s, nil, nil, nil, nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	rows := []*WAPReferencePageModel{referencePageModeRow("1", "2", "42", "", "first"), referencePageModeRow("3", "2", "42", "", "second")}
	s, p = referencePageModeFixture(rows)
	stop := errors.New("include failed")
	p.Include = func(source, _, _ legacy.Text, _ int64, _ *WAPWMLContext) (legacy.Text, error) {
		if source.String() == "second" {
			return nil, stop
		}
		return source, nil
	}
	if err := GetWAPReferenceTopDownCenter(s, x("wapindex"), x("42"), nil, x("2"), p); err != stop || s.Top.String() != "first" || s.Down.String() != "" {
		t.Fatal(err, s)
	}
	rows[0].HTMLCode = nil
	s, p = referencePageModeFixture(rows[:1])
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
	if err := GetWAPReferenceTopDownCenter(s, x("bbs"), x("42"), nil, x("2"), p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("HTML.ToLower precedes layout selection", err)
	}
}
