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

func rightRenderFixture(t *testing.T, v profileRenderCase) (*profileRenderFixture, *auth.WAPModifyRightState) {
	t.Helper()
	f := newProfileRenderFixture(t, v)
	s := &auth.WAPModifyRightState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], SiteRight: v.Input["siteright"]}
	return f, s
}

func TestWAPModifyRightRenderOriginalWholeTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_modify_right_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "7FFCA84247A4CDDF8E1FD3B7F5BC91E80DBC4056D82F7A965B37BB3F9E5F3A73" {
		t.Fatal("original role settings receipt changed")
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
	if m.Version != 1 || m.Cases != 24 || len(data.Cases) != 24 || m.Page != "modify-right" || m.Encoding != "UTF-8 BOM" || m.Template != "BB27FC7CBC38DAAB36BBE4C2B19A53825EE020F44BB8242A946C38D4BD5CE5E1" || !m.Audit.Original || !m.Audit.Contiguous || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || len(m.Audit.After) != 0 {
		t.Fatal("template provenance/accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s := rightRenderFixture(t, v)
			ended, err := RenderWAPModifyRight(s, f.pwSteps)
			if err != nil || ended != v.Ended || v.Exception != "" || !slices.Equal(f.f.output, v.Output) || !reflect.DeepEqual(f.f.events, v.Events) {
				for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
						t.Fatalf("first event difference %d got=%+v want=%+v", i, f.f.events[i], v.Events[i])
					}
				}
				t.Fatal(ended, err, "output/events differ", len(f.f.output), len(v.Output))
			}
		})
	}
}

func rightPrepared(ver string) profileRenderCase {
	x := legacy.TextFromString
	return profileRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "INFO": x("OK"), "ERROR": x(""), "http_start": x("/root/"), "siteid": x("1000"), "classid": x("42"), "sid": x("SID"), "r": x("R17"), "siteright": x("-17\"<&>")}}
}

func TestWAPModifyRightRenderPreservesRawOptionsAndDuplicateClosings(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		f, s := rightRenderFixture(t, rightPrepared(ver))
		f.pwSteps.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("new WEB path"); return nil, nil }
		if _, err := RenderWAPModifyRight(s, f.pwSteps); err != nil {
			t.Fatal(err)
		}
		out := f.f.output.String()
		if !strings.Contains(out, "ModifyRight.aspx") || !strings.Contains(out, "-17\"<&>") || !strings.HasSuffix(out, "DOWN") || ver == "2" && !strings.Contains(out, "</form></div>") || ver == "1" && !strings.Contains(out, "$(siterightR17)") {
			t.Fatal(out)
		}
	}
}

func TestWAPModifyRightRenderLiveVersionAndPrefixRetention(t *testing.T) {
	f, s := rightRenderFixture(t, rightPrepared("1"))
	top := f.pwSteps.Top
	f.pwSteps.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		v, err := top(title, wml)
		s.Ver = legacy.TextFromString("2")
		return v, err
	}
	f.pwSteps.VS = nil
	if _, err := RenderWAPModifyRight(s, f.pwSteps); !errors.Is(err, auth.ErrWAPModifyRightPending) {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.output.String(), "<form") || strings.HasSuffix(f.f.output.String(), "DOWN") {
		t.Fatal("live version/prefix lost", f.f.output.String())
	}
	if _, err := RenderWAPModifyRight(nil, WAPMobileAdminRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
