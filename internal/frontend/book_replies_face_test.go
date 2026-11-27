package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func TestBookRepliesFaceOptionExactTypedImageAndInsertText(t *testing.T) {
	valid := BookRepliesFaceOption{Value: "smile.gif", Label: " Smile ", ImageURL: "/bbs/face/smile.gif", InsertText: "/ Smile  "}
	if !bookRepliesFaceOptionValid(valid) {
		t.Fatal("original raw name and trailing ASCII space were not preserved")
	}
	for _, image := range []string{"", " a.gif ", "sub//a.gif", "a%2520b.gif", "a%252fb.gif"} {
		option := valid
		option.Value, option.ImageURL = image, "/bbs/face/"+image
		if !bookRepliesFaceOptionValid(option) {
			t.Fatal("producer-admitted raw image URL was rejected", image)
		}
	}
	for name, change := range map[string]func(*BookRepliesFaceOption){
		"missing-image":    func(v *BookRepliesFaceOption) { v.ImageURL = "" },
		"missing-insert":   func(v *BookRepliesFaceOption) { v.InsertText = "" },
		"wrong-image":      func(v *BookRepliesFaceOption) { v.ImageURL = "/bbs/face/other.gif" },
		"external-image":   func(v *BookRepliesFaceOption) { v.ImageURL = "https://fixture.invalid/smile.gif" },
		"credential-query": func(v *BookRepliesFaceOption) { v.Value = "smile.gif?sid=x"; v.ImageURL = "/bbs/face/" + v.Value },
		"fragment":         func(v *BookRepliesFaceOption) { v.Value = "smile.gif#x"; v.ImageURL = "/bbs/face/" + v.Value },
		"traversal":        func(v *BookRepliesFaceOption) { v.Value = "%2e%2e/private.gif"; v.ImageURL = "/bbs/face/" + v.Value },
		"deep-traversal": func(v *BookRepliesFaceOption) {
			v.Value = "%252e%252e/private.gif"
			v.ImageURL = "/bbs/face/" + v.Value
		},
		"deep-query":     func(v *BookRepliesFaceOption) { v.Value = "a.gif%253fsid=x"; v.ImageURL = "/bbs/face/" + v.Value },
		"deep-backslash": func(v *BookRepliesFaceOption) { v.Value = "a%255cb.gif"; v.ImageURL = "/bbs/face/" + v.Value },
		"deep-control":   func(v *BookRepliesFaceOption) { v.Value = "%2500.gif"; v.ImageURL = "/bbs/face/" + v.Value },
		"backslash":      func(v *BookRepliesFaceOption) { v.Value = "..\\private.gif"; v.ImageURL = "/bbs/face/" + v.Value },
		"wrong-insert":   func(v *BookRepliesFaceOption) { v.InsertText = "[img]invented[/img]" },
		"lost-space":     func(v *BookRepliesFaceOption) { v.InsertText = "/ Smile " },
	} {
		t.Run(name, func(t *testing.T) {
			option := valid
			change(&option)
			if bookRepliesFaceOptionValid(option) {
				t.Fatal("unadmitted image or insert argument accepted")
			}
		})
	}
}

func TestBookRepliesFaceInvalidOptionFailsBothRenderersAtomically(t *testing.T) {
	for _, quick := range []bool{false, true} {
		for _, missing := range []string{"image", "insert"} {
			var body bytes.Buffer
			var err error
			if quick {
				view := fixtureBookViewQuickReply()
				if missing == "image" {
					view.QuickReply.Form.FaceOptions[0].ImageURL = ""
				} else {
					view.QuickReply.Form.FaceOptions[0].InsertText = ""
				}
				err = RenderBookView(&body, view)
			} else {
				view := bookRepliesSubmitFixture()
				if missing == "image" {
					view.ReplyForm.FaceOptions[0].ImageURL = ""
				} else {
					view.ReplyForm.FaceOptions[0].InsertText = ""
				}
				err = RenderBookReplies(&body, view)
			}
			if err == nil || body.Len() != 0 {
				t.Fatal("invalid typed face partially rendered", quick, missing, err)
			}
		}
	}
}

func TestBookRepliesFacePopupKeepsOneSuccessfulFaceAndOriginalContext(t *testing.T) {
	for _, quick := range []bool{false, true} {
		for _, ajax := range []bool{false, true} {
			for _, custom := range []bool{false, true} {
				var body bytes.Buffer
				var err error
				id := "book-replies-form"
				if quick {
					view := fixtureBookViewQuickReply()
					view.QuickReply.Form.ShowAjax = ajax
					if custom {
						view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
					}
					err = RenderBookView(&body, view)
					id = "book-view-quick-form"
				} else {
					view := bookRepliesSubmitFixture()
					view.ReplyForm.ShowAjax = ajax
					if custom {
						view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
					}
					err = RenderBookReplies(&body, view)
				}
				if err != nil {
					t.Fatal(err)
				}
				root, err := html.Parse(strings.NewReader(body.String()))
				if err != nil {
					t.Fatal(err)
				}
				var form *html.Node
				var find func(*html.Node)
				find = func(n *html.Node) {
					if n.Type == html.ElementNode && n.Data == "form" && nodeAttr(n, "id") == id {
						form = n
					}
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						find(c)
					}
				}
				find(root)
				if form == nil {
					t.Fatal("original form missing")
				}
				context := []string{}
				faceCount, openerCount, itemCount, closeCount := 0, 0, 0, 0
				var walk func(*html.Node)
				walk = func(n *html.Node) {
					if n.Type == html.ElementNode {
						name := nodeAttr(n, "name")
						if name == "face" {
							faceCount++
							if n.Data != "input" || nodeAttr(n, "type") != "hidden" {
								t.Fatal("face changed successful-control type")
							}
						} else if n.Data == "input" && nodeAttr(n, "type") == "hidden" {
							context = append(context, name)
						}
						if n.Data == "button" && (nodeAttr(n, "class") == "bbsface kl-replies-face-open" || nodeAttr(n, "class") == "close" || nodeAttr(n, "data-face-insert") != "") {
							if name != "" || nodeAttr(n, "type") != "button" {
								t.Fatal("picker injected a submit control")
							}
							if nodeAttr(n, "class") == "close" {
								closeCount++
							} else if nodeAttr(n, "data-face-insert") != "" {
								itemCount++
							} else {
								openerCount++
							}
						}
					}
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						walk(c)
					}
				}
				walk(form)
				want := []string{"action", "id", "siteid", "lpage", "classid", "reply", "replyid", "touserid", "sid", "csrf"}
				if !reflect.DeepEqual(context, want) || faceCount != 1 || openerCount != 1 || closeCount != 1 || itemCount == 0 {
					t.Fatal("picker changed context or controls", context, faceCount, openerCount, closeCount, itemCount)
				}
				for _, marker := range []string{`id="SmohanFaceBox"`, `data-face-box hidden`, BookRepliesFaceStylesheetPath + "?v=" + BookRepliesFaceAssetVersion, BookRepliesFaceScriptPath + "?v=" + BookRepliesFaceAssetVersion} {
					if strings.Count(body.String(), marker) != 1 {
						t.Fatal("missing or duplicate popup/asset", marker)
					}
				}
				if strings.Contains(body.String(), `<select name="face"`) || strings.Contains(body.String(), "javascript:addubb") {
					t.Fatal("select or executable original interpolation survived")
				}
			}
		}
	}
}

func TestBookRepliesFaceEmptyPopupAndClone(t *testing.T) {
	view := bookRepliesSubmitFixture()
	copy := cloneBookRepliesForm(view.ReplyForm)
	copy.FaceOptions[0].ImageURL, copy.FaceOptions[0].InsertText = "changed", "changed"
	if view.ReplyForm.FaceOptions[0].ImageURL != "/bbs/face/smile" || view.ReplyForm.FaceOptions[0].InsertText != "/Smile " {
		t.Fatal("typed face clone aliased producer state")
	}
	view.ReplyForm.Face, view.ReplyForm.FaceOptions = "", nil
	var body bytes.Buffer
	if err := RenderBookReplies(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "<li>\u65e0\u56fe</li>") || strings.Contains(body.String(), "data-face-insert=") {
		t.Fatal("original empty palette fabricated an image")
	}
}

func TestBookRepliesFaceRawAliasesDuplicatesAndEmptyImageRemainVisible(t *testing.T) {
	for _, quick := range []bool{false, true} {
		options := []BookRepliesFaceOption{
			{Value: "a.gif", Label: " First ", ImageURL: "/bbs/face/a.gif", InsertText: "/ First  "},
			{Value: "a.gif", Label: "Alias", ImageURL: "/bbs/face/a.gif", InsertText: "/Alias "},
			{Value: "a.gif", Label: "Alias", ImageURL: "/bbs/face/a.gif", InsertText: "/Alias "},
			{Value: "", Label: "Empty image", ImageURL: "/bbs/face/", InsertText: "/Empty image "},
		}
		var body bytes.Buffer
		var err error
		if quick {
			view := fixtureBookViewQuickReply()
			view.QuickReply.Form.Face, view.QuickReply.Form.FaceOptions = "a.gif", options
			err = RenderBookView(&body, view)
		} else {
			view := bookRepliesSubmitFixture()
			view.ReplyForm.Face, view.ReplyForm.FaceOptions = "a.gif", options
			err = RenderBookReplies(&body, view)
		}
		if err != nil {
			t.Fatal("original palette was rejected", quick, err)
		}
		if strings.Count(body.String(), "data-face-insert=") != 4 || strings.Count(body.String(), `src="/bbs/face/a.gif"`) != 3 ||
			!strings.Contains(body.String(), `src="/bbs/face/" alt="Empty image"`) || !strings.Contains(body.String(), `data-face-insert="/ First  "`) {
			t.Fatal("raw original alias, duplicate, empty image or name spacing was lost")
		}
	}
}

func TestBookRepliesFaceAssetsExactBytesAndAtomicCollision(t *testing.T) {
	f := BookRepliesFaceAssetsFrontend{}
	for _, conflict := range []string{BookRepliesFaceStylesheetPath, BookRepliesFaceScriptPath} {
		r := gin.New()
		r.GET(conflict, func(*gin.Context) {})
		if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
			t.Fatal("face asset collision partially registered")
		}
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	for _, item := range [][3]string{{BookRepliesFaceStylesheetPath, "assets/book-replies-face.css", "text/css; charset=utf-8"}, {BookRepliesFaceScriptPath, "assets/book-replies-face.js", "application/javascript; charset=utf-8"}} {
		want, err := bookRepliesFaceAssets.ReadFile(item[1])
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, item[0], nil))
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) || w.Header().Get("Content-Type") != item[2] || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("face asset response differs from embedded bytes")
		}
	}
}
