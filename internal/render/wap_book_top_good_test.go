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

type bookTopGoodRenderFixture struct {
	f    *bookLockRenderFixture
	top  *auth.WAPBookTopState
	good *auth.WAPBookGoodState
}

func newBookTopGoodRenderFixture(action, ver, tops, info, web string) *bookTopGoodRenderFixture {
	f := newBookLockRenderFixture(ver, tops, info, web)
	c := &bookTopGoodRenderFixture{f: f}
	if action == "top" {
		c.top = &auth.WAPBookTopState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, Tops: f.s.Tops, INFO: f.s.INFO, ERROR: f.s.ERROR}
	} else {
		c.good = &auth.WAPBookGoodState{WAPLoadBodyState: f.s.WAPLoadBodyState, ID: f.s.ID, LPage: f.s.LPage, Tops: f.s.Tops, INFO: f.s.INFO, ERROR: f.s.ERROR}
	}
	return c
}

func (c *bookTopGoodRenderFixture) render() (bool, error) {
	if c.top != nil {
		return RenderWAPBookTop(c.top, c.f.p)
	}
	return RenderWAPBookGood(c.good, c.f.p)
}

func TestWAPBookTopGoodRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_top_good_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "413A42C4D43767AD7E9890106A24A93C3E7EA27B956141B32EA3A5A18A5C4082" {
		t.Fatal("pinned top/good receipt changed")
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
	if data.Manifest.Version != 1 || data.Manifest.Cases != 54 || len(data.Cases) != 54 || len(data.Manifest.Audits) != 2 {
		t.Fatal("whole batch accounting changed")
	}
	hashes := map[string]string{"top": "93881AD136BDBC7DA6D8DECDA6A62945710B75BA404A9318343EE40DC69F481B", "good": "4AA311BB9D64A3F52E1BEF11F03DCD78C282FD109ABF948670D3FECFE12459B7"}
	for _, a := range data.Manifest.Audits {
		if hashes[a.Action] != a.Template || !a.Verbatim || a.Unknown != 0 || a.Handlers != 0 || !reflect.DeepEqual(a.Before, legacy.TextFromString("\r\n")) || !reflect.DeepEqual(a.After, legacy.TextFromString("\r\n\r\n\r\n")) {
			t.Fatal("inline/literal proof accounting changed", a.Action)
		}
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookTopGoodRenderFixture(v.Action, v.Ver, v.Tops, v.Info, v.Web)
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

func TestWAPBookTopGoodRenderConvertedTemplateSlots(t *testing.T) {
	for _, action := range []string{"top", "good"} {
		t.Run(action, func(t *testing.T) {
			c := newBookTopGoodRenderFixture(action, "2", "1", "", "no-slot")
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

func TestWAPBookTopGoodRenderSuccessAdminAndLiteral(t *testing.T) {
	for _, action := range []string{"top", "good"} {
		t.Run(action, func(t *testing.T) {
			c := newBookTopGoodRenderFixture(action, "2", "0", "OK", "")
			c.f.p.GetLang = nil
			if ended, err := c.render(); err != nil || ended {
				t.Fatal(ended, err)
			}
			out := c.f.output.String()
			start := strings.Index(out, "<div class=\"tip\">")
			stop := strings.Index(out[start:], "</div>") + start
			tip := out[start:stop]
			if !strings.Contains(tip, "</b>  <a href=") || !strings.Contains(tip, "book_view_admin.aspx") || strings.Contains(tip, "book_view.aspx") {
				t.Fatal("HTML success must retain two spaces and return to admin")
			}
			if !strings.HasPrefix(out, "response-prefix:\r\nTOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || strings.Contains(out, "<form") || strings.Contains(out, "<postfield") {
				t.Fatal("original literal/no-form semantics changed")
			}
		})
	}
}

func TestWAPBookTopGoodRenderLiveFieldsAndResponseReceiver(t *testing.T) {
	for _, action := range []string{"top", "good"} {
		t.Run(action, func(t *testing.T) {
			c := newBookTopGoodRenderFixture(action, "1", "0", "", "")
			writer := 1
			var writers []int
			c.f.p.Response = func() (func(legacy.Text) error, error) {
				saved := writer
				return func(v legacy.Text) error {
					writers = append(writers, saved)
					c.f.output = append(c.f.output, v...)
					return nil
				}, nil
			}
			prior := c.f.p.Top
			c.f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				writer = 2
				if c.top != nil {
					c.top.Ver = legacy.TextFromString("2")
					c.top.Tops = legacy.TextFromString("9")
					c.top.LPage = legacy.TextFromString("LIVE")
				} else {
					c.good.Ver = legacy.TextFromString("2")
					c.good.Tops = legacy.TextFromString("9")
					c.good.LPage = legacy.TextFromString("LIVE")
				}
				return prior(v, w)
			}
			if _, err := c.render(); err != nil {
				t.Fatal(err)
			}
			out := c.f.output.String()
			if !reflect.DeepEqual(writers, []int{1, 1, 2, 2, 2}) || !strings.Contains(out, "<div class=\"title\">") || !strings.Contains(out, "tops=9&amp;id=") || !strings.Contains(out, "lpage=LIVE") || !strings.Contains(out, "Cancel Top") {
				t.Fatal("initial labels or live state/Response order changed", writers)
			}
		})
	}
}

func TestWAPBookTopGoodRenderMissingAndNullDependencies(t *testing.T) {
	for _, action := range []string{"top", "good"} {
		t.Run(action, func(t *testing.T) {
			c := newBookTopGoodRenderFixture(action, "2", "1", "", "[view]")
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
			c = newBookTopGoodRenderFixture(action, "1", "0", "", "")
			c.f.p.Top = nil
			want := auth.ErrWAPBookTopPending
			if action == "good" {
				want = auth.ErrWAPBookGoodPending
			}
			if _, err := c.render(); !errors.Is(err, want) {
				t.Fatal("wrong pending type", err)
			}
		})
	}
	if ended, err := RenderWAPBookTop(nil, WAPBookTopRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
	if ended, err := RenderWAPBookGood(nil, WAPBookGoodRenderSteps{}); ended || err == nil {
		t.Fatal(ended, err)
	}
}
