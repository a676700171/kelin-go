package render

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapLinkChangeIncrementResponse struct {
	text   func(legacy.Text) error
	object func(*auth.WAPTextBuffer) error
}

func (r *wapLinkChangeIncrementResponse) WriteString(value legacy.Text) error { return r.text(value) }
func (r *wapLinkChangeIncrementResponse) WriteObject(value *auth.WAPTextBuffer) error {
	return r.object(value)
}
func (r *wapLinkChangeIncrementResponse) End() error { return errors.New("unexpected Response.End") }

// SOURCE dependency fixtures only. Literal ASPX tail and native wrapper,
// exception/language/culture domains still need independent acceptance.
func wapLinkChangeRenderIncrementFixture(t *testing.T, events *[]string, chunks *[]legacy.Text, objects *[]*auth.WAPTextBuffer) (*auth.WAPLinkChangeState, WAPLinkChangeRenderSteps) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkChangeState(x("instance"))
	s.SiteID, s.ClassID, s.SID, s.ID, s.Page, s.ToClassID = x("1000"), x("8"), x("sid-raw"), x("73"), x("2"), x("0099")
	s.HTTPStart, s.Ver, s.Lang, s.R = x("/base/"), x("2"), x("2"), x("R7")
	s.ERROR = x("ERROR")
	s.Class = &auth.WAPClassModel{Name: x("old-class")}
	s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{{ClassID: 42, Name: x("first")}, {ClassID: 43, Name: x("second")}})
	s.WML = &auth.WAPWMLContext{Ver: s.Ver}
	log := func(event string) { *events = append(*events, event) }
	response := &wapLinkChangeIncrementResponse{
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
	p := WAPLinkChangeRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) { log("response"); return response, nil },
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			log("lang:" + value.String())
			parts := strings.Split(value.String(), "|")
			if len(parts) != 3 {
				t.Fatal("original resource must have three variants")
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("top")
			if title.String() != "Transfer part" || w != s.WML {
				t.Fatal("Top resource or WML replaced")
			}
			return &auth.WAPTextBuffer{Text: x("TOP")}, nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			log("down")
			if w != s.WML {
				t.Fatal("Down WML replaced")
			}
			return &auth.WAPTextBuffer{Text: x("DOWN")}, nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			log("vs")
			if w != s.WML {
				t.Fatal("GetVS WML replaced")
			}
			return x("VS"), nil
		},
		ClassesCount: func(list *auth.WAPClassList) (int, error) { log("count"); return len(list.Rows), nil },
		ClassesItem: func(list *auth.WAPClassList, i int) (*auth.WAPClassModel, error) {
			log("item:" + strconv.Itoa(i))
			return list.Rows[i], nil
		},
		ClassNumber: func(model *auth.WAPClassModel, name string) (int64, error) {
			log("classnumber:" + name)
			if name != "classid" {
				t.Fatal("unexpected class numeric property")
			}
			return model.ClassID, nil
		},
		ClassText: func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			log("classtext:" + name)
			return model.Name, nil
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(value, 10))
			return x(strconv.FormatInt(value, 10)), nil
		},
	}
	return s, p
}

func wapLinkChangeRenderIncrementStrings(values []legacy.Text) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = value.String()
	}
	return out
}

func wapLinkChangeRenderIncrementExpected(wml bool) []string {
	back := "<br/><a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">Back to list</a>"
	options := []string{"<option value=\"42\">42_first</option>", "<option value=\"43\">43_second</option>"}
	var out []string
	if wml {
		out = []string{"<p>", "ERROR", "Original classID: 8<br/>", "Class Name: old-class<br/>", "Change ClassID*:<br/>", "<select name=\"toclassidR7\" value=\"0099\">"}
		out = append(out, options...)
		out = append(out, "</select><br/>", "<anchor><go href=\"/base/link/admin_WAPchange.aspx\" method=\"post\" accept-charset=\"utf-8\">",
			"<postfield name=\"action\" value=\"gomod\"/>", "<postfield name=\"id\" value=\"73\"/>", "<postfield name=\"classid\" value=\"8\"/>",
			"<postfield name=\"siteid\" value=\"1000\"/>", "<postfield name=\"page\" value=\"2\"/>", "<postfield name=\"toclassid\" value=\"$(toclassidR7)\"/>",
			"<postfield name=\"sid\" value=\"sid-raw\"/>", "</go>sure? really</anchor><br/><br/>", back, "VS", "</p>")
	} else {
		out = []string{"<div class=\"title\">Modify operation</div>", "<div class=\"tip\">", "ERROR", "</div>", "<div class=\"content\">",
			"Original classID: 8<br/>", "Class Name: old-class<br/>", "Change ClassID*:<br/>", "<form name=\"go\" action=\"admin_WAPchange.aspx\" method=\"post\">",
			"<select name=\"toclassid\">", "<option value=\"0099\">0099</option>"}
		out = append(out, options...)
		out = append(out, "</select><br/>", "<input type=\"hidden\" name=\"action\" value=\"gomod\"/>", "<input type=\"hidden\" name=\"id\" value=\"73\"/>",
			"<input type=\"hidden\" name=\"classid\" value=\"8\"/>", "<input type=\"hidden\" name=\"siteid\" value=\"1000\"/>",
			"<input type=\"hidden\" name=\"page\" value=\"2\"/>", "<input type=\"hidden\" name=\"sid\" value=\"sid-raw\"/>",
			"<input type=\"submit\" name=\"bt\" value=\"sure? really\"/>", "</form></div>", "<div class=\"mylink\">", back, "VS", "</div>")
	}
	return out
}

func TestWAPLinkChangeRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("original-write-boundaries-and-object-frame", func(t *testing.T) {
		for _, version := range []string{"1", "2", "3", ""} {
			t.Run("ver-"+version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver = x(version)
				ended, err := RenderWAPLinkChange(s, p)
				if err != nil || ended {
					t.Fatalf("ended/error %v/%v", ended, err)
				}
				want := wapLinkChangeRenderIncrementExpected(version == "1")
				if got := wapLinkChangeRenderIncrementStrings(chunks); !slices.Equal(got, want) {
					t.Fatalf("write sequence\ngot %q\nwant %q", got, want)
				}
				if len(objects) != 2 || objects[0].Text.String() != "TOP" || objects[1].Text.String() != "DOWN" ||
					!slices.Equal(events[:4], []string{"response", "lang:\u8f6c\u79fb\u680f\u76ee|\u8f49\u79fb\u6b04\u76ee|Transfer part", "top", "object:TOP"}) ||
					!slices.Equal(events[len(events)-3:], []string{"response", "down", "object:DOWN"}) {
					t.Fatal("Top/Down Write(object) ordering changed")
				}
			})
		}
	})
	t.Run("success-links-retain-raw-old-and-new-class-fields", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver, s.INFO = x(version), x("OK")
				if _, err := RenderWAPLinkChange(s, p); err != nil {
					t.Fatal(err)
				}
				got := wapLinkChangeRenderIncrementStrings(chunks)
				i := slices.Index(got, "ERROR")
				want := []string{"<b>", "Transfer modified", "</b><br/>",
					"<a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=8&amp;page=2&amp;sid=sid-raw\">Return to Original list</a><br/>",
					"<a href=\"/base/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=0099&amp;page=1&amp;sid=sid-raw\">Return to new list</a><br/>"}
				if !slices.Equal(got[i+1:i+6], want) || !strings.Contains(strings.Join(got, ""), "<select") {
					t.Fatal("success changed links or suppressed form")
				}
			})
		}
	})
	t.Run("null-info-label-is-after-error-and-before-form", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		s.INFO = x("NULL")
		if _, err := RenderWAPLinkChange(s, p); err != nil {
			t.Fatal(err)
		}
		got := wapLinkChangeRenderIncrementStrings(chunks)
		i := slices.Index(got, "ERROR")
		if !slices.Equal(got[i+1:i+4], []string{"<b>", "Please select the part!", "</b><br/>"}) || !strings.Contains(strings.Join(got, ""), `action="admin_WAPchange.aspx"`) {
			t.Fatal("NULL output moved or form removed")
		}
	})
	t.Run("original-controls-and-relative-modern-post-form", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			t.Run(version, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
				s.Ver = x(version)
				if _, err := RenderWAPLinkChange(s, p); err != nil {
					t.Fatal(err)
				}
				body := strings.Join(wapLinkChangeRenderIncrementStrings(chunks), "")
				matches := regexp.MustCompile(`<(?:select|input|postfield)\b[^>]*\bname="([^"]+)"`).FindAllStringSubmatch(body, -1)
				names := make([]string, len(matches))
				for i, match := range matches {
					names[i] = match[1]
				}
				want := []string{"toclassid", "action", "id", "classid", "siteid", "page", "sid", "bt"}
				if version == "1" {
					want = []string{"toclassidR7", "action", "id", "classid", "siteid", "page", "toclassid", "sid"}
				}
				if !slices.Equal(names, want) || !strings.Contains(body, `method="post"`) || strings.Contains(body, `name="getTotal"`) {
					t.Fatalf("control order/method %v", names)
				}
				if version != "1" && !strings.Contains(body, `<form name="go" action="admin_WAPchange.aspx" method="post">`) {
					t.Fatal("modern relative action replaced")
				}
			})
		}
	})
	t.Run("option-repeats-three-indexed-property-reads-before-format", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		if _, err := RenderWAPLinkChange(s, p); err != nil {
			t.Fatal(err)
		}
		index := slices.Index(events, "item:0")
		want := []string{"item:0", "classnumber:classid", "item:0", "classnumber:classid", "item:0", "classtext:classname", "number:42", "number:42", "write:<option value=\"42\">42_first</option>"}
		if index < 0 || !slices.Equal(events[index:index+len(want)], want) {
			t.Fatalf("option index/property/boxed order %v", events)
		}
		count := 0
		for _, event := range events {
			if event == "count" {
				count++
			}
		}
		if count != 3 {
			t.Fatal("Count read was cached or skipped")
		}
	})
	t.Run("distinct-option-reads-are-not-model-cached", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{{}})
		n := 0
		p.ClassesItem = func(*auth.WAPClassList, int) (*auth.WAPClassModel, error) {
			n++
			return &auth.WAPClassModel{ClassID: int64(n), Name: x("third-name")}, nil
		}
		if _, err := RenderWAPLinkChange(s, p); err != nil || n != 3 || !slices.Contains(wapLinkChangeRenderIncrementStrings(chunks), "<option value=\"1\">2_third-name</option>") {
			t.Fatal("repeated native indexed reads collapsed")
		}
	})
	t.Run("null-and-empty-classes-render-without-extra-message", func(t *testing.T) {
		for _, kind := range []string{"null", "empty"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				var chunks []legacy.Text
				var objects []*auth.WAPTextBuffer
				s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
				if kind == "null" {
					s.Classes = nil
				} else {
					s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{})
				}
				if _, err := RenderWAPLinkChange(s, p); err != nil {
					t.Fatal(err)
				}
				body := strings.Join(wapLinkChangeRenderIncrementStrings(chunks), "")
				if strings.Count(body, "<option") != 1 || !strings.Contains(body, "<option value=\"0099\">0099</option>") || strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55") ||
					len(objects) != 2 || kind == "null" && slices.Contains(events, "count") {
					t.Fatal("null/empty options created fallback/error or skipped footer")
				}
			})
		}
	})
	t.Run("null-row-fails-after-select-prefix-before-option-write", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{nil})
		p.ClassNumber = func(*auth.WAPClassModel, string) (int64, error) {
			t.Fatal("null row bypassed property receiver check")
			return 0, nil
		}
		if _, err := RenderWAPLinkChange(s, p); err == nil || len(objects) != 1 || chunks[len(chunks)-1].String() != "<option value=\"0099\">0099</option>" {
			t.Fatal("null option failure rewound prefix or emitted row")
		}
	})
	t.Run("option-property-failure-precedes-boxed-format-and-write", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("option-name")
		old := p.ClassText
		p.ClassText = func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			if model == s.Classes.Rows[0] {
				return nil, failure
			}
			return old(model, name)
		}
		if _, err := RenderWAPLinkChange(s, p); !errors.Is(err, failure) || slices.Contains(events, "number:42") || len(objects) != 1 {
			t.Fatal("option formatting ran before late property RHS failed")
		}
	})
	t.Run("response-receiver-acquired-before-option-expression", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		old := p.Response
		p.Response = func() (auth.WAPMessageResponse, error) {
			if len(chunks) > 0 && chunks[len(chunks)-1].String() == "<option value=\"0099\">0099</option>" {
				s.Classes = auth.WAPClassListFromRows([]*auth.WAPClassModel{{ClassID: 91, Name: x("replacement")}})
			}
			return old()
		}
		if _, err := RenderWAPLinkChange(s, p); err != nil || !slices.Contains(wapLinkChangeRenderIncrementStrings(chunks), "<option value=\"91\">91_replacement</option>") {
			t.Fatal("option operands read before Response getter")
		}
	})
	t.Run("typed-null-response-still-evaluates-top-expression", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		p.Response = func() (auth.WAPMessageResponse, error) { return (*wapLinkChangeIncrementResponse)(nil), nil }
		if _, err := RenderWAPLinkChange(s, p); err == nil || !slices.Contains(events, "top") || len(chunks) != 0 || len(objects) != 0 {
			t.Fatal("Response null check moved before Top RHS")
		}
	})
	t.Run("response-getter-failure-does-not-evaluate-top", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("response")
		p.Response = func() (auth.WAPMessageResponse, error) { return nil, failure }
		if _, err := RenderWAPLinkChange(s, p); !errors.Is(err, failure) || len(events) != 0 || len(chunks) != 0 || len(objects) != 0 {
			t.Fatal("Top ran after failed Response getter")
		}
	})
	t.Run("title-language-failure-keeps-prior-top-object", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("language")
		old := p.GetLang
		p.GetLang = func(resource legacy.Text) (legacy.Text, error) {
			if strings.HasSuffix(resource.String(), "|Modify operation") {
				return nil, failure
			}
			return old(resource)
		}
		if _, err := RenderWAPLinkChange(s, p); !errors.Is(err, failure) || len(objects) != 1 || len(chunks) != 0 {
			t.Fatal("language failure emitted partial current Write or rewound Top")
		}
	})
	t.Run("class-name-null-occurs-after-resource-and-original-id", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		s.Class = nil
		p.ClassText = func(*auth.WAPClassModel, string) (legacy.Text, error) {
			t.Fatal("null class bypassed receiver check")
			return nil, nil
		}
		if _, err := RenderWAPLinkChange(s, p); err == nil || !slices.Contains(events, "lang:\u539f\u680f\u76ee\u540d|\u539f\u6b04\u76ee\u540d|Class Name") ||
			chunks[len(chunks)-1].String() != "Original classID: 8<br/>" || len(objects) != 1 {
			t.Fatal("class name failure order differs")
		}
	})
	t.Run("write-failure-stops-subsequent-expressions", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("write")
		old := p.Response
		p.Response = func() (auth.WAPMessageResponse, error) {
			value, err := old()
			if err != nil {
				return nil, err
			}
			value.(*wapLinkChangeIncrementResponse).text = func(chunk legacy.Text) error { chunks = append(chunks, slices.Clone(chunk)); return failure }
			return value, nil
		}
		if _, err := RenderWAPLinkChange(s, p); !errors.Is(err, failure) || len(chunks) != 1 || chunks[0].String() != "<div class=\"title\">Modify operation</div>" || len(objects) != 1 || slices.Contains(events, "down") {
			t.Fatal("failed write continued render or removed emitted prefix")
		}
	})
	t.Run("down-failure-preserves-complete-body", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		failure := errors.New("down")
		p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, failure }
		if _, err := RenderWAPLinkChange(s, p); !errors.Is(err, failure) || len(objects) != 1 || !slices.Equal(wapLinkChangeRenderIncrementStrings(chunks), wapLinkChangeRenderIncrementExpected(false)) {
			t.Fatal("Down failure changed prior body output")
		}
	})
	t.Run("default-class-list-property-and-number-adapters", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		p.ClassText, p.ClassNumber, p.ClassesCount, p.ClassesItem, p.Int64Text = nil, nil, nil, nil, nil
		if _, err := RenderWAPLinkChange(s, p); err != nil || !slices.Equal(wapLinkChangeRenderIncrementStrings(chunks), wapLinkChangeRenderIncrementExpected(false)) {
			t.Fatal("default adapters changed output")
		}
	})
	t.Run("null-frame-and-null-top-down-object-boundaries", func(t *testing.T) {
		var events []string
		var chunks []legacy.Text
		var objects []*auth.WAPTextBuffer
		s, p := wapLinkChangeRenderIncrementFixture(t, &events, &chunks, &objects)
		p.Top = func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil }
		p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return nil, nil }
		if _, err := RenderWAPLinkChange(s, p); err != nil || len(objects) != 2 || objects[0] != nil || objects[1] != nil {
			t.Fatal("null Write(object) argument rejected")
		}
		s.WAPLoadBodyState = nil
		if _, err := RenderWAPLinkChange(s, p); err == nil {
			t.Fatal("null base frame accepted")
		}
	})
}
