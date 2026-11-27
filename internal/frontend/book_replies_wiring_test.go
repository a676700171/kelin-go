package frontend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
)

func bookRepliesWiringOriginalURL() string {
	query := url.Values{
		"action": {"search"}, "siteid": {"1000"}, "classid": {"9"},
		"key": {"\u6545\u969c & # .aspx"}, "type": {"title"}, "page": {"3"}, "getTotal": {"95"},
	}
	return BookListPath + "?" + query.Encode()
}

func bookRepliesWiringReadURL(author string) string {
	query := url.Values{
		"action": {"class"}, "siteid": {"1000"}, "classid": {"9"}, "id": {"101"},
		"page": {"2"}, "lpage": {"3"}, "ot": {"0"}, "getTotal": {"95"},
		"return": {bookRepliesWiringOriginalURL()},
	}
	if author != "" {
		query.Set("mainuserid", author)
	}
	return BookRepliesPath + "?" + query.Encode()
}

func TestBookRepliesLayoutTypedReturnPreservesSameSiteSearchData(t *testing.T) {
	for _, author := range []string{"", "-2", "0", "42"} {
		read := bookRepliesWiringReadURL(author)
		if !bookRepliesReadURL(read, "1000", "101") || layoutURLHasLegacyTarget(read) {
			t.Fatalf("typed replies return rejected valid author %q search data", author)
		}
		u, err := url.Parse(read)
		if err != nil {
			t.Fatal(err)
		}
		back, err := url.Parse(u.Query().Get("return"))
		if err != nil || back.Query().Get("key") != "\u6545\u969c & # .aspx" || back.Query().Get("page") != "3" || u.Query().Get("lpage") != "3" {
			t.Fatal("typed return altered original search text or list page")
		}
	}
	detail := BookViewPath + "?" + url.Values{
		"siteid": {"1000"}, "classid": {"9"}, "id": {"101"}, "lpage": {"3"},
		"return": {bookRepliesWiringOriginalURL()},
	}.Encode()
	if layoutURLHasLegacyTarget(detail) || !bookRepliesReturnURL(detail, "1000", "101") {
		t.Fatal("existing typed detail return regressed")
	}
}

func TestBookRepliesLayoutTypedReturnRejectsIncompleteOrUnsafeRead(t *testing.T) {
	for name, change := range map[string]func(*url.URL, url.Values){
		"wrong site":          func(_ *url.URL, q url.Values) { q.Set("siteid", "2000") },
		"zero post":           func(_ *url.URL, q url.Values) { q.Set("id", "0") },
		"negative class":      func(_ *url.URL, q url.Values) { q.Set("classid", "-1") },
		"duplicate site":      func(_ *url.URL, q url.Values) { q.Add("siteid", "1000") },
		"duplicate return":    func(_ *url.URL, q url.Values) { q.Add("return", bookRepliesWiringOriginalURL()) },
		"missing list page":   func(_ *url.URL, q url.Values) { q.Del("lpage") },
		"wrong list page":     func(_ *url.URL, q url.Values) { q.Set("lpage", "1") },
		"write action":        func(_ *url.URL, q url.Values) { q.Set("action", "add") },
		"wrong sort":          func(_ *url.URL, q url.Values) { q.Set("ot", "2") },
		"noncanonical author": func(_ *url.URL, q url.Values) { q.Set("mainuserid", "+42") },
		"overflow author":     func(_ *url.URL, q url.Values) { q.Set("mainuserid", "9223372036854775808") },
		"SID payload":         func(_ *url.URL, q url.Values) { q.Set("sid", "private") },
		"write payload":       func(_ *url.URL, q url.Values) { q.Set("content", "private") },
		"nested SID":          func(_ *url.URL, q url.Values) { q.Set("return", bookRepliesWiringOriginalURL()+"&sid=private") },
		"cross-site return": func(_ *url.URL, q url.Values) {
			back, _ := url.Parse(bookRepliesWiringOriginalURL())
			values := back.Query()
			values.Set("siteid", "2000")
			back.RawQuery = values.Encode()
			q.Set("return", back.String())
		},
		"external return": func(_ *url.URL, q url.Values) { q.Set("return", "https://example.test"+bookRepliesWiringOriginalURL()) },
		"legacy return target": func(_ *url.URL, q url.Values) {
			q.Set("return", "/bbs/book_list.aspx?action=search&siteid=1000&key=.aspx")
		},
		"legacy read target": func(u *url.URL, _ url.Values) { u.Path = "/bbs/book_re.aspx" },
		"fragment":           func(u *url.URL, _ url.Values) { u.Fragment = "private" },
		"external read":      func(u *url.URL, _ url.Values) { u.Scheme, u.Host = "https", "example.test" },
		"untyped path":       func(u *url.URL, _ url.Values) { u.Path = "/other.html" },
	} {
		t.Run(name, func(t *testing.T) {
			u, err := url.Parse(bookRepliesWiringReadURL("42"))
			if err != nil {
				t.Fatal(err)
			}
			query := u.Query()
			change(u, query)
			u.RawQuery = query.Encode()
			candidate := u.String()
			if bookRepliesReadURL(candidate, "1000", "101") || !layoutURLHasLegacyTarget(candidate) {
				t.Fatal("typed return exception admitted incomplete or unsafe read", candidate)
			}
		})
	}
	if !layoutURLHasLegacyTarget("/bbs/book_re.aspx?siteid=1000&id=101") || !layoutURLHasLegacyTarget("/other.html?key=.aspx") {
		t.Fatal("generic legacy URL protection was broadened")
	}
}

func bookRepliesWiringProviders() (BookListPageService, BookViewPageService, *bookRepliesRouteStub) {
	stop := errors.New("routing only, not a real business operation")
	list := bookListServiceFunc(func(context.Context, *http.Request) (BookListResult, error) { return BookListResult{}, stop })
	view := bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) { return BookViewResult{}, stop })
	return list, view, &bookRepliesRouteStub{err: stop}
}

func bookRepliesWiringForum(t *testing.T) *ForumFrontend {
	t.Helper()
	list, view, replies := bookRepliesWiringProviders()
	forum, err := NewForumRepliesFrontend(searchServiceFixture{}, list, view, replies)
	if err != nil {
		t.Fatal(err)
	}
	return forum
}

func bookRepliesWiringSite(t *testing.T, forum *ForumFrontend) *SiteFrontend {
	t.Helper()
	stop := errors.New("routing only, not a real business operation")
	home := homepageServiceFunc(func(context.Context, *http.Request) (HomepageResult, error) { return HomepageResult{}, stop })
	login := loginServiceFunc(func(context.Context, *http.Request) (LoginResult, error) { return LoginResult{}, stop })
	myfile := myFileServiceFunc(func(context.Context, *http.Request) (MyFileResult, error) { return MyFileResult{}, stop })
	logout := logoutServiceFunc(func(context.Context, *http.Request) (LogoutResult, error) { return LogoutResult{}, stop })
	site, err := NewSiteFrontend(home, login, myfile, logout, forum)
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func TestNativeBookRepliesForumConstructorRequiresAllRealProviders(t *testing.T) {
	list, view, replies := bookRepliesWiringProviders()
	var typedNilReplies *bookRepliesRouteStub
	var typedNilView bookViewRouteServiceFunc
	for _, missing := range []struct {
		name    string
		search  SearchPageService
		list    BookListPageService
		view    BookViewPageService
		replies BookRepliesPageService
	}{
		{"search", nil, list, view, replies},
		{"list", searchServiceFixture{}, nil, view, replies},
		{"view", searchServiceFixture{}, list, nil, replies},
		{"typed nil view", searchServiceFixture{}, list, typedNilView, replies},
		{"replies", searchServiceFixture{}, list, view, nil},
		{"typed nil replies", searchServiceFixture{}, list, view, typedNilReplies},
	} {
		t.Run(missing.name, func(t *testing.T) {
			if _, err := NewForumRepliesFrontend(missing.search, missing.list, missing.view, missing.replies); err == nil {
				t.Fatal("combined constructor invented an absent provider")
			}
		})
	}
	forum := bookRepliesWiringForum(t)
	if forum.replies == nil || forum.view == nil || forum.validate() != nil {
		t.Fatal("real replies constructor did not retain all components")
	}
}

func TestNativeBookRepliesForumSiteRegistersUniqueReadAndSharedAssets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, batch := range []struct {
		name string
		site bool
	}{{"forum", false}, {"site", true}} {
		t.Run(batch.name, func(t *testing.T) {
			forum := bookRepliesWiringForum(t)
			register := forum.RegisterNativeRoutes
			if batch.site {
				register = bookRepliesWiringSite(t, forum).RegisterNativeRoutes
			}
			r := gin.New()
			if err := register(r); err != nil {
				t.Fatal(err)
			}
			counts := map[string]int{}
			for _, route := range r.Routes() {
				key := route.Method + " " + route.Path
				counts[key]++
				if counts[key] != 1 {
					t.Fatal("combined registration duplicated a route", key)
				}
			}
			for _, path := range []string{SearchPath, BookListPath, BookViewPath, BookViewStylesheetPath, BookViewScriptPath, BookRepliesPath, BookRepliesStylesheetPath, StylesheetPath} {
				if counts[http.MethodGet+" "+path] != 1 {
					t.Fatal("combined read/asset route missing or duplicated", path)
				}
			}
			if batch.site {
				for _, path := range []string{HomepagePath, LoginPath, MyFilePath, LogoutPath} {
					if counts[http.MethodGet+" "+path] != 1 {
						t.Fatal("site aggregation lost a P0 route", path)
					}
				}
			}
			if counts[http.MethodPost+" "+BookRepliesPath] != 0 || counts[http.MethodGet+" /bbs/book_re.aspx"] != 0 {
				t.Fatal("combined registration created a reply write or legacy route")
			}
		})
	}
}

func TestNativeBookRepliesForumSiteConflictsAreAtomic(t *testing.T) {
	for _, batch := range []struct {
		name string
		site bool
	}{{"forum", false}, {"site", true}} {
		paths := []string{BookRepliesPath, BookRepliesStylesheetPath, BookViewPath, BookListPath, SearchPath, StylesheetPath}
		if batch.site {
			paths = append(paths, HomepagePath, LoginPath, MyFilePath, LogoutPath)
		}
		for _, path := range paths {
			t.Run(batch.name+path, func(t *testing.T) {
				forum := bookRepliesWiringForum(t)
				register := forum.RegisterNativeRoutes
				if batch.site {
					register = bookRepliesWiringSite(t, forum).RegisterNativeRoutes
				}
				r := gin.New()
				r.GET(path, func(*gin.Context) {})
				if err := register(r); err == nil || len(r.Routes()) != 1 {
					t.Fatal("conflicting combined batch left partial routes")
				}
			})
		}
	}
}

func TestNativeBookRepliesForumSiteRejectsMutatedIncompleteComponents(t *testing.T) {
	for name, mutate := range map[string]func(*ForumFrontend){
		"missing replies service":  func(f *ForumFrontend) { f.replies.service = nil },
		"missing detail component": func(f *ForumFrontend) { f.view = nil },
		"missing detail service":   func(f *ForumFrontend) { f.view.service = nil },
	} {
		t.Run(name, func(t *testing.T) {
			forum := bookRepliesWiringForum(t)
			site := bookRepliesWiringSite(t, forum)
			mutate(forum)
			if forum.validate() == nil {
				t.Fatal("incomplete replies composition validated")
			}
			for _, register := range []func(*gin.Engine) error{forum.RegisterNativeRoutes, site.RegisterNativeRoutes} {
				r := gin.New()
				if err := register(r); err == nil || len(r.Routes()) != 0 {
					t.Fatal("mutated combined batch partially registered")
				}
			}
			if _, err := NewSiteFrontend(site.home.service, site.account.login.service, site.account.myfile.service, site.account.logout.service, forum); err == nil {
				t.Fatal("site constructor accepted incomplete forum")
			}
		})
	}
}

func TestNativeBookRepliesOldForumConstructorsDoNotInventReplies(t *testing.T) {
	list, view, _ := bookRepliesWiringProviders()
	for _, batch := range []struct {
		name   string
		detail bool
	}{{"P0", false}, {"P1 detail", true}} {
		t.Run(batch.name, func(t *testing.T) {
			forum, err := NewForumFrontend(searchServiceFixture{}, list)
			if batch.detail {
				forum, err = NewForumDetailFrontend(searchServiceFixture{}, list, view)
			}
			if err != nil {
				t.Fatal(err)
			}
			if forum.replies != nil {
				t.Fatal("old constructor fabricated replies provider")
			}
			site := bookRepliesWiringSite(t, forum)
			r := gin.New()
			if err := site.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			counts := map[string]int{}
			for _, route := range r.Routes() {
				counts[route.Method+" "+route.Path]++
			}
			if counts[http.MethodGet+" "+BookRepliesPath] != 0 || counts[http.MethodGet+" "+BookRepliesStylesheetPath] != 0 {
				t.Fatal("old site composition registered replies")
			}
			if batch.detail && counts[http.MethodGet+" "+BookViewPath] != 1 || !batch.detail && counts[http.MethodGet+" "+BookViewPath] != 0 {
				t.Fatal("old constructor detail behavior changed")
			}
			for _, path := range []string{BookRepliesPath, BookRepliesStylesheetPath} {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusNotFound {
					t.Fatal("old site supplied fake replies capability", path)
				}
			}
		})
	}
}
