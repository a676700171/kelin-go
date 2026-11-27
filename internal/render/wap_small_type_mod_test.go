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
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type smallTypeModRenderModel struct {
	Rank int64
	Name legacy.Text `json:"subclassName"`
}

type smallTypeModRenderCase struct {
	Name, Exception string
	Input           map[string]legacy.Text
	Model           *smallTypeModRenderModel
	Web, Output     legacy.Text
	Events          []bookLockRenderEvent
	Ended           bool
}

func smallTypeModRenderFixture(t *testing.T, v smallTypeModRenderCase) (*profileRenderFixture, *auth.WAPSmallTypeModState, WAPSmallTypeModRenderSteps) {
	t.Helper()
	f := newProfileRenderFixture(t, profileRenderCase{Input: v.Input, Web: v.Web})
	s := &auth.WAPSmallTypeModState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], BackURL: v.Input["backurl"], ID: v.Input["id"]}
	if v.Model != nil {
		s.BookVo = &auth.WAPSmallTypeModel{Rank: v.Model.Rank, SubclassName: v.Model.Name}
	}
	x := legacy.TextFromString
	event := func(stage string, values ...legacy.Text) {
		f.f.events = append(f.f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
	}
	p := WAPSmallTypeModRenderSteps{WAPMobileAdminRenderSteps: f.pwSteps,
		ModelText: func(m *auth.WAPSmallTypeModel, name string) (legacy.Text, error) {
			if m == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			event("smalltype-text", x(name), m.SubclassName)
			return m.SubclassName, nil
		},
		ModelNumber: func(m *auth.WAPSmallTypeModel, name string) (int64, error) {
			if m == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			event("smalltype-number", x(name), x(strconv.FormatInt(m.Rank, 10)))
			return m.Rank, nil
		},
	}
	return f, s, p
}

func TestWAPSmallTypeModRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_small_type_mod_render.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(archive)) != "6EFA3527D1D7156C85BF8D90C36AD2A157901B85D169B12D14830279297A80CB" {
		t.Fatal("pinned Mod-only capture archive changed")
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(gzipReader)
	closeErr := gzipReader.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "8714B2DF1C87716F0F77DAE0C7E0C77DAB20A95CA55287079A79CDB3458AAB53" {
		t.Fatal("pinned Mod-only receipt changed")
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
		Cases []smallTypeModRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 67 || len(data.Cases) != 67 || m.Page != "small-type-mod" || m.Encoding != "UTF-8 BOM" || m.Template != "347D79D46F0C51A496DFDA8E1676B470F92857F7814799BA31CD1E55D0C78468" || m.Source != "00875735442C83F0DE624FFB90E1684EACA91D2DB53F50830D35040A18C6D87A" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) || m.Audit.Generated != "A3B491600F8C185503EC6E1A6A0A8064853276C0422C5D3173ACBD0B1A97B478" {
		t.Fatal("original whole Mod template/source/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := smallTypeModRenderFixture(t, v)
			ended, err := RenderWAPSmallTypeMod(s, p)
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

func TestWAPSmallTypeModRenderLiveModelRawFieldsAndUnwrittenError(t *testing.T) {
	x := legacy.TextFromString
	v := smallTypeModRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "INFO": x(""), "ERROR": x("must-not-be-written"), "id": x(" raw-id<&> "), "sid": x("S"), "http_start": x("/"), "backurl": x("raw.aspx?x=1&y=2")}, Model: &smallTypeModRenderModel{Rank: -7, Name: x("raw\"<&>")}, Web: x("")}
	f, s, p := smallTypeModRenderFixture(t, v)
	getter := p.ModelText
	p.ModelText = func(m *auth.WAPSmallTypeModel, name string) (legacy.Text, error) {
		s.BookVo = &auth.WAPSmallTypeModel{Rank: 99, SubclassName: x("replacement")}
		return getter(m, name)
	}
	if ended, err := RenderWAPSmallTypeMod(s, p); ended || err != nil {
		t.Fatal(ended, err)
	}
	out := f.f.output.String()
	if !strings.Contains(out, `name="subjectname" value="raw"<&>"`) || !strings.Contains(out, `name="ordernum" value="99"`) || !strings.Contains(out, `name="id" value=" raw-id<&> "`) || strings.Contains(out, "must-not-be-written") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") {
		t.Fatal("original live getter/raw fields/error tail changed", out)
	}
}

func TestWAPSmallTypeModRenderMODOKSkipsModelNULLKeepsForm(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2", "other"} {
		for _, info := range []string{"MODOK", "NULL"} {
			v := smallTypeModRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "INFO": x(info), "ERROR": x(""), "id": x("100"), "sid": x("S"), "backurl": x("a.aspx")}, Web: x("")}
			if info == "NULL" {
				v.Model = &smallTypeModRenderModel{Rank: -7, Name: nil}
			}
			f, s, p := smallTypeModRenderFixture(t, v)
			p.ModelText, p.ModelNumber = nil, nil
			if ended, err := RenderWAPSmallTypeMod(s, p); ended || err != nil {
				t.Fatal(ver, info, ended, err)
			}
			out := f.f.output.String()
			if strings.Contains(out, "name=\"subjectname") != (info == "NULL") || strings.Contains(out, "gomod") != (info == "NULL") || strings.Contains(out, "modify successfully!") != (info == "MODOK") {
				t.Fatal(ver, info, out)
			}
		}
	}
}

func TestWAPSmallTypeModRenderMissingDependencyKeepsPrefix(t *testing.T) {
	x := legacy.TextFromString
	v := smallTypeModRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "INFO": x(""), "backurl": x("a.aspx")}, Model: &smallTypeModRenderModel{Rank: 0, Name: x("raw")}, Web: x("")}
	f, s, p := smallTypeModRenderFixture(t, v)
	p.WEB = nil
	if _, err := RenderWAPSmallTypeMod(s, p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") || strings.Contains(f.f.output.String(), "<form") {
		t.Fatal("builder leaked before normal Write", f.f.output.String())
	}
	f, s, p = smallTypeModRenderFixture(t, v)
	s.BookVo, p.ModelText = nil, nil
	if _, err := RenderWAPSmallTypeMod(s, p); err == nil {
		t.Fatal("null model was repaired")
	}
	if !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") || strings.Contains(f.f.output.String(), "<form") {
		t.Fatal("null model changed failure prefix")
	}
	if _, err := RenderWAPSmallTypeMod(nil, WAPSmallTypeModRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
