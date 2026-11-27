package render

import (
	"crypto/sha256"
	"encoding/json"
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

type privateMessageRenderModel struct {
	Text   map[string]legacy.Text
	Number map[string]int64
	Date   legacy.CLRDateTimeValue
}
type privateMessageRenderCase struct {
	Name, Exception string
	Input           map[string]legacy.Text
	Number          map[string]int64
	Rows            []privateMessageRenderModel
	Book            privateMessageRenderModel
	Web, Output     legacy.Text
	Events          []bookLockRenderEvent
	Ended           bool
	FinalIndex      int64         `json:"final_index"`
	FinalTitles     []legacy.Text `json:"final_titles"`
}
type privateMessageRenderFixture struct {
	f    *profileRenderFixture
	list *auth.WAPMessageListState
	view *auth.WAPMessageListViewState
	p    WAPPrivateMessageRenderSteps
}

func newPrivateMessageRenderFixture(t *testing.T, v privateMessageRenderCase) *privateMessageRenderFixture {
	t.Helper()
	txt := legacy.TextFromString
	f := newProfileRenderFixture(t, profileRenderCase{Input: v.Input, Web: v.Web, UserText: map[string]legacy.Text{}, UserNumber: map[string]int64{}})
	s, i, n := f.f.s.WAPLoadBodyState, v.Input, v.Number
	defaults := auth.WAPMessageRecordAccessors()
	model := func(v privateMessageRenderModel) *auth.WAPMessageRecord {
		m := auth.NewWAPMessageRecord()
		for k, x := range v.Text {
			if err := defaults.SetText(m, k, x); err != nil {
				t.Fatal(err)
			}
		}
		for k, x := range v.Number {
			if err := defaults.SetNumber(m, k, x); err != nil {
				t.Fatal(err)
			}
		}
		if err := defaults.SetDate(m, "addtime", v.Date); err != nil {
			t.Fatal(err)
		}
		return m
	}
	var list *auth.WAPMessageList
	if v.Rows != nil {
		list = &auth.WAPMessageList{Rows: make([]*auth.WAPMessageRecord, 0, len(v.Rows))}
		for _, row := range v.Rows {
			list.Rows = append(list.Rows, model(row))
		}
	}
	c := &privateMessageRenderFixture{f: f,
		list: &auth.WAPMessageListState{WAPLoadBodyState: s, Types: i["types"], BackURL: i["backurl"], Key: i["key"], ERROR: i["ERROR"], LinkTOP: i["linkTOP"], LinkURL: i["linkURL"], Index: n["index"], KK: n["kk"], CurrentPage: n["CurrentPage"], List: list},
		view: &auth.WAPMessageListViewState{WAPLoadBodyState: s, Types: i["types"], BackURL: i["backurl"], Key: i["key"], ERROR: i["ERROR"], ID: i["id"], Page: i["page"], Book: model(v.Book), List: list},
		p:    WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.pwSteps},
	}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.f.events = append(f.f.events, bookLockRenderEvent{stage, args})
	}
	c.p.Model = auth.WAPMessageModelSteps{
		Text: func(m *auth.WAPMessageRecord, name string) (legacy.Text, error) {
			value, err := defaults.Text(m, name)
			if err == nil {
				event("message-text", txt(name), value)
			}
			return value, err
		},
		Number: func(m *auth.WAPMessageRecord, name string) (int64, error) {
			value, err := defaults.Number(m, name)
			if err == nil {
				event("message-number", txt(name), txt(strconv.FormatInt(value, 10)))
			}
			return value, err
		},
		Date: func(m *auth.WAPMessageRecord, name string) (legacy.CLRDateTimeValue, error) {
			value, err := defaults.Date(m, name)
			if err == nil {
				event("message-date", txt(name), txt(strconv.FormatInt(value.Ticks, 10)), txt(strconv.Itoa(int(value.Kind))))
			}
			return value, err
		},
		SetText: func(m *auth.WAPMessageRecord, name string, value legacy.Text) error {
			event("message-set-text", txt(name), value)
			return defaults.SetText(m, name, value)
		},
		ListCount: func(list *auth.WAPMessageList) (int, error) {
			count, err := defaults.ListCount(list)
			if err == nil {
				event("list-count", txt(strconv.Itoa(count)))
			}
			return count, err
		},
		ListItem: func(list *auth.WAPMessageList, index int) (*auth.WAPMessageRecord, error) {
			event("list-item", txt(strconv.Itoa(index)))
			return defaults.ListItem(list, index)
		},
	}
	return c
}
func (f *privateMessageRenderFixture) run(kind string) (bool, error) {
	if kind == "list" {
		return RenderWAPMessageList(f.list, f.p)
	}
	return RenderWAPMessageListView(f.view, f.p)
}

func TestWAPPrivateMessageRenderOriginalFragments(t *testing.T) {
	pages := []struct{ kind, file, hash, template string }{
		{"list", "csharp_wap_message_list_render.json", "770FF4272CDCC44B782617754E835D2BEC345F633D05244FE581C942CC2C1315", "A8F3F4D69911D4BE4B28B14BBCE8C5DFE7199D9DB66E4D779A45CF9BD01769BF"},
		{"view", "csharp_wap_message_list_view_render.json", "CA45C7F0D5647E87125D64F4B348A37C1F262C2F4441738F55FF8AC6E3698568", "1ED5E96B423548A9AFB07EEE24540398C16FBF6AF87D468673718915F806EC4B"},
	}
	for _, p := range pages {
		t.Run(p.kind, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/" + p.file)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%X", sha256.Sum256(raw)) != p.hash {
				t.Fatal("pinned standalone receipt changed")
			}
			var data struct {
				Manifest struct {
					Version, Cases int
					Page, Encoding string
					Template       string `json:"template_sha256"`
					Audit          struct {
						Fragments  bool `json:"original_fragments_unchanged"`
						Contiguous bool `json:"whole_contiguous_inline"`
						Unknown    int  `json:"unknown_calls"`
						Handlers   int
						Before     legacy.Text `json:"before_utf16"`
						After      legacy.Text `json:"after_utf16"`
					}
				}
				Cases []privateMessageRenderCase
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			m := data.Manifest
			if m.Version != 1 || m.Cases != 8 || len(data.Cases) != 8 || m.Page != p.kind || m.Encoding != "UTF-8 BOM" || m.Template != p.template || !m.Audit.Fragments || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
				t.Fatal("original fragment/literal accounting changed")
			}
			for _, v := range data.Cases {
				t.Run(v.Name, func(t *testing.T) {
					f := newPrivateMessageRenderFixture(t, v)
					ended, err := f.run(p.kind)
					if err != nil || ended != v.Ended || v.Exception != "" {
						t.Fatal("render boundary differs", ended, err)
					}
					if !slices.Equal(f.f.f.output, v.Output) {
						for i := 0; i < len(f.f.f.output) && i < len(v.Output); i++ {
							if f.f.f.output[i] != v.Output[i] {
								t.Fatalf("first UTF16 difference %d got=%04x want=%04x", i, f.f.f.output[i], v.Output[i])
							}
						}
						t.Fatal("UTF16 length differs", len(f.f.f.output), len(v.Output))
					}
					if !reflect.DeepEqual(f.f.f.events, v.Events) {
						for i := 0; i < len(f.f.f.events) && i < len(v.Events); i++ {
							if !reflect.DeepEqual(f.f.f.events[i], v.Events[i]) {
								t.Fatalf("first event difference %d got=%+v want=%+v", i, f.f.f.events[i], v.Events[i])
							}
						}
						t.Fatal("event count differs", len(f.f.f.events), len(v.Events))
					}
					if f.list.Index != v.FinalIndex {
						t.Fatal("live index differs", f.list.Index, v.FinalIndex)
					}
					titles := []legacy.Text{}
					if f.list.List != nil {
						for _, row := range f.list.List.Rows {
							titles = append(titles, row.Title)
						}
					}
					if !reflect.DeepEqual(titles, v.FinalTitles) {
						t.Fatal("model title side effects differ", titles, v.FinalTitles)
					}
				})
			}
		})
	}
}

func TestWAPPrivateMessageRenderListLiveSetterReceiver(t *testing.T) {
	txt := legacy.TextFromString
	f := newPrivateMessageRenderFixture(t, privateMessageRenderCase{
		Input:  map[string]legacy.Text{"ver": txt("2"), "types": txt("0"), "ERROR": txt("")},
		Number: map[string]int64{"kk": 1, "CurrentPage": 1}, Rows: []privateMessageRenderModel{}, Web: txt(""),
	})
	a := auth.NewWAPMessageRecord()
	a.Title = txt("AAAAAAAAAAAAAAAAAAAAA")
	b := auth.NewWAPMessageRecord()
	b.Title = txt("BBBBBBBBBBBBBBBBBBBBB")
	c := auth.NewWAPMessageRecord()
	c.Title = txt("CCCCCCCCCCCCCCCCCCCCC")
	first := &auth.WAPMessageList{Rows: []*auth.WAPMessageRecord{a}}
	second := &auth.WAPMessageList{Rows: []*auth.WAPMessageRecord{b}}
	third := &auth.WAPMessageList{Rows: []*auth.WAPMessageRecord{c}}
	f.list.List = first
	item := f.p.Model.ListItem
	calls := 0
	f.p.Model.ListItem = func(list *auth.WAPMessageList, index int) (*auth.WAPMessageRecord, error) {
		calls++
		row, err := item(list, index)
		if calls == 1 {
			f.list.List = second
		}
		if calls == 2 {
			f.list.List = third
		}
		return row, err
	}
	if _, err := f.run("list"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.Title, txt("CCCCCCCCCCCCCCCCCCCC...")) || !slices.Equal(a.Title, txt("AAAAAAAAAAAAAAAAAAAAA")) || !slices.Equal(c.Title, txt("CCCCCCCCCCCCCCCCCCCCC")) {
		t.Fatal("list/model or setter receiver was snapshotted", a.Title, b.Title, c.Title)
	}
}

func TestWAPPrivateMessageRenderViewResponseBeforeGetter(t *testing.T) {
	txt := legacy.TextFromString
	f := newPrivateMessageRenderFixture(t, privateMessageRenderCase{
		Input:  map[string]legacy.Text{"ver": txt("2"), "types": txt("2"), "ERROR": txt("")},
		Number: map[string]int64{}, Rows: []privateMessageRenderModel{}, Web: txt(""),
	})
	response := f.p.Response
	writes := 0
	f.p.Response = func() (func(legacy.Text) error, error) {
		writes++
		if writes == 7 {
			f.view.Book.Title = txt("live-seventh-response")
		}
		return response()
	}
	if _, err := f.run("view"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.f.output.String(), "<b>live-seventh-response</b>") {
		t.Fatal("Response getter did not run before model title")
	}
}
