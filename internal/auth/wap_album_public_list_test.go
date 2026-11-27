package auth

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type albumPublicListFixture struct {
	p           WAPAlbumPublicListSteps
	query, form legacy.Values
	events      []string
}

func newAlbumPublicListFixture(t *testing.T, query, form string) *albumPublicListFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &albumPublicListFixture{query: albumViewQuery(t, query), form: albumViewQuery(t, form)}
	f.p = WAPAlbumPublicListSteps{
		Collection: func(post bool) (legacy.Values, error) {
			if post {
				f.events = append(f.events, "form")
				return f.form, nil
			}
			f.events = append(f.events, "query")
			return f.query, nil
		},
		Lower: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lower:"+v.String())
			return legacy.CLRLowerZhCN(v)
		},
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "encode:"+v.String())
			if v == nil {
				return nil, nil
			}
			return x(legacy.URLEncode(v)), nil
		},
		Host: func() (legacy.Text, error) { f.events = append(f.events, "host"); return x("host:8080"), nil },
		ClassSite: func(id int64, host legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "class-site:"+strconv.FormatInt(id, 10)+":"+host.String())
			return x("1000"), nil
		},
	}
	return f
}

func TestWAPAlbumPublicListCollectionChoiceAndMethodReadOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		method, want string
		events       []string
	}{
		{"GET", "/album/book_list.aspx?siteid=1000&classid=875", []string{"lower:GET", "query", "lower:siteid", "lower:classid", "lower:classid", "lower:GET"}},
		{"pOsT", "/album/book_list.aspx?siteid=2000&classid=876", []string{"lower:pOsT", "lower:pOsT", "form", "lower:siteid", "lower:classid", "lower:classid"}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, "siteid=1000&classid=875", "siteid=2000&classid=876")
			f.p.Host, f.p.ClassSite, f.p.URLEncode = nil, nil, nil
			got, err := ResolveWAPAlbumPublicList(x(tc.method), f.p)
			if err != nil || got.String() != tc.want || !reflect.DeepEqual(f.events, tc.events) {
				t.Fatal(got, err, f.events)
			}
		})
	}
	for _, method := range []string{"HEAD", "", " GET "} {
		f := newAlbumPublicListFixture(t, "siteid=1000", "siteid=2000")
		f.p.Collection = nil
		got, err := ResolveWAPAlbumPublicList(x(method), f.p)
		if got != nil || !errors.Is(err, legacy.ErrCLRFormat) || !reflect.DeepEqual(f.events, []string{"lower:" + method, "lower:" + method, "host"}) {
			t.Fatal("non-GET/POST must not read either collection", method, got, err, f.events)
		}
	}
}

func TestWAPAlbumPublicListOrderedKeysDuplicatesAndExtraEncoding(t *testing.T) {
	x := legacy.TextFromString
	const raw = "SITEID=%2B01000&CLASSID=875&A=hello+world&ignored=&a=%2b&unnamed&b=%u4e2d&=last&classid=9&k%26y=%26%3d%3f%2b%25%2f"
	for _, method := range []string{"GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, raw, raw)
			f.p.Host, f.p.ClassSite = nil, nil
			got, err := ResolveWAPAlbumPublicList(x(method), f.p)
			want := "/album/book_list.aspx?siteid=+01000&classid=875,9&A=hello+world%2c%2b&b=%e4%b8%ad&=last&k&y=%26%3d%3f%2b%25%2f"
			if err != nil || got.String() != want {
				t.Fatal(got, err)
			}
			var encodes []string
			for _, event := range f.events {
				if len(event) >= 7 && event[:7] == "encode:" {
					encodes = append(encodes, event)
				}
				if event == "lower:a" || event == "lower:classid" || event == "lower:unnamed" {
					t.Fatal("AllKeys duplicate/null key was enumerated", event)
				}
			}
			if !reflect.DeepEqual(encodes, []string{"encode:hello world,+", "encode:\u4e2d", "encode:last", "encode:&=?+%/"}) {
				t.Fatal(encodes)
			}
		})
	}
}

func TestWAPAlbumPublicListNullEmptyAndMixedNullValues(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name     string
		values   legacy.Values
		want     string
		fallback bool
		encoded  []legacy.Text
	}{
		{"null-site", legacy.Values{{Name: x("siteid"), Value: nil}, {Name: x("classid"), Value: x("bad")}}, "/album/book_list.aspx?siteid=&classid=bad", false, nil},
		{"empty-site", legacy.Values{{Name: x("siteid"), Value: x("")}, {Name: x("classid"), Value: x("875")}}, "/album/book_list.aspx?siteid=1000&classid=875", true, nil},
		{"null-class", legacy.Values{{Name: x("siteid"), Value: x("1000")}, {Name: x("classid"), Value: nil}}, "/album/book_list.aspx?siteid=1000&classid=", false, nil},
		{"all-null-extra", legacy.Values{{Name: x("siteid"), Value: x("1000")}, {Name: x("X"), Value: nil}, {Name: x("x"), Value: nil}}, "/album/book_list.aspx?siteid=1000&classid=&X=", false, []legacy.Text{nil}},
		{"empty-extra", legacy.Values{{Name: x("siteid"), Value: x("1000")}, {Name: x("x"), Value: x("")}}, "/album/book_list.aspx?siteid=1000&classid=", false, nil},
		{"mixed-null", legacy.Values{{Name: x("siteid"), Value: nil}, {Name: x("SITEID"), Value: x("1000")}, {Name: x("X"), Value: nil}, {Name: x("x"), Value: x("A")}, {Name: x("X"), Value: nil}, {Name: x("x"), Value: x("")}, {Name: x("x"), Value: x("B")}}, "/album/book_list.aspx?siteid=1000&classid=&X=A%2c%2cB", false, []legacy.Text{x("A,,B")}},
		{"empty-duplicates", legacy.Values{{Name: x("siteid"), Value: x("1000")}, {Name: x("X"), Value: x("")}, {Name: x("x"), Value: x("")}}, "/album/book_list.aspx?siteid=1000&classid=&X=%2c", false, []legacy.Text{x(",")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, "", "")
			f.query = tc.values
			if !tc.fallback {
				f.p.Host, f.p.ClassSite = nil, nil
			}
			var encoded []legacy.Text
			encoder := f.p.URLEncode
			f.p.URLEncode = func(value legacy.Text) (legacy.Text, error) { encoded = append(encoded, value); return encoder(value) }
			got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
			if err != nil || got.String() != tc.want || !reflect.DeepEqual(encoded, tc.encoded) {
				t.Fatal(got, err, encoded, tc.encoded)
			}
		})
	}
}

func TestWAPAlbumPublicListIndependentLowerCallbacksAndBothCollections(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumPublicListFixture(t, "siteid=1000&classid=875&Q=before", "siteid=2000&q=after")
	methodReads := 0
	f.p.Lower = func(value legacy.Text) (legacy.Text, error) {
		if value.String() == "FLIP" {
			methodReads++
			f.events = append(f.events, "method:"+strconv.Itoa(methodReads))
			if methodReads == 1 {
				return x("get"), nil
			}
			return x("post"), nil
		}
		return legacy.CLRLowerZhCN(value)
	}
	f.p.Host, f.p.ClassSite = nil, nil
	got, err := ResolveWAPAlbumPublicList(x("FLIP"), f.p)
	if err != nil || got.String() != "/album/book_list.aspx?siteid=2000&classid=875&Q=before&q=after" || !reflect.DeepEqual(f.events, []string{"method:1", "query", "encode:before", "method:2", "form", "encode:after"}) {
		t.Fatal("second method Lower must run after the entire GET branch", got, err, f.events)
	}
	f = newAlbumPublicListFixture(t, "probe=v", "")
	fieldReads := 0
	f.p.Lower = func(value legacy.Text) (legacy.Text, error) {
		if value.String() == "probe" {
			fieldReads++
			if fieldReads == 1 {
				return x("other"), nil
			}
			return x("classid"), nil
		}
		return legacy.CLRLowerZhCN(value)
	}
	f.p.URLEncode = nil
	got, err = ResolveWAPAlbumPublicList(x("GET"), f.p)
	if got != nil || !errors.Is(err, legacy.ErrCLRInt64ArgumentNull) || fieldReads != 2 || !reflect.DeepEqual(f.events, []string{"query", "host"}) {
		t.Fatal("class comparison must call Lower again and Get the fixed classid key", got, err, fieldReads, f.events)
	}
}

func TestWAPAlbumPublicListHostBeforeParseAndRawTransferFields(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("host failed")
	for _, tc := range []struct {
		name             string
		host             legacy.Text
		hostErr, wantErr error
		class            legacy.Text
	}{
		{"host-error", x("host"), stop, stop, x("bad")},
		{"null-host", nil, nil, legacy.ErrCLRNullString, x("bad")},
		{"empty-host", x(""), nil, legacy.ErrCLRFormat, x("bad")},
		{"null-class", x("host"), nil, legacy.ErrCLRInt64ArgumentNull, nil},
		{"overflow", x("host"), nil, legacy.ErrCLROverflow, x("9223372036854775808")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, "", "")
			f.query = legacy.Values{{Name: x("classid"), Value: tc.class}}
			f.p.Host = func() (legacy.Text, error) { f.events = append(f.events, "host"); return tc.host, tc.hostErr }
			f.p.ClassSite = nil
			got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
			if got != nil || !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(f.events, []string{"lower:GET", "query", "lower:classid", "lower:classid", "lower:GET", "host"}) {
				t.Fatal(got, err, f.events)
			}
		})
	}
	f := newAlbumPublicListFixture(t, "classid=%2B00875", "")
	f.p.ClassSite = func(id int64, host legacy.Text) (legacy.Text, error) {
		if id != 875 || host.String() != "host:8080" {
			t.Fatal(id, host)
		}
		return nil, nil
	}
	got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
	if err != nil || got.String() != "/album/book_list.aspx?siteid=&classid=+00875" {
		t.Fatal("null ClassSite must concatenate without revalidation", got, err)
	}
	f = newAlbumPublicListFixture(t, "", "")
	site, class := legacy.Text{'&', 'x', '=', 0xd800}, x("not numeric &raw=1")
	f.query = legacy.Values{{Name: x("siteid"), Value: site}, {Name: x("classid"), Value: class}}
	f.p.Host, f.p.ClassSite, f.p.URLEncode = nil, nil, nil
	got, err = ResolveWAPAlbumPublicList(x("GET"), f.p)
	want := concatWAPGateText(x("/album/book_list.aspx?siteid="), site, x("&classid="), class)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("site/class must not be parsed, normalized or encoded", got, err)
	}
}

func TestWAPAlbumPublicListExceptionPropagationAndNoPartialTarget(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("bridge primitive failed")
	for _, stage := range []string{"first-lower", "collection", "field-lower", "encode", "second-lower", "host", "class-site"} {
		t.Run(stage, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, "classid=875&x=v", "")
			var trace []string
			methodReads := 0
			f.p.Lower = func(value legacy.Text) (legacy.Text, error) {
				if value.String() == "GET" {
					methodReads++
					trace = append(trace, "method:"+strconv.Itoa(methodReads))
					if stage == "first-lower" && methodReads == 1 || stage == "second-lower" && methodReads == 2 {
						return nil, stop
					}
				} else {
					trace = append(trace, "field")
					if stage == "field-lower" {
						return nil, stop
					}
				}
				return legacy.CLRLowerZhCN(value)
			}
			f.p.Collection = func(bool) (legacy.Values, error) {
				trace = append(trace, "collection")
				if stage == "collection" {
					return nil, stop
				}
				return f.query, nil
			}
			f.p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
				trace = append(trace, "encode")
				if stage == "encode" {
					return nil, stop
				}
				return x(legacy.URLEncode(value)), nil
			}
			f.p.Host = func() (legacy.Text, error) {
				trace = append(trace, "host")
				if stage == "host" {
					return nil, stop
				}
				return x("host"), nil
			}
			f.p.ClassSite = func(int64, legacy.Text) (legacy.Text, error) { trace = append(trace, "class-site"); return nil, stop }
			got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
			want := map[string][]string{
				"first-lower": {"method:1"}, "collection": {"method:1", "collection"}, "field-lower": {"method:1", "collection", "field"},
				"encode":       {"method:1", "collection", "field", "field", "field", "field", "encode"},
				"second-lower": {"method:1", "collection", "field", "field", "field", "field", "encode", "method:2"},
				"host":         {"method:1", "collection", "field", "field", "field", "field", "encode", "method:2", "host"},
				"class-site":   {"method:1", "collection", "field", "field", "field", "field", "encode", "method:2", "host", "class-site"},
			}[stage]
			if got != nil || err != stop || !reflect.DeepEqual(trace, want) {
				t.Fatal(got, err, trace, want)
			}
		})
	}
}

func TestWAPAlbumPublicListNullMethodAndLazyMissingDependencies(t *testing.T) {
	x := legacy.TextFromString
	if got, err := ResolveWAPAlbumPublicList(nil, WAPAlbumPublicListSteps{}); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(got, err)
	}
	for _, stage := range []string{"lower", "collection", "encode", "host", "class-site"} {
		t.Run(stage, func(t *testing.T) {
			f := newAlbumPublicListFixture(t, "classid=875&x=v", "")
			switch stage {
			case "lower":
				f.p.Lower = nil
			case "collection":
				f.p.Collection = nil
			case "encode":
				f.p.URLEncode = nil
			case "host":
				f.p.Host = nil
			case "class-site":
				f.p.ClassSite = nil
			}
			got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
			if got != nil || !errors.Is(err, ErrWAPAlbumPublicListPending) {
				t.Fatal(got, err)
			}
		})
	}
	f := newAlbumPublicListFixture(t, "siteid=1000&classid=bad&x=", "")
	f.p.Host, f.p.ClassSite, f.p.URLEncode = nil, nil, nil
	got, err := ResolveWAPAlbumPublicList(x("GET"), f.p)
	if err != nil || got.String() != "/album/book_list.aspx?siteid=1000&classid=bad" {
		t.Fatal(got, err)
	}
	f = newAlbumPublicListFixture(t, "siteid=1000&x=v", "")
	f.p.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	got, err = ResolveWAPAlbumPublicList(x("GET"), f.p)
	if err != nil || got.String() != "/album/book_list.aspx?siteid=1000&classid=&x=" {
		t.Fatal("null encoder result must append as empty", got, err)
	}
}
