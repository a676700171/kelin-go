package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookViewListPageSourceDefaultsAndCanonicalIDs(t *testing.T) {
	x := legacy.TextFromString
	cases := []struct {
		name      string
		raw       legacy.Text
		canonical string
	}{
		{"null", nil, ""}, {"empty", x(""), ""}, {"spaces", x(" \t"), ""},
		{"zero", x("0"), ""}, {"negative", x("-2"), ""}, {"format", x("1.2"), ""},
		{"one", x("1"), "1"}, {"canonical-one", x("+0001"), "1"},
		{"sign-and-zeros", x(" +00012\t"), "12"}, {"over-page-cap", x("1001"), "1001"},
		{"wide", x("2147483648"), "2147483648"}, {"maximum", x("9223372036854775807"), "9223372036854775807"},
		{"overflow", x("9223372036854775808"), ""}, {"unicode-trim", x("\u00a0\u300042\u3000"), "42"},
		{"nul-suffix", x("42\x00\x00"), "42"}, {"surrogate", legacy.Text{0xd800}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &WAPBookViewState{LPage: x("before"), ID: x("old id"), CurrentPage: 7}
			var trace []string
			var stores []legacy.Text
			p := WAPBookViewPageSteps{RequestValue: func(legacy.Text) (legacy.Text, error) {
				t.Fatal("list helper acquired a second request")
				return nil, nil
			}, Observe: func(e *WAPBookViewEvent) error {
				trace = append(trace, e.Stage+":"+e.Name)
				if e.Stage == "field-set" {
					stores = append(stores, e.Args[0].(legacy.Text))
				}
				return nil
			}}
			err := SetWAPReferenceBookViewListPage(s, c.raw, p)
			want := c.canonical
			wantTrace := []string{"positive-id-text:", "field-set:lpage", "field-get:lpage"}
			if c.canonical == "" {
				want = "1"
				wantTrace = append(wantTrace, "field-set:lpage")
				if len(stores) != 2 || stores[0] == nil || len(stores[0]) != 0 {
					t.Fatal("canonical empty assignment was lost", stores)
				}
			}
			if err != nil || s.LPage.String() != want || !reflect.DeepEqual(trace, wantTrace) || s.ID.String() != "old id" || s.CurrentPage != 7 {
				t.Fatal(s.LPage, trace, err)
			}
		})
	}
}

func TestWAPReferenceBookViewListPageReadsStoredValueAndEscapesErrors(t *testing.T) {
	x := legacy.TextFromString
	for _, mutation := range []string{"", "9"} {
		s := &WAPBookViewState{}
		p := WAPBookViewPageSteps{Observe: func(e *WAPBookViewEvent) error {
			if e.Stage == "field-get" && e.Name == "lpage" {
				s.LPage = x(mutation)
			}
			return nil
		}}
		if err := SetWAPReferenceBookViewListPage(s, x("2"), p); err != nil {
			t.Fatal(err)
		}
		want := mutation
		if want == "" {
			want = "1"
		}
		if s.LPage.String() != want {
			t.Fatal("source field read bypassed", s.LPage)
		}
	}
	stop := errors.New("list field failure")
	s := &WAPBookViewState{LPage: x("before")}
	if err := SetWAPReferenceBookViewListPage(s, nil, WAPBookViewPageSteps{Observe: func(e *WAPBookViewEvent) error {
		if e.Stage == "field-get" {
			return stop
		}
		return nil
	}}); err != stop || s.LPage == nil || len(s.LPage) != 0 {
		t.Fatal("partial assignment/error changed", s.LPage, err)
	}
	if err := SetWAPReferenceBookViewListPage(nil, nil, WAPBookViewPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func referenceBookViewPagingFixture(raw legacy.Text, maximum int64) (*WAPBookViewState, WAPBookViewPageSteps) {
	s := &WAPBookViewState{WAPLoadBodyState: NewWAPHomepageState(), CurrentPage: 7, PageSize: 8}
	s.User = NewWAPUserModel()
	p := WAPBookViewPageSteps{
		Model: WAPBodyUserSteps{UserNumber: func(model any, name string) (int64, error) {
			if model != s.User || name != "MaxPerPage_Content" {
				return 0, errors.New("unexpected size getter")
			}
			return maximum, nil
		}},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() != "vpage" {
				return nil, errors.New("unexpected request")
			}
			return raw, nil
		},
	}
	return s, p
}

func TestWAPReferenceBookViewPaginationSourceSizeBoundsAndOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct{ raw, want int64 }{
		{math.MinInt64, 100}, {0, 100}, {99, 100}, {100, 100}, {9999, 9999}, {10000, 10000}, {10001, 10000}, {math.MaxInt64, 10000},
	} {
		s, p := referenceBookViewPagingFixture(x("2"), c.raw)
		s.ID, s.LPage, s.SType = x("id"), x("list"), x("stype")
		var trace []string
		p.Observe = func(e *WAPBookViewEvent) error {
			trace = append(trace, e.Stage+":"+e.Name)
			return nil
		}
		p.CheckFunction = func(legacy.Text, int64) error { t.Fatal("CheckFunction replayed"); return nil }
		want := []string{"field-get:userVo", "model-get:MaxPerPage_Content", "normalize-content-page-size:", "field-set:pageSize", "field-get:pageSize", "request:vpage", "safe-view-page:", "field-set:CurrentPage"}
		if err := PrepareWAPReferenceBookViewPagination(s, p); err != nil || s.PageSize != c.want || s.CurrentPage != 2 || !reflect.DeepEqual(trace, want) {
			t.Fatal(c, s.PageSize, s.CurrentPage, trace, err)
		}
		if s.ID.String() != "id" || s.LPage.String() != "list" || s.SType.String() != "stype" {
			t.Fatal("unrelated business fields changed")
		}
	}
}

func TestWAPReferenceBookViewPaginationRawInt32TryParseAndSingleRequest(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		raw  legacy.Text
		want int64
	}{
		{nil, 1}, {x(""), 1}, {x(" \t"), 1}, {x("0"), 1}, {x("-1"), 1}, {x("+"), 1}, {x("bad"), 1},
		{x(" +00012\t"), 12}, {x("1001"), 1000}, {x("2147483647"), 1000}, {x("2147483648"), 1},
		{x("9223372036854775807"), 1}, {x("9223372036854775808"), 1}, {x("\u00a042\u00a0"), 1},
		{x("\u300042\u3000"), 1}, {x("42\x00\x00"), 42}, {legacy.Text{0xd800}, 1},
	} {
		s, p := referenceBookViewPagingFixture(c.raw, 300)
		prior := p.RequestValue
		calls := 0
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			calls++
			s.CurrentPage = 99
			return prior(name)
		}
		if err := PrepareWAPReferenceBookViewPagination(s, p); err != nil || s.CurrentPage != c.want || calls != 1 {
			t.Fatal(c.raw, s.CurrentPage, calls, err)
		}
	}
}

func TestWAPReferenceBookViewPaginationConditionalSiteGetter(t *testing.T) {
	x := legacy.TextFromString
	s, p := referenceBookViewPagingFixture(x("3"), 500)
	s.Site = NewWAPUserModel()
	user, site := s.User, s.Site
	var models []any
	p.Model.UserNumber = func(model any, _ string) (int64, error) {
		models = append(models, model)
		if model == user {
			return 500, nil
		}
		if model == site {
			return math.MaxInt64, nil
		}
		t.Fatal("wrong model identity")
		return 0, nil
	}
	reads := 0
	p.Observe = func(e *WAPBookViewEvent) error {
		if e.Stage == "field-get" && e.Name == "pageSize" {
			reads++
			s.PageSize = 99
		}
		return nil
	}
	if err := PrepareWAPReferenceBookViewPagination(s, p); err != nil || s.PageSize != 10000 || s.CurrentPage != 3 || reads != 1 || !reflect.DeepEqual(models, []any{user, site}) {
		t.Fatal(s.PageSize, s.CurrentPage, reads, models, err)
	}
}

func TestWAPReferenceBookViewPaginationFailuresPreserveReachedState(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("pagination dependency failure")
	for _, fault := range []string{"model", "normalize", "request", "current-store"} {
		s, p := referenceBookViewPagingFixture(x("2"), 300)
		if fault == "model" {
			p.Model.UserNumber = func(any, string) (int64, error) { return 0, stop }
		}
		if fault == "request" {
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, stop }
		}
		p.Observe = func(e *WAPBookViewEvent) error {
			if fault == "normalize" && e.Stage == "normalize-content-page-size" || fault == "current-store" && e.Stage == "field-set" && e.Name == "CurrentPage" {
				return stop
			}
			return nil
		}
		wantSize := int64(300)
		if fault == "model" || fault == "normalize" {
			wantSize = 8
		}
		if err := PrepareWAPReferenceBookViewPagination(s, p); err != stop || s.PageSize != wantSize || s.CurrentPage != 7 {
			t.Fatal(fault, s.PageSize, s.CurrentPage, err)
		}
	}
}

func TestWAPReferenceBookViewPaginationReachedNullAndMissingDependencies(t *testing.T) {
	x := legacy.TextFromString
	s, p := referenceBookViewPagingFixture(x("2"), 300)
	s.User = (*WAPUserModel)(nil)
	if err := PrepareWAPReferenceBookViewPagination(s, p); !errors.Is(err, legacy.ErrCLRNullString) || s.PageSize != 8 {
		t.Fatal(err, s.PageSize)
	}
	s, p = referenceBookViewPagingFixture(x("2"), 300)
	p.Model.UserNumber = nil
	if err := PrepareWAPReferenceBookViewPagination(s, p); !errors.Is(err, ErrWAPBookViewPending) || s.PageSize != 8 {
		t.Fatal(err, s.PageSize)
	}
	s, p = referenceBookViewPagingFixture(x("2"), 300)
	p.RequestValue = nil
	if err := PrepareWAPReferenceBookViewPagination(s, p); !errors.Is(err, ErrWAPBookViewPending) || s.PageSize != 300 || s.CurrentPage != 7 {
		t.Fatal(err, s.PageSize, s.CurrentPage)
	}
	for _, invalid := range []*WAPBookViewState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := PrepareWAPReferenceBookViewPagination(invalid, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPReferenceBookViewPagingDoesNotCatchUnrelatedPanics(t *testing.T) {
	x := legacy.TextFromString
	s, p := referenceBookViewPagingFixture(x("2"), 300)
	marker := &struct{}{}
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { panic(marker) }
	defer func() {
		if caught := recover(); caught != marker {
			t.Fatal("unrelated panic swallowed", caught)
		}
	}()
	_ = PrepareWAPReferenceBookViewPagination(s, p)
}
