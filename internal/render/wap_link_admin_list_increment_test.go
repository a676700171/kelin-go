package render

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkAdminListIncrementResponse struct {
	text   func(legacy.Text) error
	object func(*auth.WAPTextBuffer) error
}

func (r *wapLinkAdminListIncrementResponse) WriteString(value legacy.Text) error {
	return r.text(value)
}
func (r *wapLinkAdminListIncrementResponse) WriteObject(value *auth.WAPTextBuffer) error {
	return r.object(value)
}
func (r *wapLinkAdminListIncrementResponse) End() error { return errors.New("unexpected Response.End") }

// Every recorded append is one original ASPX statement, not one final template.
// The wrapper/converter callbacks are fixtures, not native acceptance evidence.
func wapLinkAdminListRenderIncrementFixture(t *testing.T, events *[]string, appends *[]legacy.Text, texts *[]legacy.Text, objects *[]*auth.WAPTextBuffer) (*auth.WAPLinkAdminListState, WAPLinkAdminListRenderSteps) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdminListState(x("instance"))
	s.SiteID, s.ClassID, s.SID, s.HTTPStart = x("1000"), x("8"), x("sid-raw"), x("/base/")
	s.Ver, s.Lang, s.R = x("2"), x("2"), x("R7")
	s.Key, s.ToIsHidden, s.ERROR = x(" raw key "), x("1"), x("ERROR")
	s.LinkTOP, s.LinkURL = x("TOP-LINK"), x("PAGE-LINK")
	s.Index, s.CurrentPage = 10, 2
	s.Class = &auth.WAPClassModel{Name: x("class-name")}
	s.List = []*auth.WAPLinkModel{}
	s.WML = &auth.WAPWMLContext{Ver: s.Ver}
	log := func(event string) { *events = append(*events, event) }
	response := &wapLinkAdminListIncrementResponse{
		text: func(value legacy.Text) error {
			log("write:" + value.String())
			*texts = append(*texts, slices.Clone(value))
			return nil
		},
		object: func(value *auth.WAPTextBuffer) error {
			if value == nil {
				log("object:null")
			} else {
				log("object:" + value.Text.String())
			}
			*objects = append(*objects, value)
			return nil
		},
	}
	p := WAPLinkAdminListRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) { log("response"); return response, nil },
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			log("lang:" + value.String())
			parts := strings.Split(value.String(), "|")
			if len(parts) != 3 {
				t.Fatal("not an original three-language resource")
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("top")
			if title.String() != "Content of the link" || w != s.WML {
				t.Fatal("Top resource or context differs")
			}
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("down")
			if w != s.WML {
				t.Fatal("Down context differs")
			}
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			log("vs")
			if w != s.WML {
				t.Fatal("GetVS context differs")
			}
			return x("VS"), nil
		},
		Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			log("convert")
			if w != s.WML {
				t.Fatal("ToWML context differs")
			}
			return bookReplyRenderConcat(x("WML:"), value), nil
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			log("encode:" + value.String())
			return x("CLASS-ENCODED"), nil
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(value, 10))
			return x(strconv.FormatInt(value, 10)), nil
		},
		ClassText: func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			log("class:" + name)
			return model.Name, nil
		},
		ListCount: func(list []*auth.WAPLinkModel) (int, error) { log("count"); return len(list), nil },
		ListItem: func(list []*auth.WAPLinkModel, i int) (*auth.WAPLinkModel, error) {
			log("item:" + strconv.Itoa(i))
			return list[i], nil
		},
		BookText: func(model *auth.WAPLinkModel, name string) (legacy.Text, error) {
			log("property:" + name)
			if name == "classname" {
				return model.ClassName, nil
			}
			return model.Title, nil
		},
		BookNumber: func(model *auth.WAPLinkModel, name string) (int64, error) {
			log("property:" + name)
			switch name {
			case "id":
				return model.ID, nil
			case "book_classid":
				return model.ClassID, nil
			case "ishidden":
				return model.Hidden, nil
			case "book_top":
				return model.Top, nil
			case "book_good":
				return model.Good, nil
			case "book_click":
				return model.Click, nil
			case "book_re":
				return model.Re, nil
			default:
				t.Fatal("unexpected property")
				return 0, nil
			}
		},
		BuilderString: func(builder *auth.WAPTextBuffer) (legacy.Text, error) {
			log("tostring")
			return slices.Clone(builder.Text), nil
		},
		AfterAppend: func(state *auth.WAPLinkAdminListState, builder *auth.WAPTextBuffer, value legacy.Text) error {
			log("append")
			if state != s {
				t.Fatal("append state replaced")
			}
			*appends = append(*appends, slices.Clone(value))
			return nil
		},
	}
	return s, p
}

func wapLinkAdminListRenderIncrementStrings(values []legacy.Text) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = value.String()
	}
	return out
}

func wapLinkAdminListRenderIncrementExpectedEmpty(wml bool) []string {
	add := "<a href=\"/base/link/admin_WAPadd.aspx?action=go&amp;siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">\u524d\u53f0\u52a0\u5165\u7f51\u7ad9</a><br/>"
	config := "<a href=\"/base/link/classconfigall.aspx?action=go&amp;siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">\u680f\u76ee\u914d\u7f6e</a> "
	advertise := "<a href=\"/base/link/admin_WAPadvertise.aspx?action=go&amp;siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">\u63d2\u5165\u5e7f\u544a</a><br/>"
	all := "<a href=\"/base/link/admin_userlistWAP.aspx?action=gocheckall&amp;state=0&amp;siteid=1000&amp;classid=8&amp;tositeid=1000&amp;page=2&amp;sid=sid-raw\">\u5ba1\u6838\u6240\u6709</a>.<a href=\"/base/link/admin_userlistWAP.aspx?action=gocheckall&amp;state=1&amp;siteid=1000&amp;classid=8&amp;tositeid=1000&amp;page=2&amp;sid=sid-raw\">\u53d6\u6d88\u6240\u6709\u5ba1\u6838</a><br/>"
	back := "<a href=\"/base/admin/admin_wapClasslist.aspx?sid=sid-raw&amp;siteid=1000&amp;gopathname=CLASS-ENCODED&amp;gopath=link/index.aspx\">\u8fd4\u56de\u4e0a\u7ea7</a> "
	home := "<a href=\"/base/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=sid-raw\">\u8fd4\u56de\u9996\u9875</a>"
	options := []string{"<option value=\"\">\u6240\u6709</option>", "<option value=\"1\">\u672a\u5ba1\u6838</option>", "<option value=\"0\">\u5df2\u5ba1\u6838</option>", "</select><br/>"}
	var expected []string
	if wml {
		expected = []string{"<p align=\"left\">", "<b>class-name</b><br/>", add, config, advertise, "\u72b6\u6001\uff1a<select name=\"toishiddenR7\" value=\"1\">"}
		expected = append(expected, options...)
		expected = append(expected, "\u6807\u9898\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"keyR7\" value=\" raw key \" size=\"5\"/>",
			"\u680f\u76eeID\uff1a<input type=\"text\" name=\"classidR7\" value=\"8\" size=\"5\"/><br/>",
			"<anchor><go href=\"/base/link/admin_userlistWAP.aspx\" method=\"get\" accept-charset=\"utf-8\">",
			"<postfield name=\"action\" value=\"class\" />", "<postfield name=\"siteid\" value=\"1000\" />",
			"<postfield name=\"key\" value=\"$(keyR7)\" />", "<postfield name=\"toishidden\" value=\"$(toishiddenR7)\" />",
			"<postfield name=\"classid\" value=\"$(classidR7)\" />", "<postfield name=\"sid\" value=\"sid-raw\" />",
			"</go>Search</anchor>(ID\u4e3a0\u65f6\u6240\u6709) ", "<br/>", all, "<br/>", "TOP-LINK", "PAGE-LINK", back, home, "VS", "</p>")
	} else {
		expected = []string{"<div class=\"title\">class-name</div>", "<div class=\"subtitle\">", add, " " + config, advertise,
			"<form id=\"form1\" action=\"/base/link/admin_userlistWAP.aspx\" method=\"get\">", "\u72b6\u6001\uff1a<select name=\"toishidden\">", "<option value=\"1\">1</option>"}
		expected = append(expected, options...)
		expected = append(expected, "\u6807\u9898\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"key\" value=\" raw key \" size=\"5\"/>",
			"\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid\" value=\"8\" size=\"5\"/><br/>",
			"<input type=\"submit\" value=\"\u641c\u7d22\" />", "<input type=\"hidden\" name=\"action\" value=\"class\" />",
			"<input type=\"hidden\" name=\"siteid\" value=\"1000\" />", "<input type=\"hidden\" name=\"sid\" value=\"sid-raw\" />",
			"(ID\u4e3a0\u65f6\u6240\u6709)</form>", "<br/>", all, "</div>", "TOP-LINK", "PAGE-LINK", "<div class=\"mylink\">", back, home, "VS", "</div>")
	}
	return expected
}

func TestWAPLinkAdminListRenderNativeReviewPOST(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, ver, route, open, close, field, token string
	}{
		{"html", "2", "/link/review.html", `<form method="post" action="/link/review.html" style="display:inline">`, `</form>`, `<input type="hidden" name="`, "ordinary&#34;&lt;&amp;&#39;$(literal)"},
		{"wml", "1", "/link/review.html", `<go href="/link/review.html" method="post" accept-charset="utf-8">`, `</go>`, `<postfield name="`, "ordinary&#34;&lt;&amp;&#39;$$(literal)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			var appends, texts []legacy.Text
			var objects []*auth.WAPTextBuffer
			s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
			s.Ver = x(tc.ver)
			s.LinkPaths.AdminList = tc.route
			s.SID, s.Key = x("ordinary-sid$X&"), x(`filter"<key>`)
			s.List = []*auth.WAPLinkModel{{ID: 73, ClassID: 8, Hidden: 1, Top: 1, Good: 0, Title: x("<unsafe-title>")}}
			calls := 0
			p.ReviewCSRF = func() (legacy.Text, error) {
				calls++
				return x(`ordinary"<&'$(literal)`), nil
			}
			if ended, err := RenderWAPLinkAdminList(s, p); err != nil || ended || calls != 1 {
				t.Fatal(ended, err, calls)
			}
			body := s.HTML.Text.String()
			if tc.name == "html" {
				if got := wapLinkAdminHTMLSID(t, body); got != "" {
					t.Fatalf("HTML renderer emitted SID via %s", got)
				}
				if strings.Contains(body, "ordinary-sid") {
					t.Fatal("HTML renderer emitted fixture SID")
				}
			}
			forms := strings.Split(body, tc.open)[1:]
			if len(forms) != 5 {
				t.Fatalf("want five controls (two batch and three per-row), got %d: %s", len(forms), body)
			}
			wantControls := []struct{ action, state, id, label string }{
				{"gocheckall", "0", "", "\u5ba1\u6838\u6240\u6709"},
				{"gocheckall", "1", "", "\u53d6\u6d88\u6240\u6709\u5ba1\u6838"},
				{"gocheck", "0", "73", "\u5ba1\u6838"},
				{"gotop", "0", "73", "\u53d6\u9876"},
				{"gogood", "1", "73", "\u63a8\u8350"},
			}
			for i, want := range wantControls {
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
				assertField("tositeid", "1000")
				assertField("page", "2")
				count := 7
				if want.id != "" {
					assertField("id", want.id)
					count++
				}
				if tc.name == "wml" {
					assertField("sid", "ordinary-sid$$X&amp;")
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
			if strings.Contains(body, `filter"<key>`) || strings.Contains(body, `<unsafe-title>`) {
				t.Fatal("renderer failed to escape native form values and titles")
			}
		})
	}
}

func TestWAPLinkAdminListRenderReviewFailsClosed(t *testing.T) {
	stop := errors.New("fixture review token failure")
	for _, tc := range []struct {
		name, route, token string
		failure, want      error
		calls              int
	}{
		{"missing route", "", "token", nil, auth.ErrWAPLinkPending, 0},
		{"relative path", "link/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"protocol relative", "//another.invalid/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"absolute", "https://another.invalid/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"query", "/link/review.html?next=/other.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"dot segment", "/link/../review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"encoded segment", "/%2flink/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"uppercase", "/Link/review.html", "token", nil, auth.ErrWAPLinkPending, 0},
		{"legacy", "/link/review.aspx", "token", nil, auth.ErrWAPLinkPending, 0},
		{"missing token", "/link/review.html", "  ", nil, auth.ErrWAPLinkPending, 1},
		{"token error", "/link/review.html", "token", stop, stop, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []string
			var appends, texts []legacy.Text
			var objects []*auth.WAPTextBuffer
			s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
			s.LinkPaths.AdminList = tc.route
			calls := 0
			p.ReviewCSRF = func() (legacy.Text, error) {
				calls++
				return legacy.TextFromString(tc.token), tc.failure
			}
			if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, tc.want) || calls != tc.calls || len(events) != 0 {
				t.Fatal(err, calls, events)
			}
		})
	}
}

func TestWAPLinkAdminListRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("each-original-append-and-overload", func(t *testing.T) {
		for _, version := range []string{"1", "2", "3", ""} {
			t.Run("ver-"+version, func(t *testing.T) {
				var events []string
				var appends, texts []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
				s.Ver = x(version)
				builder := s.HTML
				if ended, err := RenderWAPLinkAdminList(s, p); err != nil || ended {
					t.Fatalf("ended/error %v/%v", ended, err)
				}
				wml := version == "1"
				want := wapLinkAdminListRenderIncrementExpectedEmpty(wml)
				if got := wapLinkAdminListRenderIncrementStrings(appends); !slices.Equal(got, want) {
					t.Fatalf("Append sequence\ngot %q\nwant %q", got, want)
				}
				if !slices.Equal(events[:4], []string{"response", "lang:\u53cb\u60c5\u94fe\u63a5\u5185\u5bb9|\u53cb\u60c5\u94fe\u63a5\u5167\u5bb9|Content of the link", "top", "object:TOP"}) ||
					!slices.Equal(events[len(events)-5:], []string{"response", "write:ERROR", "response", "down", "object:DOWN"}) {
					t.Fatal("Top/ERROR/Down receiver and overload order differs")
				}
				if wml {
					if len(objects) != 2 || len(texts) != 2 || texts[0].String() != "WML:"+strings.Join(want, "") || texts[1].String() != "ERROR" ||
						!slices.Contains(events, "tostring") || !slices.Contains(events, "convert") {
						t.Fatal("WML ToString/ToWML/Write(string) differs")
					}
				} else {
					if len(objects) != 3 || objects[1] != builder || len(texts) != 1 || texts[0].String() != "ERROR" || slices.Contains(events, "convert") || slices.Contains(events, "tostring") {
						t.Fatal("modern Write(object) replaced with text or conversion")
					}
				}
			})
		}
	})
	t.Run("successful-control-order-and-original-method", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var appends, texts []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
				s.Ver = x(version)
				if _, err := RenderWAPLinkAdminList(s, p); err != nil {
					t.Fatal(err)
				}
				body := s.HTML.Text.String()
				matches := regexp.MustCompile(`<(?:input|select|postfield)\b[^>]*\bname="([^"]+)"`).FindAllStringSubmatch(body, -1)
				names := make([]string, len(matches))
				for i, match := range matches {
					names[i] = match[1]
				}
				want := []string{"toishidden", "key", "classid", "action", "siteid", "sid"}
				if version == "1" {
					want = []string{"toishiddenR7", "keyR7", "classidR7", "action", "siteid", "key", "toishidden", "classid", "sid"}
				}
				if !slices.Equal(names, want) || strings.Contains(body, `name="page"`) || strings.Contains(body, `name="getTotal"`) || strings.Contains(body, `method="post"`) {
					t.Fatalf("control/method changes %v", names)
				}
			})
		}
	})
	t.Run("null-list-differs-from-empty-list", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var appends, texts []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
				s.Ver = x(version)
				s.List = nil
				if _, err := RenderWAPLinkAdminList(s, p); err != nil {
					t.Fatal(err)
				}
				message := "\u6682\u65e0\u8bb0\u5f55\uff01<br/>"
				if version != "1" {
					message = "<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>"
				}
				got := wapLinkAdminListRenderIncrementStrings(appends)
				i := slices.Index(got, "TOP-LINK")
				if !slices.Equal(got[i:i+3], []string{"TOP-LINK", message, "PAGE-LINK"}) || slices.Contains(events, "count") || s.Index != 10 {
					t.Fatal("null list folded into empty or skipped footer")
				}
			})
		}
	})
	t.Run("row-actions-original-class-routing-and-repeated-reads", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var appends, texts []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
				s.Ver = x(version)
				s.List = []*auth.WAPLinkModel{{ID: 73, ClassID: 9, Hidden: 1, Top: 1, Good: 1, Click: 17, Re: 19, ClassName: x("row-class"), Title: x("row-title")}}
				if _, err := RenderWAPLinkAdminList(s, p); err != nil {
					t.Fatal(err)
				}
				got := wapLinkAdminListRenderIncrementStrings(appends)
				row := ""
				for _, value := range got {
					if strings.HasPrefix(value, "11.") {
						row = value
					}
				}
				checks := ""
				for _, toggle := range []struct{ action, label string }{{"gocheck", "\u5ba1\u6838"}, {"gotop", "\u53d6\u9876"}, {"gogood", "\u53d6\u8350"}} {
					checks += fmt.Sprintf("[<a href=\"/base/link/admin_userlistWAP.aspx?action=%s&amp;id=73&amp;state=0&amp;siteid=1000&amp;classid=8&amp;tositeid=1000&amp;page=2&amp;sid=sid-raw\">%s</a>]", toggle.action, toggle.label)
				}
				want := "11.\u00d7<b>\u9876</b><b>\u8350</b>" + checks +
					"[<a href=\"/base/link/admin_WAPdel.aspx?action=go&amp;id=73&amp;siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">\u5220</a>]" +
					"[<a href=\"/base/link/admin_WAPmodify.aspx?action=go&amp;id=73&amp;siteid=1000&amp;classid=9&amp;page=2&amp;sid=sid-raw\">\u4fee</a>]" +
					"[<a href=\"/base/link/admin_WAPchange.aspx?action=go&amp;id=73&amp;siteid=1000&amp;classid=9&amp;page=2&amp;sid=sid-raw\">\u8f6c</a>]<br/>" +
					"[<a href=\"/base/link/admin_userlistWAP.aspx?action=class&amp;siteid=1000&amp;classid=9&amp;sid=sid-raw\">row-class</a>]" +
					"<a href=\"/base/link/book_view.aspx?siteid=1000&amp;classid=9&amp;id=73&amp;sid=sid-raw\">row-title(\u70b917/\u8fd419)</a>"
				if version == "1" {
					want += "<br/>"
				} else {
					want += "</div>"
				}
				if row != want || s.Index != 11 {
					t.Fatalf("row bytes/index\ngot %q\nwant %q", row, want)
				}
				properties := []string{}
				itemReads, countReads := 0, 0
				for _, event := range events {
					if strings.HasPrefix(event, "property:") {
						properties = append(properties, strings.TrimPrefix(event, "property:"))
					}
					if event == "item:0" {
						itemReads++
					}
					if event == "count" {
						countReads++
					}
				}
				expected := []string{"ishidden", "id", "book_top", "id", "book_good", "id", "id", "id", "book_classid", "id", "book_classid", "book_classid", "classname", "book_classid", "id", "book_title", "book_click", "book_re"}
				if !slices.Equal(properties, expected) || itemReads != 18 || countReads != 2 {
					t.Fatalf("indexed reads cached/reordered %v/%d/%d", properties, itemReads, countReads)
				}
				click, re, index := slices.Index(events, "number:17"), slices.Index(events, "property:book_re"), slices.Index(events, "number:11")
				if !(click < re && re < index) {
					t.Fatal("explicit Click.ToString or boxed Concat formatting order differs")
				}
			})
		}
	})
	t.Run("unchecked-options-and-alternating-line-wrappers", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{{ID: 73}, {ID: 74}}
		if _, err := RenderWAPLinkAdminList(s, p); err != nil {
			t.Fatal(err)
		}
		body := s.HTML.Text.String()
		if s.Index != 12 || strings.Count(body, "<div class=\"line1\">") != 1 || strings.Count(body, "<div class=\"line2\">") != 1 ||
			!strings.Contains(body, "11.\u221a") || !strings.Contains(body, "12.\u221a") || !strings.Contains(body, "action=gotop&amp;id=73&amp;state=1") ||
			!strings.Contains(body, "\u53d6\u5ba1</a>") || !strings.Contains(body, "\u7f6e\u9876</a>") || !strings.Contains(body, "\u63a8\u8350</a>") {
			t.Fatal("else options/line/index behavior differs")
		}
	})
	t.Run("append-captures-builder-before-rhs-replacement", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.Ver = x("1")
		old := s.HTML
		replacement := &auth.WAPTextBuffer{Text: x("replacement:")}
		p.ClassText = func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			s.HTML = replacement
			return model.Name, nil
		}
		if _, err := RenderWAPLinkAdminList(s, p); err != nil {
			t.Fatal(err)
		}
		if old.Text.String() != "<p align=\"left\"><b>class-name</b><br/>" || !strings.HasPrefix(replacement.Text.String(), "replacement:<a href=") {
			t.Fatal("Append receiver followed replaced HTML")
		}
	})
	t.Run("null-builder-evaluates-argument-before-null-failure", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.HTML = nil
		_, err := RenderWAPLinkAdminList(s, p)
		if err == nil || !slices.Contains(events, "class:classname") || len(appends) != 0 || len(objects) != 1 || len(texts) != 0 {
			t.Fatalf("null builder timing %v/%v", err, events)
		}
	})
	t.Run("append-failure-retains-last-completed-increment", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		failure := errors.New("append-hook")
		p.AfterAppend = func(*auth.WAPLinkAdminListState, *auth.WAPTextBuffer, legacy.Text) error { return failure }
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || s.HTML.Text.String() != "<div class=\"title\">class-name</div>" || len(objects) != 1 || len(texts) != 0 {
			t.Fatal("append rollback or continued write")
		}
	})
	t.Run("row-rhs-failure-retains-wrapper-and-index-not-payload", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{{ID: 73}}
		failure := errors.New("title-getter")
		old := p.BookText
		p.BookText = func(model *auth.WAPLinkModel, name string) (legacy.Text, error) {
			if name == "book_title" {
				return nil, failure
			}
			return old(model, name)
		}
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || s.Index != 11 || !strings.HasSuffix(s.HTML.Text.String(), "<div class=\"line1\">") || len(objects) != 1 || len(texts) != 0 {
			t.Fatal("row failure overwrote prefix/continued payload")
		}
	})
	t.Run("null-row-does-not-bypass-native-property-check", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{nil}
		p.BookNumber = func(*auth.WAPLinkModel, string) (int64, error) {
			t.Fatal("null model must not reach property seam")
			return 0, nil
		}
		if _, err := RenderWAPLinkAdminList(s, p); err == nil || s.Index != 11 || !strings.HasSuffix(s.HTML.Text.String(), "<div class=\"line1\">") {
			t.Fatal("null row swallowed")
		}
	})
	t.Run("typed-null-response-evaluates-top-before-null-failure", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		p.Response = func() (auth.WAPMessageResponse, error) {
			events = append(events, "response")
			return (*wapLinkAdminListIncrementResponse)(nil), nil
		}
		if _, err := RenderWAPLinkAdminList(s, p); err == nil || !slices.Contains(events, "top") || len(appends) != 0 || len(objects) != 0 {
			t.Fatal("Response receiver checked before Top RHS")
		}
	})
	t.Run("response-acquisition-error-precedes-top-expression", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		failure := errors.New("response-getter")
		p.Response = func() (auth.WAPMessageResponse, error) { return nil, failure }
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || len(events) != 0 || len(appends) != 0 {
			t.Fatal("Top ran after failed Response getter")
		}
	})
	t.Run("wml-conversion-failure-retains-builder-only", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.Ver = x("1")
		failure := errors.New("converter")
		p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			events = append(events, "convert")
			return nil, failure
		}
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || len(objects) != 1 || len(texts) != 0 || !strings.HasSuffix(s.HTML.Text.String(), "</p>") || slices.Contains(events, "down") {
			t.Fatal("conversion failure emitted body or footer")
		}
	})
	t.Run("error-write-failure-stops-before-down", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		failure := errors.New("error-write")
		old := p.Response
		p.Response = func() (auth.WAPMessageResponse, error) {
			response, err := old()
			if err != nil {
				return nil, err
			}
			response.(*wapLinkAdminListIncrementResponse).text = func(value legacy.Text) error { texts = append(texts, slices.Clone(value)); return failure }
			return response, nil
		}
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || len(objects) != 2 || objects[1] != s.HTML || len(texts) != 1 || texts[0].String() != "ERROR" || slices.Contains(events, "down") {
			t.Fatal("failed ERROR write continued Down")
		}
	})
	t.Run("down-failure-preserves-body-and-error", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		failure := errors.New("down")
		p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, failure }
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || len(objects) != 2 || len(texts) != 1 || texts[0].String() != "ERROR" {
			t.Fatal("Down failure rewound previous output")
		}
	})
	t.Run("boxed-row-operands-captured-before-formatters", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{{ID: 73, Click: 17, Re: 19, Title: x("title")}}
		old := p.BookNumber
		p.BookNumber = func(model *auth.WAPLinkModel, name string) (int64, error) {
			value, err := old(model, name)
			if name == "book_re" {
				s.Index = 500
			}
			return value, err
		}
		if _, err := RenderWAPLinkAdminList(s, p); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s.HTML.Text.String(), "11.\u221a") || strings.Contains(s.HTML.Text.String(), "500.\u221a") || s.Index != 500 {
			t.Fatal("Concat reevaluated index after later property callback")
		}
	})
	t.Run("modern-body-object-is-read-after-response-getter", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		replacement := &auth.WAPTextBuffer{Text: x("replacement-object")}
		old := p.Response
		calls := 0
		p.Response = func() (auth.WAPMessageResponse, error) {
			calls++
			if calls == 2 {
				s.HTML = replacement
			}
			return old()
		}
		if _, err := RenderWAPLinkAdminList(s, p); err != nil || len(objects) != 3 || objects[1] != replacement {
			t.Fatal("body captured before Response getter")
		}
	})
	t.Run("utf16-unpaired-surrogate-is-not-reencoded", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.Class.Name = legacy.Text{0xd800, 0x41}
		if _, err := RenderWAPLinkAdminList(s, p); err != nil {
			t.Fatal(err)
		}
		prefix := x("<div class=\"title\">")
		if !slices.Equal(s.HTML.Text[len(prefix):len(prefix)+2], legacy.Text{0xd800, 0x41}) {
			t.Fatal("UTF16 converted through UTF8 or sanitized")
		}
	})
	t.Run("default-row-property-adapters", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{{ID: 73, ClassID: 9, Hidden: 1, Top: 1, Good: 1, Click: 17, Re: 19, Title: x("row-title"), ClassName: x("row-class")}}
		p.ClassText, p.ListCount, p.ListItem, p.BookText, p.BookNumber, p.Int64Text = nil, nil, nil, nil, nil, nil
		if _, err := RenderWAPLinkAdminList(s, p); err != nil {
			t.Fatal(err)
		}
		body := s.HTML.Text.String()
		if !strings.Contains(body, "11.\u00d7<b>\u9876</b><b>\u8350</b>") || !strings.Contains(body, "row-title(\u70b917/\u8fd419)") ||
			!strings.Contains(body, "row-class</a>") {
			t.Fatal("default model adapters changed fields or number strings")
		}
	})
	t.Run("list-count-failure-precedes-index-and-wrapper", func(t *testing.T) {
		var events []string
		var appends, texts []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdminListRenderIncrementFixture(t, &events, &appends, &texts, &objects)
		s.List = []*auth.WAPLinkModel{{ID: 73}}
		failure := errors.New("count")
		p.ListCount = func([]*auth.WAPLinkModel) (int, error) { return 0, failure }
		if _, err := RenderWAPLinkAdminList(s, p); !errors.Is(err, failure) || s.Index != 10 ||
			!strings.HasSuffix(s.HTML.Text.String(), "TOP-LINK") || len(objects) != 1 || len(texts) != 0 {
			t.Fatal("Count failure executed loop body")
		}
	})
}
