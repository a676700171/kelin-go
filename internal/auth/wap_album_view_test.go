package auth

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func albumViewQuery(t *testing.T, raw string) legacy.Values {
	t.Helper()
	values, err := legacy.ParseRequestValues(raw, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return values.Query
}

func albumViewTestSteps(t *testing.T, values legacy.Values, events *[]string) WAPAlbumViewSteps {
	t.Helper()
	return WAPAlbumViewSteps{
		IsNumeric: func(value legacy.Text) (bool, error) {
			*events = append(*events, "numeric")
			if value == nil || len(value) != 0 {
				t.Fatal("only the initial nonnull empty id is checked", value)
			}
			return legacy.CLRIsNumericZhCN(value)
		},
		Collection: func() (legacy.Values, error) {
			*events = append(*events, "collection")
			return values, nil
		},
		NewBook: func() (any, error) {
			*events = append(*events, "new-book")
			return "album", nil
		},
		GetBook: func(owner any, id int64) (*WAPAlbumBook, error) {
			if owner != "album" {
				t.Fatal("saved album owner changed", owner)
			}
			*events = append(*events, "book:"+strconv.FormatInt(id, 10))
			return &WAPAlbumBook{UserID: 42, ClassID: 73}, nil
		},
	}
}

func TestWAPAlbumViewInitialNumericDefaultAndMethodOrder(t *testing.T) {
	for _, method := range []string{"GET", "POST", "get", "pOsT", "HEAD", "PUT"} {
		t.Run(method, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, nil, &events)
			want := []string{"numeric", "collection", "new-book", "book:0"}
			if method == "HEAD" || method == "PUT" {
				p.Collection = func() (legacy.Values, error) {
					t.Fatal("non-GET/POST must not enumerate a collection")
					return nil, nil
				}
				want = []string{"numeric", "new-book", "book:0"}
			}
			target, body, err := ResolveWAPAlbumView(method, p)
			if err != nil || body != nil || target.String() != "/album/book_view.aspx?siteid=42&classid=73&id=0" || !reflect.DeepEqual(events, want) {
				t.Fatal(target.String(), body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewOrderedASCIIAllKeysAndEncodedValues(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			values := albumViewQuery(t, "ID=568&siteid=999&A=hello+world&ignored=&a=%2b&unnamed&b=%u4e2d&=last&k%26y=%26%3d%3f%2b%25%2f")
			var events []string
			p := albumViewTestSteps(t, values, &events)
			target, body, err := ResolveWAPAlbumView(method, p)
			want := "/album/book_view.aspx?siteid=42&classid=73&id=568&A=hello+world%2c%2b&b=%e4%b8%ad&=last&k&y=%26%3d%3f%2b%25%2f"
			if err != nil || body != nil || target.String() != want || !reflect.DeepEqual(events, []string{"numeric", "collection", "new-book", "book:568"}) {
				t.Fatal(target.String(), body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewConsumesOnlyCallerSelectedCollection(t *testing.T) {
	values, err := legacy.ParseRequestValues("id=568&siteid=42&classid=73&q=query", []byte("id=777&siteid=84&classid=96&f=form"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	// The HTTP caller owns Query-versus-Form selection; this API receives one
	// collection and must not introduce a merged Request/GetRequestValue path.
	for _, tc := range []struct {
		method string
		values legacy.Values
		want   string
	}{
		{"GET", values.Query, "/album/book_view.aspx?siteid=42&classid=73&id=568&q=query"},
		{"POST", values.Form, "/album/book_view.aspx?siteid=84&classid=96&id=777&f=form"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, tc.values, &events)
			p.NewBook, p.GetBook = nil, nil
			target, body, err := ResolveWAPAlbumView(tc.method, p)
			if err != nil || body != nil || target.String() != tc.want || !reflect.DeepEqual(events, []string{"numeric", "collection"}) {
				t.Fatal(target.String(), body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewExplicitFieldsBypassLookupAndFurtherNumericChecks(t *testing.T) {
	for _, tc := range []struct {
		name, raw, want string
	}{
		{"duplicates", "ID=9&id=8&SITEID=0042&CLASSID=0073&x=a%26b", "siteid=0042&classid=0073&id=9,8&x=a%26b"},
		{"nonnumeric", "id=bad&siteid=not-a-site&classid=not-a-class", "siteid=not-a-site&classid=not-a-class&id=bad"},
		{"overflow", "id=9223372036854775808&siteid=42&classid=73", "siteid=42&classid=73&id=9223372036854775808"},
		{"empty-id", "id=&siteid=0&classid=0", "siteid=0&classid=0&id="},
		{"missing-id", "siteid=42&classid=73", "siteid=42&classid=73&id=0"},
		{"untrimmed-fields", "id=bad&siteid=+&classid=+", "siteid= &classid= &id=bad"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, tc.raw), &events)
			p.NewBook, p.GetBook = nil, nil
			target, body, err := ResolveWAPAlbumView("GET", p)
			if err != nil || body != nil || target.String() != "/album/book_view.aspx?"+tc.want || !reflect.DeepEqual(events, []string{"numeric", "collection"}) {
				t.Fatal(target.String(), body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewEitherMissingFieldReplacesBoth(t *testing.T) {
	for _, raw := range []string{"id=568", "id=568&siteid=999", "id=568&classid=999", "id=568&siteid=&classid=999", "id=568&siteid=999&classid="} {
		t.Run(raw, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, raw), &events)
			target, body, err := ResolveWAPAlbumView("GET", p)
			if err != nil || body != nil || target.String() != "/album/book_view.aspx?siteid=42&classid=73&id=568" || !reflect.DeepEqual(events, []string{"numeric", "collection", "new-book", "book:568"}) {
				t.Fatal(target.String(), body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewMissingRecordExactHTMLAndRawID(t *testing.T) {
	for _, tc := range []struct {
		raw, id string
	}{
		{"id=568", "568"},
		{"id=+%2b00568+", " +00568 "},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, tc.raw), &events)
			p.GetBook = func(owner any, id int64) (*WAPAlbumBook, error) {
				if owner != "album" || id != 568 {
					t.Fatal(owner, id)
				}
				events = append(events, "book:568")
				return nil, nil
			}
			target, body, err := ResolveWAPAlbumView("GET", p)
			want := "<html><title>\u63d0\u793a</title><body>\u62b1\u6b49\uff0c\u627e\u4e0d\u5230ID=" + tc.id + "\u6b64\u8bb0\u5f55\uff01<br/><br/><a href=\"javascript:;\" onClick=\"javascript:history.back(-1);\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"/\">\u8fd4\u56de\u9996\u9875</a></body></html>"
			if err != nil || target != nil || body.String() != want || !reflect.DeepEqual(events, []string{"numeric", "collection", "new-book", "book:568"}) {
				t.Fatal(target, body.String(), events, err)
			}
		})
	}
}

func TestWAPAlbumViewDependencyFailuresPreserveFirstError(t *testing.T) {
	marker := errors.New("album wrapper dependency failed")
	for _, stage := range []string{"numeric", "collection", "new-book", "book"} {
		t.Run(stage, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, "id=568"), &events)
			want := []string{"numeric", "collection", "new-book", "book:568"}
			switch stage {
			case "numeric":
				p.IsNumeric = func(value legacy.Text) (bool, error) {
					events = append(events, "numeric")
					if value == nil || len(value) != 0 {
						t.Fatal(value)
					}
					return false, marker
				}
				want = want[:1]
			case "collection":
				p.Collection = func() (legacy.Values, error) { events = append(events, "collection"); return nil, marker }
				want = want[:2]
			case "new-book":
				p.NewBook = func() (any, error) { events = append(events, "new-book"); return nil, marker }
				want = want[:3]
			case "book":
				p.GetBook = func(any, int64) (*WAPAlbumBook, error) { events = append(events, "book:568"); return nil, marker }
			}
			target, body, err := ResolveWAPAlbumView("GET", p)
			if err != marker || target != nil || body != nil || !reflect.DeepEqual(events, want) {
				t.Fatal(target, body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewLookupParsesAfterConstructionAndBeforeNullReceiver(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		owner     any
		want      error
	}{
		{"format", "id=bad", "album", legacy.ErrCLRFormat},
		{"overflow", "id=9223372036854775808", "album", legacy.ErrCLROverflow},
		{"duplicate-id", "id=568&id=499", "album", legacy.ErrCLRFormat},
		{"empty-id", "id=", "album", legacy.ErrCLRFormat},
		{"null-owner", "id=568", nil, legacy.ErrCLRNullString},
		{"typed-null-owner", "id=568", (*WAPAlbumBook)(nil), legacy.ErrCLRNullString},
		{"parse-before-null", "id=bad", nil, legacy.ErrCLRFormat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, tc.raw), &events)
			p.NewBook = func() (any, error) { events = append(events, "new-book"); return tc.owner, nil }
			p.GetBook = func(any, int64) (*WAPAlbumBook, error) {
				t.Fatal("lookup reached after invalid argument or null receiver")
				return nil, nil
			}
			target, body, err := ResolveWAPAlbumView("GET", p)
			if !errors.Is(err, tc.want) || target != nil || body != nil || !reflect.DeepEqual(events, []string{"numeric", "collection", "new-book"}) {
				t.Fatal(target, body, events, err)
			}
		})
	}
}

func TestWAPAlbumViewMissingStepsAndUnicodeNamesStayPending(t *testing.T) {
	for _, stage := range []string{"numeric", "collection", "new-book", "book", "unicode-name"} {
		t.Run(stage, func(t *testing.T) {
			var events []string
			p := albumViewTestSteps(t, albumViewQuery(t, "id=568"), &events)
			var want []string
			switch stage {
			case "numeric":
				p.IsNumeric = nil
			case "collection":
				p.Collection = nil
				want = []string{"numeric"}
			case "new-book":
				p.NewBook = nil
				want = []string{"numeric", "collection"}
			case "book":
				p.GetBook = nil
				want = []string{"numeric", "collection", "new-book"}
			case "unicode-name":
				p = albumViewTestSteps(t, albumViewQuery(t, "id=568&%u212aid=1"), &events)
				want = []string{"numeric", "collection"}
			}
			target, body, err := ResolveWAPAlbumView("GET", p)
			if !errors.Is(err, ErrWAPAlbumViewPending) || target != nil || body != nil || !reflect.DeepEqual(events, want) {
				t.Fatal(target, body, events, err)
			}
		})
	}
}
