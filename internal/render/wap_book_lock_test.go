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

type bookLockRenderEvent struct {
	Stage  string        `json:"stage"`
	Values []legacy.Text `json:"values"`
}
type bookLockRenderFixture struct {
	s           *auth.WAPBookLockState
	p           WAPBookLockRenderSteps
	events      []bookLockRenderEvent
	output, web legacy.Text
}

func newBookLockRenderFixture(ver, tops, info, web string) *bookLockRenderFixture {
	t := legacy.TextFromString
	s := &auth.WAPBookLockState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: t("101"), LPage: t("2"), Tops: t(tops), INFO: t(info), WhyLock: append(t("reason<&"), 0xd800, '>'), ERROR: append(t("error<&"), 0xdc00, '>')}
	s.Ver, s.HTTPStart, s.SiteID, s.ClassID, s.SID, s.R = t(ver), t("/root/"), t("1000"), t("42"), t("SID<&>"), t("R17")
	f := &bookLockRenderFixture{s: s, output: t("response-prefix:"), web: t(web), events: []bookLockRenderEvent{}}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.events = append(f.events, bookLockRenderEvent{stage, args})
	}
	w := func(wml *auth.WAPWMLContext) legacy.Text {
		if wml == nil {
			return nil
		}
		return t("wml")
	}
	f.p = WAPBookLockRenderSteps{
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			event("lang", v)
			return bookReplyRenderConcat(t("L["), v, t("]")), nil
		},
		Top: func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			event("top", v, w(wml))
			return bookReplyRenderConcat(t("TOP["), v, t("]")), nil
		},
		Down: func(wml *auth.WAPWMLContext) (legacy.Text, error) { event("down", w(wml)); return t("DOWN"), nil },
		WEB:  func(v legacy.Text) (legacy.Text, error) { event("web", v); return f.web, nil },
		Convert: func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			event("convert", v, w(wml))
			return bookReplyRenderConcat(t("C["), v, t("]")), nil
		},
		Response: func() (func(legacy.Text) error, error) {
			event("response")
			return func(v legacy.Text) error { event("write", v); f.output = append(f.output, v...); return nil }, nil
		},
		Clear: func() error { event("clear"); f.output = legacy.Text{}; return nil },
		End:   func() error { event("end"); return nil },
	}
	return f
}

func TestWAPBookLockRenderOriginalFullInline(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_lock_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "A160E9717D1469A2CF33F7414CAE6319D571A83BCE1E6AC5B314C391C0304DC7" {
		t.Fatal("pinned original inline receipt changed")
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
			Name, Ver, Tops, Info, Web string
			Output                     legacy.Text
			Events                     []bookLockRenderEvent
			Ended                      bool
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 27 || len(data.Cases) != 27 || data.Manifest.Template != "DB130B27D6A8364D625463886447347591A0A6E98DA14DF3CD7A1D6EDAFF6D93" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || !reflect.DeepEqual(data.Manifest.Audit.Before, legacy.TextFromString("\r\n")) || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("original inline/literal accounting changed")
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			f := newBookLockRenderFixture(c.Ver, c.Tops, c.Info, c.Web)
			ended, err := RenderWAPBookLock(f.s, f.p)
			if err != nil || ended != c.Ended {
				t.Fatal("original End boundary differs", ended, err)
			}
			if !reflect.DeepEqual(f.output, c.Output) {
				for i := 0; i < len(f.output) && i < len(c.Output); i++ {
					if f.output[i] != c.Output[i] {
						t.Fatalf("first output difference offset %d got=%04X want=%04X", i, f.output[i], c.Output[i])
					}
				}
				t.Fatalf("output length got=%d want=%d", len(f.output), len(c.Output))
			}
			if !reflect.DeepEqual(f.events, c.Events) {
				for i := 0; i < len(f.events) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(f.events[i], c.Events[i]) {
						t.Fatalf("first event difference %d got=%v want=%v", i, f.events[i], c.Events[i])
					}
				}
				t.Fatalf("event count got=%d want=%d", len(f.events), len(c.Events))
			}
		})
	}
}

func TestWAPBookLockRenderConvertedSlotAndRawSurrogates(t *testing.T) {
	f := newBookLockRenderFixture("2", "1", "", "no-slot")
	f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("must convert WEB before body insertion")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	ended, err := RenderWAPBookLock(f.s, f.p)
	if err != nil || !ended {
		t.Fatal(ended, err)
	}
	if f.output[0] != 0xd800 || f.output[len(f.output)-1] != 0xdc00 || strings.Count(f.output.String(), "<form name=\"f\"") != 2 || strings.Contains(f.output.String(), "DOWN") || strings.Contains(f.output.String(), "mylink") || strings.Contains(f.output.String(), "[view]") {
		t.Fatal("template/raw UTF16/End behavior changed")
	}
	if !strings.Contains(f.output.String(), "name=\"whylock\" value=\"reason<&") {
		t.Fatal("body must remain unescaped")
	}
}

func TestWAPBookLockRenderOriginalFormAndLiteral(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			f := newBookLockRenderFixture(ver, "1", "", "")
			f.p.GetLang = nil
			f.s.Book = nil
			ended, err := RenderWAPBookLock(f.s, f.p)
			if err != nil || ended {
				t.Fatal(ended, err)
			}
			out := f.output.String()
			if !strings.HasPrefix(out, "response-prefix:\r\nTOP[") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") || strings.Contains(out, "maxlength") || strings.Contains(out, "GetVS") {
				t.Fatal("literal/form semantics changed")
			}
			if ver == "1" {
				if !strings.Contains(out, "name=\"conR17tent\"") || !strings.Contains(out, "name=\"whylock\" value=\"$(conR17tent)\"") || !strings.Contains(out, "accept-charset=\"utf-8\"") {
					t.Fatal("original WML random postfield changed")
				}
			} else if !strings.Contains(out, "<input type=\"hidden\" name=\"tops\" value=\"1\"/>") {
				t.Fatal("original hidden form changed")
			}
		})
	}
}

func TestWAPBookLockRenderResponseAndLiveVersion(t *testing.T) {
	f := newBookLockRenderFixture("1", "0", "OK", "")
	writer := 1
	var writers []int
	f.p.Response = func() (func(legacy.Text) error, error) {
		saved := writer
		return func(v legacy.Text) error {
			writers = append(writers, saved)
			f.output = append(f.output, v...)
			return nil
		}, nil
	}
	prior := f.p.GetLang
	f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
		writer = 2
		f.s.Ver = legacy.TextFromString("2")
		return prior(v)
	}
	if _, err := RenderWAPBookLock(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 1, 2, 2, 2}) || !strings.Contains(f.output.String(), "<div class=\"title\">") {
		t.Fatal("Response receiver or live ver order changed", writers)
	}
}

func TestWAPBookLockRenderDependencyErrorsStopAtBoundary(t *testing.T) {
	f := newBookLockRenderFixture("2", "1", "", "[view]")
	sentinel := errors.New("convert stopped")
	f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
	if ended, err := RenderWAPBookLock(f.s, f.p); ended || err != sentinel {
		t.Fatal(ended, err)
	}
	for _, e := range f.events {
		if e.Stage == "end" || e.Stage == "down" {
			t.Fatal("failed conversion must not continue")
		}
	}
	f = newBookLockRenderFixture("1", "1", "", "")
	f.p.Top = nil
	if _, err := RenderWAPBookLock(f.s, f.p); !errors.Is(err, auth.ErrWAPBookLockPending) {
		t.Fatal("missing helper incorrectly succeeds", err)
	}
}
