package httpapp

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type referenceListDispatchFlow struct {
	bookListDispatchFlow
	wrapper, reply func(*gin.Context) error
}

func (f referenceListDispatchFlow) ServeWAPReferenceList(c *gin.Context) error { return f.wrapper(c) }
func (f referenceListDispatchFlow) ServeWAPBookReply(c *gin.Context) error     { return f.reply(c) }

func TestReferenceListAndReplyAliasesPreserveRawRequest(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, tc := range []struct {
			path, target, query string
			reply               bool
		}{
			{"/bbslist-875-1.html", "/bbs/list.aspx", "classid=875&page=1", false},
			{"/BBSLIST-00875.HTML", "/bbs/list.aspx", "classid=00875", false},
			{"/bbsre-1000-875-499-1.html", "/bbs/book_re.aspx", "siteid=1000&classid=875&id=499&page=1", true},
		} {
			t.Run(method+tc.path, func(t *testing.T) {
				path := tc.path + "?action=class&page=8&x=%2526&X=+"
				r := httptest.NewRequest(method, path, strings.NewReader("classid=42&siteid=1000&key=form"))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "kept=opaque")
				calls := 0
				serve := func(c *gin.Context) error {
					calls++
					if c.Request != r || r.RequestURI != path || r.URL.Path != tc.target || r.URL.RawQuery != tc.query+"&action=class&page=8&x=%2526&X=+" || r.Header.Get("Cookie") != "kept=opaque" {
						t.Fatal(r.URL)
					}
					v, err := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}).Values()
					if err != nil || v.Query.Get("x").String() != "%26, " {
						t.Fatal(v, err)
					}
					if method == "POST" && v.Form.Get("classid").String() != "42" {
						t.Fatal("form overwritten", v)
					}
					c.Header("Set-Cookie", "source=1")
					c.Status(200)
					_, err = c.Writer.WriteString("dynamic original handler")
					return err
				}
				flow := referenceListDispatchFlow{bookListDispatchFlow: bookListDispatchFlow{serve: func(*gin.Context) error { t.Fatal("wrapper bypassed"); return nil }}, wrapper: serve, reply: serve}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "dynamic original handler" || w.Header().Get("Location") != "" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			})
		}
	}
}

func TestReferenceListCanonicalAndFailureAreNotBlankSuccess(t *testing.T) {
	for _, path := range []string{"/bbs/list.aspx?classid=875", "/BBS/LIST.ASPX?classid=875", "/bbslist-875.html"} {
		calls := 0
		flow := referenceListDispatchFlow{wrapper: func(*gin.Context) error { calls++; return auth.ErrWAPReferenceListPending }}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if calls != 1 || w.Code != 503 || w.Header().Get("Location") != "" {
			t.Fatal(path, calls, w.Code)
		}
	}
	for _, path := range []string{"/bbslist-875%2D1.html", "/bbsre-1000-875-499.html", "/bbsre-1000-875-499-1.html/"} {
		flow := referenceListDispatchFlow{wrapper: func(*gin.Context) error { t.Fatal("malformed list"); return nil }, reply: func(*gin.Context) error { t.Fatal("malformed reply"); return nil }}
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestReferenceListTransferKeepsFormPathAndRawQuerySemantics(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "/bbs/list.aspx?classid=875&key=old", strings.NewReader("classid=42&key=form"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.Request.Header.Set("Cookie", "identity=kept")
		c.Request.RequestURI = "/bbslist-875-1.html?key=old"
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		before, err := h.Values()
		if err != nil {
			t.Fatal(err)
		}
		r, original := c.Request, *c.Request.URL
		calls := 0
		err = transferWAPReferenceList(h, legacy.TextFromString("/bbs/book_list.aspx?siteid=1000&classid=875&key=a+b&injected=1&page=2"), func(same *WAPHomepageHTTP) error {
			calls++
			v, err := same.Values()
			path, _ := same.Path()
			raw, _ := same.RawURL()
			if err != nil || same != h || !reflect.DeepEqual(v.Form, before.Form) || v.Query.Get("key").String() != "a b" || v.Query.Get("injected").String() != "1" || path.String() != "/bbs/list.aspx" || raw.String() != r.RequestURI || c.Request != r || !reflect.DeepEqual(*r.URL, original) || r.Header.Get("Cookie") != "identity=kept" {
				t.Fatal(v, err)
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatal(err, calls)
		}
	}
	for _, target := range []string{"/custom/list.aspx", "https://external.invalid/bbs/book_list.aspx", "/bbs/%62ook_list.aspx", "/bbs/book_list.aspx#fragment"} {
		if err := transferWAPReferenceList(nil, legacy.TextFromString(target), nil); !errors.Is(err, auth.ErrWAPReferenceListPending) {
			t.Fatal(target, err)
		}
	}
}

func TestReferenceWrapperVersionMapsOnlySourceWMLOutcomes(t *testing.T) {
	f := runtimeWAPRender(t)
	one, four := "wml-agent", "save-agent"
	var err error
	f.WAPSettings, err = legacy.NewAppSettings(map[string]*string{"KL_GoVersion1": &one, "KL_GoVersion4": &four})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ ua, want string }{{"", "2"}, {"unmatched-agent", "2"}, {one, "2"}, {four, "4"}} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/bbs/list.aspx?classid=875", nil)
		c.Request.Header.Set("User-Agent", tc.ua)
		got, err := f.referenceWrapperVersion(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
		if err != nil || got.String() != tc.want {
			t.Fatal(got, err)
		}
	}
}

func TestReferenceListTransferQueryMatchesFrameworkStringVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference_transfer_query_20261109.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	wantHash := [32]byte{0xc7, 0x22, 0x67, 0xb6, 0xff, 0xaa, 0x15, 0xa1, 0xae, 0xc9, 0x8a, 0x94, 0x26, 0x1e, 0x8a, 0xde, 0x70, 0x2c, 0xaf, 0x82, 0xfb, 0xae, 0xfd, 0xe7, 0x74, 0xae, 0x60, 0xa0, 0xce, 0xca, 0xd2, 0xac}
	if sha256.Sum256(raw) != wantHash {
		t.Fatal("saved Framework string parser evidence changed")
	}
	type entry struct {
		Name   *string  `json:"name"`
		Values []string `json:"values"`
	}
	s := bufio.NewScanner(bytes.NewReader(raw))
	count := 0
	for s.Scan() {
		var tc struct {
			Charset, Query string
			Entries        []entry
		}
		if err := json.Unmarshal(s.Bytes(), &tc); err != nil {
			t.Fatal(err)
		}
		got, err := parseReferenceTransferQuery(legacy.TextFromString(tc.Query), tc.Charset)
		if err != nil {
			t.Fatal(err)
		}
		groups := []entry{}
		for _, v := range got {
			var name *string
			if v.Name != nil {
				x := v.Name.String()
				name = &x
			}
			i := 0
			for ; i < len(groups); i++ {
				if reflect.DeepEqual(groups[i].Name, name) {
					break
				}
			}
			if i == len(groups) {
				groups = append(groups, entry{Name: name})
			}
			groups[i].Values = append(groups[i].Values, v.Value.String())
		}
		if !reflect.DeepEqual(groups, tc.Entries) {
			t.Fatalf("%s %q: got %#v want %#v", tc.Charset, tc.Query, groups, tc.Entries)
		}
		count++
	}
	if s.Err() != nil || count != 30 {
		t.Fatal(count, s.Err())
	}
}

func TestReferenceListTransferPreservesGB2312RawUnicode(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/bbs/list.aspx?key=%D6%D0", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestEncoding: "gb2312"})
	before, err := h.Values()
	if err != nil || before.Query.Get("key").String() != "\u4e2d" {
		t.Fatal(before, err)
	}
	err = transferWAPReferenceList(h, legacy.TextFromString("/bbs/book_list.aspx?key=\u4e2d%D6%D0+%2B"), func(same *WAPHomepageHTTP) error {
		got, err := same.Values()
		if err != nil || got.Query.Get("key").String() != "\u4e2d\u4e2d +" {
			t.Fatal(got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
