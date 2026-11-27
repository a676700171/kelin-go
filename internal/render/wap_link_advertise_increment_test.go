package render

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkAdvertiseIncrementResponse struct {
	text   func(legacy.Text) error
	object func(*auth.WAPTextBuffer) error
}

func (r *wapLinkAdvertiseIncrementResponse) WriteString(value legacy.Text) error {
	return r.text(value)
}
func (r *wapLinkAdvertiseIncrementResponse) WriteObject(value *auth.WAPTextBuffer) error {
	return r.object(value)
}
func (r *wapLinkAdvertiseIncrementResponse) End() error { return errors.New("unexpected Response.End") }

// Literal writes are checked independently of the renderer's helpers. The
// dependency fixtures do not qualify native language/wrapper/transport behavior.
func wapLinkAdvertiseRenderIncrementFixture(t *testing.T, events *[]string, chunks *[]legacy.Text, objects *[]*auth.WAPTextBuffer) (*auth.WAPLinkAdvertiseState, WAPLinkAdvertiseRenderSteps) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkAdvertiseState(x("instance"))
	s.SiteID, s.ClassID, s.SID, s.Page = x("1000"), x("8"), x("sid-raw"), x("2")
	s.HTTPStart, s.Ver, s.Lang, s.R = x("/base/"), x("2"), x("2"), x("R7")
	s.ERROR = x("ERROR")
	s.Ad = &auth.WAPAdShowModel{SecondShowTop: x("top2"), SecondShowDown: x("down2"), ThreeShowTop: x("top3"), ThreeShowDown: x("down3")}
	s.WML = &auth.WAPWMLContext{Ver: s.Ver}
	log := func(event string) { *events = append(*events, event) }
	response := &wapLinkAdvertiseIncrementResponse{
		text: func(value legacy.Text) error {
			log("write:" + value.String())
			*chunks = append(*chunks, slices.Clone(value))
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
	p := WAPLinkAdvertiseRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) { log("response"); return response, nil },
		GetLang: func(resource legacy.Text) (legacy.Text, error) {
			log("lang:" + resource.String())
			parts := strings.Split(resource.String(), "|")
			if len(parts) != 3 {
				t.Fatal("resource does not contain three original variants")
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("top")
			if title.String() != "Manage Ads" || w != s.WML {
				t.Fatal("Top language/context changed")
			}
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("down")
			if w != s.WML {
				t.Fatal("Down context changed")
			}
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			log("vs")
			if w != s.WML {
				t.Fatal("GetVS context changed")
			}
			return x("VS"), nil
		},
		AdText: func(model *auth.WAPAdShowModel, name string) (legacy.Text, error) {
			log("ad:" + name)
			switch name {
			case "secondShowTop":
				return model.SecondShowTop, nil
			case "secondShowDown":
				return model.SecondShowDown, nil
			case "threeShowTop":
				return model.ThreeShowTop, nil
			case "threeShowDown":
				return model.ThreeShowDown, nil
			default:
				t.Fatal("unexpected ad property")
				return nil, nil
			}
		},
	}
	return s, p
}

func wapLinkAdvertiseRenderIncrementStrings(values []legacy.Text) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = value.String()
	}
	return out
}

func wapLinkAdvertiseRenderIncrementExpected(wml bool) []string {
	back := "<br/><a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">Back to list</a>"
	if wml {
		return []string{"<p>", "ERROR", "Two top of the list*:<br/>", "<input type=\"text\" name=\"secondShowTopR7\" value=\"top2\"/><br/>",
			"Two down of the list:<br/>", "<input type=\"text\" name=\"secondShowDownR7\" value=\"down2\"/><br/>",
			"Three top of the list:<br/>", "<input type=\"text\" name=\"threeShowTopR7\" value=\"top3\"/><br/>",
			"Three down of the list*:<br/>", "<input type=\"text\"  name=\"threeShowDownR7\" value=\"down3\" /><br/>",
			"<anchor><go href=\"/base/link/admin_WAPadvertise.aspx\" method=\"post\" accept-charset=\"utf-8\">",
			"<postfield name=\"action\" value=\"gomod\"/>", "<postfield name=\"classid\" value=\"8\"/>",
			"<postfield name=\"siteid\" value=\"1000\"/>", "<postfield name=\"page\" value=\"2\"/>",
			"<postfield name=\"secondShowTop\" value=\"$(secondShowTopR7)\"/>", "<postfield name=\"secondShowDown\" value=\"$(secondShowDownR7)\"/>",
			"<postfield name=\"threeShowTop\" value=\"$(threeShowTopR7)\"/>", "<postfield name=\"threeShowDown\" value=\"$(threeShowDownR7)\"/>",
			"<postfield name=\"sid\" value=\"sid-raw\"/>", "</go>Save</anchor><br/><br/>", back, "VS", "</p>"}
	}
	return []string{"<div class=\"title\">Modify operation</div>", "<div class=\"tip\">", "ERROR", "</div>", "<div class=\"content\">",
		"<form name=\"go\" action=\"/base/link/admin_WAPadvertise.aspx\" method=\"post\">",
		"Two top of the list*:<br/>", "<textarea name=\"secondShowTop\" rows=\"5\" style=\"width:100%\">top2</textarea><br/>",
		"Two down of the list:<br/>", "<textarea name=\"secondShowDown\" rows=\"5\" style=\"width:100%\">down2</textarea><br/>",
		"Three top of the list:<br/>", "<textarea name=\"threeShowTop\" rows=\"5\" style=\"width:100%\">top3</textarea><br/>",
		"Three down of the list*:<br/>", "<textarea name=\"threeShowDown\" rows=\"5\" style=\"width:100%\">down3</textarea><br/>",
		"<input type=\"hidden\" name=\"action\" value=\"gomod\"/>", "<input type=\"hidden\" name=\"classid\" value=\"8\"/>",
		"<input type=\"hidden\" name=\"siteid\" value=\"1000\"/>", "<input type=\"hidden\" name=\"page\" value=\"2\"/>",
		"<input type=\"hidden\" name=\"sid\" value=\"sid-raw\"/>", "<input type=\"submit\" name=\"bt\" value=\"Save\"/>",
		"</form></div>", "<div class=\"mylink\">", back, "VS", "</div>"}
}

func TestWAPLinkAdvertiseRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("complete-per-write-aspx-and-object-frame", func(t *testing.T) {
		for _, version := range []string{"1", "2", "3", "", "null"} {
			t.Run("ver-"+version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver = x(version)
				if version == "null" {
					s.Ver = nil
				}
				ended, err := RenderWAPLinkAdvertise(s, p)
				if err != nil || ended || !slices.Equal(wapLinkAdvertiseRenderIncrementStrings(chunks), wapLinkAdvertiseRenderIncrementExpected(version == "1")) {
					t.Fatalf("ended/error/writes %v/%v/%q", ended, err, wapLinkAdvertiseRenderIncrementStrings(chunks))
				}
				if len(objects) != 2 || objects[0].Text.String() != "TOP" || objects[1].Text.String() != "DOWN" ||
					!slices.Equal(events[:4], []string{"response", "lang:\u7ba1\u7406\u5e7f\u544a|\u7ba1\u7406\u5ee3\u544a|Manage Ads", "top", "object:TOP"}) ||
					!slices.Equal(events[len(events)-3:], []string{"response", "down", "object:DOWN"}) {
					t.Fatal("object writes or receiver-before-expression order changed")
				}
			})
		}
	})
	t.Run("exact-ok-success-four-writes-and-form-retained", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver, s.INFO = x(version), x("OK")
				if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
					t.Fatal(err)
				}
				got := wapLinkAdvertiseRenderIncrementStrings(chunks)
				i := slices.Index(got, "ERROR")
				want := []string{"<b>", "Successfully saved", "</b><br/>",
					"<a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">Back to list</a><br/>"}
				if i < 0 || !slices.Equal(got[i+1:i+5], want) || strings.Count(strings.Join(got, ""), "Back to list") != 2 ||
					!strings.Contains(strings.Join(got, ""), "name=\"secondShowTop") {
					t.Fatal("success writes changed or suppress form/back link")
				}
			})
		}
	})
	t.Run("other-info-never-adds-notice", func(t *testing.T) {
		for _, info := range []string{"ok", "OK ", "NULL", "null"} {
			t.Run(info, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.INFO = x(info)
				if info == "null" {
					s.INFO = nil
				}
				if _, err := RenderWAPLinkAdvertise(s, p); err != nil || !slices.Equal(wapLinkAdvertiseRenderIncrementStrings(chunks), wapLinkAdvertiseRenderIncrementExpected(false)) {
					t.Fatal("added unknown-info notice or case/trim normalization")
				}
			})
		}
	})
	t.Run("nine-exact-resource-triples", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		s.INFO = x("OK")
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, event := range events {
			if strings.HasPrefix(event, "lang:") {
				value := strings.TrimPrefix(event, "lang:")
				if !slices.Contains(got, value) {
					got = append(got, value)
				}
			}
		}
		want := []string{
			"\u7ba1\u7406\u5e7f\u544a|\u7ba1\u7406\u5ee3\u544a|Manage Ads",
			"\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation",
			"\u4fdd\u5b58\u6210\u529f\uff01|\u4fdd\u5b58\u6210\u529f\uff01|Successfully saved",
			"\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list",
			"\u4e8c\u7ea7\u5217\u8868\u9876\u90e8|\u4e8c\u7d1a\u5217\u8868\u9802\u90e8|Two top of the list",
			"\u4e8c\u7ea7\u5217\u8868\u5e95\u90e8|\u4e8c\u7d1a\u5217\u8868\u5e95\u90e8|Two down of the list",
			"\u4e09\u7ea7\u5185\u5bb9\u9876\u90e8|\u4e09\u7d1a\u5167\u5bb9\u9802\u90e8|Three top of the list",
			"\u4e09\u7ea7\u5185\u5bb9\u5e95\u90e8|\u4e09\u7d1a\u5167\u5bb9\u5e95\u90e8|Three down of the list",
			"\u4fdd \u5b58|\u4fdd \u5b58|Save",
		}
		if !slices.Equal(got, want) {
			t.Fatalf("resource sequence %q", got)
		}
	})
	t.Run("control-names-postfield-order-and-original-space-bytes", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver = x(version)
				if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
					t.Fatal(err)
				}
				body := strings.Join(wapLinkAdvertiseRenderIncrementStrings(chunks), "")
				matches := regexp.MustCompile(`<(?:textarea|input|postfield)\b[^>]*\bname="([^"]+)"`).FindAllStringSubmatch(body, -1)
				names := make([]string, len(matches))
				for i, match := range matches {
					names[i] = match[1]
				}
				want := []string{"secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "action", "classid", "siteid", "page", "sid", "bt"}
				if version == "1" {
					want = []string{"secondShowTopR7", "secondShowDownR7", "threeShowTopR7", "threeShowDownR7", "action", "classid", "siteid", "page",
						"secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown", "sid"}
					if !strings.Contains(body, `<input type="text"  name="threeShowDownR7" value="down3" /><br/>`) ||
						!strings.Contains(body, `method="post" accept-charset="utf-8"`) {
						t.Fatal("WML fourth control spaces or go attributes normalized")
					}
				} else if !strings.Contains(body, `<form name="go" action="/base/link/admin_WAPadvertise.aspx" method="post">`) {
					t.Fatal("modern absolute form action changed")
				}
				if !slices.Equal(names, want) {
					t.Fatalf("controls %q", names)
				}
			})
		}
	})
	t.Run("ad-error-and-url-output-remain-raw", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver, s.SID, s.ERROR = x(version), x("S&\"raw"), x("<ERR>[br]&\"")
				s.Ad.SecondShowTop = x("</textarea><raw&\">[br]")
				if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
					t.Fatal(err)
				}
				body := strings.Join(wapLinkAdvertiseRenderIncrementStrings(chunks), "")
				if !strings.Contains(body, s.ERROR.String()) || !strings.Contains(body, s.Ad.SecondShowTop.String()) || !strings.Contains(body, "&amp;sid=S&\"raw") ||
					strings.Contains(body, "&lt;raw") || strings.Contains(body, "%26") {
					t.Fatal("HTML/URL/WML escaping or conversion added")
				}
			})
		}
	})
	t.Run("back-url-scalar-operands-captured-before-language", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		s.INFO = x("OK")
		lang := p.GetLang
		p.GetLang = func(resource legacy.Text) (legacy.Text, error) {
			if strings.HasSuffix(resource.String(), "|Back to list") {
				s.HTTPStart, s.SiteID, s.ClassID, s.Page, s.SID = x("/after/"), x("2000"), x("9"), x("3"), x("changed")
			}
			return lang(resource)
		}
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
			t.Fatal(err)
		}
		got := wapLinkAdvertiseRenderIncrementStrings(chunks)
		if !slices.Contains(got, `<a href="/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw">Back to list</a><br/>`) ||
			!slices.Contains(got, `<br/><a href="/after/link/admin_userlistWAP.aspx?siteid=2000&amp;classid=9&amp;page=3&amp;sid=changed">Back to list</a>`) {
			t.Fatal("back operands read after callback or whole render snapshot cached")
		}
	})
	t.Run("back-links-omit-action-and-list-filters-and-sid2", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		s.INFO, s.SID2 = x("OK"), x("not-used")
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
			t.Fatal(err)
		}
		for _, chunk := range wapLinkAdvertiseRenderIncrementStrings(chunks) {
			if strings.Contains(chunk, "admin_userlistWAP.aspx?") {
				for _, absent := range []string{"action=", "ToSiteID", "key=", "IsCheck", "getTotal", "not-used", "admin_userlistWAP00"} {
					if strings.Contains(chunk, absent) {
						t.Fatal("back link retained foreign filters or wrong list")
					}
				}
			}
		}
	})
	t.Run("random-name-read-precedes-ad-property-callback", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		s.Ver = x("1")
		read := p.AdText
		p.AdText = func(ad *auth.WAPAdShowModel, name string) (legacy.Text, error) {
			s.R = x("changed")
			return read(ad, name)
		}
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil {
			t.Fatal(err)
		}
		got := wapLinkAdvertiseRenderIncrementStrings(chunks)
		if !slices.Contains(got, `<input type="text" name="secondShowTopR7" value="top2"/><br/>`) ||
			!slices.Contains(got, `<input type="text" name="secondShowDownchanged" value="down2"/><br/>`) ||
			!slices.Contains(got, `<postfield name="secondShowTop" value="$(secondShowTopchanged)"/>`) {
			t.Fatal("r operand read too late or cached across independent expressions")
		}
	})
	t.Run("each-ad-property-loads-current-model-once", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		original := s.Ad
		replacement := &auth.WAPAdShowModel{SecondShowDown: x("new-down"), ThreeShowTop: x("new-top3"), ThreeShowDown: x("new-down3")}
		read := p.AdText
		p.AdText = func(ad *auth.WAPAdShowModel, name string) (legacy.Text, error) {
			if name == "secondShowTop" {
				if ad != original {
					t.Fatal("current model receiver changed before accessor")
				}
				s.Ad = replacement
			} else if ad != replacement {
				t.Fatal("later property retained stale model")
			}
			return read(ad, name)
		}
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || !strings.Contains(strings.Join(wapLinkAdvertiseRenderIncrementStrings(chunks), ""), ">new-down</textarea>") {
			t.Fatal("later ad getter did not observe current frame")
		}
		reads := []string{}
		for _, event := range events {
			if strings.HasPrefix(event, "ad:") {
				reads = append(reads, event)
			}
		}
		if !slices.Equal(reads, []string{"ad:secondShowTop", "ad:secondShowDown", "ad:threeShowTop", "ad:threeShowDown"}) {
			t.Fatal("extra/different ad property reads")
		}
	})
	t.Run("response-getter-precedes-control-expression", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		get := p.Response
		p.Response = func() (auth.WAPMessageResponse, error) {
			if len(chunks) > 0 && chunks[len(chunks)-1].String() == "Two top of the list*:<br/>" {
				s.Ad = &auth.WAPAdShowModel{SecondShowTop: x("from-response")}
			}
			return get()
		}
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || !strings.Contains(strings.Join(wapLinkAdvertiseRenderIncrementStrings(chunks), ""), ">from-response</textarea>") {
			t.Fatal("control operands read before Response getter")
		}
	})
	t.Run("null-model-after-label-before-property-or-current-write", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver, s.Ad = x(version), nil
				p.AdText = func(*auth.WAPAdShowModel, string) (legacy.Text, error) {
					t.Fatal("null model accessor invoked")
					return nil, nil
				}
				if _, err := RenderWAPLinkAdvertise(s, p); err == nil || len(objects) != 1 || chunks[len(chunks)-1].String() != "Two top of the list*:<br/>" ||
					slices.Contains(events, "down") {
					t.Fatal("null model was substituted or earlier prefix rewound")
				}
			})
		}
	})
	t.Run("ad-property-error-keeps-previous-writes", func(t *testing.T) {
		for _, name := range []string{"secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"} {
			t.Run(name, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				failure, read := errors.New(name), p.AdText
				p.AdText = func(ad *auth.WAPAdShowModel, key string) (legacy.Text, error) {
					if key == name {
						return nil, failure
					}
					return read(ad, key)
				}
				if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(objects) != 1 || slices.Contains(events, "down") {
					t.Fatal("ad failure swallowed or footer emitted")
				}
				want := wapLinkAdvertiseRenderIncrementExpected(false)
				got := wapLinkAdvertiseRenderIncrementStrings(chunks)
				if !slices.Equal(got, want[:len(got)]) || !strings.HasSuffix(got[len(got)-1], ":<br/>") {
					t.Fatal("property failure changed partial output or emitted current control")
				}
			})
		}
	})
	t.Run("typed-null-response-still-evaluates-top-rhs", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		p.Response = func() (auth.WAPMessageResponse, error) { return (*wapLinkAdvertiseIncrementResponse)(nil), nil }
		if _, err := RenderWAPLinkAdvertise(s, p); err == nil || !slices.Contains(events, "top") || len(chunks) != 0 || len(objects) != 0 {
			t.Fatal("null response rejected before argument evaluation")
		}
	})
	t.Run("failed-response-getter-does-not-evaluate-top", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("response")
		p.Response = func() (auth.WAPMessageResponse, error) { return nil, failure }
		if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(events) != 0 || len(chunks) != 0 || len(objects) != 0 {
			t.Fatal("Top ran after failed receiver acquisition")
		}
	})
	t.Run("property-error-precedes-null-response-callvirt", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		get := p.Response
		p.Response = func() (auth.WAPMessageResponse, error) {
			if len(chunks) > 0 && chunks[len(chunks)-1].String() == "Two top of the list*:<br/>" {
				return (*wapLinkAdvertiseIncrementResponse)(nil), nil
			}
			return get()
		}
		failure := errors.New("property")
		p.AdText = func(*auth.WAPAdShowModel, string) (legacy.Text, error) { return nil, failure }
		if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || chunks[len(chunks)-1].String() != "Two top of the list*:<br/>" {
			t.Fatal("null Response callvirt preempted failed argument")
		}
	})
	t.Run("language-error-stops-current-write-and-preserves-top", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		lang, failure := p.GetLang, errors.New("title")
		p.GetLang = func(resource legacy.Text) (legacy.Text, error) {
			if strings.HasSuffix(resource.String(), "|Modify operation") {
				return nil, failure
			}
			return lang(resource)
		}
		if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(objects) != 1 || len(chunks) != 0 {
			t.Fatal("failed title Write committed or rewound Top")
		}
	})
	t.Run("write-failure-stops-subsequent-writes", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		get, failure := p.Response, errors.New("write")
		p.Response = func() (auth.WAPMessageResponse, error) {
			response, err := get()
			if err != nil {
				return nil, err
			}
			response.(*wapLinkAdvertiseIncrementResponse).text = func(value legacy.Text) error { chunks = append(chunks, slices.Clone(value)); return failure }
			return response, nil
		}
		if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(chunks) != 1 || chunks[0].String() != `<div class="title">Modify operation</div>` ||
			len(objects) != 1 || slices.Contains(events, "down") {
			t.Fatal("write failure continued or erased emitted prefix")
		}
	})
	t.Run("top-write-object-failure-stops-body", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		get, failure := p.Response, errors.New("object")
		p.Response = func() (auth.WAPMessageResponse, error) {
			response, err := get()
			if err != nil {
				return nil, err
			}
			response.(*wapLinkAdvertiseIncrementResponse).object = func(value *auth.WAPTextBuffer) error { objects = append(objects, value); return failure }
			return response, nil
		}
		if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(objects) != 1 || len(chunks) != 0 || slices.Contains(events, "down") {
			t.Fatal("failed top object write continued body")
		}
	})
	t.Run("vs-and-down-failures-preserve-partial-output", func(t *testing.T) {
		for _, stage := range []string{"vs", "down"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				failure := errors.New(stage)
				if stage == "vs" {
					p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, failure }
				} else {
					p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, failure }
				}
				if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, failure) || len(objects) != 1 {
					t.Fatal("tail error swallowed or emitted failed object")
				}
				got, want := wapLinkAdvertiseRenderIncrementStrings(chunks), wapLinkAdvertiseRenderIncrementExpected(false)
				if stage == "vs" {
					want = want[:len(want)-2]
				}
				if !slices.Equal(got, want) {
					t.Fatal("tail failure changed prior writes")
				}
			})
		}
	})
	t.Run("default-ad-accessors-and-null-string-concat", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		p.AdText = nil
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || !slices.Equal(wapLinkAdvertiseRenderIncrementStrings(chunks), wapLinkAdvertiseRenderIncrementExpected(false)) {
			t.Fatal("default accessor changed output")
		}
		chunks, objects, events = nil, nil, nil
		s.Ad = &auth.WAPAdShowModel{}
		s.ERROR = nil
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || chunks[2] != nil ||
			!strings.Contains(strings.Join(wapLinkAdvertiseRenderIncrementStrings(chunks), ""), `style="width:100%"></textarea>`) {
			t.Fatal("null ad strings or direct null ERROR rejected/normalized")
		}
	})
	t.Run("top-mutated-version-selects-later-branch", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		top := p.Top
		p.Top = func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			s.Ver = x("1")
			return top(title, w)
		}
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || !slices.Equal(wapLinkAdvertiseRenderIncrementStrings(chunks), wapLinkAdvertiseRenderIncrementExpected(true)) {
			t.Fatal("ver read before showTop expression")
		}
	})
	t.Run("null-top-and-down-object-arguments-are-allowed", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
		p.Top = func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil }
		p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil }
		if _, err := RenderWAPLinkAdvertise(s, p); err != nil || len(objects) != 2 || objects[0] != nil || objects[1] != nil {
			t.Fatal("null Write(object) argument incorrectly rejected")
		}
	})
	t.Run("missing-response-wrapper-and-vs-remain-pending", func(t *testing.T) {
		for _, stage := range []string{"response", "top", "down", "vs"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				switch stage {
				case "response":
					p.Response = nil
				case "top":
					p.Top = nil
				case "down":
					p.Down = nil
				case "vs":
					p.GetVS = nil
				}
				if _, err := RenderWAPLinkAdvertise(s, p); !errors.Is(err, auth.ErrWAPLinkPending) {
					t.Fatal("missing original render dependency not pending")
				}
			})
		}
	})
	t.Run("null-base-frame-rejected-without-response-access", func(t *testing.T) {
		for _, kind := range []string{"state", "body", "sid"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkAdvertiseRenderIncrementFixture(t, &events, &chunks, &objects)
				switch kind {
				case "state":
					s = nil
				case "body":
					s.WAPLoadBodyState = nil
				case "sid":
					s.SIDReadState = nil
				}
				if _, err := RenderWAPLinkAdvertise(s, p); err == nil || len(events) != 0 {
					t.Fatal("renderer accepted null base frame")
				}
			})
		}
	})
}
