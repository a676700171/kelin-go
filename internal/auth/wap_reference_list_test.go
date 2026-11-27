package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceListTestSteps(t *testing.T, raw string, events *[]string) WAPReferenceListSteps {
	t.Helper()
	x := legacy.TextFromString
	return WAPReferenceListSteps{
		Collection: func() (legacy.Values, error) {
			*events = append(*events, "collection")
			values, err := legacy.ParseRequestValues(raw, nil, "utf-8")
			return values.Query, err
		},
		Host: func() (legacy.Text, error) { *events = append(*events, "host"); return x("127.0.0.1:8080"), nil },
		ClassSite: func(class int64, host legacy.Text) (legacy.Text, error) {
			*events = append(*events, "class-site")
			if class != 875 || host.String() != "127.0.0.1:8080" {
				t.Fatal("class or host changed", class, host)
			}
			return x("1000"), nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			*events = append(*events, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		ApplicationGet: func(key legacy.Text) (any, error) {
			*events = append(*events, "get:"+key.String())
			return nil, nil
		},
		NewPageModels: func() (any, error) { *events = append(*events, "new-pm"); return "pm-owner", nil },
		GetPageModels: func(owner any, site int64) ([]*WAPReferencePageModel, error) {
			*events = append(*events, "models")
			if owner != "pm-owner" || site != 1000 {
				t.Fatal("owner or parsed site changed", owner, site)
			}
			return nil, nil
		},
		ApplicationSet: func(key legacy.Text, value any) error {
			*events = append(*events, "set:"+key.String())
			if value != nil {
				t.Fatal("nil models became a nonnull cache value", value)
			}
			return nil
		},
		AutoVersion: func() (legacy.Text, error) { *events = append(*events, "auto"); return x("3"), nil },
	}
}

func TestReferenceListCollectionOrderRawValuesAndMethods(t *testing.T) {
	const raw = "PAGE=2&CLASSID=875&key=a%2Bb%26x%3D1&TYPE=hello+world&ignored=&type=%2b&unnamed&b=%u4e2d&=last"
	for _, method := range []string{"GET", "POST", "gEt", "pOsT"} {
		t.Run(method, func(t *testing.T) {
			var events []string
			p := referenceListTestSteps(t, raw, &events)
			p.Collection = func() (legacy.Values, error) {
				events = append(events, "collection")
				values, err := legacy.ParseRequestValues(raw, []byte(raw), "utf-8")
				if method == "POST" || method == "pOsT" {
					return values.Form, err
				}
				return values.Query, err
			}
			target, err := ResolveWAPReferenceList(method, p)
			want := "/bbs/book_list.aspx?siteid=1000&classid=875&key=a+b&x=1&PAGE=2&TYPE=hello world,+&b=\u4e2d&=last"
			if err != nil || target.String() != want {
				t.Fatal(target.String(), err)
			}
			if !reflect.DeepEqual(events, []string{"collection", "host", "class-site", "numeric:1000", "get:PM1000", "new-pm", "models", "set:PM1000", "auto"}) {
				t.Fatal(events)
			}
		})
	}
}

func TestReferenceListExplicitFieldsPreserveCommaAndRawUTF16(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	p := referenceListTestSteps(t, "", &events)
	key := legacy.Text{'k', '&', 'x', '=', 0xd800}
	p.Collection = func() (legacy.Values, error) {
		return legacy.Values{
			{Name: x("ClassID"), Value: x("875")}, {Name: x("SITEID"), Value: x("01000")},
			{Name: x("key"), Value: key}, {Name: x("classid"), Value: x("9")},
			{Name: nil, Value: x("discarded")}, {Name: x("empty"), Value: x("")},
			{Name: x("X"), Value: x("+")}, {Name: x("x"), Value: x("&")},
		}, nil
	}
	p.Host, p.ClassSite = nil, nil
	target, err := ResolveWAPReferenceList("GET", p)
	want := concatWAPGateText(x("/bbs/book_list.aspx?siteid=01000&classid=875,9&key="), key, x("&X=+,&"))
	if err != nil || !reflect.DeepEqual(target, want) || !reflect.DeepEqual(events, []string{"numeric:01000", "get:PM01000", "new-pm", "models", "set:PM01000", "auto"}) {
		t.Fatal(target, err, events)
	}
}

func TestReferenceListHostPrecedesClassParseAndIsLazy(t *testing.T) {
	x := legacy.TextFromString
	for _, raw := range []string{"classid=bad", "classid=9223372036854775808", "classid=875&classid=9", ""} {
		t.Run(raw, func(t *testing.T) {
			var events []string
			p := referenceListTestSteps(t, raw, &events)
			p.ClassSite = nil
			target, err := ResolveWAPReferenceList("GET", p)
			if target != nil || err == nil || errors.Is(err, ErrWAPReferenceListPending) || !reflect.DeepEqual(events, []string{"collection", "host"}) {
				t.Fatal(target, err, events)
			}
		})
	}
	for _, host := range []legacy.Text{nil, x("")} {
		var events []string
		p := referenceListTestSteps(t, "classid=bad", &events)
		p.Host = func() (legacy.Text, error) { events = append(events, "host"); return host, nil }
		target, err := ResolveWAPReferenceList("GET", p)
		if target != nil || err == nil || !reflect.DeepEqual(events, []string{"collection", "host"}) || (host == nil && err != legacy.ErrCLRNullString) || (host != nil && err == legacy.ErrCLRNullString) {
			t.Fatal(target, err, events)
		}
	}
	var events []string
	p := referenceListTestSteps(t, "siteid=1000&classid=not-an-int", &events)
	p.Host, p.ClassSite = nil, nil
	target, err := ResolveWAPReferenceList("POST", p)
	if err != nil || target.String() != "/bbs/book_list.aspx?siteid=1000&classid=not-an-int&key=" {
		t.Fatal(target.String(), err)
	}
}

func TestReferenceListNumericSiteAndConstructorBeforeParse(t *testing.T) {
	var events []string
	p := referenceListTestSteps(t, "siteid=invalid&classid=875", &events)
	p.GetPageModels = func(owner any, site int64) ([]*WAPReferencePageModel, error) {
		events = append(events, "models")
		if owner != "pm-owner" || site != 0 {
			t.Fatal(owner, site)
		}
		return nil, nil
	}
	target, err := ResolveWAPReferenceList("GET", p)
	if err != nil || target.String() != "/bbs/book_list.aspx?siteid=0&classid=875&key=" || !reflect.DeepEqual(events, []string{"collection", "numeric:invalid", "get:PM0", "new-pm", "models", "set:PM0", "auto"}) {
		t.Fatal(target.String(), err, events)
	}
	events = nil
	p = referenceListTestSteps(t, "siteid=bad&classid=875", &events)
	p.IsNumeric = func(v legacy.Text) (bool, error) { events = append(events, "numeric:"+v.String()); return true, nil }
	p.GetPageModels = nil
	target, err = ResolveWAPReferenceList("GET", p)
	if target != nil || err == nil || errors.Is(err, ErrWAPReferenceListPending) || !reflect.DeepEqual(events, []string{"collection", "numeric:bad", "get:PMbad", "new-pm"}) {
		t.Fatal(target, err, events)
	}
	events = nil
	p = referenceListTestSteps(t, "classid=875", &events)
	p.ClassSite = func(int64, legacy.Text) (legacy.Text, error) { events = append(events, "class-site"); return nil, nil }
	p.GetPageModels = func(any, int64) ([]*WAPReferencePageModel, error) { return nil, nil }
	target, err = ResolveWAPReferenceList("GET", p)
	if err != nil || target.String() != "/bbs/book_list.aspx?siteid=0&classid=875&key=" {
		t.Fatal(target, err)
	}
}

func TestReferenceListCacheMissKeepsNullAndEmptyLists(t *testing.T) {
	x := legacy.TextFromString
	for _, models := range [][]*WAPReferencePageModel{nil, {}, {{PageName: x("/unrelated"), Ver: x("3")}}} {
		var events []string
		p := referenceListTestSteps(t, "siteid=1000&classid=875", &events)
		p.GetPageModels = func(any, int64) ([]*WAPReferencePageModel, error) {
			events = append(events, "models")
			return models, nil
		}
		p.ApplicationSet = func(key legacy.Text, value any) error {
			events = append(events, "set:"+key.String())
			if models == nil {
				if value != nil {
					t.Fatal("null list did not cache null", value)
				}
			} else {
				actual, ok := value.([]*WAPReferencePageModel)
				if !ok || actual == nil || !reflect.DeepEqual(actual, models) {
					t.Fatal("empty/nonnull list became null", value)
				}
			}
			return nil
		}
		target, err := ResolveWAPReferenceList("GET", p)
		if err != nil || target.String() != "/bbs/book_list.aspx?siteid=1000&classid=875&key=" || !reflect.DeepEqual(events, []string{"collection", "numeric:1000", "get:PM1000", "new-pm", "models", "set:PM1000", "auto"}) {
			t.Fatal(target, err, events)
		}
	}
}

func TestReferenceListCacheHitReadsTwiceAndUsesFirstMatchingTemplate(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	p := referenceListTestSteps(t, "siteid=01000&classid=875&key=a%26b&page=2", &events)
	reads := 0
	p.ApplicationGet = func(key legacy.Text) (any, error) {
		reads++
		events = append(events, "get:"+key.String())
		if key.String() != "PM01000" {
			t.Fatal(key)
		}
		if reads == 1 {
			return "the first hit is not cast", nil
		}
		return []*WAPReferencePageModel{
			{PageName: x("/bbs/book_view.aspx"), Ver: x("3")},
			{PageName: x("/bbs/book_list.aspx"), Ver: x("2"), HTMLCode: x("/wrong")},
			{PageName: x("/BBS/BOOK_LIST.ASPX"), Ver: x("3"), HTMLCode: x("/first")},
			nil,
		}, nil
	}
	p.NewPageModels, p.GetPageModels, p.ApplicationSet = nil, nil, nil
	target, err := ResolveWAPReferenceList("GET", p)
	if err != nil || target.String() != "/first?route=1&siteid=01000&classid=875&key=a&b&page=2" || reads != 2 || !reflect.DeepEqual(events, []string{"collection", "numeric:01000", "get:PM01000", "get:PM01000", "auto"}) {
		t.Fatal(target, err, events)
	}
}

func TestReferenceListCacheHitNullCastAndModelErrors(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		second  any
		wantErr error
	}{
		{"null", nil, nil},
		{"typed null", ([]*WAPReferencePageModel)(nil), nil},
		{"wrong cast", "not a list", ErrWAPReferenceListPending},
		{"null row", []*WAPReferencePageModel{nil}, legacy.ErrCLRNullString},
		{"null pageName", []*WAPReferencePageModel{{PageName: nil}}, legacy.ErrCLRNullString},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			p := referenceListTestSteps(t, "siteid=1000&classid=875", &events)
			reads := 0
			p.ApplicationGet = func(legacy.Text) (any, error) {
				reads++
				if reads == 1 {
					return []*WAPReferencePageModel{{PageName: x("/unrelated")}}, nil
				}
				return tc.second, nil
			}
			p.NewPageModels, p.GetPageModels, p.ApplicationSet = nil, nil, nil
			target, err := ResolveWAPReferenceList("GET", p)
			if reads != 2 || !errors.Is(err, tc.wantErr) || (err != nil && target != nil) || (err == nil && target.String() != "/bbs/book_list.aspx?siteid=1000&classid=875&key=") {
				t.Fatal(target, err, reads)
			}
		})
	}
}

func TestReferenceListNullAutoAndHTMLCodeCompareAsSourceStrings(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	p := referenceListTestSteps(t, "siteid=1000&classid=875", &events)
	p.ApplicationGet = func(legacy.Text) (any, error) {
		return []*WAPReferencePageModel{{PageName: x("/bbs/book_list.aspx"), Ver: nil, HTMLCode: nil}}, nil
	}
	p.AutoVersion = func() (legacy.Text, error) { return nil, nil }
	target, err := ResolveWAPReferenceList("GET", p)
	if err != nil || target.String() != "?route=1&siteid=1000&classid=875&key=" {
		t.Fatal(target, err)
	}
}

func TestReferenceListDependencyFailuresStopAtOriginalBoundary(t *testing.T) {
	stop := errors.New("dependency failed")
	for _, tc := range []struct {
		name   string
		change func(*WAPReferenceListSteps)
		prefix []string
	}{
		{"collection", func(p *WAPReferenceListSteps) { p.Collection = func() (legacy.Values, error) { return nil, stop } }, nil},
		{"host", func(p *WAPReferenceListSteps) { p.Host = func() (legacy.Text, error) { return nil, stop } }, []string{"collection"}},
		{"class-site", func(p *WAPReferenceListSteps) {
			p.ClassSite = func(int64, legacy.Text) (legacy.Text, error) { return nil, stop }
		}, []string{"collection", "host"}},
		{"numeric", func(p *WAPReferenceListSteps) { p.IsNumeric = func(legacy.Text) (bool, error) { return false, stop } }, []string{"collection", "host", "class-site"}},
		{"get", func(p *WAPReferenceListSteps) { p.ApplicationGet = func(legacy.Text) (any, error) { return nil, stop } }, []string{"collection", "host", "class-site", "numeric:1000"}},
		{"new", func(p *WAPReferenceListSteps) { p.NewPageModels = func() (any, error) { return nil, stop } }, []string{"collection", "host", "class-site", "numeric:1000", "get:PM1000"}},
		{"models", func(p *WAPReferenceListSteps) {
			p.GetPageModels = func(any, int64) ([]*WAPReferencePageModel, error) { return nil, stop }
		}, []string{"collection", "host", "class-site", "numeric:1000", "get:PM1000", "new-pm"}},
		{"set", func(p *WAPReferenceListSteps) { p.ApplicationSet = func(legacy.Text, any) error { return stop } }, []string{"collection", "host", "class-site", "numeric:1000", "get:PM1000", "new-pm", "models"}},
		{"auto", func(p *WAPReferenceListSteps) { p.AutoVersion = func() (legacy.Text, error) { return nil, stop } }, []string{"collection", "host", "class-site", "numeric:1000", "get:PM1000", "new-pm", "models", "set:PM1000"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			p := referenceListTestSteps(t, "classid=875", &events)
			tc.change(&p)
			target, err := ResolveWAPReferenceList("GET", p)
			if target != nil || err != stop || !reflect.DeepEqual(events, tc.prefix) {
				t.Fatal(target, err, events)
			}
		})
	}
}

func TestReferenceListMissingAdaptersAreReachedLazily(t *testing.T) {
	for _, change := range []func(*WAPReferenceListSteps){
		func(p *WAPReferenceListSteps) { p.Collection = nil },
		func(p *WAPReferenceListSteps) { p.Host = nil },
		func(p *WAPReferenceListSteps) { p.ClassSite = nil },
		func(p *WAPReferenceListSteps) { p.IsNumeric = nil },
		func(p *WAPReferenceListSteps) { p.ApplicationGet = nil },
		func(p *WAPReferenceListSteps) { p.NewPageModels = nil },
		func(p *WAPReferenceListSteps) { p.GetPageModels = nil },
		func(p *WAPReferenceListSteps) { p.ApplicationSet = nil },
		func(p *WAPReferenceListSteps) { p.AutoVersion = nil },
	} {
		var events []string
		p := referenceListTestSteps(t, "classid=875", &events)
		change(&p)
		target, err := ResolveWAPReferenceList("GET", p)
		if target != nil || !errors.Is(err, ErrWAPReferenceListPending) {
			t.Fatal(target, err)
		}
	}
}

func TestReferenceListUnknownMethodAndUnsupportedNames(t *testing.T) {
	for _, method := range []string{"", "PUT", "HEAD"} {
		var events []string
		p := referenceListTestSteps(t, "siteid=1000&classid=875", &events)
		p.Collection = nil
		target, err := ResolveWAPReferenceList(method, p)
		if target != nil || err == nil || errors.Is(err, ErrWAPReferenceListPending) || !reflect.DeepEqual(events, []string{"host"}) {
			t.Fatal(target, err, events)
		}
	}
	var events []string
	p := referenceListTestSteps(t, "siteid=1000&classid=875&%u212aey=secret", &events)
	target, err := ResolveWAPReferenceList("GET", p)
	if target != nil || !errors.Is(err, ErrWAPReferenceListPending) || !reflect.DeepEqual(events, []string{"collection"}) {
		t.Fatal(target, err, events)
	}
}
