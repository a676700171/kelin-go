package httpapp

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func htmlCompatRouter() *gin.Engine { return gin.New() }

func htmlCompatRequest(handler http.Handler, method, target string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, body)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestHTMLPageCompatCanonicalGetAndHeadKeepRawQuery(t *testing.T) {
	g := htmlCompatRouter()
	calls := 0
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		g.Handle(method, "/admin/usermanage.aspx", func(c *gin.Context) { calls++; c.String(200, "original") })
	}
	h := HTMLCompatibleHandler(g)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := htmlCompatRequest(h, method, "http://site.test/Admin/UserManage.aspx?x=%2f&back=%2Fbbs%2FaddUser.aspx&x=2", nil)
		if w.Code != 308 || w.Header().Get("Location") != "/admin/usermanage.html?x=%2f&back=%2Fbbs%2FaddUser.aspx&x=2" || w.Body.Len() != 0 || calls != 0 {
			t.Fatal(method, w.Code, w.Header(), w.Body.String(), calls)
		}
	}
}

func TestHTMLPageCompatPostAliasesPreserveBodySessionAndQuery(t *testing.T) {
	g := htmlCompatRouter()
	calls := 0
	g.POST("/bbs/adduser.aspx", func(c *gin.Context) {
		calls++
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Fatal(err)
		}
		cookie, err := c.Request.Cookie(ASPNETSessionCookieName)
		if err != nil || cookie.Value != "session-id" || string(body) != "title=a%26b&csrf=token" || c.Request.Method != "POST" || c.Request.URL.Path != "/bbs/adduser.aspx" || c.Request.URL.RawQuery != "x=%2f&back=/old.aspx" || c.Request.RequestURI != "/bbs/adduser.aspx?x=%2f&back=/old.aspx" {
			t.Fatal(c.Request.URL, string(body), cookie, err)
		}
		c.Header("Set-Cookie", "a=1; Path=/")
		c.Writer.Header().Add("Set-Cookie", "b=2; Path=/")
		c.Data(201, "text/html; charset=utf-8", []byte(`<form action="/bbs/addUser.aspx?back=/old.aspx"></form>`))
	})
	h := HTMLCompatibleHandler(g)
	for _, path := range []string{"/bbs/addUser.html", "/bbs/addUser.aspx", "/bbs/adduser.aspx"} {
		r := httptest.NewRequest(http.MethodPost, "http://site.test"+path+"?x=%2f&back=/old.aspx", strings.NewReader("title=a%26b&csrf=token"))
		// Model a normal origin-form request instead of httptest's absolute URI.
		r.RequestURI = r.URL.RequestURI()
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "session-id"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 201 || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 2 || !strings.Contains(w.Body.String(), `action="/bbs/addUser.html?back=/old.aspx"`) {
			t.Fatal(path, w.Code, w.Header(), w.Body.String())
		}
		if r.URL.Path != path || r.URL.RawQuery != "x=%2f&back=/old.aspx" {
			t.Fatal("original request URL mutated", r.URL)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}

func TestHTMLPageCompatRewritesOnlyActualHTMLURLAttributes(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/admin/usermanage.aspx", func(c *gin.Context) { c.String(200, "user") })
	g.POST("/bbs/adduser.aspx", func(c *gin.Context) { c.String(200, "save") })
	body := `<!doctype html><A HREF='/Admin/UserManage.aspx?back=/bbs/addUser.aspx&amp;x=%2f'>go</A><form action=addUser.aspx><button formaction="../admin/usermanage.aspx">save</button></form><frame src="/Admin/UserManage.aspx"><iframe src="//site.test/Admin/UserManage.aspx"></iframe><img src="https://outside.test/Admin/UserManage.aspx"><link href="/NetCSS/style.css?back=/Admin/UserManage.aspx"><a href="/future.aspx">future</a><a href="?back=/Admin/UserManage.aspx">query</a><a href="#/Admin/UserManage.aspx">fragment</a><a href="javascript:open('/Admin/UserManage.aspx')">script</a><div data-url="/Admin/UserManage.aspx" onclick="open('/Admin/UserManage.aspx')">/Admin/UserManage.aspx</div><script>var x='<a href="/Admin/UserManage.aspx">'; var sql="update x set path='/Admin/UserManage.aspx'";</script><!-- <a href="/Admin/UserManage.aspx"> --><style>.x{background:url('/Admin/UserManage.aspx')}</style>`
	g.GET("/bbs/edit.aspx", func(c *gin.Context) { c.Data(200, "text/html; charset=utf-8", []byte(body)) })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/bbs/edit.html", nil)
	out := w.Body.String()
	for _, wanted := range []string{`HREF='/Admin/UserManage.html?back=/bbs/addUser.aspx&amp;x=%2f'`, `action="addUser.html"`, `formaction="../admin/usermanage.html"`, `<frame src="/Admin/UserManage.html">`, `src="//site.test/Admin/UserManage.html"`, `src="https://outside.test/Admin/UserManage.aspx"`, `href="/NetCSS/style.css?back=/Admin/UserManage.aspx"`, `href="/future.aspx"`, `href="?back=/Admin/UserManage.aspx"`, `data-url="/Admin/UserManage.aspx"`, `onclick="open('/Admin/UserManage.aspx')"`, `var x='<a href="/Admin/UserManage.aspx">'`, `path='/Admin/UserManage.aspx'`, `<!-- <a href="/Admin/UserManage.aspx"> -->`, `background:url('/Admin/UserManage.aspx')`} {
		if !strings.Contains(out, wanted) {
			t.Fatal("missing/polluted", wanted, out)
		}
	}
	if w.Code != 200 || w.Header().Get("Content-Length") != strconv.Itoa(len(out)) {
		t.Fatal(w.Code, w.Header())
	}
}

func TestHTMLPageCompatLocationIntegrityAndRepeatedCookies(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/admin/usermanage.aspx", func(c *gin.Context) { c.String(200, "user") })
	g.POST("/save.aspx", func(c *gin.Context) {
		c.Header("Location", "/Admin/UserManage.aspx?x=%2f&back=/old.aspx&x=2")
		c.Header("ETag", `W/"old"`)
		c.Header("Content-MD5", "old-digest")
		c.Header("Digest", "old-digest")
		c.Writer.Header().Add("Set-Cookie", "one=1")
		c.Writer.Header().Add("Set-Cookie", "two=2")
		c.Data(202, "text/html", []byte(`<a href="/Admin/UserManage.aspx">next</a>`))
	})
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "POST", "http://site.test/save.html", nil)
	if w.Code != 202 || w.Header().Get("Location") != "/Admin/UserManage.html?x=%2f&back=/old.aspx&x=2" || len(w.Header().Values("Set-Cookie")) != 2 || w.Header().Get("ETag") != "" || w.Header().Get("Content-MD5") != "" || w.Header().Get("Digest") != "" || w.Header().Get("Content-Length") != strconv.Itoa(w.Body.Len()) {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
}

func TestHTMLPageCompatPassesNonHTMLCompressionDownloadsAndRanges(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, encoding, disposition string
		status                                   int
	}{{"json", "application/json", "", "", 200}, {"wml", "text/vnd.wap.wml; charset=utf-8", "", "", 200}, {"xml", "application/xml", "", "", 200}, {"plain", "text/plain", "", "", 200}, {"gbk", "text/html; charset=gb2312", "", "", 200}, {"gzip", "text/html", "gzip", "", 200}, {"attachment", "text/html", "", "attachment; filename=page.aspx", 200}, {"partial", "text/html", "", "", 206}} {
		t.Run(tc.name, func(t *testing.T) {
			g := htmlCompatRouter()
			g.GET("/target.aspx", func(c *gin.Context) { c.String(200, "target") })
			body := []byte(`<a href="/target.aspx">x</a>`)
			if tc.encoding == "gzip" {
				var compressed bytes.Buffer
				z := gzip.NewWriter(&compressed)
				z.Write(body)
				z.Close()
				body = compressed.Bytes()
			}
			g.GET("/response.aspx", func(c *gin.Context) {
				c.Header("Content-Encoding", tc.encoding)
				c.Header("Content-Disposition", tc.disposition)
				c.Header("ETag", `"unchanged"`)
				c.Header("Content-Length", strconv.Itoa(len(body)))
				c.Data(tc.status, tc.contentType, body)
			})
			w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/response.html", nil)
			if w.Code != tc.status || !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("ETag") != `"unchanged"` || w.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
				t.Fatal(w.Code, w.Header(), w.Body.Bytes())
			}
		})
	}
}

func TestHTMLPageCompatStreamingKeepsBytesAndLocation(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/target.aspx", func(c *gin.Context) { c.String(200, "target") })
	body := `<a href="/target.aspx">one</a>`
	g.GET("/stream.aspx", func(c *gin.Context) {
		c.Header("Content-Type", "text/html")
		c.Header("ETag", `"stream"`)
		c.Header("Location", "/target.aspx?back=/old.aspx")
		c.Writer.WriteString(body)
		c.Writer.Flush()
		c.Writer.WriteString(body)
	})
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/stream.html", nil)
	if !w.Flushed || w.Body.String() != body+body || w.Header().Get("ETag") != `"stream"` || w.Header().Get("Location") != "/target.html?back=/old.aspx" {
		t.Fatal(w.Header(), w.Body.String(), w.Flushed)
	}
}

func TestHTMLPageCompatHeadNeverWritesBody(t *testing.T) {
	for _, stream := range []bool{false, true} {
		g := htmlCompatRouter()
		g.GET("/target.aspx", func(c *gin.Context) { c.String(200, "target") })
		g.HEAD("/head.aspx", func(c *gin.Context) {
			c.Header("Content-Type", "text/html")
			c.Header("ETag", `"head"`)
			c.Writer.WriteString(`<a href="/target.aspx">x</a>`)
			if stream {
				c.Writer.Flush()
				c.Writer.WriteString("tail")
			}
		})
		w := htmlCompatRequest(HTMLCompatibleHandler(g), "HEAD", "http://site.test/head.html", nil)
		if w.Code != 200 || w.Body.Len() != 0 {
			t.Fatal(stream, w.Code, w.Body.String())
		}
		if !stream && w.Header().Get("ETag") != "" {
			t.Fatal("rewritten HEAD representation must not retain old ETag", w.Header())
		}
	}
}

func TestHTMLPageCompatBufferLimitPassesLargeBytes(t *testing.T) {
	g := htmlCompatRouter()
	body := strings.Repeat("x", htmlPageCompatBufferLimit) + `<a href="/large.aspx">x</a>`
	g.GET("/large.aspx", func(c *gin.Context) { c.Data(200, "text/html", []byte(body)) })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/large.html", nil)
	if w.Code != 200 || w.Body.String() != body {
		t.Fatal(w.Code, w.Body.Len())
	}
}

func TestHTMLPageCompatCaseLookupAndNativeHTMLCollision(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/admin/usermanage.aspx", func(c *gin.Context) { c.String(200, "Go page") })
	g.GET("/bbs/adduser.aspx", func(c *gin.Context) { c.String(200, "edit") })
	h := HTMLCompatibleHandler(g)
	for _, path := range []string{"/Admin/UserManage.html", "/ADMIN/USERMANAGE.HTML", "/bbs/addUser.html"} {
		w := htmlCompatRequest(h, "GET", "http://site.test"+path, nil)
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
	}
	g2 := htmlCompatRouter()
	g2.GET("/Admin/UserManage.aspx", func(c *gin.Context) { c.String(200, "aspx") })
	g2.GET("/admin/usermanage.html", func(c *gin.Context) { c.String(200, "native html") })
	h2 := HTMLCompatibleHandler(g2)
	w := htmlCompatRequest(h2, "GET", "http://site.test/admin/usermanage.html", nil)
	if w.Code != 200 || w.Body.String() != "native html" {
		t.Fatal(w.Code, w.Body.String())
	}
	w = htmlCompatRequest(h2, "GET", "http://site.test/Admin/UserManage.aspx", nil)
	if w.Code != 200 || w.Body.String() != "aspx" || w.Header().Get("Location") != "" {
		t.Fatal("native HTML collision must not hijack aspx", w.Code, w.Header(), w.Body.String())
	}
}

func TestHTMLPageCompatAmbiguousCaseRoutesDoNotGuess(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/Case.aspx", func(c *gin.Context) { c.String(200, "upper") })
	g.GET("/case.aspx", func(c *gin.Context) { c.String(200, "lower") })
	h := HTMLCompatibleHandler(g)
	for _, tc := range []struct{ path, want string }{{"/Case.html", "upper"}, {"/case.html", "lower"}} {
		w := htmlCompatRequest(h, "GET", "http://site.test"+tc.path, nil)
		if w.Code != 200 || w.Body.String() != tc.want {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	w := htmlCompatRequest(h, "GET", "http://site.test/CASE.html", nil)
	if w.Code != 404 {
		t.Fatal("ambiguous case must not choose a page", w.Code, w.Body.String())
	}
}

func TestHTMLPageCompatUnknownPagesKeepFailureStatus(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/known.aspx", func(c *gin.Context) { c.String(200, "known") })
	g.NoRoute(func(c *gin.Context) { c.String(501, "unimplemented") })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/unimplemented.html", nil)
	if w.Code != 501 || w.Body.String() != "unimplemented" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestHTMLPageCompatUnchangedHTMLRetainsETagAndExactBytes(t *testing.T) {
	g := htmlCompatRouter()
	body := `<script>"/unchanged.aspx"</script><a href="https://other.test/unchanged.aspx">external</a>`
	g.GET("/unchanged.aspx", func(c *gin.Context) { c.Header("ETag", `"same"`); c.Data(200, "text/html", []byte(body)) })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/unchanged.html", nil)
	if w.Body.String() != body || w.Header().Get("ETag") != `"same"` {
		t.Fatal(w.Header(), w.Body.String())
	}
}

func TestHTMLPageCompatURLRewriteKeepsRawQueryAndExternalOrigins(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/bbs/edit.aspx", func(c *gin.Context) {})
	catalog := buildHTMLPageCatalog(g.Routes())
	r := httptest.NewRequest("GET", "http://site.test/bbs/index.html", nil)
	for _, tc := range []struct {
		input, want string
		changed     bool
	}{{"edit.aspx?x=%2f&x=%2F&back=/a.aspx#part", "edit.html?x=%2f&x=%2F&back=/a.aspx#part", true}, {"https://site.test/bbs/edit.aspx?x=%2f", "https://site.test/bbs/edit.html?x=%2f", true}, {"//site.test/bbs/edit.aspx?x=%2f", "//site.test/bbs/edit.html?x=%2f", true}, {"https://external.test/bbs/edit.aspx?x=%2f", "https://external.test/bbs/edit.aspx?x=%2f", false}, {"/bbs/edit.aspx?", "/bbs/edit.html?", true}, {"?return=/bbs/edit.aspx", "?return=/bbs/edit.aspx", false}, {"mailto:edit.aspx", "mailto:edit.aspx", false}, {"javascript:open('/bbs/edit.aspx')", "javascript:open('/bbs/edit.aspx')", false}, {"http://user:pass@site.test/bbs/edit.aspx", "http://user:pass@site.test/bbs/edit.aspx", false}} {
		next, changed := catalog.rewriteURL(tc.input, r)
		if next != tc.want || changed != tc.changed {
			t.Fatal(tc, next, changed)
		}
	}
}

func TestHTMLPageCompatHonorsLocalAndExternalDocumentBase(t *testing.T) {
	for _, tc := range []struct{ base, want string }{{"/bbs/", `href="edit.html?back=/old.aspx"`}, {"https://external.test/bbs/", `href="edit.aspx?back=/old.aspx"`}} {
		g := htmlCompatRouter()
		g.GET("/bbs/edit.aspx", func(c *gin.Context) { c.String(200, "edit") })
		g.GET("/admin/page.aspx", func(c *gin.Context) {
			c.Data(200, "text/html", []byte(`<base href="`+tc.base+`"><a href="edit.aspx?back=/old.aspx">relative</a><a href="https://site.test/bbs/edit.aspx">absolute</a>`))
		})
		w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/admin/page.html", nil)
		if !strings.Contains(w.Body.String(), tc.want) || !strings.Contains(w.Body.String(), `href="https://site.test/bbs/edit.html"`) {
			t.Fatal(tc, w.Body.String())
		}
	}
}

func TestHTMLPageCompatGinStreamDoesNotRequireRecorderCloseNotifier(t *testing.T) {
	g := htmlCompatRouter()
	calls := 0
	g.GET("/stream.aspx", func(c *gin.Context) {
		c.Header("Content-Type", "text/html")
		c.Stream(func(w io.Writer) bool {
			calls++
			io.WriteString(w, `<a href="/stream.aspx">chunk</a>`)
			return calls < 2
		})
	})
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/stream.html", nil)
	if calls != 2 || !w.Flushed || w.Body.String() != strings.Repeat(`<a href="/stream.aspx">chunk</a>`, 2) {
		t.Fatal(calls, w.Flushed, w.Body.String())
	}
}

func TestHTMLPageCompatNativeHTMLParameterRouteIsNotHijacked(t *testing.T) {
	g := htmlCompatRouter()
	g.GET("/files/:name.html", func(c *gin.Context) { c.String(200, "native") })
	g.GET("/files/edit.aspx", func(c *gin.Context) { c.String(200, "aspx") })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/files/edit.html", nil)
	if w.Code != 200 || w.Body.String() != "native" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestHTMLPageCompatUnchangedTagCaseAndEntityBytesStayExact(t *testing.T) {
	g := htmlCompatRouter()
	source := `<BASE HREF="https://outside.test/dir/?a=1&#38;b=2"><A DATA-X="A&#38;B" HREF="future.aspx">x</A>`
	g.GET("/page.aspx", func(c *gin.Context) { c.Header("ETag", `"unchanged"`); c.Data(200, "text/html", []byte(source)) })
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/page.html", nil)
	if w.Body.String() != source || w.Header().Get("ETag") != `"unchanged"` {
		t.Fatal(w.Header(), w.Body.String())
	}
}

func TestHTMLPageCompatMultipleEncodingHeadersStayUntouched(t *testing.T) {
	g := htmlCompatRouter()
	source := `<a href="/page.aspx">encoded bytes fixture</a>`
	g.GET("/page.aspx", func(c *gin.Context) {
		c.Header("Content-Encoding", "identity")
		c.Writer.Header().Add("Content-Encoding", "gzip")
		c.Data(200, "text/html", []byte(source))
	})
	w := htmlCompatRequest(HTMLCompatibleHandler(g), "GET", "http://site.test/page.html", nil)
	if w.Body.String() != source || len(w.Header().Values("Content-Encoding")) != 2 {
		t.Fatal(w.Header(), w.Body.String())
	}
}
