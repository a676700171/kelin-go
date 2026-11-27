package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type wmlContentFixture struct {
	r     *WAPCacheRuntime
	p     WAPWMLContentSteps
	owner *int
	rows  *WAPWMLContentList
	trace []string
}

func newWMLContentFixture(t *testing.T) *wmlContentFixture {
	t.Helper()
	x := legacy.TextFromString
	var initialization []string
	f := &wmlContentFixture{owner: new(int)}
	f.r = wapCacheRuntimeFixture(&initialization)
	if err := f.r.Ensure(); err != nil {
		t.Fatal(err)
	}
	if f.r.WML.Load() == nil || f.r.WML.Load().Count() != 0 {
		t.Fatal("WML dictionary not initialized independently")
	}
	f.rows = &WAPWMLContentList{Values: []*WAPWMLContentModel{{
		ID: 305, UserID: 1000, ClassID: 20, Content: x("WML"), Content2: x("HTML"),
	}}}
	f.p = WAPWMLContentSteps{
		IsNumeric: func(value legacy.Text) (bool, error) {
			f.trace = append(f.trace, "numeric:"+value.String())
			return WAPAlbumListReferenceIsNumeric(value)
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			f.trace = append(f.trace, "new:"+instance.String())
			return f.owner, nil
		},
		List: func(owner any, where legacy.Text) (*WAPWMLContentList, error) {
			if owner != f.owner {
				t.Fatal("lost saved BLL owner", owner)
			}
			f.trace = append(f.trace, "list:"+where.String())
			return f.rows, nil
		},
	}
	return f
}

func requireWMLContentTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace = %#v; want %#v", got, want)
	}
}

func TestWAPWMLContentNumericShortCircuitAndErrors(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("numeric failed")
	for _, tc := range []struct {
		name           string
		idOK, siteOK   bool
		idErr, siteErr error
		want           []string
		wantErr        error
	}{
		{"id-false", false, true, nil, nil, []string{"numeric:305"}, nil},
		{"id-error", true, true, stop, nil, []string{"numeric:305"}, stop},
		{"site-false", true, false, nil, nil, []string{"numeric:305", "numeric:1000"}, nil},
		{"site-error", true, true, nil, stop, []string{"numeric:305", "numeric:1000"}, stop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWMLContentFixture(t)
			f.r.WML.Store(nil)
			calls := 0
			f.p.IsNumeric = func(value legacy.Text) (bool, error) {
				f.trace = append(f.trace, "numeric:"+value.String())
				calls++
				if calls == 1 {
					return tc.idOK, tc.idErr
				}
				return tc.siteOK, tc.siteErr
			}
			got, err := f.r.GetWMLContent(x("1"), x("305"), nil, x("1000"), f.p)
			if err != tc.wantErr || tc.wantErr == nil && (got == nil || len(got) != 0) {
				t.Fatal(got, err)
			}
			requireWMLContentTrace(t, f.trace, tc.want)
		})
	}
}

func TestWAPWMLContentRawIDVersionSIDAndUnmodifiedContent(t *testing.T) {
	x := legacy.TextFromString
	f := newWMLContentFixture(t)
	wml := append(x("<wml><card>getwml=305[sid][img]X[/img]</card></wml>"), 0xd800)
	html := append(x("<body>&amp;getwml=305[sid]</body>"), 0xdc00)
	wantWML := append(legacy.Text{}, wml...)
	wantHTML := append(legacy.Text{}, html...)
	f.rows.Values[0].Content, f.rows.Values[0].Content2 = wml, html
	if err := f.r.WML.Load().Add(x("1000"), f.rows); err != nil {
		t.Fatal(err)
	}
	f.p.NewBLL, f.p.List = nil, nil
	for _, tc := range []struct {
		name               string
		ver, id, sid, want legacy.Text
	}{
		{"wml", x("1"), x("305"), nil, wantWML},
		{"html", x("2"), x("305"), legacy.Text{0xd800}, wantHTML},
		{"null-version", nil, x("305"), x("not numeric"), wantHTML},
		{"nonliteral-version", x("01"), x("305"), x("305"), wantHTML},
		{"spaced-version", x(" 1"), x("305"), x("1000"), wantHTML},
		{"plus-zero-id", x("1"), x("+00305"), nil, x("")},
		{"spaced-id", x("1"), x(" 305 "), nil, x("")},
		{"unmatched-id", x("1"), x("306"), nil, x("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.trace = nil
			got, err := f.r.GetWMLContent(tc.ver, tc.id, tc.sid, x("1000"), f.p)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatal(got, err, tc.want)
			}
			requireWMLContentTrace(t, f.trace, []string{"numeric:" + tc.id.String(), "numeric:1000"})
		})
	}
	if !reflect.DeepEqual(f.rows.Values[0].Content, wantWML) || !reflect.DeepEqual(f.rows.Values[0].Content2, wantHTML) {
		t.Fatal("helper changed cached content")
	}
}

func TestWAPWMLContentRawSiteKeysAndCanonicalQuery(t *testing.T) {
	x := legacy.TextFromString
	f := newWMLContentFixture(t)
	for _, site := range []string{"1000", "+01000", " 1000 "} {
		f.trace = nil
		got, err := f.r.GetWMLContent(x("2"), x("305"), nil, x(site), f.p)
		if err != nil || got.String() != "HTML" {
			t.Fatal(site, got, err)
		}
		requireWMLContentTrace(t, f.trace, []string{
			"numeric:305", "numeric:" + site, "new:kelinkWAP_Check",
			"list: ischeck=0 and (userid=1000 or userid=1000)",
		})
		cached, found, err := f.r.WML.Load().TryGet(x(site))
		if err != nil || !found || cached != f.rows {
			t.Fatal("raw key or list identity changed", site, cached, found, err)
		}
	}
	if f.r.WML.Load().Count() != 3 {
		t.Fatal("raw site keys were normalized", f.r.WML.Load().Count())
	}
	f.p.NewBLL, f.p.List = nil, nil
	for _, site := range []string{"1000", "+01000", " 1000 "} {
		if _, err := f.r.GetWMLContent(x("2"), x("305"), nil, x(site), f.p); err != nil {
			t.Fatal("cache hit used a missing miss-only dependency", site, err)
		}
	}
}

func TestWAPWMLContentNilEmptyAndLiveListCache(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name      string
		rows      *WAPWMLContentList
		wantReads int
	}{
		{"nil-list", nil, 2},
		{"nonnil-empty", &WAPWMLContentList{Values: []*WAPWMLContentModel{}}, 1},
		{"nonnil-nil-values", &WAPWMLContentList{}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWMLContentFixture(t)
			f.rows = tc.rows
			reads := 0
			list := f.p.List
			f.p.List = func(owner any, where legacy.Text) (*WAPWMLContentList, error) {
				reads++
				return list(owner, where)
			}
			for i := 0; i < 2; i++ {
				got, err := f.r.GetWMLContent(x("2"), x("305"), nil, x("1000"), f.p)
				if err != nil || got == nil || len(got) != 0 {
					t.Fatal(got, err)
				}
				cached, found, err := f.r.WML.Load().TryGet(x("1000"))
				if err != nil || !found || cached != tc.rows || f.r.WML.Load().Count() != 1 {
					t.Fatal("nil must be stored, then cleared before the next Add", cached, found, err)
				}
			}
			if reads != tc.wantReads {
				t.Fatal(reads, tc.wantReads)
			}
		})
	}
	f := newWMLContentFixture(t)
	if _, err := f.r.GetWMLContent(x("2"), x("305"), nil, x("1000"), f.p); err != nil {
		t.Fatal(err)
	}
	f.p.NewBLL, f.p.List = nil, nil
	f.rows.Values = []*WAPWMLContentModel{{ID: 306, Content2: x("later")}}
	got, err := f.r.GetWMLContent(x("2"), x("306"), nil, x("1000"), f.p)
	if err != nil || got.String() != "later" {
		t.Fatal("cached List was snapshotted", got, err)
	}
	f.rows.Values[0].Content2 = x("changed")
	got, err = f.r.GetWMLContent(x("2"), x("306"), nil, x("1000"), f.p)
	if err != nil || got.String() != "changed" {
		t.Fatal("cached model was copied", got, err)
	}
}

func TestWAPWMLContentMissReadsCurrentInstanceOnly(t *testing.T) {
	x := legacy.TextFromString
	f := newWMLContentFixture(t)
	if err := f.r.SetInstanceName(x("A")); err != nil {
		t.Fatal(err)
	}
	var instances []legacy.Text
	f.p.NewBLL = func(instance legacy.Text) (any, error) {
		instances = append(instances, instance)
		if len(instances) == 1 {
			if err := f.r.SetInstanceName(x("B")); err != nil {
				t.Fatal(err)
			}
		}
		return f.owner, nil
	}
	for _, site := range []string{"1000", "1000", "1001"} {
		got, err := f.r.GetWMLContent(x("2"), x("305"), nil, x(site), f.p)
		if err != nil || got.String() != "HTML" {
			t.Fatal(got, err)
		}
	}
	if err := f.r.ClearWMLContent(x("1000")); err != nil {
		t.Fatal(err)
	}
	if err := f.r.SetInstanceName(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.GetWMLContent(x("2"), x("305"), nil, x("1000"), f.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(instances, []legacy.Text{x("A"), x("B"), nil}) {
		t.Fatal("constructor used a config/connection snapshot or hit reloaded", instances)
	}
}

func TestWAPWMLContentClearExactKeysAndSwallowedDictionaryErrors(t *testing.T) {
	x := legacy.TextFromString
	f := newWMLContentFixture(t)
	f.r.IndexOf = func(legacy.Text, legacy.Text) (int, error) {
		t.Fatal("WML clear used cultural substring matching")
		return 0, nil
	}
	keys := []string{"1000", "11000", "1000x", "ABC", "abc", "+0", "00", " 0 "}
	for _, key := range keys {
		if err := f.r.WML.Load().Add(x(key), f.rows); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"1000", "ABC", "+0", "00", " 0 "} {
		before := f.r.WML.Load().Count()
		if err := f.r.ClearWMLContent(x(key)); err != nil || f.r.WML.Load().Count() != before-1 {
			t.Fatal(key, err, f.r.WML.Load().Count())
		}
		if _, found, err := f.r.WML.Load().TryGet(x(key)); err != nil || found {
			t.Fatal(key, found, err)
		}
	}
	for _, key := range []string{"11000", "1000x", "abc"} {
		if _, found, err := f.r.WML.Load().TryGet(x(key)); err != nil || !found {
			t.Fatal("non-exact key removed", key, found, err)
		}
	}
	for _, key := range []legacy.Text{x("missing"), nil} {
		if err := f.r.ClearWMLContent(key); err != nil || f.r.WML.Load().Count() != 3 {
			t.Fatal("Remove failure must be swallowed", err)
		}
	}
	if err := f.r.Temp.Load().Add(x("keep"), x("other cache")); err != nil {
		t.Fatal(err)
	}
	if err := f.r.ClearWMLContent(x("0")); err != nil || f.r.WML.Load().Count() != 0 || f.r.Temp.Load().Count() != 1 {
		t.Fatal("literal zero must clear only WML", err)
	}
	f.r.WML.Store(nil)
	for _, key := range []legacy.Text{x("0"), x("1000"), nil} {
		if err := f.r.ClearWMLContent(key); err != nil {
			t.Fatal("nil dictionary owner escaped Clear's catch", key, err)
		}
	}
}

func TestWAPWMLContentEnsureFailurePrecedesMethodBodies(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("static configuration failed")
	var events []string
	r := wapCacheRuntimeFixture(&events)
	reads := 0
	r.Config = func(legacy.Text) (legacy.Text, error) { reads++; return nil, stop }
	called := false
	p := WAPWMLContentSteps{IsNumeric: func(legacy.Text) (bool, error) { called = true; return false, nil }}
	_, first := r.GetWMLContent(nil, nil, nil, nil, p)
	var initErr *WAPToolInitializationError
	if !errors.As(first, &initErr) || !errors.Is(first, stop) || called || r.WML.Load() != nil {
		t.Fatal(first, called)
	}
	for _, key := range []legacy.Text{x("0"), nil} {
		if err := r.ClearWMLContent(key); err != first {
			t.Fatal("static failure swallowed/retried by Clear", err, first)
		}
	}
	if _, err := r.GetWMLContent(x("1"), x("305"), nil, x("1000"), p); err != first || reads != 1 || called {
		t.Fatal("static failure not sticky or numeric ran first", err, reads, called)
	}
	var absent *WAPCacheRuntime
	if _, err := absent.GetWMLContent(nil, nil, nil, nil, p); !errors.Is(err, ErrWAPLoadInputPending) {
		t.Fatal(err)
	}
	if err := absent.ClearWMLContent(x("0")); !errors.Is(err, ErrWAPLoadInputPending) {
		t.Fatal(err)
	}
	clearFirst := wapCacheRuntimeFixture(&events)
	clearFirst.Config = func(legacy.Text) (legacy.Text, error) { return nil, stop }
	if err := clearFirst.ClearWMLContent(x("0")); !errors.As(err, &initErr) || !errors.Is(err, stop) {
		t.Fatal("first Clear swallowed static initialization failure", err)
	}
}

func TestWAPWMLContentParseAndLookupFailureOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name string
		site legacy.Text
		want error
	}{
		{"null", nil, legacy.ErrCLRInt64ArgumentNull},
		{"format", x("bad"), legacy.ErrCLRFormat},
		{"overflow", x("9223372036854775808"), legacy.ErrCLROverflow},
		{"valid-nil-dictionary", x("1000"), legacy.ErrCLRNullString},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWMLContentFixture(t)
			f.r.WML.Store(nil)
			f.p.IsNumeric = func(value legacy.Text) (bool, error) {
				f.trace = append(f.trace, "numeric:"+value.String())
				return true, nil
			}
			_, err := f.r.GetWMLContent(x("1"), x("305"), nil, tc.site, f.p)
			if !errors.Is(err, tc.want) {
				t.Fatal(err, tc.want)
			}
			requireWMLContentTrace(t, f.trace, []string{"numeric:305", "numeric:" + tc.site.String()})
		})
	}
	f := newWMLContentFixture(t)
	if err := f.r.WML.Load().Add(x("bad"), f.rows); err != nil {
		t.Fatal(err)
	}
	f.p.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
	if _, err := f.r.GetWMLContent(x("1"), x("305"), nil, x("bad"), f.p); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("cache hit bypassed site Parse", err)
	}
	if err := f.r.WML.Load().Add(x("1000"), f.rows); err != nil {
		t.Fatal(err)
	}
	got, err := f.r.GetWMLContent(x("1"), x("9223372036854775808"), nil, x("1000"), f.p)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("ID was parsed instead of compared raw after numeric callback", got, err)
	}
}

func TestWAPWMLContentConstructorListAndMissingDependencyOrder(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("saved BLL failure")
	for _, tc := range []struct {
		name  string
		want  error
		trace []string
	}{
		{"no-numeric", ErrWAPWMLContentPending, nil},
		{"no-constructor", ErrWAPWMLContentPending, []string{"numeric:305", "numeric:1000"}},
		{"constructor-error", stop, []string{"numeric:305", "numeric:1000", "new"}},
		{"nil-owner", legacy.ErrCLRNullString, []string{"numeric:305", "numeric:1000", "new"}},
		{"typed-nil-owner", legacy.ErrCLRNullString, []string{"numeric:305", "numeric:1000", "new"}},
		{"no-list", ErrWAPWMLContentPending, []string{"numeric:305", "numeric:1000", "new:kelinkWAP_Check"}},
		{"list-error", stop, []string{"numeric:305", "numeric:1000", "new:kelinkWAP_Check", "list"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWMLContentFixture(t)
			if err := f.r.WML.Load().Add(x("1000"), nil); err != nil {
				t.Fatal(err)
			}
			if err := f.r.WML.Load().Add(x("other"), f.rows); err != nil {
				t.Fatal(err)
			}
			version := f.r.WML.Load().version
			switch tc.name {
			case "no-numeric":
				f.p.IsNumeric = nil
			case "no-constructor":
				f.p.NewBLL = nil
			case "constructor-error":
				f.p.NewBLL = func(legacy.Text) (any, error) { f.trace = append(f.trace, "new"); return f.owner, stop }
			case "nil-owner":
				f.p.NewBLL = func(legacy.Text) (any, error) { f.trace = append(f.trace, "new"); return nil, nil }
				f.p.List = nil
			case "typed-nil-owner":
				f.p.NewBLL = func(legacy.Text) (any, error) { f.trace = append(f.trace, "new"); return (*int)(nil), nil }
				f.p.List = nil
			case "no-list":
				f.p.List = nil
			case "list-error":
				f.p.List = func(any, legacy.Text) (*WAPWMLContentList, error) {
					f.trace = append(f.trace, "list")
					return f.rows, stop
				}
			}
			_, err := f.r.GetWMLContent(x("1"), x("305"), nil, x("1000"), f.p)
			if !errors.Is(err, tc.want) {
				t.Fatal(err, tc.want)
			}
			requireWMLContentTrace(t, f.trace, tc.trace)
			cached, found, err := f.r.WML.Load().TryGet(x("1000"))
			if err != nil || !found || cached != nil || f.r.WML.Load().Count() != 2 || f.r.WML.Load().version != version {
				t.Fatal("failed miss cleared or stored cache state", cached, found, err)
			}
		})
	}
}

func TestWAPWMLContentClearThenAddUsesCurrentDictionary(t *testing.T) {
	x := legacy.TextFromString
	for _, site := range []string{"1000", "0"} {
		t.Run(site, func(t *testing.T) {
			f := newWMLContentFixture(t)
			old := f.r.WML.Load()
			replacement := &WAPDictionary[*WAPWMLContentList]{}
			stale := &WAPWMLContentList{}
			f.p.List = func(owner any, where legacy.Text) (*WAPWMLContentList, error) {
				if owner != f.owner || where.String() != " ischeck=0 and (userid=1000 or userid="+site+")" {
					t.Fatal(owner, where)
				}
				if err := replacement.Add(x(site), stale); err != nil {
					t.Fatal(err)
				}
				if err := replacement.Add(x("other"), stale); err != nil {
					t.Fatal(err)
				}
				f.r.WML.Store(replacement)
				return f.rows, nil
			}
			got, err := f.r.GetWMLContent(x("2"), x("305"), nil, x(site), f.p)
			if err != nil || got.String() != "HTML" || old.Count() != 0 {
				t.Fatal("clear/add retained the pre-query dictionary", got, err, old.Count())
			}
			cached, found, err := replacement.TryGet(x(site))
			wantCount := 2
			if site == "0" {
				wantCount = 1
			}
			if err != nil || !found || cached != f.rows || replacement.Count() != wantCount {
				t.Fatal("List must finish before clear then Add", cached, found, err, replacement.Count())
			}
		})
	}
	f := newWMLContentFixture(t)
	f.p.List = func(any, legacy.Text) (*WAPWMLContentList, error) {
		f.r.WML.Store(nil)
		return nil, nil
	}
	_, err := f.r.GetWMLContent(x("1"), x("305"), nil, x("1000"), f.p)
	if !errors.Is(err, legacy.ErrCLRNullString) || f.r.WML.Load() != nil {
		t.Fatal("nil List still reaches Add after Clear catches nil owner", err)
	}
}

func TestWAPWMLContentRowOrderNullContentAndNoExtraFiltering(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		rows    []*WAPWMLContentModel
		ver     legacy.Text
		want    legacy.Text
		wantErr error
	}{
		{"nil-before-match", []*WAPWMLContentModel{nil, {ID: 305, Content2: x("later")}}, x("2"), nil, legacy.ErrCLRNullString},
		{"unmatched-then-nil", []*WAPWMLContentModel{{ID: 1}, nil}, x("2"), nil, legacy.ErrCLRNullString},
		{"match-before-nil", []*WAPWMLContentModel{{ID: 305, UserID: 9999, ClassID: -20, Content2: x("first")}, nil}, x("2"), x("first"), nil},
		{"duplicate-first", []*WAPWMLContentModel{{ID: 305, Content2: x("first")}, {ID: 305, Content2: x("second")}}, x("2"), x("first"), nil},
		{"null-content", []*WAPWMLContentModel{{ID: 305, Content2: x("not a fallback")}, nil}, x("1"), nil, nil},
		{"null-content2", []*WAPWMLContentModel{{ID: 305, Content: x("not a fallback")}, nil}, x("2"), nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newWMLContentFixture(t)
			f.rows.Values = tc.rows
			got, err := f.r.GetWMLContent(tc.ver, x("305"), nil, x("1000"), f.p)
			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(got, tc.want) {
				t.Fatal(got, err, tc.want, tc.wantErr)
			}
			cached, found, cacheErr := f.r.WML.Load().TryGet(x("1000"))
			if cacheErr != nil || !found || cached != f.rows {
				t.Fatal("row failure occurred before original cache Add", cached, found, cacheErr)
			}
		})
	}
}
