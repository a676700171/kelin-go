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

type bookChangeRenderFixture struct {
	f *bookLockRenderFixture
	s *auth.WAPBookChangeState
	p WAPBookChangeRenderSteps
}

func newBookChangeRenderFixture(ver, info, web, list string) *bookChangeRenderFixture {
	f := newBookLockRenderFixture(ver, "", info, web)
	s := &auth.WAPBookChangeState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, INFO: f.s.INFO, ERROR: f.s.ERROR}
	s.ToClassID = legacy.TextFromString("99")
	s.Class = &auth.WAPClassModel{ClassID: 42, Name: append(legacy.TextFromString("original<&"), 0xd800, '>')}
	if list != "null" {
		s.ClassList = &auth.WAPClassList{Rows: []*auth.WAPClassModel{}}
	}
	if list == "two" {
		s.ClassList.Rows = []*auth.WAPClassModel{
			{ClassID: -5, Name: append(legacy.TextFromString("first<&"), 0xdc00, '>')},
			{ClassID: 99, Name: append(legacy.TextFromString("target<&"), 0xd800, '>')},
		}
	}
	return &bookChangeRenderFixture{f: f, s: s, p: WAPBookChangeRenderSteps{WAPBookLockRenderSteps: f.p}}
}

func TestWAPBookChangeRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_change_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "26DDB4A53CC9E19FF93A9AB7A24CC963EDCCAF52228B61BE6ED8B349C260E8F5" {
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
			Name, Ver, Info, Web, List string
			Output                     legacy.Text
			Events                     []bookLockRenderEvent
			Ended                      bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 27 || len(data.Cases) != 27 || data.Manifest.Template != "6FEA8A6509771DC9856C10E507DCCF15ED8751CDA3CCB8619D128143C4ED217E" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookChangeRenderFixture(v.Ver, v.Info, v.Web, v.List)
			ended, err := RenderWAPBookChange(c.s, c.p)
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

func TestWAPBookChangeRenderConvertBeforeReplaceAndEnd(t *testing.T) {
	c := newBookChangeRenderFixture("2", "OK", "no-slot", "two")
	c.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("body inserted before Convert")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	if ended, err := RenderWAPBookChange(c.s, c.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<form name=\"go\"") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") || strings.Contains(out, "response-prefix") {
		t.Fatal("custom Clear/UTF16/repeated Replace/End changed")
	}
	c = newBookChangeRenderFixture("2", "", "", "two")
	c.f.web = nil
	if ended, err := RenderWAPBookChange(c.s, c.p); !ended || err != nil || c.f.output.String() != "C[]" {
		t.Fatal("null WEB must not equal the original empty string", ended, err)
	}
}

func TestWAPBookChangeRenderSavedResponseAndLiveVersion(t *testing.T) {
	c := newBookChangeRenderFixture("1", "", "", "two")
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
	if _, err := RenderWAPBookChange(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2, 2}) || !strings.Contains(c.f.output.String(), "<form name=\"go\"") {
		t.Fatal("Response captured after helper or version cached before Top", writers)
	}
}

func TestWAPBookChangeRenderPendingAndExceptionBoundaries(t *testing.T) {
	for _, missing := range []string{"top", "web", "clear", "convert", "end", "down"} {
		t.Run(missing, func(t *testing.T) {
			web := "[view]"
			if missing == "down" {
				web = ""
			}
			c := newBookChangeRenderFixture("2", "", web, "two")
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
			if _, err := RenderWAPBookChange(c.s, c.p); !errors.Is(err, auth.ErrWAPBookChangePending) {
				t.Fatal("pending helper changed", err)
			}
		})
	}
	c := newBookChangeRenderFixture("2", "", "[view]", "two")
	sentinel := errors.New("controlled Convert failure")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookChange(c.s, c.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range c.f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed conversion continued")
		}
	}
	c = newBookChangeRenderFixture("2", "", "[view]", "two")
	c.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
	if ended, err := RenderWAPBookChange(c.s, c.p); ended || err == nil {
		t.Fatal("null Convert result must fail Replace", ended, err)
	}
	c = newBookChangeRenderFixture("2", "", "[view]", "two")
	c.p.End = func() error { return sentinel }
	if ended, err := RenderWAPBookChange(c.s, c.p); !ended || err != sentinel {
		t.Fatal("End return boundary changed", ended, err)
	}
	c = newBookChangeRenderFixture("1", "", "", "two")
	c.p.WEB, c.p.Convert, c.p.Clear, c.p.End = nil, nil, nil, nil
	if _, err := RenderWAPBookChange(c.s, c.p); err != nil {
		t.Fatal("WML should not use HTML-only helpers", err)
	}
	if ended, err := RenderWAPBookChange(nil, WAPBookChangeRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}

func TestWAPBookChangeRenderOriginalFormTargetAndList(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"", "OK", "SELECT", "UNKNOWN"} {
			t.Run(ver+":"+info, func(t *testing.T) {
				c := newBookChangeRenderFixture(ver, info, "", "two")
				c.p.GetLang = nil
				c.s.Lang = legacy.TextFromString("0")
				c.s.Book, c.s.BookVo = nil, nil
				if ended, err := RenderWAPBookChange(c.s, c.p); ended || err != nil {
					t.Fatal(ended, err)
				}
				out := c.f.output.String()
				if !strings.HasPrefix(out, "response-prefix:TOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || strings.Contains(out, "selected") || strings.Contains(out, "&lt;") || !strings.Contains(out, "<option value=\"-5\">-5_first<&") || !strings.Contains(out, "<option value=\"99\">99_target<&") {
					t.Fatal("raw option order/literals changed")
				}
				if !strings.Contains(out, "<br/><a href=\"/root/bbs/book_view.aspx?siteid=1000&amp;classid=99&amp;lpage=2&amp;id=101&amp;sid=SID<&>") || !strings.Contains(out, "book_list.aspx?action=class&amp;siteid=1000&amp;classid=42&amp;page=2&amp;sid=") || !strings.Contains(out, "book_view_admin.aspx?siteid=1000&amp;classid=42&amp;lpage=2&amp;id=") {
					t.Fatal("target subject/original list/admin or leading footer br changed")
				}
				prefix := "<input type=\"hidden\" name=\""
				names := []string{"action", "id", "classid", "siteid", "lpage", "sid"}
				if ver == "1" {
					prefix = "<postfield name=\""
					names = []string{"action", "id", "classid", "siteid", "lpage", "toclassid", "sid"}
					if !strings.Contains(out, "<select name=\"toclassidR17\" value=\"42\">") || !strings.Contains(out, "value=\"$(toclassidR17)\"") {
						t.Fatal("WML current select/R changed")
					}
				} else if !strings.Contains(out, "<form name=\"go\" action=\"book_view_change.aspx\" method=\"post\">") || !strings.Contains(out, "<select name=\"toclassid\" value=\"42\">") {
					t.Fatal("relative HTML form/current select changed")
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
				if info == "SELECT" && !strings.Contains(out, "<b>\u8bf7\u9009\u62e9\u680f\u76ee\uff01</b><br/>") {
					t.Fatal("SELECT tip changed")
				}
				if info == "OK" && ver == "2" && !strings.Contains(out, "\u8f6c\u79fb\u6210\u529f\uff01<a href=\"/root/bbs/book_list.aspx?action=class&amp;siteid=1000&amp;classid=42") {
					t.Fatal("HTML OK must return to original list")
				}
			})
		}
	}
}

func TestWAPBookChangeRenderLiveListReceiversAndRepeatedGetters(t *testing.T) {
	c := newBookChangeRenderFixture("2", "", "", "empty")
	first := &auth.WAPClassModel{ClassID: 10, Name: legacy.TextFromString("FIRST")}
	second := &auth.WAPClassModel{ClassID: 20, Name: legacy.TextFromString("SECOND")}
	third := &auth.WAPClassModel{ClassID: 30, Name: legacy.TextFromString("THIRD<&>")}
	c.s.ClassList.Rows = []*auth.WAPClassModel{first}
	listReads, numbers := 0, 0
	c.p.Classes = func() (*auth.WAPClassList, error) { listReads++; return c.s.ClassList, nil }
	c.p.ClassNumber = func(model *auth.WAPClassModel, name string) (int64, error) {
		if name != "classid" {
			t.Fatal(name)
		}
		numbers++
		if numbers == 1 {
			if model != first {
				t.Fatal("first item receiver changed")
			}
			c.s.ClassList = &auth.WAPClassList{Rows: []*auth.WAPClassModel{second}}
		} else {
			if model != second {
				t.Fatal("second item read was cached")
			}
			c.s.ClassList = &auth.WAPClassList{Rows: []*auth.WAPClassModel{third}}
		}
		return model.ClassID, nil
	}
	if _, err := RenderWAPBookChange(c.s, c.p); err != nil {
		t.Fatal(err)
	}
	if listReads != 7 || numbers != 2 || !strings.Contains(c.f.output.String(), "<option value=\"10\">20_THIRD<&></option>") {
		t.Fatal("List null/Count/three item reads or repeated classid changed", listReads, numbers)
	}
}

func TestWAPBookChangeRenderNullListAndItems(t *testing.T) {
	for _, mode := range []string{"null", "empty"} {
		c := newBookChangeRenderFixture("1", "", "", mode)
		if _, err := RenderWAPBookChange(c.s, c.p); err != nil || strings.Contains(c.f.output.String(), "<option") {
			t.Fatal("null/empty list must render an empty select", mode, err)
		}
	}
	c := newBookChangeRenderFixture("2", "", "", "empty")
	c.s.ClassList.Rows = []*auth.WAPClassModel{nil}
	if _, err := RenderWAPBookChange(c.s, c.p); err == nil {
		t.Fatal("null list item must fail original field access")
	}
	c = newBookChangeRenderFixture("2", "", "", "two")
	reads := 0
	c.p.Classes = func() (*auth.WAPClassList, error) {
		reads++
		if reads == 1 {
			return c.s.ClassList, nil
		}
		return nil, nil
	}
	if _, err := RenderWAPBookChange(c.s, c.p); err == nil || reads != 2 {
		t.Fatal("Count's separate null receiver must not be cached", reads, err)
	}
}
