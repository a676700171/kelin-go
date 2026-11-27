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

type bookAdminRenderEvent struct {
	Stage  string        `json:"stage"`
	Values []legacy.Text `json:"values"`
}

func bookAdminRenderState(ver string, flags int) *auth.WAPBookAdminState {
	t := legacy.TextFromString
	s := &auth.WAPBookAdminState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: t("101"), LPage: t("2")}
	s.Ver, s.HTTPStart, s.SiteID, s.ClassID, s.SID = t(ver), t("/root/"), t("1000"), t("42"), t("SID<&>")
	s.Class = &auth.WAPClassModel{Position: t("left<&>"), Name: append(t("class<&"), 0xdc00, '>'), ClassID: 99}
	s.Book = auth.NewWAPBBSModel()
	s.Book.BookTitle, s.Book.BookPub, s.Book.BookAuthor = append(t("title<&"), 0xd800, '>'), t("17"), t("author<&>")
	s.Book.BookDate = legacy.CLRDateTimeValue{Ticks: 639292196960000000, Kind: 0}
	s.Book.BookTop, s.Book.BookGood, s.Book.IsLock, s.Book.IsDown, s.Book.Topic = int64(flags), int64(flags), int64(flags), int64(flags), 7
	return s
}

type bookAdminRenderFixture struct {
	s      *auth.WAPBookAdminState
	p      WAPBookAdminRenderSteps
	events []bookAdminRenderEvent
	output legacy.Text
	web    legacy.Text
}

func newBookAdminRenderFixture(ver string, flags int, web legacy.Text) *bookAdminRenderFixture {
	t := legacy.TextFromString
	f := &bookAdminRenderFixture{s: bookAdminRenderState(ver, flags), output: t("response-prefix:"), web: web, events: []bookAdminRenderEvent{}}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.events = append(f.events, bookAdminRenderEvent{stage, args})
	}
	w := func(wml *auth.WAPWMLContext) legacy.Text {
		if wml == nil {
			return nil
		}
		return t("wml")
	}
	f.p = WAPBookAdminRenderSteps{
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			event("lang", value)
			return bookReplyRenderConcat(t("L["), value, t("]")), nil
		},
		Top: func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			event("top", title, w(wml))
			return bookReplyRenderConcat(t("TOP["), title, t("]")), nil
		},
		Down:       func(wml *auth.WAPWMLContext) (legacy.Text, error) { event("down", w(wml)); return t("DOWN"), nil },
		GetVS:      func(wml *auth.WAPWMLContext) (legacy.Text, error) { event("vs", w(wml)); return t("VS"), nil },
		WEB:        func(class legacy.Text) (legacy.Text, error) { event("web", class); return f.web, nil },
		SmallType:  func(site, id legacy.Text) (legacy.Text, error) { event("small", site, id); return t("TOPIC<&>"), nil },
		FormatDate: legacy.FormatCLRVisitGeneralDateZhCN,
		Convert: func(value legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
			event("convert", value, w(wml))
			return bookReplyRenderConcat(t("C["), value, t("]")), nil
		},
		Response: func() (func(legacy.Text) error, error) {
			event("response")
			return func(value legacy.Text) error {
				event("write", value)
				f.output = append(f.output, value...)
				return nil
			}, nil
		},
		Clear: func() error { event("clear"); f.output = legacy.Text{}; return nil },
		End:   func() error { event("end"); return nil },
	}
	return f
}

func TestWAPBookAdminRenderOriginalFullMenu(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_book_admin_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "2FD36BA6A508E120973750E79A74127DF9A22ABCFC7494B6EB59B04F32007BEE" {
		t.Fatal("verbatim CP936 inline evidence changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Template       string `json:"template_sha256"`
			Audit          struct {
				Verbatim bool `json:"verbatim_inline"`
				Unknown  int  `json:"unknown_calls"`
				Handlers int
				Literal  legacy.Text `json:"literal_utf16"`
			}
		}
		Cases []struct {
			Name, Ver, Web string
			Flags          int
			Output         legacy.Text
			Events         []bookAdminRenderEvent
			Ended          bool
		}
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != 11 || len(data.Cases) != 11 || data.Manifest.Template != "834B847E232FE97398364980A4A595673F225926DD6EB32E1422F6975B332F69" || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Literal) != 0 {
		t.Fatal("whole inline accounting differs")
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			f := newBookAdminRenderFixture(c.Ver, c.Flags, legacy.TextFromString(c.Web))
			ended, err := RenderWAPBookAdmin(f.s, f.p)
			if err != nil || ended != c.Ended {
				t.Fatal("render End control differs", ended, err)
			}
			if !reflect.DeepEqual(f.output, c.Output) {
				for i := 0; i < len(f.output) && i < len(c.Output); i++ {
					if f.output[i] != c.Output[i] {
						t.Fatalf("first original output difference offset %d got=%04X want=%04X", i, f.output[i], c.Output[i])
					}
				}
				t.Fatalf("original output length differs got=%d want=%d", len(f.output), len(c.Output))
			}
			if !reflect.DeepEqual(f.events, c.Events) {
				for i := 0; i < len(f.events) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(f.events[i], c.Events[i]) {
						t.Fatalf("first original event difference %d got=%v want=%v", i, f.events[i], c.Events[i])
					}
				}
				t.Fatalf("original event count differs got=%d want=%d", len(f.events), len(c.Events))
			}
		})
	}
}

func TestWAPBookAdminRenderKeepsEveryOptionForGuest(t *testing.T) {
	f := newBookAdminRenderFixture("2", 2, legacy.TextFromString(""))
	f.p.GetLang = nil
	f.s.User = nil
	if ended, err := RenderWAPBookAdmin(f.s, f.p); err != nil || ended {
		t.Fatal(err)
	}
	out := f.output.String()
	for path, count := range map[string]int{"book_view_mod.aspx": 2, "book_view_modadd.aspx": 2, "book_view_addfileadd.aspx": 2, "book_view_del.aspx": 2, "book_view_end.aspx": 2, "book_view_modfile.aspx": 2, "book_view_check.aspx": 1, "book_view_top.aspx": 1, "book_view_good.aspx": 1, "book_view_lock.aspx": 1, "book_view_down.aspx": 1, "book_view_topall.aspx": 1, "book_view_chtoDown.aspx": 1, "book_view_chtopic.aspx": 1, "lockuser_list.aspx": 2} {
		if strings.Count(out, path) != count {
			t.Fatalf("original guest option %s got=%d want=%d", path, strings.Count(out, path), count)
		}
	}
	if !strings.Contains(out, "book_view_down.aspx?action=go&amp;tops=0") || !strings.Contains(out, "book_view_top.aspx?action=go&amp;tops=1") || !strings.Contains(out, "book_view_topall.aspx?action=go&amp;tops=0") || strings.HasSuffix(out, "\r\n") {
		t.Fatal("source-specific toggle or absent final literal changed")
	}
}

func TestWAPBookAdminRenderResponseReceiverAndLiveVersion(t *testing.T) {
	f := newBookAdminRenderFixture("1", 0, legacy.TextFromString(""))
	writer := 1
	var writers []int
	f.p.Response = func() (func(legacy.Text) error, error) {
		saved := writer
		return func(value legacy.Text) error {
			writers = append(writers, saved)
			f.output = append(f.output, value...)
			return nil
		}, nil
	}
	prior := f.p.GetLang
	f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
		writer = 2
		f.s.Ver = legacy.TextFromString("2")
		return prior(value)
	}
	if _, err := RenderWAPBookAdmin(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(writers, []int{1, 2, 2}) || !strings.Contains(f.output.String(), "<div class=\"title\">") || strings.Contains(f.output.String(), "<p align=") {
		t.Fatal("Response getter/argument or post-Top ver read order changed", writers)
	}
}

func TestWAPBookAdminRenderWEBLateAndTemplateOmitsFooter(t *testing.T) {
	f := newBookAdminRenderFixture("2", 0, legacy.TextFromString("[view]/[view]"))
	prior := f.p.SmallType
	f.p.SmallType = func(site, id legacy.Text) (legacy.Text, error) {
		if site.String() != "1000" || id.String() != "7" {
			t.Fatal("topic arguments changed")
		}
		f.s.ClassID = legacy.TextFromString("77")
		return prior(site, id)
	}
	priorWeb := f.p.WEB
	f.p.WEB = func(class legacy.Text) (legacy.Text, error) {
		if class.String() != "77" {
			t.Fatal("WEB used pre-menu classid")
		}
		return priorWeb(class)
	}
	ended, err := RenderWAPBookAdmin(f.s, f.p)
	if err != nil || !ended {
		t.Fatal(ended, err)
	}
	out := f.output.String()
	if strings.Contains(out, "Back to subject") || strings.Contains(out, "<div class=\"mylink\">") || strings.Contains(out, "VS") || strings.Contains(out, "DOWN") || strings.Count(out, "book_view_chtoDown.aspx") != 2 {
		t.Fatal("template added normal footer or failed repeated replacement")
	}
}

func TestWAPBookAdminRenderNullWEBPreservesClearPrefix(t *testing.T) {
	f := newBookAdminRenderFixture("2", 0, nil)
	ended, err := RenderWAPBookAdmin(f.s, f.p)
	var typed *WAPBookAdminRenderError
	if ended || !errors.As(err, &typed) || typed.CLRType() != "System.NullReferenceException" || len(f.output) != 0 {
		t.Fatal("null WEB fabricated empty/normal output", ended, err)
	}
	stages := []string{}
	for _, e := range f.events {
		stages = append(stages, e.Stage)
	}
	if strings.Join(stages[len(stages)-3:], ",") != "response,clear,response" {
		t.Fatal("original Clear/Write argument evaluation prefix changed", stages)
	}
}

func TestWAPBookAdminRenderMissingDependenciesDoNotSucceed(t *testing.T) {
	for _, kind := range []string{"top", "date", "small", "web", "down"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookAdminRenderFixture("2", 0, legacy.TextFromString(""))
			switch kind {
			case "top":
				f.p.Top = nil
			case "date":
				f.p.FormatDate = nil
			case "small":
				f.p.SmallType = nil
			case "web":
				f.p.WEB = nil
			case "down":
				f.p.Down = nil
			}
			if ended, err := RenderWAPBookAdmin(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPBookAdminPending) {
				t.Fatal("missing adapter became success", ended, err)
			}
		})
	}
}
