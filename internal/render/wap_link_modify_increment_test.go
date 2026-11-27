package render

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkModifyLatestRenderOriginalForm(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	var chunks []legacy.Text
	s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
	s.Book.ID, s.Book.UserID, s.Book.ClassID = 73, 1000, 8
	s.Book.Image, s.Book.File = x(`images/logo".png`), x("first.png| |second.png")
	s.Book.RedirectURL = x("/link/book_list.html?siteid=1000&classid=8")
	s.Book.Content = x("one[br]two</textarea><script>bad</script>")
	s.LinkPaths = auth.WAPLinkPagePaths{AdminModify: "/link/admin_wapmodify.html", AdminList: "/link/admin_userlistwap.html", Return: "/link/gourl.html"}
	p.Latest = &auth.WAPLinkModifyLatestDisplay{CSRF: x(strings.Repeat("a", 64)), ImageEditorPath: "/link/admin_wapmodifyadd.html"}
	if ended, err := RenderWAPLinkModify(s, p); ended || err != nil {
		t.Fatalf("latest render: ended=%v err=%v", ended, err)
	}
	body := strings.Join(wapLinkModifyRenderIncrementStrings(chunks), "")
	for _, fragment := range []string{`<div class="subtitle">`, `<div class="content">`, `<div class="btBox"><div class="bt1">`, `style="width:120px;height:120px"`, `style="width:150px;height:150px"`} {
		if !strings.Contains(body, fragment) {
			t.Errorf("missing original structure %q", fragment)
		}
	}
	if strings.Contains(body, ".aspx") || strings.Contains(body, "<script>") || strings.Contains(body, `class="mylink"`) {
		t.Fatal("latest form has stale navigation, injected markup, or old layout")
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	attr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	form := url.Values{}
	editorKinds := map[string]bool{}
	images, forms, scripts, textareas := 0, 0, 0, 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "form":
				forms++
				if attr(n, "method") != "post" || attr(n, "action") != s.LinkPaths.AdminModify {
					t.Fatal("form action/method changed")
				}
			case "input":
				form.Add(attr(n, "name"), attr(n, "value"))
			case "textarea":
				textareas++
				if attr(n, "name") != "book_content" || n.FirstChild == nil || n.FirstChild.Data != strings.ReplaceAll(s.Book.Content.String(), "[br]", "\n") {
					t.Fatal("content changed at HTML boundary")
				}
			case "img":
				images++
			case "script":
				scripts++
			case "a":
				u, err := url.Parse(attr(n, "href"))
				if err != nil {
					t.Fatal(err)
				}
				if u.Path == p.Latest.ImageEditorPath {
					q := u.Query()
					if q.Get("siteid") != "1000" || q.Get("classid") != "8" || q.Get("id") != "73" || q.Get("sid") != "sid-raw" {
						t.Fatal("image editor lost record scope")
					}
					editorKinds[q.Get("types")] = true
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	for name, want := range map[string]string{"book_img": s.Book.Image.String(), "book_file": s.Book.File.String(), "redirectURL": s.Book.RedirectURL.String(), "csrf": p.Latest.CSRF.String(), "action": "gomod", "siteid": "1000", "classid": "8", "id": "73", "page": "2", "sid": "sid-raw"} {
		if got := form[name]; len(got) != 1 || got[0] != want {
			t.Errorf("field %s changed: %q", name, got)
		}
	}
	if forms != 1 || images != 3 || scripts != 0 || textareas != 1 || len(editorKinds) != 2 || !editorKinds["1"] || !editorKinds["2"] {
		t.Fatalf("wrong control inventory %d/%d/%d/%d/%v", forms, images, scripts, textareas, editorKinds)
	}
}

func TestWAPLinkModifyLatestRenderRejectsIncompleteDataBeforeOutput(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	var chunks []legacy.Text
	s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
	p.Latest = &auth.WAPLinkModifyLatestDisplay{CSRF: x(strings.Repeat("a", 64)), ImageEditorPath: "/link/admin_wapmodifyadd.html"}
	if _, err := RenderWAPLinkModify(s, p); !errors.Is(err, auth.ErrWAPLinkPending) || len(events) != 0 || len(chunks) != 0 {
		t.Fatalf("missing latest model columns produced output: %v events=%v", err, events)
	}
}

func TestWAPLinkModifyRenderZeroValueKeepsLegacyOutput(t *testing.T) {
	var events []string
	var chunks []legacy.Text
	s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
	if _, err := RenderWAPLinkModify(s, p); err != nil {
		t.Fatal(err)
	}
	body := strings.Join(wapLinkModifyRenderIncrementStrings(chunks), "")
	if !strings.Contains(body, `<div class="title">`) || !strings.Contains(body, `<div class="mylink">`) || strings.Contains(body, `name="csrf"`) || strings.Contains(body, `name="book_img"`) || strings.Contains(body, `name="redirectURL"`) {
		t.Fatal("zero capability changed the legacy form")
	}
}

type wapLinkModifyIncrementResponse struct {
	text   func(legacy.Text) error
	object func(*auth.WAPTextBuffer) error
	end    func() error
}

func (r *wapLinkModifyIncrementResponse) WriteString(v legacy.Text) error { return r.text(v) }
func (r *wapLinkModifyIncrementResponse) WriteObject(v *auth.WAPTextBuffer) error {
	return r.object(v)
}
func (r *wapLinkModifyIncrementResponse) End() error { return r.end() }

// The frame callbacks deliberately expose every write. Wrapper bytes and
// language/culture correctness require separate native evidence.
func wapLinkModifyRenderIncrementFixture(t *testing.T, events *[]string, chunks *[]legacy.Text) (*auth.WAPLinkModifyState, WAPLinkModifyRenderSteps) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkModifyState(x("instance"))
	s.SiteID, s.ClassID, s.SID, s.ID, s.Page = x("1000"), x("8"), x("sid-raw"), x("73"), x("2")
	s.Ver, s.Lang, s.R, s.HTTPStart = x("2"), x("2"), x("R7"), x("/base/")
	s.ERROR = x("ERROR-first")
	s.Book = &auth.WAPLinkModel{Title: x("title"), Author: x("author"), Pub: x("raw-relative&amp;x"), Content: x("one[br]two[BR]three")}
	s.WML = &auth.WAPWMLContext{Ver: s.Ver}
	response := &wapLinkModifyIncrementResponse{
		text: func(v legacy.Text) error {
			*events = append(*events, "write:"+v.String())
			*chunks = append(*chunks, slices.Clone(v))
			return nil
		},
		object: func(v *auth.WAPTextBuffer) error {
			if v == nil {
				*events = append(*events, "object:null")
			} else {
				*events = append(*events, "object:"+v.Text.String())
			}
			return nil
		},
		end: func() error { t.Fatal("Modify ASPX must not Response.End"); return nil },
	}
	p := WAPLinkModifyRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) { *events = append(*events, "response"); return response, nil },
		GetLang: func(resource legacy.Text) (legacy.Text, error) {
			*events = append(*events, "lang:"+resource.String())
			parts := strings.Split(resource.String(), "|")
			if len(parts) != 3 {
				t.Fatal("not an original three-language resource")
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			*events = append(*events, "top")
			if title.String() != "content modification" || w != s.WML {
				t.Fatal("Top resource or context differs")
			}
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			*events = append(*events, "down")
			if w != s.WML {
				t.Fatal("Down replaced WML")
			}
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		Host: func() (legacy.Text, error) { *events = append(*events, "host"); return x("raw-host:8080"), nil },
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			*events = append(*events, "vs")
			if w != s.WML {
				t.Fatal("GetVS replaced WML")
			}
			return x("VS"), nil
		},
	}
	return s, p
}

func wapLinkModifyRenderIncrementStrings(chunks []legacy.Text) []string {
	result := make([]string, len(chunks))
	for i, chunk := range chunks {
		result[i] = chunk.String()
	}
	return result
}

func TestWAPLinkModifyRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("native-form-back-and-share", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			var events []string
			var chunks []legacy.Text
			s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
			s.Ver, s.WML.Ver = x(version), x(version)
			s.LinkPaths = auth.WAPLinkPagePaths{
				AdminList: "/link/admin_userlistWAP.html", AdminModify: "/link/admin_WAPmodify.html",
				Return: "/link/gourl.html",
			}
			if ended, err := RenderWAPLinkModify(s, p); ended || err != nil {
				t.Fatalf("version %s: ended=%v err=%v", version, ended, err)
			}
			body := strings.Join(wapLinkModifyRenderIncrementStrings(chunks), "")
			form := `action="/link/admin_WAPmodify.html" method="post"`
			if version == "1" {
				form = `href="/link/admin_WAPmodify.html" method="post"`
			}
			for _, want := range []string{form, `href="/link/admin_userlistWAP.html?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw"`, "http://raw-host:8080/link/gourl.html?id=1000_73"} {
				if !strings.Contains(body, want) {
					t.Errorf("version %s missing %q", version, want)
				}
			}
			if strings.Contains(body, ".aspx") {
				t.Errorf("version %s rendered an old route: %s", version, body)
			}
		}
	})
	t.Run("original-incremental-body-and-successful-control-order", func(t *testing.T) {
		for _, version := range []string{"1", "2", "3", ""} {
			t.Run("ver-"+version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
				s.Ver = x(version)
				ended, err := RenderWAPLinkModify(s, p)
				if err != nil || ended {
					t.Fatalf("error/ended = %v/%v", err, ended)
				}
				list := "<br/><a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">Back to list</a>"
				share := "<input type=\"text\" name=\"toshareR7\" value=\"http://raw-host:8080/link/gourl.aspx?id=1000_73\"/><br/>"
				var want []string
				if version == "1" {
					want = []string{"<p>", "ERROR-first", "Title*:<br/>",
						"<input type=\"text\" name=\"book_titleR7\" value=\"title\"/><br/>", "Author:<br/>",
						"<input type=\"text\" name=\"book_authorR7\" value=\"author\"/><br/>", "User id:<br/>",
						"<input type=\"text\" name=\"book_pubR7\" value=\"raw-relative&amp;x\"/><br/>",
						"\u7ed9\u5bf9\u65b9\u5730\u5740:<br/>", share, "Content*:<br/>",
						"<input type=\"text\"  name=\"book_contentR7\" value=\"one[br]two[BR]three\" /><br/>",
						"<anchor><go href=\"/base/link/admin_WAPmodify.aspx\" method=\"post\" accept-charset=\"utf-8\">",
						"<postfield name=\"action\" value=\"gomod\"/>", "<postfield name=\"id\" value=\"73\"/>",
						"<postfield name=\"classid\" value=\"8\"/>", "<postfield name=\"siteid\" value=\"1000\"/>",
						"<postfield name=\"page\" value=\"2\"/>", "<postfield name=\"book_title\" value=\"$(book_titleR7)\"/>",
						"<postfield name=\"book_author\" value=\"$(book_authorR7)\"/>", "<postfield name=\"book_pub\" value=\"$(book_pubR7)\"/>",
						"<postfield name=\"book_content\" value=\"$(book_contentR7)\"/>", "<postfield name=\"sid\" value=\"sid-raw\"/>",
						"</go>Modify</anchor><br/><br/>", list, "VS", "</p>"}
				} else {
					want = []string{"<div class=\"title\">Modify operation</div>", "<div class=\"tip\">", "ERROR-first", "</div>",
						"<div class=\"content\">", "<form name=\"go\" action=\"/base/link/admin_WAPmodify.aspx\" method=\"post\">",
						"Title*:<br/>", "<input type=\"text\" name=\"book_title\" value=\"title\"/><br/>", "Author:<br/>",
						"<input type=\"text\" name=\"book_author\" value=\"author\"/><br/>", "User ID:<br/>",
						"<input type=\"text\" name=\"book_pub\" value=\"raw-relative&amp;x\"/><br/>",
						"\u7ed9\u5bf9\u65b9\u5730\u5740:<br/>", share, "Content*:<br/>",
						"<textarea name=\"book_content\" rows=\"6\" style=\"width:100%\">one\r\ntwo[BR]three</textarea><br/>",
						"<input type=\"hidden\" name=\"action\" value=\"gomod\"/>", "<input type=\"hidden\" name=\"id\" value=\"73\"/>",
						"<input type=\"hidden\" name=\"classid\" value=\"8\"/>", "<input type=\"hidden\" name=\"siteid\" value=\"1000\"/>",
						"<input type=\"hidden\" name=\"page\" value=\"2\"/>", "<input type=\"hidden\" name=\"sid\" value=\"sid-raw\"/>",
						"<input type=\"submit\" name=\"bt\" value=\"Modify\"/>", "</form></div>", "<div class=\"mylink\">", list, "VS", "</div>"}
				}
				if got := wapLinkModifyRenderIncrementStrings(chunks); !slices.Equal(got, want) {
					t.Fatalf("incremental body\ngot: %q\nwant: %q", got, want)
				}
				if !slices.Equal(events[:4], []string{"response", "lang:\u4fee\u6539\u7b80\u4ecb|\u4fee\u6539\u7b80\u4ecb|content modification", "top", "object:TOP"}) ||
					!slices.Equal(events[len(events)-3:], []string{"response", "down", "object:DOWN"}) {
					t.Fatalf("Top/Down object overload order = %v", events)
				}
				body := strings.Join(wapLinkModifyRenderIncrementStrings(chunks), "")
				matches := regexp.MustCompile(`<(?:input|textarea|postfield)\b[^>]*\bname="([^"]+)"`).FindAllStringSubmatch(body, -1)
				names := make([]string, len(matches))
				for i, match := range matches {
					names[i] = match[1]
				}
				wantNames := []string{"book_title", "book_author", "book_pub", "toshareR7", "book_content", "action", "id", "classid", "siteid", "page", "sid", "bt"}
				if version == "1" {
					wantNames = []string{"book_titleR7", "book_authorR7", "book_pubR7", "toshareR7", "book_contentR7",
						"action", "id", "classid", "siteid", "page", "book_title", "book_author", "book_pub", "book_content", "sid"}
				}
				if !slices.Equal(names, wantNames) {
					t.Fatalf("control/postfield order = %v", names)
				}
			})
		}
	})
	t.Run("error-before-info-and-form-remains-after-success", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			for _, info := range []string{"OK", "NULL"} {
				t.Run(version+"-"+info, func(t *testing.T) {
					var events []string
					var chunks []legacy.Text
					s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
					s.Ver, s.INFO = x(version), x(info)
					if ended, err := RenderWAPLinkModify(s, p); err != nil || ended {
						t.Fatalf("error/ended = %v/%v", err, ended)
					}
					got := wapLinkModifyRenderIncrementStrings(chunks)
					message := "Successfully modified"
					links := 2
					if info == "NULL" {
						message, links = "The title or content can not be empty!", 1
					}
					index := slices.Index(got, "ERROR-first")
					if index < 0 || !slices.Equal(got[index:index+4], []string{"ERROR-first", "<b>", message, "</b><br/>"}) {
						t.Fatalf("ERROR/INFO incremental order = %q", got)
					}
					body := strings.Join(got, "")
					if strings.Count(body, "admin_userlistWAP.aspx?") != links || !strings.Contains(body, "admin_WAPmodify.aspx\" method=\"post\"") || !strings.Contains(body, "book_title") {
						t.Fatal("INFO removed edit controls or changed return links")
					}
				})
			}
		}
	})
	t.Run("host-failure-retains-prefix-and-stops-before-content-label", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
		fault := errors.New("HTTP_HOST fixture fault")
		p.Host = func() (legacy.Text, error) { events = append(events, "host"); return nil, fault }
		if ended, err := RenderWAPLinkModify(s, p); ended || !errors.Is(err, fault) {
			t.Fatalf("error/ended = %v/%v", err, ended)
		}
		if !slices.Equal(events[len(events)-2:], []string{"response", "host"}) || chunks[len(chunks)-1].String() != "\u7ed9\u5bf9\u65b9\u5730\u5740:<br/>" || slices.Contains(events, "vs") || slices.Contains(events, "down") {
			t.Fatalf("partial output/failure order = %v", events)
		}
	})
	t.Run("response-evaluated-before-language-and-null-after-expression", func(t *testing.T) {
		for _, stage := range []string{"response-error", "null-response", "typed-null-response", "language-error"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
				fault := errors.New("selected Top fixture fault")
				p.Response = func() (auth.WAPMessageResponse, error) {
					events = append(events, "response")
					if stage == "response-error" {
						return nil, fault
					}
					if stage == "typed-null-response" {
						var response *wapLinkModifyIncrementResponse
						return response, nil
					}
					return nil, nil
				}
				if stage == "language-error" {
					p.GetLang = func(legacy.Text) (legacy.Text, error) { events = append(events, "lang-fault"); return nil, fault }
				}
				ended, err := RenderWAPLinkModify(s, p)
				if ended || len(chunks) != 0 {
					t.Fatal("Top failure wrote body or ended")
				}
				if stage == "null-response" || stage == "typed-null-response" {
					var null *WAPPersonalRenderError
					if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" || len(events) != 3 || events[2] != "top" {
						t.Fatalf("null receiver order = %v/%v", err, events)
					}
				} else if !errors.Is(err, fault) || (stage == "response-error" && !slices.Equal(events, []string{"response"})) ||
					(stage == "language-error" && !slices.Equal(events, []string{"response", "lang-fault"})) {
					t.Fatalf("error/order = %v/%v", err, events)
				}
			})
		}
	})
	t.Run("model-loaded-after-response-and-content-null-mode-difference", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
				s.Ver = x(version)
				s.Book.Content = nil
				response := p.Response
				p.Response = func() (auth.WAPMessageResponse, error) {
					if len(chunks) > 0 && chunks[len(chunks)-1].String() == "Title*:<br/>" {
						s.Book.Title = legacy.Text{0xde00, '<', '&', '>'}
					}
					return response()
				}
				ended, err := RenderWAPLinkModify(s, p)
				if ended {
					t.Fatal("unexpected End")
				}
				var input legacy.Text
				for _, chunk := range chunks {
					if strings.Contains(chunk.String(), "name=\"book_title") {
						input = chunk
						break
					}
				}
				if !slices.Contains(input, uint16(0xde00)) || !strings.Contains(input.String(), "<&>") {
					t.Fatal("Response-before-property read or raw UTF16 units lost")
				}
				if version == "1" {
					if err != nil || !slices.Contains(events, "vs") || !slices.Contains(events, "down") {
						t.Fatalf("WML null concatenation = %v/%v", err, events)
					}
				} else {
					var null *WAPPersonalRenderError
					if !errors.As(err, &null) || chunks[len(chunks)-1].String() != "Content*:<br/>" || slices.Contains(events, "vs") || slices.Contains(events, "down") {
						t.Fatalf("modern null Replace receiver = %v/%v", err, events)
					}
				}
			})
		}
	})
	t.Run("incremental-write-failure-stops-before-next-expression", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
		fault := errors.New("first title body write fault")
		response := &wapLinkModifyIncrementResponse{
			text: func(v legacy.Text) error {
				chunks = append(chunks, v)
				events = append(events, "failed-write")
				return fault
			},
			object: func(*auth.WAPTextBuffer) error { events = append(events, "top-object"); return nil },
			end:    func() error { t.Fatal("unexpected End"); return nil },
		}
		p.Response = func() (auth.WAPMessageResponse, error) { events = append(events, "response"); return response, nil }
		if ended, err := RenderWAPLinkModify(s, p); ended || !errors.Is(err, fault) || len(chunks) != 1 || chunks[0].String() != "<div class=\"title\">Modify operation</div>" {
			t.Fatalf("partial output = %v/%v/%q", err, ended, wapLinkModifyRenderIncrementStrings(chunks))
		}
		if events[len(events)-1] != "failed-write" || slices.Contains(events, "host") || slices.Contains(events, "down") {
			t.Fatalf("write failure expanded later expressions = %v", events)
		}
	})
	t.Run("missing-host-or-vs-stays-pending-at-reached-boundary", func(t *testing.T) {
		for _, stage := range []string{"host", "vs"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				s, p := wapLinkModifyRenderIncrementFixture(t, &events, &chunks)
				if stage == "host" {
					p.Host = nil
				} else {
					p.GetVS = nil
				}
				if ended, err := RenderWAPLinkModify(s, p); ended || !errors.Is(err, auth.ErrWAPLinkPending) || len(chunks) == 0 || slices.Contains(events, "down") {
					t.Fatalf("pending boundary = %v/%v/%v", err, ended, events)
				}
			})
		}
	})
}
