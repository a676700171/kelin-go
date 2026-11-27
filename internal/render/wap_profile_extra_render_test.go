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

type profileExtraRenderCase struct {
	profileRenderCase
	FinalSysImg legacy.Text `json:"final_sysimg"`
}

type profileExtraRenderFixture struct {
	f         *profileRenderFixture
	nick      *auth.WAPModifyNickState
	remark    *auth.WAPModifyRemarkState
	head      *auth.WAPModifyHeadState
	headSteps WAPModifyHeadRenderSteps
}

func newProfileExtraRenderFixture(t *testing.T, v profileExtraRenderCase) *profileExtraRenderFixture {
	t.Helper()
	f := newProfileRenderFixture(t, v.profileRenderCase)
	s, i := f.f.s.WAPLoadBodyState, v.Input
	return &profileExtraRenderFixture{
		f:         f,
		nick:      &auth.WAPModifyNickState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"], ToNickname: i["tonickname"], BackURL: i["backurl"]},
		remark:    &auth.WAPModifyRemarkState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"]},
		head:      &auth.WAPModifyHeadState{WAPLoadBodyState: s, INFO: i["INFO"], ERROR: i["ERROR"], SysImg: i["sysimg"], ToHeadImg: i["toheadimg"]},
		headSteps: WAPModifyHeadRenderSteps{WAPMobileAdminRenderSteps: f.pwSteps, IndexOf: personalRenderOrdinalIndex},
	}
}

func (f *profileExtraRenderFixture) run(kind string) (bool, error) {
	switch kind {
	case "nick":
		return RenderWAPModifyNick(f.nick, f.f.pwSteps)
	case "remark":
		return RenderWAPModifyRemark(f.remark, WAPModifyRemarkRenderSteps{WAPMobileAdminRenderSteps: f.f.pwSteps, UserText: f.f.infoSteps.UserText})
	case "head":
		return RenderWAPModifyHead(f.head, f.headSteps)
	}
	panic("unknown extra page")
}

func TestWAPProfileExtraRenderOriginalFragments(t *testing.T) {
	pages := []struct {
		kind, file, hash, template string
		cases                      int
	}{
		{"nick", "csharp_wap_modify_nick_render.json", "5FC9761BAF217D72560E8AC825F8CD8AB004D3A2B8FF823B713C53440204C5AF", "74B72E12479F65E01824CE10020B1B1E0036A8D010199D1A42A1DFDDD5CAC20C", 8},
		{"remark", "csharp_wap_modify_remark_render.json", "A5A4AAE486B5323BCD8EF63BCC7D7F5A6F8EB3E162339B846F3912F8D3C03AC2", "6A6A004C16EC92530383E498329091901B2D6CC5954CDC4BFAB065FF53F625A0", 6},
		{"head", "csharp_wap_modify_head_render.json", "FF6AF56E661FFCE23B6957B1FB7E4178B1BD64EDA5F0B32D595399E8E2CF9275", "223D06D87BF08A155DCC827B867F38A9D410AE1C37CDB2CF10FE305CBFB5AB17", 8},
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
				Cases []profileExtraRenderCase
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			after := legacy.Text{}
			if p.kind == "nick" {
				after = legacy.TextFromString("\r\n\r\n\r\n\r\n")
			}
			m := data.Manifest
			if m.Version != 1 || m.Cases != p.cases || len(data.Cases) != p.cases || m.Page != p.kind || m.Encoding != "UTF-8 BOM" || m.Template != p.template || !m.Audit.Fragments || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, after) {
				t.Fatal("original fragments/literal accounting changed")
			}
			for _, v := range data.Cases {
				t.Run(v.Name, func(t *testing.T) {
					c := newProfileExtraRenderFixture(t, v)
					ended, err := c.run(p.kind)
					if err != nil || ended != v.Ended || v.Exception != "" {
						t.Fatal("render boundary differs", ended, err)
					}
					f := c.f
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
					if p.kind == "head" && !slices.Equal(c.head.SysImg, v.FinalSysImg) {
						t.Fatal("live SysImg differs", c.head.SysImg, v.FinalSysImg)
					}
				})
			}
		})
	}
}

func TestWAPProfileExtraRenderHeadLiveNumericShortCircuit(t *testing.T) {
	txt := legacy.TextFromString
	v := profileExtraRenderCase{profileRenderCase: profileRenderCase{Input: map[string]legacy.Text{"ver": txt("2"), "INFO": txt(""), "ERROR": txt(""), "sysimg": txt(""), "toheadimg": txt("1.gif")}, UserText: map[string]legacy.Text{}, UserNumber: map[string]int64{}, Web: txt("")}}
	f := newProfileExtraRenderFixture(t, v)
	calls := 0
	f.headSteps.ConvertInt64 = func(value legacy.Text) (int64, error) {
		calls++
		if !slices.Equal(value, txt("1")) {
			t.Fatal("default SysImg must be live before conversion", value)
		}
		return legacy.ParseCLRInt64ZhCN(value)
	}
	if _, err := f.run("head"); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || !slices.Equal(f.head.SysImg, txt("1")) {
		t.Fatal("first false && must skip second conversion", calls)
	}

	v.Input["sysimg"] = txt("2")
	f = newProfileExtraRenderFixture(t, v)
	calls = 0
	f.headSteps.ConvertInt64 = func(value legacy.Text) (int64, error) {
		calls++
		n, err := legacy.ParseCLRInt64ZhCN(value)
		if calls == 1 {
			f.head.SysImg = txt("64")
		}
		return n, err
	}
	if _, err := f.run("head"); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || !strings.Contains(f.f.f.output.String(), "name=\"sysimg\"  type=\"hidden\" value=\"64\"") {
		t.Fatal("numeric field was snapshotted", calls)
	}
}

func TestWAPProfileExtraRenderRemarkLiveUserAfterTop(t *testing.T) {
	txt := legacy.TextFromString
	v := profileExtraRenderCase{profileRenderCase: profileRenderCase{Input: map[string]legacy.Text{"ver": txt("2"), "INFO": txt(""), "ERROR": txt("")}, UserText: map[string]legacy.Text{}, UserNumber: map[string]int64{}, Web: txt("")}}
	f := newProfileExtraRenderFixture(t, v)
	top := f.f.pwSteps.Top
	f.f.pwSteps.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		value, err := top(title, wml)
		u := auth.NewWAPUserModel()
		if err := u.Set("remark", txt("live-after-top")); err != nil {
			t.Fatal(err)
		}
		f.remark.User = u
		return value, err
	}
	if _, err := f.run("remark"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.f.output.String(), "value=\"live-after-top\"") {
		t.Fatal("remark user was snapshotted")
	}
}
