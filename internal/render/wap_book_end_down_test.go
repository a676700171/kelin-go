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

type bookEndDownRenderFixture struct {
	f    *bookLockRenderFixture
	end  *auth.WAPBookEndState
	down *auth.WAPBookDownState
}

func newBookEndDownRenderFixture(action, ver, tops, info, web string) *bookEndDownRenderFixture {
	f := newBookLockRenderFixture(ver, tops, info, web)
	c := &bookEndDownRenderFixture{f: f}
	if action == "end" {
		c.end = &auth.WAPBookEndState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, Tops: f.s.Tops, INFO: f.s.INFO, ERROR: f.s.ERROR, WhyLock: f.s.WhyLock}
	} else {
		c.down = &auth.WAPBookDownState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, Tops: f.s.Tops, INFO: f.s.INFO, ERROR: f.s.ERROR}
	}
	return c
}

func (c *bookEndDownRenderFixture) render() (bool, error) {
	if c.end != nil {
		return RenderWAPBookEnd(c.end, c.f.p)
	}
	return RenderWAPBookDown(c.down, c.f.p)
}

func TestWAPBookEndDownRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_end_down_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "02DAE1027AAF9F7CBC95454385F99F2EA181F7384D8FBC30E8AE697C9D69CFD0" {
		t.Fatal("pinned end/down receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Audits         []struct {
				Action   string
				Template string `json:"template_sha256"`
				Verbatim bool   `json:"verbatim_inline"`
				Unknown  int    `json:"unknown_calls"`
				Handlers int
				Before   legacy.Text `json:"before_utf16"`
				After    legacy.Text `json:"after_utf16"`
			}
		}
		Cases []struct {
			Name, Action, Ver, Tops, Info, Web string
			Output                             legacy.Text
			Events                             []bookLockRenderEvent
			Ended                              bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 60 || len(data.Cases) != 60 || len(data.Manifest.Audits) != 2 {
		t.Fatal("whole batch accounting changed")
	}
	hashes := map[string]string{"end": "91DA54C66D873D2AE5EFB51ECF6BD8B0A2013A72DB7F8CB629B25407EDCC1A9C", "down": "6741C774E2B8DEA70AEF5FC2B770739978E376F4F2AFBDF984F1F06BA1FC4AB0"}
	for _, a := range data.Manifest.Audits {
		if hashes[a.Action] != a.Template || !a.Verbatim || a.Unknown != 0 || a.Handlers != 0 || !reflect.DeepEqual(a.Before, legacy.TextFromString("\r\n")) || !reflect.DeepEqual(a.After, legacy.TextFromString("\r\n\r\n\r\n")) {
			t.Fatal("inline/literal proof accounting changed", a.Action)
		}
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookEndDownRenderFixture(v.Action, v.Ver, v.Tops, v.Info, v.Web)
			ended, err := c.render()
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

func TestWAPBookEndDownRenderConvertedTemplateSlots(t *testing.T) {
	for _, action := range []string{"end", "down"} {
		t.Run(action, func(t *testing.T) {
			c := newBookEndDownRenderFixture(action, "2", "2", "", "no-slot")
			c.f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
				if v.String() != "no-slot" {
					t.Fatal("WEB must convert before body insertion")
				}
				return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
			}
			ended, err := c.render()
			if err != nil || !ended {
				t.Fatal(ended, err)
			}
			out := c.f.output.String()
			if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Count(out, "<div class=\"title\">") != 2 || strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") {
				t.Fatal("raw UTF16 converted slot/End semantics changed")
			}
		})
	}
}

func TestWAPBookEndRenderLiveFieldsAfterTop(t *testing.T) {
	c := newBookEndDownRenderFixture("end", "1", "0", "", "")
	prior := c.f.p.Top
	c.f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		c.end.Ver = legacy.TextFromString("2")
		c.end.Tops = legacy.TextFromString("2")
		c.end.LPage = legacy.TextFromString("LATE")
		c.end.WhyLock = legacy.TextFromString("LIVE<&>")
		return prior(v, w)
	}
	ended, err := c.render()
	if err != nil || ended {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if !strings.Contains(out, "<form name=\"f\"") || !strings.Contains(out, "name=\"tops\" value=\"2\"") || !strings.Contains(out, "name=\"lpage\" value=\"LATE\"") || !strings.Contains(out, "name=\"whylock\" value=\"LIVE<&>\"") || !strings.Contains(out, "Cancel Lock") {
		t.Fatal("initial cancel labels or live form fields changed")
	}
}

func TestWAPBookDownRenderOriginalNotDownAndHint(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			c := newBookEndDownRenderFixture("down", ver, "1", "NOTDOWN", "")
			c.f.p.GetLang = nil
			if _, err := c.render(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(c.f.output.String(), "<b>\u9644\u4ef6\u8d34\u4e0d\u80fd\u8bbe\u7f6e</b><br/>") {
				t.Fatal("NOTDOWN literal changed")
			}
			c = newBookEndDownRenderFixture("down", ver, "1", "", "")
			if _, err := c.render(); err != nil {
				t.Fatal(err)
			}
			out := c.f.output.String()
			tail := "</a><br/>\u6ce8\u610f\uff1a"
			if ver == "1" {
				tail = "</a><br/><br/>\u6ce8\u610f\uff1a"
			}
			if !strings.Contains(out, tail) || strings.Contains(out, "<form") || strings.Contains(out, "<postfield") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") {
				t.Fatal("original hint/form/literal semantics changed")
			}
		})
	}
}

func TestWAPBookEndDownRenderMissingAndNullDependencies(t *testing.T) {
	for _, action := range []string{"end", "down"} {
		t.Run(action, func(t *testing.T) {
			c := newBookEndDownRenderFixture(action, "2", "2", "", "[view]")
			sentinel := errors.New("conversion stopped")
			c.f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			if ended, err := c.render(); ended || err != sentinel {
				t.Fatal(ended, err)
			}
			for _, e := range c.f.events {
				if e.Stage == "end" || e.Stage == "down" {
					t.Fatal("error continued past boundary")
				}
			}
			c = newBookEndDownRenderFixture(action, "1", "0", "", "")
			c.f.p.Top = nil
			want := auth.ErrWAPBookEndPending
			if action == "down" {
				want = auth.ErrWAPBookDownPending
			}
			if _, err := c.render(); !errors.Is(err, want) {
				t.Fatal("wrong pending type", err)
			}
		})
	}
	if ended, err := RenderWAPBookEnd(nil, WAPBookEndRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
	if ended, err := RenderWAPBookDown(nil, WAPBookDownRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}
