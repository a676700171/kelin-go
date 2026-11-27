package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkColumnQueryUsesOriginalClassHostAndQueryProjection(t *testing.T) {
	x := legacy.TextFromString
	values, err := legacy.ParseRequestValues("siteid=9999&CLASSID=%2B0891&page=2&action=search&go=first&siteurl=a%26siteid%3D5678&sitename=&gettotal=12&type=title&key=a%2Bb%26go%3Dwrong&sid=drop&other=drop", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	query, err := resolveNativeWAPLinkColumnQuery(values.Query, func() (legacy.Text, error) {
		calls = append(calls, "host")
		return x("127.0.0.1:8080"), nil
	}, func(class int64, domain legacy.Text) (legacy.Text, error) {
		calls = append(calls, "site")
		if class != 891 || domain.String() != "127.0.0.1:8080" {
			t.Fatalf("lookup identity changed: class=%d host=%q", class, domain)
		}
		return x("1000"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := legacy.Values{
		{Name: x("siteid"), Value: x("1000")},
		{Name: x("classid"), Value: x("+0891")},
		{Name: x("page"), Value: x("2")},
		{Name: x("action"), Value: x("search")},
		{Name: x("go"), Value: x("first")},
		{Name: x("siteurl"), Value: x("a&siteid=5678")},
		{Name: x("getTotal"), Value: x("12")},
		{Name: x("key"), Value: x("a+b&go=wrong")},
		{Name: x("type"), Value: x("title")},
	}
	if !reflect.DeepEqual(query, want) || !reflect.DeepEqual(calls, []string{"host", "site"}) {
		t.Fatalf("query projection or callback order differs: %#v %v", query, calls)
	}
}

func TestNativeWAPLinkColumnQueryDefaultsInvalidClassesToZero(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ name, query string }{
		{"absent", ""},
		{"empty", "classid="},
		{"fraction", "classid=2.5"},
		{"negative-zero", "classid=-0"},
		{"overflow", "classid=9223372036854775808"},
		{"joined-duplicate", "classid=8&ClassID=9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, err := legacy.ParseRequestValues(tc.query, nil, "utf-8")
			if err != nil {
				t.Fatal(err)
			}
			query, err := resolveNativeWAPLinkColumnQuery(input.Query,
				func() (legacy.Text, error) { return x("example.test"), nil },
				func(class int64, _ legacy.Text) (legacy.Text, error) {
					if class != 0 {
						t.Fatalf("lookup class=%d, want 0", class)
					}
					return x("1000"), nil
				})
			if err != nil || query.Get("classid").String() != "0" {
				t.Fatalf("invalid class did not resolve as original zero: %#v %v", query, err)
			}
		})
	}
}

func TestNativeWAPLinkColumnTransferKeepsRequestSessionFormAndResponse(t *testing.T) {
	x := legacy.TextFromString
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "http://loopback.test:8080"+NativeWAPLinkColumnPath+"?go=first&classid=891", nil)
	r := c.Request
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	if _, err := h.Values(); err != nil {
		t.Fatal(err)
	}
	form := legacy.Values{{Name: x("existing"), Value: x("value")}}
	h.values.Form = form
	session := &ASPNETSession{}
	h.referenceSession = session
	stop := errors.New("target result")
	resolve := func(class int64, domain legacy.Text) (legacy.Text, error) {
		if class != 891 || domain.String() != "loopback.test:8080" {
			t.Fatal("transfer did not use the request host and class")
		}
		return x("1000"), nil
	}
	if err := transferNativeWAPLinkColumnEntry(h, resolve, func() error {
		got, err := h.Values()
		if err != nil || got.Query.Get("siteid").String() != "1000" || got.Query.Get("go").String() != "first" || !reflect.DeepEqual(got.Form, form) {
			t.Fatalf("target did not receive transfer values: %#v %v", got, err)
		}
		if h.referenceSession != session || c.Request != r || r.URL.RawQuery != "go=first&classid=891" || r.URL.Path != NativeWAPLinkColumnPath || h.ended || h.committed || recorder.Header().Get("Location") != "" {
			t.Fatal("transfer changed the request, response, or Session owner")
		}
		return stop
	}); err != stop {
		t.Fatalf("target error changed: %v", err)
	}
	if err := transferNativeWAPLinkColumnEntry(h, resolve, func() error { t.Fatal("reentered the target"); return nil }); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatalf("reentering transfer must be rejected: %v", err)
	}
}

func TestNativeWAPLinkColumnTransferRejectsOtherPathsAndMethods(t *testing.T) {
	for _, item := range []struct{ method, path string }{
		{http.MethodGet, NativeWAPLinkListPath},
		{http.MethodGet, "/link/%63olumn.html"},
		{http.MethodPost, NativeWAPLinkColumnPath},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(item.method, item.path, nil)
		err := transferNativeWAPLinkColumnEntry(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), func(int64, legacy.Text) (legacy.Text, error) {
			t.Fatal("lookup was reached without the exact route")
			return nil, nil
		}, func() error { t.Fatal("unexpected target"); return nil })
		if !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("unexpected boundary error: %v", err)
		}
	}
}
