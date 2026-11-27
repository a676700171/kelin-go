package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type toGroupViewRenderRow struct {
	ID   int64       `json:"id"`
	Name legacy.Text `json:"name"`
}

type toGroupViewRenderCase struct {
	Name, Exception   string
	Input             map[string]legacy.Text
	SmallRows         []*toGroupViewRenderRow `json:"small_rows"`
	ClassRows         []*toGroupViewRenderRow `json:"class_rows"`
	CurrentClassNull  bool                    `json:"current_class_null"`
	CurrentClassName  legacy.Text             `json:"current_class_name"`
	InitialIndex      int64                   `json:"initial_index"`
	KK                int64                   `json:"kk"`
	FinalIndex        int64                   `json:"final_index"`
	HTML, Web, Output legacy.Text
	Events            []bookLockRenderEvent
	Ended             bool
	WMLNull           bool   `json:"wml_null"`
	FailureStage      string `json:"failure_stage"`
	FailureOccurrence int    `json:"failure_occurrence"`
}

func toGroupViewRenderFixture(t *testing.T, v toGroupViewRenderCase) (*profileRenderFixture, *auth.WAPToGroupViewState, WAPToGroupViewRenderSteps) {
	t.Helper()
	f := newProfileRenderFixture(t, profileRenderCase{Input: v.Input, Web: v.Web})
	s := &auth.WAPToGroupViewState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, ToID: v.Input["toid"], ToIDName: v.Input["toidname"],
		ERROR: v.Input["ERROR"], LinkTOP: v.Input["linkTOP"], LinkURL: v.Input["linkURL"], HTML: slices.Clone(v.Input["html"]), Index: v.InitialIndex, KK: v.KK}
	if v.WMLNull {
		s.WML = nil
	}
	if v.CurrentClassNull {
		s.Class = nil
	} else {
		s.Class = &auth.WAPClassModel{ClassID: 42, Name: v.CurrentClassName}
	}
	if v.SmallRows != nil {
		s.SmallTypes = &auth.WAPSmallTypeList{Rows: make([]*auth.WAPSmallTypeModel, 0, len(v.SmallRows))}
		for _, row := range v.SmallRows {
			var model *auth.WAPSmallTypeModel
			if row != nil {
				model = &auth.WAPSmallTypeModel{ID: row.ID, SubclassName: row.Name}
			}
			s.SmallTypes.Rows = append(s.SmallTypes.Rows, model)
		}
	}
	if v.ClassRows != nil {
		s.List = &auth.WAPClassList{Rows: make([]*auth.WAPClassModel, 0, len(v.ClassRows))}
		for _, row := range v.ClassRows {
			var model *auth.WAPClassModel
			if row != nil {
				model = &auth.WAPClassModel{ClassID: row.ID, Name: row.Name}
			}
			s.List.Rows = append(s.List.Rows, model)
		}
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
	null := func() error { return &WAPPersonalRenderError{"System.NullReferenceException"} }
	p := WAPToGroupViewRenderSteps{WAPMobileAdminRenderSteps: WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: WAPBookLockRenderSteps{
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
	}, VS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if err := record("vs", wml(w)); err != nil {
			return nil, err
		}
		return x("VS"), nil
	}}, ShowImg: func(v legacy.Text) (legacy.Text, error) {
		if err := record("show-img", v); err != nil {
			return nil, err
		}
		return bookReplyRenderConcat(x("IMG["), v, x("]")), nil
	}, SmallCount: func(list *auth.WAPSmallTypeList) (int, error) {
		if list == nil {
			return 0, null()
		}
		return len(list.Rows), record("small-count", x(strconv.Itoa(len(list.Rows))))
	}, SmallItem: func(list *auth.WAPSmallTypeList, i int) (*auth.WAPSmallTypeModel, error) {
		if err := record("small-item", x(strconv.Itoa(i))); err != nil {
			return nil, err
		}
		return list.Rows[i], nil
	}, SmallText: func(m *auth.WAPSmallTypeModel, name string) (legacy.Text, error) {
		if m == nil {
			return nil, null()
		}
		return m.SubclassName, record("small-text", x(name), m.SubclassName)
	}, SmallNumber: func(m *auth.WAPSmallTypeModel, name string) (int64, error) {
		if m == nil {
			return 0, null()
		}
		return m.ID, record("small-number", x(name), x(strconv.FormatInt(m.ID, 10)))
	}, ClassCount: func(list *auth.WAPClassList) (int, error) {
		if list == nil {
			return 0, null()
		}
		return len(list.Rows), record("class-count", x(strconv.Itoa(len(list.Rows))))
	}, ClassItem: func(list *auth.WAPClassList, i int) (*auth.WAPClassModel, error) {
		if err := record("class-item", x(strconv.Itoa(i))); err != nil {
			return nil, err
		}
		return list.Rows[i], nil
	}, ClassText: func(m *auth.WAPClassModel, name string) (legacy.Text, error) {
		if m == nil {
			return nil, null()
		}
		return m.Name, record("class-text", x(name), m.Name)
	}, ClassNumber: func(m *auth.WAPClassModel, name string) (int64, error) {
		if m == nil {
			return 0, null()
		}
		return m.ClassID, record("class-number", x(name), x(strconv.FormatInt(m.ClassID, 10)))
	}}
	return f, s, p
}

func TestWAPToGroupViewRenderOriginalWholeTemplate(t *testing.T) {
	archive, err := os.ReadFile("testdata/csharp_wap_to_group_view_render.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(archive)) != "BB4F261B4E9614C7C62D69CB298C4C8E5417BC0873DCE50970B0A464DC47B62D" {
		t.Fatal("new toGroupView capture archive changed")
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
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "93F55762EBE0E5FF7268FAA836678ED1C7BFAB8E5C656906401014B9A5331068" {
		t.Fatal("new standalone receipt changed")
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
		Cases []toGroupViewRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 190 || len(data.Cases) != 190 || m.Page != "to-group-view" || m.Encoding != "UTF-8 BOM" || m.Template != "1573B87169F1DF60A74105952F21C1692E42D55AB969CF8E69D51DABFF46295B" || m.Source != "7E83ADBCB341DCC9D0D6E71C18A7312A8BACBD8A68E261BFA1244D87FD623537" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) || m.Audit.Generated != "EB7F3774850348595D3B24CD83B1A05C015237277EEDA98147CADAC01060BC47" {
		t.Fatal("complete unchanged inline/source/literal accounting differs")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := toGroupViewRenderFixture(t, v)
			ended, err := RenderWAPToGroupView(s, p)
			kind := ""
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal(err)
				}
				kind = clr.CLRType()
			}
			if ended != v.Ended || kind != v.Exception || !slices.Equal(f.f.output, v.Output) || !reflect.DeepEqual(f.f.events, v.Events) || !slices.Equal(s.HTML, v.HTML) || s.Index != v.FinalIndex {
				for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
						t.Fatalf("event %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
					}
				}
				for i := 0; i < len(s.HTML) && i < len(v.HTML); i++ {
					if s.HTML[i] != v.HTML[i] {
						t.Fatalf("builder UTF16 offset %d got=%04X want=%04X", i, s.HTML[i], v.HTML[i])
					}
				}
				t.Fatal("output/events/builder/Index/prefix/End differ", ended, v.Ended, kind, v.Exception, len(f.f.output), len(v.Output), len(s.HTML), len(v.HTML), s.Index, v.FinalIndex)
			}
		})
	}
}

func TestWAPToGroupViewRenderRawFormNullEmptyAndVisibleError(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		for _, empty := range []bool{false, true} {
			v := toGroupViewRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "toid": x("0"), "toidname": x("raw/name/"), "siteid": x("raw<&>"), "sid": x("S\"<&>"), "http_start": x("/"), "ERROR": x("visible-error")}, KK: 1}
			if empty {
				v.SmallRows, v.ClassRows = []*toGroupViewRenderRow{}, []*toGroupViewRenderRow{}
			}
			f, s, p := toGroupViewRenderFixture(t, v)
			f.f.web = x("")
			if ended, err := RenderWAPToGroupView(s, p); ended || err != nil {
				t.Fatal(ended, err)
			}
			out := f.f.output.String()
			if strings.Contains(out, "\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b") == empty || strings.Contains(out, "\u6682\u65e0\u8bb0\u5f55") == empty || !strings.Contains(out, "siteid=raw<&>") || !strings.HasSuffix(out, "visible-errorDOWN\r\n\r\n\r\n") {
				t.Fatal("null/empty/raw/ERROR changed", out)
			}
			if ver == "1" && !strings.Contains(out, "name=\"action\" value=\"class\"") || ver == "2" && (!strings.Contains(out, "aciont=\"/bbs/toGroupView.aspx\"") || !strings.Contains(out, "name=\"action\" value=\"search\"")) {
				t.Fatal("original form typo/action changed", out)
			}
		}
	}
}

func TestWAPToGroupViewRenderWEBMylinkEndAndIndexWrap(t *testing.T) {
	x := legacy.TextFromString
	v := toGroupViewRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "toid": x("0"), "ERROR": x("must-skip-error"), "html": x("initial-builder:"), "http_start": x("/")}, Web: x("[view]/[view]"), InitialIndex: math.MaxInt64, KK: 1, ClassRows: []*toGroupViewRenderRow{{ID: 9, Name: x("raw<&>")}}}
	f, s, p := toGroupViewRenderFixture(t, v)
	ended, err := RenderWAPToGroupView(s, p)
	out := f.f.output.String()
	if err != nil || !ended || s.Index != math.MinInt64 || strings.Count(out, "initial-builder:") != 2 || !strings.Contains(out, "-9223372036854775808.") || !strings.Contains(out, "bbs/togroupinfo.aspx") || strings.Contains(out, "must-skip-error") || strings.Contains(out, "DOWN") || strings.Contains(out, "VS") || strings.Contains(out, "response-prefix:") {
		t.Fatal("WEB/End/mylink/initial-builder/wrap changed", ended, err, out)
	}
	for _, event := range f.f.events {
		if event.Stage == "url-encode" {
			t.Fatal("template must never URL-encode")
		}
	}
}

func TestWAPToGroupViewRenderFailureKeepsBuilderAndIndexPrefix(t *testing.T) {
	x := legacy.TextFromString
	v := toGroupViewRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "toid": x("17"), "toidname": x("x"), "ERROR": x("unwritten")}, InitialIndex: 5, KK: -1, ClassRows: []*toGroupViewRenderRow{nil}}
	f, s, p := toGroupViewRenderFixture(t, v)
	if _, err := RenderWAPToGroupView(s, p); err == nil || s.Index != 4 || !strings.HasSuffix(s.HTML.String(), "<div class=\"line1\">") || !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") || strings.Contains(f.f.output.String(), "unwritten") {
		t.Fatal("row failure lost original builder/Index prefix", err, s.Index, s.HTML.String())
	}
	f, s, p = toGroupViewRenderFixture(t, toGroupViewRenderCase{Input: map[string]legacy.Text{"ver": x("1"), "toid": x("17")}})
	p.ShowImg = nil
	if _, err := RenderWAPToGroupView(s, p); !errors.Is(err, auth.ErrWAPToGroupViewPending) || !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") {
		t.Fatal("missing helper must preserve written top, not fabricate success", err)
	}
	if _, err := RenderWAPToGroupView(nil, WAPToGroupViewRenderSteps{}); err == nil {
		t.Fatal("nil page accepted")
	}
}
