package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookModAddRenderFixture struct {
	f *bookLockRenderFixture
	s *auth.WAPBookModAddState
	p WAPBookModAddRenderSteps
}

func newBookModAddRenderFixture(ver, info, web string) *bookModAddRenderFixture {
	f := newBookLockRenderFixture(ver, "", info, web)
	s := &auth.WAPBookModAddState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, INFO: f.s.INFO, ERROR: f.s.ERROR}
	s.Book = auth.NewWAPBBSModel()
	s.Book.BookTitle = append(legacy.TextFromString("title<&"), 0xd800, '>')
	s.Book.BookAuthor = append(legacy.TextFromString("author<&"), 0xdc00, '>')
	s.Book.BookContent = legacy.TextFromString("stored content must not appear")
	s.BookContent = append(append(legacy.TextFromString("continue<&"), 0xd800), legacy.TextFromString(">[br]next[BR]\r\nraw")...)
	s.TitleMax, s.ContentMax = legacy.TextFromString("2"), legacy.TextFromString("5")
	return &bookModAddRenderFixture{f: f, s: s, p: WAPBookModAddRenderSteps{WAPBookLockRenderSteps: f.p}}
}

func TestWAPBookModAddRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_modadd_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "950FB05E342EB0EA412A4A541FBCA22580A42591FDCD81116CFF814DEE326707" {
		t.Fatal("pinned check receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Template       string `json:"template_sha256"`
			Audit          struct {
				Verbatim bool `json:"verbatim_inline"`
				Unknown  int  `json:"unknown_calls"`
				Handlers int
				Before   legacy.Text `json:"before_utf16"`
				After    legacy.Text `json:"after_utf16"`
			}
		}
		Cases []struct {
			Name, Ver, Info, Web string
			Output               legacy.Text
			Events               []bookLockRenderEvent
			Ended                bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 11 || len(data.Cases) != 11 || data.Manifest.Template != "A5C7AFA6212B90DD9A108AE8E9859F4745236CD5FA36F02FBA26F48EA3D31492" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookModAddRenderFixture(v.Ver, v.Info, v.Web)
			ended, err := RenderWAPBookModAdd(c.s, c.p)
			if err != nil || ended != v.Ended {
				t.Fatal("original End boundary differs", ended, err)
			}
			if !reflect.DeepEqual(c.f.output, v.Output) {
				for i := 0; i < len(c.f.output) && i < len(v.Output); i++ {
					if c.f.output[i] != v.Output[i] {
						t.Fatalf("first original output difference offset %d got=%04X want=%04X", i, c.f.output[i], v.Output[i])
					}
				}
				t.Fatalf("output length got=%d want=%d", len(c.f.output), len(v.Output))
			}
			if !reflect.DeepEqual(c.f.events, v.Events) {
				for i := 0; i < len(c.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(c.f.events[i], v.Events[i]) {
						t.Fatalf("first original event difference %d got=%v want=%v", i, c.f.events[i], v.Events[i])
					}
				}
				t.Fatalf("event count got=%d want=%d", len(c.f.events), len(v.Events))
			}
		})
	}
}

func TestWAPBookModAddRenderConvertBeforeReplaceAndEnd(t *testing.T) {
	c := newBookModAddRenderFixture("2", "OK", "no-slot")
	c.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("body inserted before Convert")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	if ended, err := RenderWAPBookModAdd(c.s, c.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<form name=\"go\"") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") || strings.Contains(out, "response-prefix") {
		t.Fatal("custom Clear/UTF16/repeated Replace/End changed")
	}
	c = newBookModAddRenderFixture("2", "", "")
	c.f.web = nil
	if ended, err := RenderWAPBookModAdd(c.s, c.p); !ended || err != nil || c.f.output.String() != "C[]" {
		t.Fatal("null WEB must not equal the original empty string", ended, err)
	}
}

func TestWAPBookModAddRenderSavedResponseAndLiveVersion(t *testing.T) {
	c := newBookModAddRenderFixture("1", "", "")
	writer := 1
	var writers []int
	c.p.Response = func() (func(legacy.Text) error, error) {
		saved := writer
		return func(v legacy.Text) error {
			writers = append(writers, saved)
			c.f.output = append(c.f.output, v...)
			return nil
		}, nil
	}
	old := c.p.Top
	c.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		writer = 2
		c.s.Ver = legacy.TextFromString("2")
		return old(v, w)
	}
	if _, err := RenderWAPBookModAdd(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2, 2}) || !strings.Contains(c.f.output.String(), "<form name=\"go\"") {
		t.Fatal("Response captured after helper or version cached before Top", writers)
	}
}

func TestWAPBookModAddRenderPendingAndExceptionBoundaries(t *testing.T) {
	for _, missing := range []string{"top", "web", "clear", "convert", "end", "down"} {
		t.Run(missing, func(t *testing.T) {
			web := "[view]"
			if missing == "down" {
				web = ""
			}
			c := newBookModAddRenderFixture("2", "", web)
			switch missing {
			case "top":
				c.p.Top = nil
			case "web":
				c.p.WEB = nil
			case "clear":
				c.p.Clear = nil
			case "convert":
				c.p.Convert = nil
			case "end":
				c.p.End = nil
			case "down":
				c.p.Down = nil
			}
			if _, err := RenderWAPBookModAdd(c.s, c.p); !errors.Is(err, auth.ErrWAPBookModAddPending) {
				t.Fatal("pending helper changed", err)
			}
		})
	}
	c := newBookModAddRenderFixture("2", "", "[view]")
	sentinel := errors.New("controlled Convert failure")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookModAdd(c.s, c.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range c.f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed conversion continued")
		}
	}
	c = newBookModAddRenderFixture("2", "", "[view]")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
	if ended, err := RenderWAPBookModAdd(c.s, c.p); ended || err == nil {
		t.Fatal("null Convert result must fail Replace", ended, err)
	}
	c = newBookModAddRenderFixture("2", "", "[view]")
	c.p.End = func() error { return sentinel }
	if ended, err := RenderWAPBookModAdd(c.s, c.p); !ended || err != sentinel {
		t.Fatal("End return boundary changed", ended, err)
	}
	c = newBookModAddRenderFixture("1", "", "")
	c.p.WEB, c.p.Convert, c.p.Clear, c.p.End = nil, nil, nil, nil
	if _, err := RenderWAPBookModAdd(c.s, c.p); err != nil {
		t.Fatal("WML should not use HTML-only helpers", err)
	}
	if ended, err := RenderWAPBookModAdd(nil, WAPBookModAddRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}

func TestWAPBookModAddRenderOriginalFormRawContinuedField(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"", "OK", "NULL", "UNKNOWN"} {
			t.Run(ver+":"+info, func(t *testing.T) {
				c := newBookModAddRenderFixture(ver, info, "")
				c.p.GetLang = nil
				c.s.Lang = legacy.TextFromString("0")
				before := append(legacy.Text{}, c.s.BookContent...)
				if ended, err := RenderWAPBookModAdd(c.s, c.p); ended || err != nil {
					t.Fatal(ended, err)
				}
				out := c.f.output.String()
				if !strings.HasPrefix(out, "response-prefix:TOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || !strings.Contains(out, "[br]next[BR]\r\nraw") || strings.Contains(out, "stored content must not appear") || strings.Contains(out, "book_author\"") || strings.Contains(out, "&lt;") || !reflect.DeepEqual(before, c.s.BookContent) {
					t.Fatal("raw standalone continued field or literal changed")
				}
				prefix := "<input type=\"hidden\" name=\""
				names := []string{"action", "id", "classid", "siteid", "lpage", "sid"}
				if ver == "1" {
					prefix = "<postfield name=\""
					names = []string{"action", "id", "classid", "siteid", "lpage", "book_title", "book_content", "sid"}
					if !strings.Contains(out, "name=\"book_contentR17\"") || !strings.Contains(out, "value=\"$(book_contentR17)\"") || !strings.Contains(out, "<input type=\"text\"  name=\"book_content") || !strings.Contains(out, "\" /><br/>") || !strings.Contains(out, "</go>\u786e \u5b9a</anchor>") {
						t.Fatal("WML R/spacing/submit changed")
					}
				} else if !strings.Contains(out, "<div class=\"title\">\u7e8c\u8cbc\u5185\u5bb9</div>") || !strings.Contains(out, "<form name=\"go\" action=\"/root/bbs/book_view_modadd.aspx\" method=\"post\">") || !strings.Contains(out, "name=\"bt\" value=\"\u63d0 \u4ea4\"") || !strings.Contains(out, "rows=\"12\" style=\"width:100%\"") {
					t.Fatal("mixed-script title/HTML form changed")
				}
				position := -1
				for _, name := range names {
					next := strings.Index(out, prefix+name+"\"")
					if next <= position {
						t.Fatal("original field order changed", name)
					}
					position = next
				}
				if strings.Count(out, prefix) != len(names) {
					t.Fatal("field count changed")
				}
				if info == "NULL" && !strings.Contains(out, "<b><b>\u6807\u9898\u6700\u5c112\u5b57\uff0c\u5185\u5bb9\u6700\u5c115\u5b57\uff01</b><br/></b><br/>") {
					t.Fatal("original NULL duplicate bold tags changed")
				}
				if info == "OK" && ver == "2" && !strings.Contains(out, "</a></b><br/></div>") {
					t.Fatal("HTML OK link acquired a trailing space")
				}
			})
		}
	}
}

func TestWAPBookModAddRenderLiveBookAndNullContinuedContent(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		c := newBookModAddRenderFixture(ver, "", "")
		c.s.BookContent, c.s.Book.BookTitle, c.s.Book.BookAuthor = nil, nil, nil
		if _, err := RenderWAPBookModAdd(c.s, c.p); err != nil {
			t.Fatal("null concatenation must not call Replace", err)
		}
		c = newBookModAddRenderFixture(ver, "", "")
		calls := []string{}
		c.p.BookText = func(model *auth.WAPBBSModel, name string) (legacy.Text, error) {
			if model != c.s.Book {
				t.Fatal("stale model")
			}
			calls = append(calls, name)
			if name == "book_title" {
				c.s.Book = &auth.WAPBBSModel{BookAuthor: legacy.TextFromString("NEW_AUTHOR")}
				return legacy.TextFromString("LIVE_TITLE"), nil
			}
			c.s.BookContent = legacy.TextFromString("LIVE_CONTENT[br]")
			return model.BookAuthor, nil
		}
		if _, err := RenderWAPBookModAdd(c.s, c.p); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(calls, []string{"book_title", "book_author"}) || !strings.Contains(c.f.output.String(), "NEW_AUTHOR") || !strings.Contains(c.f.output.String(), "LIVE_CONTENT[br]") {
			t.Fatal("live getter order or independent content changed", calls)
		}
	}
}
