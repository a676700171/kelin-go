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

type smallTypeDelRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	Web, Output       legacy.Text
	Events            []bookLockRenderEvent
	Ended             bool
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
}

func smallTypeDelRenderFixture(t *testing.T, v smallTypeDelRenderCase) (*profileRenderFixture, *auth.WAPSmallTypeDelState, WAPSmallTypeDelRenderSteps) {
	t.Helper()
	f := newProfileRenderFixture(t, profileRenderCase{Input: v.Input, Web: v.Web})
	s := &auth.WAPSmallTypeDelState{WAPLoadBodyState: f.f.s.WAPLoadBodyState,
		INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], Action: v.Input["action"],
		ID: v.Input["id"], BackURL: v.Input["backurl"], Page: v.Input["page"], FavTypeID: v.Input["favtypeid"]}
	if v.WMLNull {
		s.WML = nil
	}
	x := legacy.TextFromString
	counts := map[string]int{}
	record := func(stage string, values ...legacy.Text) error {
		f.f.events = append(f.f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
		counts[stage]++
		if stage == v.FailureStage && counts[stage] == v.FailureOccurrence {
			return &WAPPersonalRenderError{"System.InvalidOperationException"}
		}
		return nil
	}
	wml := func(w *auth.WAPWMLContext) legacy.Text {
		if w == nil {
			return nil
		}
		return x("wml")
	}
	p := WAPSmallTypeDelRenderSteps{WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: WAPBookLockRenderSteps{
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			if err := record("lang", v); err != nil {
				return nil, err
			}
			return bookReplyRenderConcat(x("L["), v, x("]")), nil
		},
		Top: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("top", v, wml(w)); err != nil {
				return nil, err
			}
			return bookReplyRenderConcat(x("TOP["), v, x("]")), nil
		},
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("down", wml(w)); err != nil {
				return nil, err
			}
			return x("DOWN"), nil
		},
		WEB: func(v legacy.Text) (legacy.Text, error) {
			if err := record("web", v); err != nil {
				return nil, err
			}
			return f.f.web, nil
		},
		Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if err := record("convert", v, wml(w)); err != nil {
				return nil, err
			}
			return bookReplyRenderConcat(x("C["), v, x("]")), nil
		},
		Response: func() (func(legacy.Text) error, error) {
			if err := record("response"); err != nil {
				return nil, err
			}
			return func(v legacy.Text) error {
				if err := record("write", v); err != nil {
					return err
				}
				f.f.output = append(f.f.output, v...)
				return nil
			}, nil
		},
		Clear: func() error {
			if err := record("clear"); err != nil {
				return err
			}
			f.f.output = legacy.Text{}
			return nil
		},
		End: func() error { return record("end") },
	}}, URLEncode: func(v legacy.Text) (legacy.Text, error) {
		if err := record("url-encode", v); err != nil {
			return nil, err
		}
		if v == nil {
			return nil, nil
		}
		return x(legacy.URLEncode(v)), nil
	}}
	return f, s, p
}

func TestWAPSmallTypeDelRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_small_type_del_render.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(archive)) != "439606D89AB0D9830B5B5DD71CC2828F3DF53344349B5198228CB386C8420F3D" {
		t.Fatal("pinned Del-only capture archive changed")
	}
	reader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "C043B26768FB8F043D937B773A10CE2FB8129896F3B804F2EC37FC8E84F29F9D" {
		t.Fatal("pinned Del-only receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Source         string `json:"source_sha256"`
			Audit          struct {
				Original   bool `json:"original_fragments_unchanged"`
				Contiguous bool `json:"whole_contiguous_inline"`
				Unknown    int  `json:"unknown_calls"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
				Generated  string      `json:"generated_source_sha256"`
			}
		}
		Cases []smallTypeDelRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 82 || len(data.Cases) != 82 || m.Page != "small-type-del" || m.Encoding != "UTF-8 BOM" || m.Template != "5B9531ED6B5A384EFB7FEBDE89EBA63B78A3D7570051037A3C7D5ED0C4288670" || m.Source != "61C85D2B79E347A0670344FF8ADC46729BBAEE2BE1D79A0365689F23892563BF" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) || m.Audit.Generated != "73133493F2117BB67A126AD70A6E552B099567B7BB9D6C373F6742E37179E188" {
		t.Fatal("original whole Del template/source/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := smallTypeDelRenderFixture(t, v)
			ended, err := RenderWAPSmallTypeDel(s, p)
			kind := ""
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal(err)
				}
				kind = clr.CLRType()
			}
			if ended != v.Ended || kind != v.Exception || !slices.Equal(f.f.output, v.Output) || !reflect.DeepEqual(f.f.events, v.Events) {
				for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
						t.Fatalf("event %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
					}
				}
				for i := 0; i < len(f.f.output) && i < len(v.Output); i++ {
					if f.f.output[i] != v.Output[i] {
						t.Fatalf("UTF16 offset %d got=%04X want=%04X", i, f.f.output[i], v.Output[i])
					}
				}
				t.Fatal("output/events/prefix/End differ", ended, kind, len(f.f.output), len(v.Output), len(f.f.events), len(v.Events))
			}
		})
	}
}

func TestWAPSmallTypeDelRenderRawActionFieldsAndVisibleError(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		v := smallTypeDelRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "INFO": x(""), "ERROR": x("visible-error<&>"), "action": x("godelall"), "id": x(" raw-id<&> "), "page": x(" -002 "), "favtypeid": x("fav&"), "sid": x("S"), "classid": x("42"), "siteid": x("1000"), "http_start": x("/"), "backurl": x("a.aspx?x=1&y=2")}, Web: x("")}
		f, s, p := smallTypeDelRenderFixture(t, v)
		p.URLEncode = nil
		if ended, err := RenderWAPSmallTypeDel(s, p); ended || err != nil {
			t.Fatal(ended, err)
		}
		out := f.f.output.String()
		if !strings.Contains(out, "visible-error<&>") || !strings.Contains(out, "action=gogodelall") || !strings.Contains(out, "&amp;id= raw-id<&> ") || !strings.Contains(out, "&amp;page= -002 ") || strings.Count(out, "backurl=a.aspx%3fx%3d1%26y%3d2") != 2 || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") {
			t.Fatal("raw fields/action/visible ERROR changed", out)
		}
	}
}

func TestWAPSmallTypeDelRenderWEBContainsMylinkAndEndsBeforeDown(t *testing.T) {
	x := legacy.TextFromString
	v := smallTypeDelRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "INFO": x("OK"), "ERROR": x("visible-error"), "backurl": x("a.aspx")}, Web: x("[view]/[view]")}
	f, s, p := smallTypeDelRenderFixture(t, v)
	p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		return append(append(legacy.Text{0xd800}, v...), 0xdc00), nil
	}
	ended, err := RenderWAPSmallTypeDel(s, p)
	if err != nil || !ended || len(f.f.output) == 0 || f.f.output[0] != 0xd800 || f.f.output[len(f.f.output)-1] != 0xdc00 {
		t.Fatal(ended, err, f.f.output)
	}
	out := f.f.output.String()
	if strings.Count(out, `<div class="mylink">`) != 2 || strings.Count(out, "visible-error") != 2 || strings.Contains(out, "DOWN") || strings.Contains(out, "response-prefix:") || strings.Contains(out, "[view]") || strings.HasSuffix(out, "\r\n\r\n\r\n") {
		t.Fatal("WEB must wrap complete mylink/body and end", out)
	}
}

func TestWAPSmallTypeDelRenderMissingDependencyAndNullKeepPrefix(t *testing.T) {
	x := legacy.TextFromString
	v := smallTypeDelRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "INFO": x(""), "ERROR": x("visible-error"), "backurl": x("a.aspx")}, Web: x("")}
	f, s, p := smallTypeDelRenderFixture(t, v)
	p.WEB = nil
	if _, err := RenderWAPSmallTypeDel(s, p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") || strings.Contains(f.f.output.String(), "visible-error") || strings.Contains(f.f.output.String(), "<div") {
		t.Fatal("builder leaked before normal Write", f.f.output.String())
	}
	if _, err := RenderWAPSmallTypeDel(nil, WAPSmallTypeDelRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
