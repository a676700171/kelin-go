package render

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkList00Response struct {
	text   func(legacy.Text) error
	object func(*auth.WAPTextBuffer) error
}

func (r *wapLinkList00Response) WriteString(v legacy.Text) error         { return r.text(v) }
func (r *wapLinkList00Response) WriteObject(v *auth.WAPTextBuffer) error { return r.object(v) }
func (r *wapLinkList00Response) End() error                              { return errors.New("unexpected End") }

// Recorded appends correspond to individual ASPX statements. Wrapper and
// response fixtures do not qualify the native lifecycle or real HTTP output.
func wapLinkList00RenderFixture(t *testing.T, events *[]string, appends *[]legacy.Text, texts *[]legacy.Text, objects *[]*auth.WAPTextBuffer) (*auth.WAPLinkAdminList00State, WAPLinkAdminList00RenderSteps) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminList00State(x("instance"))
	s.SiteID, s.ClassID, s.SID, s.SID2, s.HTTPStart = x("1000"), x("8"), x("SID"), x("SID2"), x("/base/")
	s.Ver, s.Lang, s.R = x("2"), x("2"), x("R7")
	s.ToSiteID, s.IsCheck, s.Key, s.ERROR = x("2000"), x("1"), x(" raw key "), x("ERROR")
	s.LinkTOP, s.LinkURL = x("TOP-LINK"), x("PAGE-LINK")
	s.Index, s.CurrentPage = 10, 2
	s.Class = &auth.WAPClassModel{Name: x("class-name")}
	s.List = []*auth.WAPLinkModel{}
	s.WML = &auth.WAPWMLContext{Ver: s.Ver}
	log := func(e string) { *events = append(*events, e) }
	resp := &wapLinkList00Response{
		text: func(v legacy.Text) error {
			log("write:" + v.String())
			*texts = append(*texts, slices.Clone(v))
			return nil
		},
		object: func(v *auth.WAPTextBuffer) error { log("object"); *objects = append(*objects, v); return nil },
	}
	p := WAPLinkAdminList00RenderSteps{
		Response: func() (auth.WAPMessageResponse, error) { log("response"); return resp, nil },
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			log("lang:" + v.String())
			parts := strings.Split(v.String(), "|")
			if len(parts) != 3 {
				t.Fatal("resource")
			}
			return x(parts[2]), nil
		},
		Top: func(v legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("top")
			if v.String() != "Check Content of the link" || w != s.WML {
				t.Fatal("Top")
			}
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("down")
			if w != s.WML {
				t.Fatal("Down")
			}
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			log("vs")
			if w != s.WML {
				t.Fatal("VS")
			}
			return x("VS"), nil
		},
		Int64Text: func(n int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(n, 10))
			return x(strconv.FormatInt(n, 10)), nil
		},
		ClassText: func(m *auth.WAPClassModel, k string) (legacy.Text, error) { log("class:" + k); return m.Name, nil },
		ListCount: func(v []*auth.WAPLinkModel) (int, error) { log("count"); return len(v), nil },
		ListItem: func(v []*auth.WAPLinkModel, i int) (*auth.WAPLinkModel, error) {
			log("item:" + strconv.Itoa(i))
			return v[i], nil
		},
		BookText: func(m *auth.WAPLinkModel, k string) (legacy.Text, error) {
			log("property:" + k)
			switch k {
			case "classname":
				return m.ClassName, nil
			case "book_title":
				return m.Title, nil
			default:
				t.Fatal(k)
				return nil, nil
			}
		},
		BookNumber: func(m *auth.WAPLinkModel, k string) (int64, error) {
			log("property:" + k)
			switch k {
			case "id":
				return m.ID, nil
			case "userid":
				return m.UserID, nil
			case "book_classid":
				return m.ClassID, nil
			case "ishidden":
				return m.Hidden, nil
			case "book_click":
				return m.Click, nil
			default:
				t.Fatal(k)
				return 0, nil
			}
		},
		AfterAppend: func(state *auth.WAPLinkAdminList00State, b *auth.WAPTextBuffer, v legacy.Text) error {
			log("append")
			if state != s {
				t.Fatal("state")
			}
			*appends = append(*appends, slices.Clone(v))
			return nil
		},
	}
	return s, p
}

func wapLinkList00RenderStrings(v []legacy.Text) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = x.String()
	}
	return out
}

func wapLinkList00ExpectedEmpty(wml bool) []string {
	options := []string{"<option value=\"\">\u6240\u6709</option>", "<option value=\"1\">\u672a\u5ba1\u6838</option>", "<option value=\"0\">\u5df2\u5ba1\u6838</option>", "</select><br/>"}
	all := "<a href=\"/base/link/admin_userlistWAP00.aspx?action=gocheckall&amp;state=0&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID\">\u5ba1\u6838\u6240\u6709</a>.<a href=\"/base/link/admin_userlistWAP00.aspx?action=gocheckall&amp;state=1&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID\">\u53d6\u6d88\u6240\u6709\u5ba1\u6838</a>"
	back := "<a href=\"/base/admin/basesitemodifywml00.aspx?sid=SID&amp;siteid=1000\">\u8fd4\u56de\u4e0a\u7ea7</a> "
	home := "<a href=\"/base/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=SID\">\u8fd4\u56de\u9996\u9875</a>"
	var out []string
	if wml {
		out = []string{"<p align=\"left\">", "<b>class-name</b><br/>", "\u7f51\u7ad9ID\uff1a<input type=\"text\" name=\"tositeidR7\" value=\"2000\" size=\"5\"/><br/>", "\u680f\u76eeID\uff1a<input type=\"text\" name=\"classidR7\" value=\"8\" size=\"5\"/><br/>", "\u72b6\u6001\uff1a<select name=\"ischeckR7\" value=\"1\">"}
		out = append(out, options...)
		out = append(out, "\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"keyR7\" value=\" raw key \" size=\"5\"/>", "<anchor><go href=\"/base/link/admin_userlistWAP00.aspx\" method=\"get\" accept-charset=\"utf-8\">",
			"<postfield name=\"action\" value=\"class\" />", "<postfield name=\"siteid\" value=\"1000\" />", "<postfield name=\"key\" value=\"$(keyR7)\" />", "<postfield name=\"classid\" value=\"$(classidR7)\" />", "<postfield name=\"ischeck\" value=\"$(ischeckR7)\" />", "<postfield name=\"tositeid\" value=\"$(tositeidR7)\" />", "<postfield name=\"sid\" value=\"SID\" />", "</go>Search</anchor> ", "<br/>", all+"<br/>", "TOP-LINK", "PAGE-LINK", back, home, "VS", "</p>")
	} else {
		out = []string{"<div class=\"title\">class-name</div>", "<div class=\"subtitle\">", "<form name=\"f\" aciont=\"/base/link/admin_userlistWAP00.aspx\" method=\"post\">", "\u7f51\u7ad9ID\uff1a<input type=\"text\" name=\"tositeid\" value=\"2000\" size=\"5\"/> ", "\u72b6\u6001\uff1a<select name=\"ischeck\" value=\"1\">"}
		out = append(out, options...)
		out = append(out, "\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid\" value=\"8\" size=\"5\"/>", "\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"key\" value=\" raw key \" size=\"5\"/>", "<input type=\"hidden\" name=\"action\" value=\"class\" />", "<input type=\"hidden\" name=\"siteid\" value=\"1000\" />", "<input type=\"hidden\" name=\"sid\" value=\"SID\" />", "<br/><input type=\"submit\" name=\"g\" value=\"Search\"/>", "</form></div>", "<div class=\"tip\">"+all+"</div>", "TOP-LINK", "PAGE-LINK", "<div class=\"mylink\">", back, home, "VS", "</div>")
	}
	return out
}

func TestWAPLinkAdminList00RenderExplicitPaths(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name string
		ver  string
		form string
	}{
		{"html", "2", `<form name="f" action="/native/links/review.html" method="post">`},
		{"wml", "1", `<anchor><go href="/native/links/review.html" method="get" accept-charset="utf-8">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			var appends, texts []legacy.Text
			var objects []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &events, &appends, &texts, &objects)
			s.Ver = x(tc.ver)
			s.LinkPaths = auth.WAPLinkPagePaths{
				AdminList:     "/native/links/ordinary.html",
				AdminList00:   "/native/links/review.html",
				AdminDelete:   "/native/links/ordinary-delete.html",
				AdminDelete00: "native/links/review-delete.html",
				View:          "native/links/detail.html",
				Home:          "/",
			}
			s.List = []*auth.WAPLinkModel{
				{ID: 73, UserID: 2001, ClassID: 9, Hidden: 1, Title: x("Title"), ClassName: x("Class9"), Click: 5},
				{ID: 74, UserID: 2002, ClassID: 10, Title: x("Approved"), ClassName: x("Class10"), Click: 6},
			}
			if ended, err := RenderWAPLinkAdminList00(s, p); err != nil || ended {
				t.Fatal(ended, err)
			}
			body := s.HTML.Text.String()
			for _, want := range []string{
				tc.form,
				`href="/native/links/review.html?action=gocheckall&amp;state=0&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID"`,
				`href="/native/links/review.html?action=gocheckall&amp;state=1&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID"`,
				`href="/native/links/review.html?action=gocheck&amp;id=73&amp;state=0&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID"`,
				`href="/native/links/review.html?action=gocheck&amp;id=74&amp;state=1&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID"`,
				`href="/base/native/links/review-delete.html?action=go&amp;id=73&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID"`,
				`href="/native/links/review.html?action=class&amp;siteid=1000&amp;tositeid=2000&amp;classid=9&amp;sid=SID">Class9</a>`,
				`href="/base/native/links/detail.html?siteid=1000&amp;classid=9&amp;id=73&amp;sid=SID2">Title(5)</a>`,
				`href="/?siteid=1000&amp;classid=0&amp;sid=SID"`,
				`href="/base/admin/basesitemodifywml00.aspx?sid=SID&amp;siteid=1000"`,
				"TOP-LINK", "PAGE-LINK",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, forbidden := range []string{"aciont=", "ordinary", "admin_userlistWAP00.aspx", "admin_WAPdel00.aspx", "book_view.aspx", "wapindex.aspx"} {
				if strings.Contains(body, forbidden) {
					t.Errorf("unexpected %q", forbidden)
				}
			}
		})
	}
}

func TestWAPLinkAdminList00RenderNativeReviewPOST(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, ver, route, open, close, field, token string
	}{
		{"html", "2", "link/review.html", `<form method="post" action="/link/review.html" style="display:inline">`, `</form>`, `<input type="hidden" name="`, "review&#34;&lt;&amp;&#39;$(literal)"},
		{"wml", "1", "/link/review.html", `<go href="/link/review.html" method="post" accept-charset="utf-8">`, `</go>`, `<postfield name="`, "review&#34;&lt;&amp;&#39;$$(literal)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			s.Ver = x(tc.ver)
			s.LinkPaths.AdminList00 = tc.route
			s.SID, s.SID2 = x("review-sid$X&"), x("public-sid")
			s.Key = x(`filter"<key>`)
			s.List = []*auth.WAPLinkModel{{ID: 73, Hidden: 1, Title: x("<unsafe-title>")}, {ID: 74, Hidden: 0}}
			calls := 0
			p.ReviewCSRF = func() (legacy.Text, error) {
				calls++
				return x(`review"<&'$(literal)`), nil
			}
			if ended, err := RenderWAPLinkAdminList00(s, p); err != nil || ended || calls != 1 {
				t.Fatal(ended, err, calls)
			}
			body := s.HTML.Text.String()
			for _, raw := range []string{"?action=gocheck", "csrf=", `<unsafe-title>`, `filter"<key>`} {
				if strings.Contains(body, raw) {
					t.Errorf("rendered raw %q", raw)
				}
			}
			if tc.name == "html" {
				if !strings.Contains(body, "&amp;classid=8") {
					t.Fatal("test no longer exercises classid navigation")
				}
				if found := wapLinkAdminHTMLSID(t, body); found != "" {
					t.Errorf("HTML renderer emitted a SID via %s", found)
				}
				if strings.Contains(body, "review-sid") || strings.Contains(body, "public-sid") {
					t.Error("HTML renderer exposed a fixture SID")
				}
			}
			forms := strings.Split(body, tc.open)[1:]
			if len(forms) != 4 {
				t.Fatalf("want four review controls, got %d: %s", len(forms), body)
			}
			for i, want := range []struct{ action, state, id, label string }{
				{"gocheckall", "0", "", "\u5ba1\u6838\u6240\u6709"},
				{"gocheckall", "1", "", "\u53d6\u6d88\u6240\u6709\u5ba1\u6838"},
				{"gocheck", "0", "73", "\u5ba1\u6838"},
				{"gocheck", "1", "74", "\u53d6\u5ba1"},
			} {
				fields, after, ok := strings.Cut(forms[i], tc.close)
				if !ok {
					t.Fatal("missing form end")
				}
				assertField := func(name, value string) {
					t.Helper()
					if marker := tc.field + name + `" value="` + value + `" />`; !strings.Contains(fields, marker) {
						t.Errorf("control %d missing %q: %s", i, marker, fields)
					}
				}
				assertField("csrf", tc.token)
				assertField("action", want.action)
				assertField("ishidden", want.state)
				assertField("siteid", "1000")
				assertField("classid", "8")
				assertField("tositeid", "2000")
				assertField("page", "2")
				count := 7
				if want.id != "" {
					assertField("id", want.id)
					count++
				}
				if tc.name == "wml" {
					assertField("sid", "review-sid$$X&amp;")
					count++
					if !strings.HasPrefix(after, want.label+"</anchor>") {
						t.Errorf("control %d changed WML label", i)
					}
				} else if !strings.HasSuffix(fields, ">"+want.label+"</button>") {
					t.Errorf("control %d changed HTML label", i)
				}
				if strings.Count(fields, tc.field) != count {
					t.Errorf("control %d sent unexpected fields: %s", i, fields)
				}
			}
		})
	}
}

func wapLinkAdminHTMLSID(t *testing.T, body string) string {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse review HTML: %v", err)
	}
	var find func(*html.Node) string
	find = func(n *html.Node) string {
		if n.Type == html.ElementNode {
			for _, attr := range n.Attr {
				switch attr.Key {
				case "name":
					if n.Data == "input" && strings.EqualFold(attr.Val, "sid") {
						return "input name"
					}
				case "href", "action", "formaction", "src":
					u, err := url.Parse(attr.Val)
					if err != nil {
						t.Fatalf("parse review URL in %s: %v", attr.Key, err)
					}
					values, err := url.ParseQuery(u.RawQuery)
					if err != nil {
						t.Fatalf("parse review URL query in %s: %v", attr.Key, err)
					}
					for key := range values {
						if strings.EqualFold(key, "sid") {
							return attr.Key + " query"
						}
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if found := find(child); found != "" {
				return found
			}
		}
		return ""
	}
	return find(doc)
}

func TestWAPLinkAdminHTMLSIDDetection(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"classid-not-sid", `<a href="/link/list.html?siteid=1000&amp;classid=8&amp;key=sid%3Dother">list</a><input name="classid" value="8">`, ""},
		{"href-sid", `<a href="/link/list.html?classid=8&amp;sid=fixture">list</a>`, "href query"},
		{"form-action-encoded-sid", `<form action="/link/list.html?%53ID=fixture"></form>`, "action query"},
		{"button-action-empty-sid", `<button formaction="/link/list.html?sid=">submit</button>`, "formaction query"},
		{"input-sid", `<input value='fixture' name='SID'>`, "input name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wapLinkAdminHTMLSID(t, tc.body); got != tc.want {
				t.Errorf("found %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWAPLinkAdminList00RenderReviewFailsClosed(t *testing.T) {
	stop := errors.New("fixture review token failure")
	for _, tc := range []struct {
		name, route, token string
		failure, want      error
		calls              int
	}{
		{"missing route", "", "token", nil, auth.ErrWAPLinkPending, 0},
		{"protocol relative", "//another.invalid/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"absolute", "https://another.invalid/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"query", "/link/review.html?next=/other.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"dot segment", "/link/../review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"encoded segment", "/%2flink/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"legacy", "/link/review.aspx", "token", nil, auth.ErrWAPLinkPending, 0},
		{"missing token", "/link/review.html", "  ", nil, auth.ErrWAPLinkPending, 1},
		{"token error", "/link/review.html", "token", stop, stop, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			s.LinkPaths.AdminList00 = tc.route
			calls := 0
			p.ReviewCSRF = func() (legacy.Text, error) {
				calls++
				return legacy.TextFromString(tc.token), tc.failure
			}
			if _, err := RenderWAPLinkAdminList00(s, p); !errors.Is(err, tc.want) || calls != tc.calls || len(e) != 0 {
				t.Fatal(err, calls, e)
			}
		})
	}
}

func TestWAPLinkAdminList00RenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	for _, wml := range []bool{true, false} {
		t.Run("empty-exact-appends-object-output-"+strconv.FormatBool(wml), func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			if wml {
				s.Ver = x("1")
			}
			builder := s.HTML
			ended, err := RenderWAPLinkAdminList00(s, p)
			if err != nil || ended {
				t.Fatal(err, ended)
			}
			if !slices.Equal(wapLinkList00RenderStrings(a), wapLinkList00ExpectedEmpty(wml)) || len(obj) != 3 || obj[1] != builder || obj[0].Text.String() != "TOP" || obj[2].Text.String() != "DOWN" || len(txt) != 1 || txt[0].String() != "ERROR" {
				t.Fatalf("appends=%q objects=%d text=%q", wapLinkList00RenderStrings(a), len(obj), wapLinkList00RenderStrings(txt))
			}
			if strings.Contains(builder.Text.String(), "selected") || strings.Contains(builder.Text.String(), "admin_WAPadd") || strings.Contains(builder.Text.String(), "ToWML") {
				t.Fatal("substituted ordinary renderer")
			}
			if !slices.Equal(e[:4], []string{"response", "lang:\u53cb\u94fe\u5185\u5bb9\u5ba1\u6838|\u53cb\u94fe\u5167\u5bb9\u5ba1\u6838|Check Content of the link", "top", "object"}) || !slices.Equal(e[len(e)-7:], []string{"response", "object", "response", "write:ERROR", "response", "down", "object"}) {
				t.Fatal(e)
			}
		})
	}
	for _, wml := range []bool{true, false} {
		t.Run("null-list-only-no-records-"+strconv.FormatBool(wml), func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			if wml {
				s.Ver = x("1")
			}
			s.List = nil
			if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(s.HTML.Text.String(), "\u6682\u65e0\u8bb0\u5f55\uff01") || slices.Contains(e, "count") {
				t.Fatal(e)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		hidden int64
		wml    bool
	}{{"wml-hidden", 1, true}, {"wml-approved", 0, true}, {"modern-hidden", 1, false}, {"modern-other", 2, false}} {
		t.Run("row-"+tc.name, func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			if tc.wml {
				s.Ver = x("1")
			}
			s.List = []*auth.WAPLinkModel{{ID: 73, UserID: 2001, ClassID: 9, Hidden: tc.hidden, Title: x("Title"), ClassName: x("Class9"), Click: 5, Top: 1, Good: 1, Re: 8}}
			if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
				t.Fatal(err)
			}
			yes, state, label := "\u221a", "1", "\u53d6\u5ba1"
			if tc.hidden == 1 {
				yes, state, label = "\u00d7", "0", "\u5ba1\u6838"
			}
			ending := ")</a></div>"
			if tc.wml {
				ending = ")</a><br/>"
			}
			want := "11." + yes + "[2001][<a href=\"/base/link/admin_userlistWAP00.aspx?action=gocheck&amp;id=73&amp;state=" + state + "&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID\">" + label + "</a>][<a href=\"/base/link/admin_WAPdel00.aspx?action=go&amp;id=73&amp;siteid=1000&amp;classid=8&amp;tositeid=2000&amp;page=2&amp;sid=SID\">\u5220</a>][<a href=\"/base/link/admin_userlistWAP00.aspx?action=class&amp;siteid=1000&amp;tositeid=2000&amp;classid=9&amp;sid=SID\">Class9</a>]<a href=\"/base/link/book_view.aspx?siteid=1000&amp;classid=9&amp;id=73&amp;sid=SID2\">Title(5" + ending
			if !slices.Contains(wapLinkList00RenderStrings(a), want) || s.Index != 11 {
				t.Fatal(wapLinkList00RenderStrings(a), s.Index)
			}
			var props []string
			items := 0
			counts := 0
			for _, event := range e {
				if strings.HasPrefix(event, "property:") {
					props = append(props, strings.TrimPrefix(event, "property:"))
				}
				if event == "item:0" {
					items++
				}
				if event == "count" {
					counts++
				}
			}
			if !slices.Equal(props, []string{"ishidden", "id", "userid", "id", "book_classid", "classname", "book_classid", "id", "book_title", "book_click"}) || items != 10 || counts != 2 {
				t.Fatal(props, items, counts)
			}
			if strings.Contains(want, "key=") || strings.Contains(want, "ischeck=") || strings.Contains(want, "getTotal=") || strings.Contains(s.HTML.Text.String(), "<b>\u9876</b>") {
				t.Fatal("retained filters or top/good embellishment")
			}
		})
	}
	t.Run("modern-stripe-before-hidden-and-kk", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.KK = 3
		s.List = []*auth.WAPLinkModel{{}, {}}
		old := p.BookNumber
		p.BookNumber = func(m *auth.WAPLinkModel, k string) (int64, error) {
			if k == "ishidden" {
				last := a[len(a)-1].String()
				if last != "<div class=\"line1\">" && last != "<div class=\"line2\">" {
					t.Fatal("stripe must precede hidden", last)
				}
			}
			return old(m, k)
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil || s.Index != 16 {
			t.Fatal(err, s.Index)
		}
		if !slices.Contains(wapLinkList00RenderStrings(a), "<div class=\"line2\">") {
			t.Fatal("stripe")
		}
	})
	t.Run("each-indexed-read-uses-live-list", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{{}}
		calls := 0
		p.ListItem = func(v []*auth.WAPLinkModel, i int) (*auth.WAPLinkModel, error) {
			calls++
			return &auth.WAPLinkModel{Hidden: 1, ID: int64(100 + calls), UserID: int64(100 + calls), ClassID: int64(100 + calls), ClassName: x("C" + strconv.Itoa(calls)), Title: x("T" + strconv.Itoa(calls)), Click: int64(100 + calls)}, nil
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		body := s.HTML.Text.String()
		for _, part := range []string{"[103]", "gocheck&amp;id=102", "admin_WAPdel00.aspx?action=go&amp;id=104", "classid=105", "C6", "classid=107&amp;id=108", "T9(110)"} {
			if !strings.Contains(body, part) {
				t.Fatal(part, body)
			}
		}
		if calls != 10 {
			t.Fatal(calls)
		}
	})
	t.Run("boxed-operands-and-index-before-later-getters", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{{ID: 73, UserID: 2001, ClassID: 9, Click: 5, Title: x("T"), ClassName: x("C")}}
		old := p.BookNumber
		p.BookNumber = func(m *auth.WAPLinkModel, k string) (int64, error) {
			if k == "userid" {
				s.Index = 99
				s.HTTPStart = x("/after-user/")
			}
			if k == "book_click" {
				s.Index = 100
				s.SID2 = x("click-sid")
			}
			return old(m, k)
		}
		format := p.Int64Text
		p.Int64Text = func(n int64) (legacy.Text, error) {
			if n == 11 {
				s.HTTPStart = x("/formatter/")
				s.SID = x("formatter-sid")
			}
			return format(n)
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		row := ""
		for _, v := range a {
			if strings.HasPrefix(v.String(), "11.") {
				row = v.String()
			}
		}
		if !strings.Contains(row, "[2001]") || !strings.Contains(row, "/after-user/link/admin_WAPdel00") || !strings.Contains(row, "&amp;sid=SID2\">T(5)") || strings.Contains(row, "formatter") || strings.Contains(row, "click-sid") {
			t.Fatal(row)
		}
	})
	t.Run("check-url-prefix-before-id-getter", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{{ID: 73}}
		old := p.BookNumber
		calls := 0
		p.BookNumber = func(m *auth.WAPLinkModel, k string) (int64, error) {
			if k == "id" {
				calls++
				if calls == 1 {
					s.HTTPStart = x("/after-id/")
					s.SiteID = x("later-site")
				}
			}
			return old(m, k)
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s.HTML.Text.String(), "/base/link/admin_userlistWAP00.aspx?action=gocheck&amp;id=73&amp;state=1&amp;siteid=later-site") {
			t.Fatal(s.HTML.Text.String())
		}
	})
	t.Run("append-receiver-captured-before-class-callback", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		original := s.HTML
		replacement := &auth.WAPTextBuffer{Text: x("NEW:")}
		p.ClassText = func(*auth.WAPClassModel, string) (legacy.Text, error) {
			s.HTML = replacement
			return x("class-name"), nil
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		if original.Text.String() != "<div class=\"title\">class-name</div>" || obj[1] != replacement || strings.Contains(replacement.Text.String(), "class=\"title\"") {
			t.Fatal(original.Text.String(), replacement.Text.String())
		}
	})
	t.Run("null-builder-evaluates-class-rhs-first", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.HTML = nil
		stop := errors.New("class-rhs")
		p.ClassText = func(*auth.WAPClassModel, string) (legacy.Text, error) { return nil, stop }
		if _, err := RenderWAPLinkAdminList00(s, p); !errors.Is(err, stop) || len(obj) != 1 || len(a) != 0 {
			t.Fatal(err, e)
		}
	})
	t.Run("null-response-evaluates-top-rhs-first", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		p.Response = func() (auth.WAPMessageResponse, error) { return (*wapLinkList00Response)(nil), nil }
		stop := errors.New("top-rhs")
		p.Top = func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, stop }
		if _, err := RenderWAPLinkAdminList00(s, p); !errors.Is(err, stop) || len(a) != 0 {
			t.Fatal(err, e)
		}
	})
	t.Run("null-builder-object-allowed-after-last-append", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		old := p.AfterAppend
		p.AfterAppend = func(s *auth.WAPLinkAdminList00State, b *auth.WAPTextBuffer, v legacy.Text) error {
			if v.String() == "</div>" {
				s.HTML = nil
			}
			return old(s, b, v)
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil || len(obj) != 3 || obj[1] != nil {
			t.Fatal(err, obj)
		}
	})
	for _, stage := range []string{"response", "lang", "top", "class", "append", "count", "item", "property", "number", "vs", "down"} {
		t.Run("failure-prefix-"+stage, func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			stop := errors.New(stage)
			switch stage {
			case "response":
				p.Response = func() (auth.WAPMessageResponse, error) { return nil, stop }
			case "lang":
				p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "top":
				p.Top = func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, stop }
			case "class":
				p.ClassText = func(*auth.WAPClassModel, string) (legacy.Text, error) { return nil, stop }
			case "append":
				p.AfterAppend = func(*auth.WAPLinkAdminList00State, *auth.WAPTextBuffer, legacy.Text) error { return stop }
			case "count":
				p.ListCount = func([]*auth.WAPLinkModel) (int, error) { return 0, stop }
			case "item":
				s.List = []*auth.WAPLinkModel{{}}
				p.ListItem = func([]*auth.WAPLinkModel, int) (*auth.WAPLinkModel, error) { return nil, stop }
			case "property":
				s.List = []*auth.WAPLinkModel{{}}
				p.BookNumber = func(*auth.WAPLinkModel, string) (int64, error) { return 0, stop }
			case "number":
				p.Int64Text = func(int64) (legacy.Text, error) { return nil, stop }
			case "vs":
				p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			case "down":
				p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, stop }
			}
			ended, err := RenderWAPLinkAdminList00(s, p)
			if !errors.Is(err, stop) || ended {
				t.Fatal(err, ended)
			}
			if stage != "down" && len(txt) != 0 {
				t.Fatal("ERROR emitted after failure")
			}
			if stage == "down" && (len(txt) != 1 || len(obj) != 2) {
				t.Fatal("lost partial output")
			}
			if stage == "append" && s.HTML.Text.String() != "<div class=\"title\">class-name</div>" {
				t.Fatal("Append mutated before observer")
			}
		})
	}
	for _, which := range []string{"top-object", "body-object", "error-string", "down-object"} {
		t.Run("write-failure-"+which, func(t *testing.T) {
			var e []string
			var a, txt []legacy.Text
			var obj []*auth.WAPTextBuffer
			s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
			stop := errors.New(which)
			calls := 0
			resp := &wapLinkList00Response{text: func(legacy.Text) error {
				e = append(e, "error-write")
				if which == "error-string" {
					return stop
				}
				return nil
			}, object: func(*auth.WAPTextBuffer) error {
				calls++
				e = append(e, "object-write")
				if which == "top-object" && calls == 1 || which == "body-object" && calls == 2 || which == "down-object" && calls == 3 {
					return stop
				}
				return nil
			}}
			p.Response = func() (auth.WAPMessageResponse, error) { return resp, nil }
			if _, err := RenderWAPLinkAdminList00(s, p); !errors.Is(err, stop) {
				t.Fatal(err)
			}
			if which == "top-object" && len(a) != 0 || which == "body-object" && slices.Contains(e, "error-write") || which == "error-string" && slices.Contains(e, "down") {
				t.Fatal(e)
			}
		})
	}
	t.Run("null-class-stops-before-accessor", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.Class = nil
		if _, err := RenderWAPLinkAdminList00(s, p); err == nil || slices.Contains(e, "class:classname") || len(obj) != 1 {
			t.Fatal(err, e)
		}
	})
	t.Run("null-row-keeps-index-and-stripe", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{nil}
		if _, err := RenderWAPLinkAdminList00(s, p); err == nil || s.Index != 11 || a[len(a)-1].String() != "<div class=\"line1\">" || slices.Contains(e, "property:ishidden") {
			t.Fatal(err, e)
		}
	})
	t.Run("null-string-properties-concat-empty", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.Class.Name = nil
		s.Key = nil
		s.IsCheck = nil
		s.ToSiteID = nil
		s.ERROR = nil
		s.List = []*auth.WAPLinkModel{{}}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil || len(txt) != 1 || txt[0] != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s.HTML.Text.String(), ">(0)</a>") || !strings.Contains(s.HTML.Text.String(), "<div class=\"title\"></div>") {
			t.Fatal(s.HTML.Text.String())
		}
	})
	t.Run("live-list-null-after-row-controls-loop-and-no-records", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{{}}
		old := p.AfterAppend
		p.AfterAppend = func(s *auth.WAPLinkAdminList00State, b *auth.WAPTextBuffer, v legacy.Text) error {
			if strings.HasPrefix(v.String(), "11.") {
				s.List = nil
			}
			return old(s, b, v)
		}
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		counts := 0
		for _, v := range e {
			if v == "count" {
				counts++
			}
		}
		if counts != 1 || !strings.Contains(s.HTML.Text.String(), "\u6682\u65e0\u8bb0\u5f55\uff01") {
			t.Fatal(e)
		}
	})
	t.Run("default-model-accessors-use-original-fields", func(t *testing.T) {
		var e []string
		var a, txt []legacy.Text
		var obj []*auth.WAPTextBuffer
		s, p := wapLinkList00RenderFixture(t, &e, &a, &txt, &obj)
		s.List = []*auth.WAPLinkModel{{ID: 7, UserID: 9, ClassID: 3, Hidden: 1, Click: 4, ClassName: x("C"), Title: x("T")}}
		p.ClassText = nil
		p.ListItem = nil
		p.ListCount = nil
		p.BookText = nil
		p.BookNumber = nil
		p.Int64Text = nil
		if _, err := RenderWAPLinkAdminList00(s, p); err != nil || !strings.Contains(s.HTML.Text.String(), "11.\u00d7[9]") || !strings.Contains(s.HTML.Text.String(), ">T(4)</a>") {
			t.Fatal(err)
		}
	})
}
