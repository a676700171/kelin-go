package render

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type privateMessageComposeRenderCase struct {
	profileRenderCase
	Admin bool
}
type privateMessageComposeRenderFixture struct {
	f   *profileRenderFixture
	add *auth.WAPMessageListAddState
	del *auth.WAPMessageListDelState
	p   WAPPrivateMessageRenderSteps
}

func newPrivateMessageComposeRenderFixture(t *testing.T, v privateMessageComposeRenderCase) *privateMessageComposeRenderFixture {
	t.Helper()
	f := newProfileRenderFixture(t, v.profileRenderCase)
	s, i := f.f.s.WAPLoadBodyState, v.Input
	return &privateMessageComposeRenderFixture{f: f,
		add: &auth.WAPMessageListAddState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"], Types: i["types"], BackURL: i["backurl"], Action: i["action"], Page: i["page"], ID: i["id"], ToUserIDListAll: i["touseridlistall"], Title: i["title"], Content: i["content"], NeedPWFlag: i["needpwFlag"], NeedPW: i["needpw"], KLSendMSGCount: i["KL_SendMSGCount"], KLCheckIPTime: i["KL_CheckIPTime"], IsAdmin: v.Admin},
		del: &auth.WAPMessageListDelState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"], Types: i["types"], BackURL: i["backurl"], Action: i["action"], Page: i["page"], ID: i["id"]},
		p:   WAPPrivateMessageRenderSteps{WAPMobileAdminRenderSteps: f.pwSteps},
	}
}
func (f *privateMessageComposeRenderFixture) run(kind string) (bool, error) {
	if kind == "add" {
		return RenderWAPMessageListAdd(f.add, f.p)
	}
	return RenderWAPMessageListDel(f.del, f.p)
}

func TestWAPPrivateMessageComposeRenderOriginalFragments(t *testing.T) {
	pages := []struct {
		kind, file, hash, template string
		cases                      int
	}{
		{"add", "csharp_wap_message_list_add_render.json", "7AA21C1F1E26DE678ECD645FD96CD466EEE440A93E1A99EEE9E2E0A3DB6CF706", "14A7D6E2596C91064E881E369D3DA162BF288A1C4CFC09CC9F111CD985C11521", 18},
		{"del", "csharp_wap_message_list_del_render.json", "49C08DBFFFFD2191DD5E1A17A952D4A8AA453B599F8928D70636333E03ACCE7D", "9D9624D5C6775209EDB06F421E05DF2A9BBB7835C36CED22BE7C62A0001C21ED", 10},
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
				Cases []privateMessageComposeRenderCase
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			before := legacy.Text{}
			if p.kind == "del" {
				before = legacy.TextFromString("\r\n")
			}
			m := data.Manifest
			if m.Version != 1 || m.Cases != p.cases || len(data.Cases) != p.cases || m.Page != p.kind || m.Encoding != "UTF-8 BOM" || m.Template != p.template || !m.Audit.Fragments || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || !slices.Equal(m.Audit.Before, before) || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
				t.Fatal("original fragment/literal accounting changed")
			}
			for _, v := range data.Cases {
				t.Run(v.Name, func(t *testing.T) {
					f := newPrivateMessageComposeRenderFixture(t, v)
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
				})
			}
		})
	}
}

func TestWAPPrivateMessageComposeRenderDifferentLiveWEBBoundary(t *testing.T) {
	txt := legacy.TextFromString
	v := privateMessageComposeRenderCase{profileRenderCase: profileRenderCase{
		Input: map[string]legacy.Text{"ver": txt("2"), "INFO": txt(""), "ERROR": txt(""), "siteid": txt("1000"), "classid": txt("42"), "types": txt("0"), "needpwFlag": txt("")}, Web: txt(""),
	}}
	for _, kind := range []string{"add", "del"} {
		t.Run(kind, func(t *testing.T) {
			f := newPrivateMessageComposeRenderFixture(t, v)
			web := f.p.WEB
			f.p.WEB = func(column legacy.Text) (legacy.Text, error) {
				value, err := web(column)
				f.add.ClassID = txt("99")
				return value, err
			}
			if _, err := f.run(kind); err != nil {
				t.Fatal(err)
			}
			output := f.f.f.output.String()
			if kind == "add" && !strings.Contains(output, "messagelist.aspx?action=class&amp;siteid=1000&amp;classid=99") {
				t.Fatal("add footer must read fields after WEB")
			}
			if kind == "del" && (!strings.Contains(output, "messagelist.aspx?siteid=1000&amp;classid=42") || strings.Contains(output, "classid=99")) {
				t.Fatal("del footer must be built before WEB")
			}
		})
	}
}
