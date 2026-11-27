package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookCheckRenderFixture struct {
	f *bookLockRenderFixture
	s *auth.WAPBookCheckState
	p WAPBookCheckRenderSteps
}

func newBookCheckRenderFixture(ver, info, web string) *bookCheckRenderFixture {
	f := newBookLockRenderFixture(ver, "", info, web)
	s := &auth.WAPBookCheckState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, INFO: f.s.INFO, ERROR: f.s.ERROR}
	return &bookCheckRenderFixture{f: f, s: s, p: f.p}
}

func TestWAPBookCheckRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_check_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "2369B1545BFC7EB3A6019AFA680124D161478E463A65D36DF512EECE9EB5416B" {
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
	if data.Manifest.Version != 1 || data.Manifest.Cases != 11 || len(data.Cases) != 11 || data.Manifest.Template != "E3DF089CD3C3BF8BB9F630474B0830723475F93E96773D4C617701FE3BC8848B" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookCheckRenderFixture(v.Ver, v.Info, v.Web)
			ended, err := RenderWAPBookCheck(c.s, c.p)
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

func TestWAPBookCheckRenderAllInfoFormNoModelDependency(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"", "OK", "NULL", "UNKNOWN"} {
			t.Run(ver+":"+info, func(t *testing.T) {
				c := newBookCheckRenderFixture(ver, info, "")
				c.p.GetLang = nil
				c.s.Lang = legacy.TextFromString("0")
				c.s.Book, c.s.Class, c.s.Site, c.s.R = nil, nil, nil, nil
				c.s.Action = legacy.TextFromString("not the inline action")
				if ended, err := RenderWAPBookCheck(c.s, c.p); err != nil || ended {
					t.Fatal(ended, err)
				}
				out := c.f.output.String()
				if !strings.HasPrefix(out, "response-prefix:TOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || strings.Contains(out, "book_title") || strings.Contains(out, "book_content") || strings.Contains(out, "ischeck") || strings.Contains(out, "not the inline action") {
					t.Fatal("literal/form/model independence changed")
				}
				if !strings.Contains(out, "=[sid]\u6216=[sid1]") || !strings.Contains(out, "\u8fc7\u6ee4\u6210=[sid2]") || !strings.Contains(out, "\u6ce8\u610f[sid2]\u524d\u9762\u6709=\u53f7\u624d\u5904\u7406") {
					t.Fatal("original SID placeholder explanation changed")
				}
				prefix := "<input type=\"hidden\" name=\""
				if ver == "1" {
					prefix = "<postfield name=\""
					if !strings.Contains(out, "<anchor><go href=\"/root/bbs/book_view_check.aspx\" method=\"post\" accept-charset=\"utf-8\">") || !strings.Contains(out, "</go>\u786e\u5b9a</anchor>") {
						t.Fatal("WML submission changed")
					}
				} else if !strings.Contains(out, "<form name=\"go\" action=\"/root/bbs/book_view_check.aspx\" method=\"post\">") || !strings.Contains(out, "name=\"bt\" value=\"\u786e\u5b9a\"") {
					t.Fatal("HTML form changed")
				}
				position := -1
				for _, name := range []string{"action", "id", "classid", "siteid", "lpage", "sid"} {
					next := strings.Index(out, prefix+name+"\"")
					if next <= position {
						t.Fatal("original six-field order changed", name)
					}
					position = next
				}
				if strings.Count(out, prefix) != 6 || !strings.Contains(out, prefix+"action\" value=\"gomod\"") || !strings.Contains(out, prefix+"sid\" value=\"SID<&>\"") || strings.Contains(out, "&lt;") {
					t.Fatal("original field count/raw values changed")
				}
				if info == "NULL" && (strings.Contains(out, "<b>") || strings.Contains(out, "\u6807\u9898\u6700\u5c11")) {
					t.Fatal("NULL is deliberately an empty branch")
				}
				if info == "OK" && ver == "2" && !strings.Contains(out, "</a> </b><br/></div>") {
					t.Fatal("HTML OK link must remain inside bold tip with trailing space")
				}
				if !strings.Contains(out, "book_list.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=SID<&>") || !strings.Contains(out, "</a> <a href=\"/root/bbs/book_view_admin.aspx") {
					t.Fatal("footer query order/spacing changed")
				}
			})
		}
	}
}

func TestWAPBookCheckRenderUTF16NullAndLiveFields(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			c := newBookCheckRenderFixture(ver, "OK", "")
			c.s.ID, c.s.LPage, c.s.INFO, c.s.ERROR = legacy.Text{0xd800}, nil, nil, nil
			if _, err := RenderWAPBookCheck(c.s, c.p); err != nil {
				t.Fatal("null string concatenation must succeed", err)
			}
			needle := append(append(legacy.TextFromString("name=\"id\" value=\""), 0xd800), '"')
			if !slices.Contains(c.f.output, uint16(0xd800)) || !strings.Contains(c.f.output.String(), "name=\"lpage\" value=\"\"") {
				t.Fatal("raw/null field output changed", needle)
			}
			c = newBookCheckRenderFixture(ver, "OK", "")
			old := c.p.GetLang
			c.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
				if strings.HasSuffix(v.String(), "|Successfully modified") {
					c.s.ID = legacy.TextFromString("LIVE<&>")
				}
				return old(v)
			}
			if _, err := RenderWAPBookCheck(c.s, c.p); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(c.f.output.String(), "name=\"id\" value=\"LIVE<&>\"") || !strings.Contains(c.f.output.String(), "&amp;id=LIVE<&>&amp;sid=") {
				t.Fatal("fields were snapshotted before their original use")
			}
		})
	}
}

func TestWAPBookCheckRenderConvertBeforeReplaceAndEnd(t *testing.T) {
	c := newBookCheckRenderFixture("2", "OK", "no-slot")
	c.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("body inserted before Convert")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	if ended, err := RenderWAPBookCheck(c.s, c.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<form name=\"go\"") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") || strings.Contains(out, "response-prefix") {
		t.Fatal("custom Clear/UTF16/repeated Replace/End changed")
	}
	c = newBookCheckRenderFixture("2", "", "")
	c.f.web = nil
	if ended, err := RenderWAPBookCheck(c.s, c.p); !ended || err != nil || c.f.output.String() != "C[]" {
		t.Fatal("null WEB must not equal the original empty string", ended, err)
	}
}

func TestWAPBookCheckRenderSavedResponseAndLiveVersion(t *testing.T) {
	c := newBookCheckRenderFixture("1", "", "")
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
	if _, err := RenderWAPBookCheck(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2, 2}) || !strings.Contains(c.f.output.String(), "<form name=\"go\"") {
		t.Fatal("Response captured after helper or version cached before Top", writers)
	}
}

func TestWAPBookCheckRenderPendingAndExceptionBoundaries(t *testing.T) {
	for _, missing := range []string{"top", "web", "clear", "convert", "end", "down"} {
		t.Run(missing, func(t *testing.T) {
			web := "[view]"
			if missing == "down" {
				web = ""
			}
			c := newBookCheckRenderFixture("2", "", web)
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
			if _, err := RenderWAPBookCheck(c.s, c.p); !errors.Is(err, auth.ErrWAPBookCheckPending) {
				t.Fatal("pending helper changed", err)
			}
		})
	}
	c := newBookCheckRenderFixture("2", "", "[view]")
	sentinel := errors.New("controlled Convert failure")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookCheck(c.s, c.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range c.f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed conversion continued")
		}
	}
	c = newBookCheckRenderFixture("2", "", "[view]")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
	if ended, err := RenderWAPBookCheck(c.s, c.p); ended || err == nil {
		t.Fatal("null Convert result must fail Replace", ended, err)
	}
	c = newBookCheckRenderFixture("2", "", "[view]")
	c.p.End = func() error { return sentinel }
	if ended, err := RenderWAPBookCheck(c.s, c.p); !ended || err != sentinel {
		t.Fatal("End return boundary changed", ended, err)
	}
	c = newBookCheckRenderFixture("1", "", "")
	c.p.WEB, c.p.Convert, c.p.Clear, c.p.End = nil, nil, nil, nil
	if _, err := RenderWAPBookCheck(c.s, c.p); err != nil {
		t.Fatal("WML should not use HTML-only helpers", err)
	}
	if ended, err := RenderWAPBookCheck(nil, WAPBookCheckRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}
