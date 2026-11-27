package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type smallTypeRenderRow struct {
	ID, Rank int64
	Name     legacy.Text `json:"subclassName"`
}
type smallTypeRenderCase struct {
	Name, Exception string
	Input           map[string]legacy.Text
	Rows            []*smallTypeRenderRow
	Web, Output     legacy.Text
	Events          []bookLockRenderEvent
	Ended           bool
}

func smallTypeRenderFixture(t *testing.T, v smallTypeRenderCase) (*profileRenderFixture, *auth.WAPSmallTypeListState, WAPSmallTypeListRenderSteps) {
	t.Helper()
	f := newProfileRenderFixture(t, profileRenderCase{Input: v.Input, Web: v.Web})
	s := &auth.WAPSmallTypeListState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], SubjectName: v.Input["subjectname"], OrderNum: v.Input["ordernum"], BackURL: v.Input["backurl"]}
	if v.Rows != nil {
		s.List = &auth.WAPSmallTypeList{Rows: make([]*auth.WAPSmallTypeModel, 0, len(v.Rows))}
		for _, row := range v.Rows {
			if row == nil {
				s.List.Rows = append(s.List.Rows, nil)
			} else {
				s.List.Rows = append(s.List.Rows, &auth.WAPSmallTypeModel{ID: row.ID, Rank: row.Rank, SubclassName: row.Name})
			}
		}
	}
	x := legacy.TextFromString
	event := func(stage string, values ...legacy.Text) {
		f.f.events = append(f.f.events, bookLockRenderEvent{stage, append([]legacy.Text{}, values...)})
	}
	p := WAPSmallTypeListRenderSteps{WAPMobileAdminRenderSteps: f.pwSteps,
		URLEncode: func(v legacy.Text) (legacy.Text, error) { event("url-encode", v); return x(legacy.URLEncode(v)), nil },
		ShowImg: func(v legacy.Text) (legacy.Text, error) {
			event("show-img", v)
			return bookReplyRenderConcat(x("IMG["), v, x("]")), nil
		},
		Count: func(list *auth.WAPSmallTypeList) (int, error) {
			if list == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			event("list-count", x(strconv.Itoa(len(list.Rows))))
			return len(list.Rows), nil
		},
		Item: func(list *auth.WAPSmallTypeList, i int) (*auth.WAPSmallTypeModel, error) {
			event("list-item", x(strconv.Itoa(i)))
			return list.Rows[i], nil
		},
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
			v := m.ID
			if name == "rank" {
				v = m.Rank
			}
			event("smalltype-number", x(name), x(strconv.FormatInt(v, 10)))
			return v, nil
		},
	}
	return f, s, p
}

func TestWAPSmallTypeListRenderOriginalWholeTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_small_type_list_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "50FFEFF2C274A9AE6B4CCE42F83E42A9F4E1DB3C9D70D90617619C47DC0E9C61" {
		t.Fatal("pinned smalltypelist receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Original   bool `json:"original_fragments_unchanged"`
				Contiguous bool `json:"whole_contiguous_inline"`
				Unknown    int  `json:"unknown_calls"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
			}
		}
		Cases []smallTypeRenderCase
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 35 || len(data.Cases) != 35 || m.Page != "small-type-list" || m.Encoding != "UTF-8 BOM" || m.Template != "3927CDFFA0DBDC7E4E3644446801F304FA98679A04DD0B90AFA50AB5870AD2C0" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("original whole template/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s, p := smallTypeRenderFixture(t, v)
			ended, err := RenderWAPSmallTypeList(s, p)
			kind := ""
			if err != nil {
				var clr interface{ CLRType() string }
				if errors.As(err, &clr) {
					kind = clr.CLRType()
				} else {
					t.Fatal(err)
				}
			}
			if ended != v.Ended || kind != v.Exception || !slices.Equal(f.f.output, v.Output) || !reflect.DeepEqual(f.f.events, v.Events) {
				for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
						t.Fatalf("event %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
					}
				}
				t.Fatal("output/events/prefix/End differ", ended, kind, len(f.f.output), len(v.Output), len(f.f.events), len(v.Events))
			}
		})
	}
}

func TestWAPSmallTypeListRenderLiveListNullAndUnwrittenError(t *testing.T) {
	x := legacy.TextFromString
	v := smallTypeRenderCase{Input: map[string]legacy.Text{"ver": x("1"), "INFO": x(""), "ERROR": x("must-not-be-written"), "sid": x("S"), "http_start": x("/"), "subjectname": x("raw\"<&>"), "ordernum": x("0")}, Rows: []*smallTypeRenderRow{{ID: 1, Rank: 2, Name: x("one")}, {ID: 2, Rank: 3, Name: x("two")}}}
	f, s, p := smallTypeRenderFixture(t, v)
	img := p.ShowImg
	p.ShowImg = func(v legacy.Text) (legacy.Text, error) {
		s.List = &auth.WAPSmallTypeList{Rows: []*auth.WAPSmallTypeModel{{ID: 7, Rank: 8, SubclassName: x("live")}}}
		return img(v)
	}
	if _, err := RenderWAPSmallTypeList(s, p); err != nil {
		t.Fatal(err)
	}
	out := f.f.output.String()
	if !strings.Contains(out, "<b>1</b>_IMG[one]_\uFFE58.00") || !strings.Contains(out, "toid=7") || strings.Contains(out, "must-not-be-written") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") {
		t.Fatal(out)
	}
	for _, rows := range [][]*smallTypeRenderRow{nil, {}} {
		v.Rows = rows
		f, s, p = smallTypeRenderFixture(t, v)
		if _, err := RenderWAPSmallTypeList(s, p); err != nil {
			t.Fatal(err)
		}
		present := strings.Contains(f.f.output.String(), "\u6CA1\u6709\u5EFA\u5206\u7C7B")
		if present != (rows == nil) {
			t.Fatal("null/empty list collapsed")
		}
	}
}

func TestWAPSmallTypeListRenderMissingDependencyKeepsTopPrefix(t *testing.T) {
	x := legacy.TextFromString
	f, s, p := smallTypeRenderFixture(t, smallTypeRenderCase{Input: map[string]legacy.Text{"ver": x("2"), "INFO": x(""), "ERROR": x(""), "backurl": x("x")}, Rows: []*smallTypeRenderRow{{ID: 1, Name: x("x")}}})
	p.ShowImg = nil
	if _, err := RenderWAPSmallTypeList(s, p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.f.output.String(), "response-prefix:TOP[") || strings.Contains(f.f.output.String(), "<form") {
		t.Fatal("builder leaked before normal Write", f.f.output.String())
	}
	if _, err := RenderWAPSmallTypeList(nil, WAPSmallTypeListRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
