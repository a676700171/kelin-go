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

type bookDelRenderFixture struct {
	f *bookLockRenderFixture
	s *auth.WAPBookDelState
	p WAPBookDelRenderSteps
}

func newBookDelRenderFixture(ver string, owner bool, info, web string) *bookDelRenderFixture {
	f := newBookLockRenderFixture(ver, "", info, web)
	s := &auth.WAPBookDelState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, INFO: f.s.INFO, ERROR: f.s.ERROR, Why: f.s.WhyLock, Book: auth.NewWAPBBSModel()}
	s.UserID = legacy.TextFromString("17")
	s.Book.BookPub = legacy.TextFromString("19")
	if owner {
		s.Book.BookPub = legacy.TextFromString("17")
	}
	return &bookDelRenderFixture{f: f, s: s, p: WAPBookDelRenderSteps{WAPBookLockRenderSteps: f.p}}
}

func TestWAPBookDelRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_del_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "7514EDA2792454C667EDCE02E52E2D142E3485E99333EB424679595E4A61B3CE" {
		t.Fatal("pinned delete receipt changed")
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
			Owner                bool
			Output               legacy.Text
			Events               []bookLockRenderEvent
			Ended                bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 18 || len(data.Cases) != 18 || data.Manifest.Template != "3ABDDADC0F547F708127BBD4BA69D1227CE26F7C72E9041FE7DCFCE1E7E22BD8" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookDelRenderFixture(v.Ver, v.Owner, v.Info, v.Web)
			ended, err := RenderWAPBookDel(c.s, c.p)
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

func TestWAPBookDelRenderOriginalDistinctForms(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			c := newBookDelRenderFixture(ver, false, "", "")
			c.p.GetLang = nil
			if ended, err := RenderWAPBookDel(c.s, c.p); err != nil || ended {
				t.Fatal(ended, err)
			}
			out := c.f.output.String()
			if !strings.HasPrefix(out, "response-prefix:TOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || !strings.Contains(out, "book_list.aspx?action=class&amp;siteid=") {
				t.Fatal("literal or footer changed")
			}
			if ver == "1" {
				if strings.Count(out, "method=\"post\" accept-charset=\"utf-8\"") != 3 || strings.Contains(out, "name=\"whyR") || !strings.Contains(out, "name=\"why\" value=\"$(why)\" />") {
					t.Fatal("WML original fixed why/POST fields changed")
				}
				for _, sub := range []string{"1", "2", "0"} {
					if !strings.Contains(out, "name=\"sub\" value=\""+sub+"\" />") {
						t.Fatal("original WML sub missing", sub)
					}
				}
			} else {
				if !strings.Contains(out, "method=\"get\">") || strings.Contains(out, "name=\"sub\"") || strings.Contains(out, "type=\"hidden\" name=\"action\"") {
					t.Fatal("HTML must retain original GET/action buttons")
				}
				for _, action := range []string{"Del_1", "Del_2", "Del_3"} {
					if !strings.Contains(out, "name=\"action\" value=\""+action+"\"") {
						t.Fatal("original HTML action button missing", action)
					}
				}
			}
			c = newBookDelRenderFixture(ver, true, "", "")
			if _, err := RenderWAPBookDel(c.s, c.p); err != nil {
				t.Fatal(err)
			}
			out = c.f.output.String()
			if strings.Contains(out, "name=\"why\"") || strings.Contains(out, "name=\"sub\"") || !strings.Contains(out, "action=godel&amp;id=101") || strings.Contains(out, "&amp;sub=") {
				t.Fatal("owner GET link must not acquire non-owner fields")
			}
		})
	}
}

func TestWAPBookDelRenderOwnerRawStringAndGetterOrder(t *testing.T) {
	c := newBookDelRenderFixture("2", true, "", "")
	c.s.Book.BookPub = legacy.TextFromString("017")
	if _, err := RenderWAPBookDel(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.f.output.String(), "<form name=\"f\"") {
		t.Fatal("owner comparison must not normalize numeric strings")
	}
	c = newBookDelRenderFixture("2", true, "", "")
	calls := 0
	c.p.BookText = func(book *auth.WAPBBSModel, name string) (legacy.Text, error) {
		calls++
		if book != c.s.Book || name != "book_pub" {
			t.Fatal("wrong getter receiver/property")
		}
		c.s.UserID = legacy.TextFromString("19")
		c.s.ID = legacy.TextFromString("LATE")
		return legacy.TextFromString("17"), nil
	}
	if _, err := RenderWAPBookDel(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || strings.Contains(c.f.output.String(), "<form name=\"f\"") || !strings.Contains(c.f.output.String(), "action=godel&amp;id=LATE") {
		t.Fatal("owner left operand must be captured before getter, links read live")
	}
}

func TestWAPBookDelRenderConvertedTemplateSlotsAndEnd(t *testing.T) {
	c := newBookDelRenderFixture("2", false, "", "no-slot")
	c.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("WEB must convert before body insertion")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	ended, err := RenderWAPBookDel(c.s, c.p)
	if err != nil || !ended {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<form name=\"f\"") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") {
		t.Fatal("raw UTF16 template replacement or End changed")
	}
}

func TestWAPBookDelRenderSkipsBookForOKAndUnknown(t *testing.T) {
	for _, info := range []string{"OK", "UNKNOWN"} {
		t.Run(info, func(t *testing.T) {
			c := newBookDelRenderFixture("2", true, info, "")
			c.s.Book = nil
			c.p.BookText = func(*auth.WAPBBSModel, string) (legacy.Text, error) {
				t.Fatal("must not read book outside blank INFO branch")
				return nil, nil
			}
			if _, err := RenderWAPBookDel(c.s, c.p); err != nil {
				t.Fatal(err)
			}
			out := c.f.output.String()
			if strings.Contains(out, "<form") || strings.Contains(out, "action=godel") {
				t.Fatal("success/unknown must not retain deletion controls")
			}
			if info == "OK" {
				start := strings.Index(out, "<div class=\"tip\">")
				stop := strings.Index(out[start:], "</div>") + start
				tip := out[start:stop]
				if !strings.Contains(tip, "book_list.aspx?action=class") || strings.Contains(tip, "book_view.aspx") {
					t.Fatal("HTML success must return to list")
				}
			}
		})
	}
}

func TestWAPBookDelRenderLiveVersionAndSavedResponse(t *testing.T) {
	c := newBookDelRenderFixture("1", true, "", "")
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
	if _, err := RenderWAPBookDel(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2, 2}) || !strings.Contains(c.f.output.String(), "<div class=\"title\">") {
		t.Fatal("saved Response receiver or post-Top version read changed", writers)
	}
}

func TestWAPBookDelRenderNullAndDependencyErrors(t *testing.T) {
	c := newBookDelRenderFixture("2", true, "", "")
	c.s.Book.BookPub = nil
	if _, err := RenderWAPBookDel(c.s, c.p); err == nil {
		t.Fatal("null BookPub.ToString must not become non-owner")
	}
	c = newBookDelRenderFixture("1", true, "", "")
	c.p.Top = nil
	if _, err := RenderWAPBookDel(c.s, c.p); !errors.Is(err, auth.ErrWAPBookDelPending) {
		t.Fatal("missing top pending changed", err)
	}
	c = newBookDelRenderFixture("2", false, "", "[view]")
	sentinel := errors.New("conversion stopped")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookDel(c.s, c.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range c.f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed dependency continued")
		}
	}
	if ended, err := RenderWAPBookDel(nil, WAPBookDelRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}
