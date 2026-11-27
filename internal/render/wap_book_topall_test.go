package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookTopAllRenderCase struct {
	Name    string
	Inputs  map[string]legacy.Text
	Web     legacy.Text
	WML     bool
	FaultAt int `json:"fault_at"`
	Output  legacy.Text
	Events  []bookLockRenderEvent
	Ended   bool
	Failure *string
}

type bookTopAllRenderReceipt struct {
	Manifest struct {
		Version, Cases int
		Action         string
		Baseline       int    `json:"baseline_cases"`
		Injected       int    `json:"injected_cases"`
		CompiledSHA    string `json:"compiled_sha256"`
		GeneratedSHA   string `json:"generated_sha256"`
		OriginalDLL    bool   `json:"original_dll_executed"`
		PageLoad       bool   `json:"page_load_executed"`
		Database       bool   `json:"database_executed"`
		HTTP           bool   `json:"http_executed"`
		Audit          struct {
			Template     string `json:"template_sha256"`
			InlineSHA    string `json:"original_inline_utf8_sha256"`
			CompiledSHA  string `json:"compiled_il_sha256"`
			Verbatim     bool   `json:"verbatim_inline"`
			Instructions int
			Handlers     int
			Unknown      int         `json:"unknown_calls"`
			Before       legacy.Text `json:"before_utf16"`
			After        legacy.Text `json:"after_utf16"`
		}
	}
	Cases []bookTopAllRenderCase
}

func readBookTopAllRenderReceipt(t *testing.T) bookTopAllRenderReceipt {
	t.Helper()
	archive, err := os.ReadFile("testdata/csharp_wap_book_topall_render.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(archive)) != "165BCA82E0B43CE355AE9AAE541A49D4E05D5FEF3ED7042409C0551CE203BD5D" {
		t.Fatal("closed TopAll archive changed", err)
	}
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	closeErr := z.Close()
	if err != nil || closeErr != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "37AE2083523F713AC93951A16D7360FC6200C094FFBD2030BF8A4DA9A2717FB3" {
		t.Fatal("closed TopAll receipt bytes changed", err, closeErr)
	}
	var receipt bookTopAllRenderReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	m := receipt.Manifest
	a := m.Audit
	if m.Version != 1 || m.Action != "topall" || m.Cases != 187 || len(receipt.Cases) != 187 || m.Baseline != 136 || m.Injected != 51 ||
		m.OriginalDLL || m.PageLoad || m.Database || m.HTTP ||
		m.CompiledSHA != "ECC2C943C7C4962E6BAF1EB106CAAC90D5625425F5360DCB4E9CA1EBCC58ED78" ||
		m.GeneratedSHA != "DA1A11E6EF17AC018103B6A096F293EDD30CE0CDE71B759CF367B6D05601C6AF" ||
		a.Template != "FA4C07045632002C933AE8D4A3474FCDAA13EED17F9B3223D89189B886C4AE65" ||
		a.InlineSHA != "75337A848B0E9F62C98964F0330B1BBDDB9F5D95060B8486BC2438EB334A6E0A" ||
		a.CompiledSHA != "1279677E1E6425261C20A38E472AE00489C2ED5217B71F90E436E793EBEE4775" ||
		!a.Verbatim || a.Instructions != 970 || a.Unknown != 0 || a.Handlers != 0 ||
		!reflect.DeepEqual(a.Before, legacy.TextFromString("\r\n")) || !reflect.DeepEqual(a.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("TopAll whole-inline or standalone scope changed")
	}
	seen, baseline, injected := map[string]bool{}, 0, 0
	for _, c := range receipt.Cases {
		if seen[c.Name] {
			t.Fatal("duplicate TopAll case", c.Name)
		}
		seen[c.Name] = true
		if c.FaultAt == 0 {
			baseline++
		} else {
			injected++
			if c.FaultAt < 1 || c.Ended || c.Failure == nil || *c.Failure != "ActionProbe+FaultBoundary" || len(c.Events) != c.FaultAt {
				t.Fatal("closed fault prefix changed", c.Name)
			}
		}
	}
	if baseline != 136 || injected != 51 {
		t.Fatal("TopAll case membership differs", baseline, injected)
	}
	return receipt
}

type bookTopAllRenderFixture struct {
	s      *auth.WAPBookTopAllState
	p      WAPBookTopAllRenderSteps
	output legacy.Text
	events []bookLockRenderEvent
	ended  bool
	fault  error
}

func newBookTopAllRenderFixture(c bookTopAllRenderCase) *bookTopAllRenderFixture {
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	s := &auth.WAPBookTopAllState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.Ver, s.Tops, s.INFO, s.ERROR = c.Inputs["ver"], c.Inputs["tops"], c.Inputs["INFO"], c.Inputs["ERROR"]
	s.HTTPStart, s.SiteID, s.ClassID = c.Inputs["http_start"], c.Inputs["siteid"], c.Inputs["classid"]
	s.LPage, s.ID, s.SID = c.Inputs["lpage"], c.Inputs["id"], c.Inputs["sid"]
	s.WML = nil
	if c.WML {
		s.WML = &auth.WAPWMLContext{}
	}
	f := &bookTopAllRenderFixture{s: s, output: x("response-prefix:"), events: []bookLockRenderEvent{}, fault: errors.New("synthetic TopAll boundary")}
	event := func(stage string, values ...legacy.Text) error {
		args := make([]legacy.Text, len(values))
		for i, value := range values {
			args[i] = slices.Clone(value)
		}
		f.events = append(f.events, bookLockRenderEvent{Stage: stage, Values: args})
		if c.FaultAt == len(f.events) {
			return f.fault
		}
		return nil
	}
	wml := func(w *auth.WAPWMLContext) legacy.Text {
		if w == nil {
			return nil
		}
		return x("wml")
	}
	f.p = WAPBookTopAllRenderSteps{
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			if err := event("lang", v); err != nil {
				return nil, err
			}
			return cat(x("L["), v, x("]")), nil
		},
		Top: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := event("top", v, wml(w)); err != nil {
				return nil, err
			}
			return cat(x("TOP["), v, x("]")), nil
		},
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := event("down", wml(w)); err != nil {
				return nil, err
			}
			return x("DOWN"), nil
		},
		WEB: func(v legacy.Text) (legacy.Text, error) {
			if err := event("web", v); err != nil {
				return nil, err
			}
			return c.Web, nil
		},
		Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := event("convert", v, wml(w)); err != nil {
				return nil, err
			}
			return cat(x("C["), v, x("]")), nil
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := event("response"); err != nil {
				return nil, err
			}
			return func(v legacy.Text) error {
				if err := event("write", v); err != nil {
					return err
				}
				f.output = append(f.output, v...)
				return nil
			}, nil
		},
		Clear: func() error {
			if err := event("clear"); err != nil {
				return err
			}
			f.output = legacy.Text{}
			return nil
		},
		End: func() error {
			if err := event("end"); err != nil {
				return err
			}
			f.ended = true
			return nil
		},
	}
	return f
}

func TestWAPBookTopAllRenderOriginalWholeInline(t *testing.T) {
	receipt := readBookTopAllRenderReceipt(t)
	for _, c := range receipt.Cases {
		t.Run(c.Name, func(t *testing.T) {
			f := newBookTopAllRenderFixture(c)
			ended, err := RenderWAPBookTopAll(f.s, f.p)
			var failure *string
			if err != nil {
				if !errors.Is(err, f.fault) {
					t.Fatal("unexpected render error", err)
				}
				kind := "ActionProbe+FaultBoundary"
				failure = &kind
			} else if ended {
				kind := "ActionProbe+EndBoundary"
				failure = &kind
			}
			if ended != c.Ended || f.ended != c.Ended || !reflect.DeepEqual(failure, c.Failure) {
				t.Fatal("standalone terminal boundary differs", ended, f.ended, failure, c.Failure)
			}
			if !reflect.DeepEqual(f.output, c.Output) {
				for i := 0; i < len(f.output) && i < len(c.Output); i++ {
					if f.output[i] != c.Output[i] {
						t.Fatalf("first UTF16 output difference at %d: got %04X want %04X", i, f.output[i], c.Output[i])
					}
				}
				t.Fatalf("output lengths: got %d want %d", len(f.output), len(c.Output))
			}
			if !reflect.DeepEqual(f.events, c.Events) {
				for i := 0; i < len(f.events) && i < len(c.Events); i++ {
					if !reflect.DeepEqual(f.events[i], c.Events[i]) {
						t.Fatalf("first event difference at %d: got %#v want %#v", i, f.events[i], c.Events[i])
					}
				}
				t.Fatalf("event counts: got %d want %d", len(f.events), len(c.Events))
			}
		})
	}
}

func bookTopAllExtraCase(ver, tops, info, web string) bookTopAllRenderCase {
	x := legacy.TextFromString
	return bookTopAllRenderCase{WML: true, Web: x(web), Inputs: map[string]legacy.Text{
		"ver": x(ver), "tops": x(tops), "INFO": x(info), "ERROR": x("error<&>"),
		"http_start": x("/root/"), "siteid": x("1000"), "classid": x("42"), "lpage": x("2"), "id": x("101"), "sid": x("SID<&>"),
	}}
}

func TestWAPBookTopAllRenderLiveFieldsAndSavedResponse(t *testing.T) {
	f := newBookTopAllRenderFixture(bookTopAllExtraCase("1", "0", "", ""))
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
	top := f.p.Top
	f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		writer = 2
		f.s.Ver, f.s.Tops, f.s.LPage = legacy.TextFromString("2"), legacy.TextFromString("9"), legacy.TextFromString("LIVE")
		return top(v, w)
	}
	if ended, err := RenderWAPBookTopAll(f.s, f.p); err != nil || ended {
		t.Fatal(ended, err)
	}
	out := f.output.String()
	if !reflect.DeepEqual(writers, []int{1, 1, 2, 2, 2}) || !strings.Contains(out, "Cancel Top Notes") ||
		!strings.Contains(out, "<div class=\"title\">") || !strings.Contains(out, "Book_View_topall.aspx?action=gomod&amp;tops=9") || !strings.Contains(out, "lpage=LIVE") {
		t.Fatal("live field or saved Response order changed", writers)
	}
}

func TestWAPBookTopAllRenderConvertedSlotsAndSuccessLink(t *testing.T) {
	f := newBookTopAllRenderFixture(bookTopAllExtraCase("2", "0", "OK", "no-slot"))
	f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("body inserted before conversion")
		}
		return append(append(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]")...), 0xdc00), nil
	}
	if ended, err := RenderWAPBookTopAll(f.s, f.p); err != nil || !ended {
		t.Fatal(ended, err)
	}
	out := f.output.String()
	if f.output[0] != 0xd800 || f.output[len(f.output)-1] != 0xdc00 || strings.Count(out, "<div class=\"title\">") != 2 ||
		!strings.Contains(out, "</b> <a href=\"/root/bbs/book_view.aspx") || strings.Contains(out, "book_view_admin") ||
		strings.Contains(out, "mylink") || strings.Contains(out, "DOWN") || strings.Contains(out, "[view]") {
		t.Fatal("TopAll subject link, converted UTF16 slots or End changed")
	}
}

func TestWAPBookTopAllRenderPendingNullAndLanguageFallback(t *testing.T) {
	for _, name := range []string{"response", "top", "web", "clear", "convert", "end", "down"} {
		t.Run(name, func(t *testing.T) {
			web := "[view]"
			if name == "down" {
				web = ""
			}
			f := newBookTopAllRenderFixture(bookTopAllExtraCase("2", "1", "", web))
			switch name {
			case "response":
				f.p.Response = nil
			case "top":
				f.p.Top = nil
			case "web":
				f.p.WEB = nil
			case "clear":
				f.p.Clear = nil
			case "convert":
				f.p.Convert = nil
			case "end":
				f.p.End = nil
			case "down":
				f.p.Down = nil
			}
			if ended, err := RenderWAPBookTopAll(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPBookTopAllPending) {
				t.Fatal("missing dependency accepted", ended, err)
			}
		})
	}
	for _, s := range []*auth.WAPBookTopAllState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		ended, err := RenderWAPBookTopAll(s, WAPBookTopAllRenderSteps{})
		var null *WAPBookTopAllRenderError
		if ended || !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" {
			t.Fatal("null state", ended, err)
		}
	}
	f := newBookTopAllRenderFixture(bookTopAllExtraCase("2", "0", "OK", ""))
	f.p.GetLang = nil
	f.s.Lang = legacy.TextFromString("2")
	if ended, err := RenderWAPBookTopAll(f.s, f.p); err != nil || ended || !strings.Contains(f.output.String(), "Cancel Top Notes") {
		t.Fatal("original language fallback", ended, err)
	}
	f = newBookTopAllRenderFixture(bookTopAllExtraCase("2", "1", "", "[view]"))
	f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
	ended, err := RenderWAPBookTopAll(f.s, f.p)
	var null *WAPBookTopAllRenderError
	if ended || !errors.As(err, &null) || f.ended || len(f.output) != 0 {
		t.Fatal("null converted string continued", ended, err)
	}
}
