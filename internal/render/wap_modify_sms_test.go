package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func smsSettingsRenderFixture(t *testing.T, v profileRenderCase) (*profileRenderFixture, *auth.WAPModifySMSState) {
	t.Helper()
	f := newProfileRenderFixture(t, v)
	s := &auth.WAPModifySMSState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], IsClose: v.Input["strisclose"], Remark: v.Input["strremark"], MyOrder: v.Input["strmyorder"], MyOrderID: v.Input["strmyorderid"], CheckCode: v.Input["strcheckcode"], FirstName: v.Input["firstname"], ToMyLink: v.Input["toMylink"]}
	return f, s
}

func TestWAPModifySMSRenderOriginalContiguousTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_modify_sms_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "6F2543FAC65194D0EA7E00B5DEF6C5B40189B5D775652EAA7FF86B590DB7D942" {
		t.Fatal("pinned standalone receipt changed")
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
		Cases []profileRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 28 || len(data.Cases) != 28 || m.Page != "modify-sms" || m.Encoding != "UTF-8 BOM" || m.Template != "A7E17D1A5E845A075173C5AF325ABD33DE55BE9FAB97E0E3E173BEC83E990A7A" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || len(m.Audit.After) != 0 {
		t.Fatal("original contiguous inline accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s := smsSettingsRenderFixture(t, v)
			ended, err := RenderWAPModifySMS(s, f.pwSteps)
			if err != nil || ended != v.Ended || v.Exception != "" {
				t.Fatal(ended, err, v.Exception)
			}
			if !slices.Equal(f.f.output, v.Output) {
				for i := 0; i < len(f.f.output) && i < len(v.Output); i++ {
					if f.f.output[i] != v.Output[i] {
						t.Fatalf("first UTF16 difference %d got=%04x want=%04x", i, f.f.output[i], v.Output[i])
					}
				}
				t.Fatal("UTF16 output length differs", len(f.f.output), len(v.Output))
			}
			if !reflect.DeepEqual(f.f.events, v.Events) {
				for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
						t.Fatalf("first call-order difference %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
					}
				}
				t.Fatal("event count differs", len(f.f.events), len(v.Events))
			}
		})
	}
}

func smsSettingsPrepared(ver string) profileRenderCase {
	x := legacy.TextFromString
	return profileRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "INFO": x("UPOK"), "ERROR": x(""), "http_start": x("/root/"), "siteid": x("1000"), "classid": x("42"), "sid": x("SID"), "r": x("R17"), "strisclose": x("4"), "strremark": x("raw\"<&>")}}
}

func TestWAPModifySMSRenderFormAlwaysVisibleAndOriginalRawFields(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		f, s := smsSettingsRenderFixture(t, smsSettingsPrepared(ver))
		f.pwSteps.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("new WEB rendering path"); return nil, nil }
		f.pwSteps.Clear = func() error { t.Fatal("new Clear"); return nil }
		f.pwSteps.End = func() error { t.Fatal("new End"); return nil }
		if _, err := RenderWAPModifySMS(s, f.pwSteps); err != nil {
			t.Fatal(err)
		}
		out := f.f.output.String()
		if !strings.Contains(out, "ModifySMS.aspx") || !strings.Contains(out, "raw\"<&>") || !strings.Contains(out, "maxlength=\"4\"") || !strings.Contains(out, "maxlength=\"50\"") || !strings.HasSuffix(out, "DOWN") {
			t.Fatal(out)
		}
		if ver == "2" && strings.Count(out, "<option value=\"4\">") != 2 {
			t.Fatal("raw current-value option changed", out)
		}
	}
}

func TestWAPModifySMSRenderPartialOutputAndLiveVersion(t *testing.T) {
	f, s := smsSettingsRenderFixture(t, smsSettingsPrepared("1"))
	top := f.pwSteps.Top
	f.pwSteps.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		v, err := top(title, wml)
		s.Ver = legacy.TextFromString("2")
		return v, err
	}
	f.pwSteps.VS = nil
	if _, err := RenderWAPModifySMS(s, f.pwSteps); !errors.Is(err, auth.ErrWAPModifySMSPending) {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.output.String(), "<form") || strings.HasSuffix(f.f.output.String(), "DOWN") {
		t.Fatal("live version/partial output lost", f.f.output.String())
	}
	if _, err := RenderWAPModifySMS(nil, WAPMobileAdminRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
