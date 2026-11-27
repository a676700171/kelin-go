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

type bookModRenderFixture struct {
	f *bookLockRenderFixture
	s *auth.WAPBookModState
	p WAPBookModRenderSteps
}

func newBookModRenderFixture(ver, info string, viewtype int64, web string) *bookModRenderFixture {
	t := legacy.TextFromString
	f := newBookLockRenderFixture(ver, "", info, web)
	s := &auth.WAPBookModState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, INFO: f.s.INFO, ERROR: f.s.ERROR, TitleMax: t("2"), ContentMax: t("5"), Book: auth.NewWAPBBSModel()}
	s.Book.BookTitle = append(t("title<&"), 0xd800, '>')
	s.Book.BookAuthor = append(t("author<&"), 0xdc00, '>')
	s.Book.BookContent = append(append(t("content<&"), 0xd800), t(">[br]next[BR]\r\nraw")...)
	s.Book.ViewType, s.Book.ViewMoney = viewtype, -5
	s.Site = &auth.WAPUserModel{SiteMoneyName: t("coins<&>")}
	return &bookModRenderFixture{f: f, s: s, p: WAPBookModRenderSteps{WAPBookLockRenderSteps: f.p}}
}

func TestWAPBookModRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_mod_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "D5959BECBCCF9319D6E7BF64E66AF76ECB926E1D837D15CE6A6C403E64038268" {
		t.Fatal("pinned modify receipt changed")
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
			ViewType             int64
			Output               legacy.Text
			Events               []bookLockRenderEvent
			Ended                bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 27 || len(data.Cases) != 27 || data.Manifest.Template != "EE6C7C0DB6E34719D6DE7663E884D24BF09F4061B9CEF5E135579AACE7417B14" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookModRenderFixture(v.Ver, v.Info, v.ViewType, v.Web)
			ended, err := RenderWAPBookMod(c.s, c.p)
			if err != nil || ended != v.Ended {
				t.Fatal("End boundary differs", ended, err)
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

func TestWAPBookModRenderAllInfoKeepOriginalForm(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"", "OK", "NULL", "UNKNOWN"} {
			t.Run(ver+":"+info, func(t *testing.T) {
				c := newBookModRenderFixture(ver, info, 7, "")
				c.p.GetLang = nil
				if ended, err := RenderWAPBookMod(c.s, c.p); err != nil || ended {
					t.Fatal(ended, err)
				}
				out := c.f.output.String()
				if !strings.HasPrefix(out, "response-prefix:TOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || !strings.Contains(out, "book_list.aspx?action=class&amp;siteid=") {
					t.Fatal("literal/local builder/footer changed")
				}
				if ver == "1" {
					if !strings.Contains(out, "<anchor><go href=") || !strings.Contains(out, "name=\"book_titleR17\"") || !strings.Contains(out, "value=\"$(viewmoneyR17)\"") {
						t.Fatal("WML form must remain in every INFO")
					}
				} else if !strings.Contains(out, "<form name=\"go\"") || !strings.Contains(out, "rows=\"12\" style=\"width:100%\"") {
					t.Fatal("HTML form must remain in every INFO")
				}
				if info == "NULL" && !strings.Contains(out, "<b><b>\u6807\u9898\u6700\u5c112\u5b57\uff0c\u5185\u5bb9\u6700\u5c115\u5b57\uff01</b><br/></b><br/>") {
					t.Fatal("original duplicate NULL bold tags changed")
				}
				for option := 0; option < 8; option++ {
					if !strings.Contains(out, fmt.Sprintf("<option value=\"%d\">%d_", option, option)) {
						t.Fatal("original special option missing", option)
					}
				}
				if !strings.Contains(out, "6_\u4ed8\u8d39coins<&>\u53ef\u89c1\u9700\u8981") || strings.Contains(out, "&lt;") {
					t.Fatal("raw money name/text unexpectedly escaped")
				}
			})
		}
	}
}

func TestWAPBookModRenderUTF16ContentAndRandomFields(t *testing.T) {
	tx := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			c := newBookModRenderFixture(ver, "", 7, "")
			c.s.R = legacy.Text{0xd800}
			before := append(legacy.Text{}, c.s.Book.BookContent...)
			if _, err := RenderWAPBookMod(c.s, c.p); err != nil {
				t.Fatal(err)
			}
			out := c.f.output
			contains := func(needle legacy.Text) bool {
				for i := 0; i+len(needle) <= len(out); i++ {
					if reflect.DeepEqual(out[i:i+len(needle)], needle) {
						return true
					}
				}
				return false
			}
			if ver == "1" {
				if !contains(append(append(tx("name=\"viewmoney"), 0xd800), tx("\"")...)) || !contains(before) {
					t.Fatal("WML raw content/random surrogate changed")
				}
			} else {
				if !contains(before.Replace("[br]", "\r\n")) || !strings.Contains(out.String(), "[BR]") {
					t.Fatal("HTML exact UTF16 [br] replacement changed")
				}
			}
			if !reflect.DeepEqual(c.s.Book.BookContent, before) {
				t.Fatal("renderer must not mutate stored model content")
			}
		})
	}
}

func TestWAPBookModRenderLiveGettersAndRepeatedCurrentOption(t *testing.T) {
	c := newBookModRenderFixture("2", "", 7, "")
	calls := 0
	c.p.BookNumber = func(book *auth.WAPBBSModel, name string) (int64, error) {
		if book != c.s.Book {
			t.Fatal("stale getter model")
		}
		if name == "viewtype" {
			calls++
			if calls == 1 {
				return 7, nil
			}
			return 9, nil
		}
		return book.ViewMoney, nil
	}
	c.p.SiteText = func(site any, name string) (legacy.Text, error) {
		if site != c.s.Site || name != "sitemoneyname" {
			t.Fatal("site getter receiver/property changed")
		}
		c.s.ID = legacy.TextFromString("LATE")
		return legacy.TextFromString("LIVE<&>"), nil
	}
	if _, err := RenderWAPBookMod(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	out := c.f.output.String()
	if calls != 2 || !strings.Contains(out, "<option value=\"7\">9</option>") || !strings.Contains(out, "name=\"id\" value=\"LATE\"") || !strings.Contains(out, "6_\u4ed8\u8d39LIVE<&>") {
		t.Fatal("repeated/live model or field reads changed")
	}
}

func TestWAPBookModRenderConvertedSlotsAndEnd(t *testing.T) {
	c := newBookModRenderFixture("2", "OK", 7, "no-slot")
	c.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("must convert WEB before body insertion")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	ended, err := RenderWAPBookMod(c.s, c.p)
	if err != nil || !ended {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<form name=\"go\"") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") {
		t.Fatal("converted slots/raw UTF16/End changed")
	}
}

func TestWAPBookModRenderLiveVersionAndSavedResponse(t *testing.T) {
	c := newBookModRenderFixture("1", "", 0, "")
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
	prior := c.p.Top
	c.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		writer = 2
		c.s.Ver = legacy.TextFromString("2")
		return prior(v, w)
	}
	if _, err := RenderWAPBookMod(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2, 2}) || !strings.Contains(c.f.output.String(), "<form name=\"go\"") {
		t.Fatal("saved Response or live ver changed", writers)
	}
}

func TestWAPBookModRenderNullAndDependencyErrors(t *testing.T) {
	c := newBookModRenderFixture("1", "", 0, "")
	c.s.Book.BookContent = nil
	if _, err := RenderWAPBookMod(c.s, c.p); err != nil {
		t.Fatal("WML concat accepts null content", err)
	}
	c = newBookModRenderFixture("2", "", 0, "")
	c.s.Book.BookContent = nil
	if _, err := RenderWAPBookMod(c.s, c.p); err == nil {
		t.Fatal("HTML content.Replace null must fail")
	}
	c = newBookModRenderFixture("1", "", 0, "")
	c.p.Top = nil
	if _, err := RenderWAPBookMod(c.s, c.p); !errors.Is(err, auth.ErrWAPBookModPending) {
		t.Fatal("missing helper pending changed", err)
	}
	c = newBookModRenderFixture("2", "", 0, "[view]")
	sentinel := errors.New("conversion stopped")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookMod(c.s, c.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range c.f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed conversion continued")
		}
	}
	if ended, err := RenderWAPBookMod(nil, WAPBookModRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}
