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

type profileRenderCase struct {
	Name, Exception string
	Input           map[string]legacy.Text
	UserText        map[string]legacy.Text `json:"user_text"`
	UserNumber      map[string]int64       `json:"user_number"`
	Web, Output     legacy.Text
	Events          []bookLockRenderEvent
	Ended           bool
}

type profileRenderFixture struct {
	f         *bookLockRenderFixture
	dir       *auth.WAPModifyUserInfoState
	pw        *auth.WAPModifyPWState
	info      *auth.WAPModifyInfoState
	base      *auth.WAPBaseSiteModifyWMLState
	base00    *auth.WAPBaseSiteModifyWML00State
	dirSteps  WAPModifyUserInfoRenderSteps
	pwSteps   WAPModifyPWRenderSteps
	infoSteps WAPModifyInfoRenderSteps
	baseSteps WAPBaseSiteModifyWMLRenderSteps
}

func newProfileRenderFixture(t *testing.T, v profileRenderCase) *profileRenderFixture {
	t.Helper()
	txt := legacy.TextFromString
	f := newBookLockRenderFixture("", "", "", "")
	s, i := f.s.WAPLoadBodyState, v.Input
	s.Ver, s.HTTPStart, s.SiteID, s.UserID, s.ClassID = i["ver"], i["http_start"], i["siteid"], i["userid"], i["classid"]
	s.SID, s.Lang, s.MyUA, s.R = i["sid"], i["lang"], i["myua"], i["r"]
	f.web = v.Web
	u := auth.NewWAPUserModel()
	for name, value := range v.UserText {
		if err := u.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range v.UserNumber {
		if err := u.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	s.User = u
	c := &profileRenderFixture{f: f,
		dir:    &auth.WAPModifyUserInfoState{WAPLoadBodyState: s},
		pw:     &auth.WAPModifyPWState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"]},
		info:   &auth.WAPModifyInfoState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"], AiHao: i["aihao"], QQ: i["qq"]},
		base:   &auth.WAPBaseSiteModifyWMLState{WAPLoadBodyState: s},
		base00: &auth.WAPBaseSiteModifyWML00State{WAPLoadBodyState: s, IsReg: i["isReg"]},
	}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.events = append(f.events, bookLockRenderEvent{stage, args})
	}
	common := WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: f.p, VS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
		var w legacy.Text
		if wml != nil {
			w = txt("wml")
		}
		event("vs", w)
		return txt("VS"), nil
	}}
	c.dirSteps = WAPModifyUserInfoRenderSteps{WAPMobileAdminRenderSteps: common,
		UA: func(ua, ver, lang, sid legacy.Text, kind int) (legacy.Text, error) {
			event("ua", ua, ver, lang, sid, txt(strconv.Itoa(kind)))
			return bookReplyRenderConcat(txt("UA["), ua, txt("]")), nil
		},
	}
	c.pwSteps, c.baseSteps = common, WAPBaseSiteModifyWMLRenderSteps{WAPMobileAdminRenderSteps: common}
	c.infoSteps = WAPModifyInfoRenderSteps{WAPMobileAdminRenderSteps: common,
		UserText: func(receiver any, name string) (legacy.Text, error) {
			model, ok := receiver.(*auth.WAPUserModel)
			if !ok || model == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			var value legacy.Text
			if name == "nickname" {
				value = model.Nickname
			} else {
				v, err := model.Get(name)
				if err != nil {
					return nil, err
				}
				value = v.(legacy.Text)
			}
			event("user-text", txt(name), value)
			return value, nil
		},
		UserNumber: func(receiver any, name string) (int64, error) {
			model, ok := receiver.(*auth.WAPUserModel)
			if !ok || model == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			v, err := model.Get(name)
			if err != nil {
				return 0, err
			}
			value := v.(int64)
			event("user-number", txt(name), txt(strconv.FormatInt(value, 10)))
			return value, nil
		},
	}
	return c
}

func (f *profileRenderFixture) run(kind string) (bool, error) {
	switch kind {
	case "userinfo":
		return RenderWAPModifyUserInfo(f.dir, f.dirSteps)
	case "pw":
		return RenderWAPModifyPW(f.pw, f.pwSteps)
	case "info":
		return RenderWAPModifyInfo(f.info, f.infoSteps)
	case "base":
		return RenderWAPBaseSiteModifyWML(f.base, f.baseSteps)
	case "base00":
		return RenderWAPBaseSiteModifyWML00(f.base00, f.baseSteps)
	}
	panic("unknown fixture page")
}

func TestWAPProfileRenderOriginalFragments(t *testing.T) {
	pages := []struct{ kind, file, hash, template string }{
		{"userinfo", "csharp_wap_modify_user_info_render.json", "0531496A1722C1D237E8812B02EFD33753A30F96953D40418FC1307426D36573", "E5C6BCDA8415E0913883B1EAAA7C31ABDB6C8EA05DFC33A6E5D829FE04D01CF1"},
		{"pw", "csharp_wap_modify_pw_render.json", "A2C55AD2F278674418BE101F64117B0BA7B40AC0269E41C86ED33FF9EBFD4FEC", "4EACFFD9BA8620812D330951EF5635E73E6274DF88BF5925637CAAEB8BEC4586"},
		{"info", "csharp_wap_modify_info_render.json", "40D37A65C41A051083093A94B59482B6B54A6A3F63D14A90FC4683C28B0A6C91", "9D29D0E256BC3F2D29DDB00AD681064A1EAF888197C6870EB3F321D78339F65A"},
		{"base", "csharp_wap_base_site_modify_wml_render.json", "31800053556C355552641188AFB9B5EA18AB1A12BC90540159ED49593A4228A6", "ACEBAE1424C113044A39AD5B8DC103299ACCA15BB9066657A416F258BD7CE0C3"},
		{"base00", "csharp_wap_base_site_modify_wml00_render.json", "36374C722B7EC6375706292EAC9F5AC2A41ECD397C1DE4163BF8898643717C74", "304614A62292BB6396B3119E8746609D253C1F6BADB98B60AE34DA53966CEDCB"},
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
				Cases []profileRenderCase
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			cases, encoding, after := 6, "UTF-8 BOM", legacy.Text{}
			if p.kind == "pw" {
				cases = 8
			}
			if p.kind == "base" || p.kind == "base00" {
				encoding, after = "CP936", legacy.TextFromString("\r\n")
			}
			m := data.Manifest
			if m.Version != 1 || m.Cases != cases || len(data.Cases) != cases || m.Page != p.kind || m.Encoding != encoding || m.Template != p.template || !m.Audit.Fragments || m.Audit.Contiguous != (encoding == "UTF-8 BOM") || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, after) {
				t.Fatal("original fragments/literal accounting changed")
			}
			for _, v := range data.Cases {
				t.Run(v.Name, func(t *testing.T) {
					f := newProfileRenderFixture(t, v)
					ended, err := f.run(p.kind)
					if err != nil || ended != v.Ended || v.Exception != "" {
						t.Fatal("render boundary differs", ended, err)
					}
					if !slices.Equal(f.f.output, v.Output) {
						for i := 0; i < len(f.f.output) && i < len(v.Output); i++ {
							if f.f.output[i] != v.Output[i] {
								t.Fatalf("first UTF-16 difference %d got=%04x want=%04x", i, f.f.output[i], v.Output[i])
							}
						}
						t.Fatal("UTF-16 length differs", len(f.f.output), len(v.Output))
					}
					if !reflect.DeepEqual(f.f.events, v.Events) {
						for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
							if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
								t.Fatalf("first event difference %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
							}
						}
						t.Fatal("event count differs", len(f.f.events), len(v.Events))
					}
				})
			}
		})
	}
}

func TestWAPProfileRenderInfoRepeatedSexAndLiveUser(t *testing.T) {
	txt := legacy.TextFromString
	v := profileRenderCase{Input: map[string]legacy.Text{"ver": txt("2"), "INFO": txt(""), "ERROR": txt(""), "classid": txt("42")}, UserText: map[string]legacy.Text{}, UserNumber: map[string]int64{}, Web: txt("")}
	f := newProfileRenderFixture(t, v)
	f.info.User = &auth.WAPUserModel{Sex: 1}
	reads := 0
	get := f.infoSteps.UserNumber
	f.infoSteps.UserNumber = func(receiver any, name string) (int64, error) {
		value, err := get(receiver, name)
		if name == "sex" {
			reads++
			if reads == 1 {
				f.info.User = &auth.WAPUserModel{Sex: 0}
			}
		}
		return value, err
	}
	if _, err := RenderWAPModifyInfo(f.info, f.infoSteps); err != nil {
		t.Fatal(err)
	}
	if reads != 2 || !strings.Contains(f.f.output.String(), "<option value=\"1\">0</option>") {
		t.Fatal("sex or live User model was snapshotted", reads, f.f.output.String())
	}
}
