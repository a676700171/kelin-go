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

type domainRenderCase struct {
	profileRenderCase
	PD bool `json:"pd"`
}

func domainRenderFixture(t *testing.T, v domainRenderCase) (*profileRenderFixture, *auth.WAPModifyDomainState) {
	t.Helper()
	f := newProfileRenderFixture(t, v.profileRenderCase)
	s := &auth.WAPModifyDomainState{WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: v.Input["INFO"], ERROR: v.Input["ERROR"], Domain: v.Input["domain"], HostIP: v.Input["hostIP"], PD: v.PD}
	return f, s
}

func TestWAPModifyDomainRenderOriginalMixedTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_modify_domain_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "4AB69FF71C4EDBE01227552A77822F38DBF4596631E4BFF45E02BA5F5211E140" {
		t.Fatal("pinned domain receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Original   bool        `json:"original_fragments_unchanged"`
				Mixed      bool        `json:"mixed_complete_template"`
				Contiguous bool        `json:"whole_contiguous_inline"`
				Literals   int         `json:"literal_count"`
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
				Pieces     []struct {
					Kind  string
					Units legacy.Text `json:"utf16"`
				}
				Render struct {
					Unknown  int `json:"unknown_calls"`
					Handlers int
				}
			}
		}
		Cases []domainRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 48 || len(data.Cases) != 48 || m.Page != "modify-domain" || m.Encoding != "UTF-8 BOM" || m.Template != "1AC72337A869227FCD0A1417E63776F0A3F466E83589D0E4CCC7BC9BC8F31B46" || !m.Audit.Original || !m.Audit.Mixed || m.Audit.Contiguous || m.Audit.Literals != 1 || len(m.Audit.Before) != 0 || len(m.Audit.After) != 0 || len(m.Audit.Pieces) != 3 || m.Audit.Pieces[1].Kind != "literal" || !slices.Equal(m.Audit.Pieces[1].Units, legacy.Text{13, 10}) || m.Audit.Render.Unknown != 0 || m.Audit.Render.Handlers != 0 {
		t.Fatal("original mixed template accounting differs", m)
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f, s := domainRenderFixture(t, v)
			ended, err := RenderWAPModifyDomain(s, f.pwSteps)
			if err != nil || ended != v.Ended || v.Exception != "" {
				t.Fatal(ended, err, v.Exception)
			}
			if !slices.Equal(f.f.output, v.Output) {
				for i := 0; i < len(f.f.output) && i < len(v.Output); i++ {
					if f.f.output[i] != v.Output[i] {
						t.Fatalf("first UTF16 difference %d got=%04x want=%04x", i, f.f.output[i], v.Output[i])
					}
				}
				t.Fatal("UTF16 length differs", len(f.f.output), len(v.Output))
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

func domainRenderPrepared(ver string, pd bool) domainRenderCase {
	x := legacy.TextFromString
	return domainRenderCase{PD: pd, profileRenderCase: profileRenderCase{Input: map[string]legacy.Text{"ver": x(ver), "INFO": x("UPOK"), "ERROR": x(""), "http_start": x("/root/"), "siteid": x("1000"), "classid": x("42"), "sid": x("SID"), "r": x("R17"), "domain": x("raw\"<&>.test"), "hostIP": x("ip\"<&>")}}}
}

func TestWAPModifyDomainRenderPDOnlyHidesFormAndKeepsOriginalDefects(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, pd := range []bool{false, true} {
			f, s := domainRenderFixture(t, domainRenderPrepared(ver, pd))
			f.pwSteps.Clear = func() error { t.Fatal("new Clear"); return nil }
			f.pwSteps.End = func() error { t.Fatal("new End"); return nil }
			if _, err := RenderWAPModifyDomain(s, f.pwSteps); err != nil {
				t.Fatal(err)
			}
			out := f.f.output.String()
			if !strings.Contains(out, "ip\"<&>") || !strings.HasSuffix(out, "DOWN") || strings.Contains(out, "maxlength") || strings.Contains(out, "type=\"submit\"") == pd && ver == "2" {
				t.Fatal(pd, out)
			}
			if !pd && (!strings.Contains(out, "ModifyDomain.aspx") || !strings.Contains(out, "raw\"<&>.test")) {
				t.Fatal(out)
			}
			if ver == "2" && !pd && !strings.Contains(out, "</form></div>") {
				t.Fatal("original duplicate closings changed", out)
			}
		}
	}
}

func TestWAPModifyDomainRenderLiveVersionAndPartialOutput(t *testing.T) {
	f, s := domainRenderFixture(t, domainRenderPrepared("1", false))
	top := f.pwSteps.Top
	f.pwSteps.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		v, err := top(title, wml)
		s.Ver = legacy.TextFromString("2")
		s.PD = true
		return v, err
	}
	f.pwSteps.VS = nil
	if _, err := RenderWAPModifyDomain(s, f.pwSteps); !errors.Is(err, auth.ErrWAPModifyDomainPending) {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.output.String(), "<div") || strings.Contains(f.f.output.String(), "<form") || strings.HasSuffix(f.f.output.String(), "DOWN") {
		t.Fatal(f.f.output.String())
	}
	if _, err := RenderWAPModifyDomain(nil, WAPMobileAdminRenderSteps{}); err == nil {
		t.Fatal("null page accepted")
	}
}
