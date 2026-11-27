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

type basicSiteInfoRenderType struct {
	ID        int64
	ClassName legacy.Text
}
type basicSiteInfoRenderCase struct {
	profileRenderCase
	SiteText   map[string]legacy.Text `json:"site_text"`
	SiteNumber map[string]int64       `json:"site_number"`
	NullSite   bool                   `json:"null_site"`
	NullList   bool                   `json:"null_list"`
	Types      []*basicSiteInfoRenderType
}
type basicSiteInfoRenderFixture struct {
	f *profileRenderFixture
	s *auth.WAPBaseSiteModifyWMLInfoState
	p WAPBaseSiteModifyWMLInfoRenderSteps
}

func newBasicSiteInfoRenderFixture(t *testing.T, v basicSiteInfoRenderCase) *basicSiteInfoRenderFixture {
	t.Helper()
	f := newProfileRenderFixture(t, v.profileRenderCase)
	i := v.Input
	s := &auth.WAPBaseSiteModifyWMLInfoState{
		WAPLoadBodyState: f.f.s.WAPLoadBodyState, INFO: i["INFO"], ERROR: i["ERROR"],
		SiteName: i["sitename"], SiteSpace: i["sitespace"], MySpace: i["myspace"], EndTime: i["endtime"],
		SiteMoneyName: i["sitemoneyname"], MaxPerPageDefault: i["MaxPerPage_Default"], MaxPerPageContent: i["MaxPerPage_Content"],
		MaxFileSize: i["MaxFileSize"], UpFileType: i["UpFileType"], CharFilter: i["charfilter"], UAFilter: i["UAFilter"],
		IPFilter: i["IPFilter"], MailServer: i["MailServer"], MailServerPassWord: i["MailServerPassWord"], SiteType: i["sitetype"],
	}
	if !v.NullSite {
		s.Site = &struct{}{}
	} else {
		s.Site = nil
	}
	if !v.NullList {
		s.ListVo = &auth.WAPSiteTypeList{Values: []*auth.WAPSiteTypeModel{}}
		for _, m := range v.Types {
			if m == nil {
				s.ListVo.Values = append(s.ListVo.Values, nil)
			} else {
				s.ListVo.Values = append(s.ListVo.Values, &auth.WAPSiteTypeModel{ID: m.ID, ClassName: m.ClassName})
			}
		}
	}
	event := func(stage string, args ...legacy.Text) {
		values := make([]legacy.Text, len(args))
		copy(values, args)
		f.f.events = append(f.f.events, bookLockRenderEvent{stage, values})
	}
	p := WAPBaseSiteModifyWMLInfoRenderSteps{
		WAPMobileAdminRenderSteps: f.pwSteps,
		UserText: func(receiver any, name string) (legacy.Text, error) {
			if receiver == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			value := v.SiteText[name]
			event("site-text", legacy.TextFromString(name), value)
			return value, nil
		},
		UserNumber: func(receiver any, name string) (int64, error) {
			if receiver == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			value := v.SiteNumber[name]
			event("site-number", legacy.TextFromString(name), legacy.TextFromString(strconv.FormatInt(value, 10)))
			return value, nil
		},
		SiteVIP: func(value legacy.Text) (legacy.Text, error) {
			event("vip", value)
			return bookReplyRenderConcat(legacy.TextFromString("VIP["), value, legacy.TextFromString("]")), nil
		},
		ListCount: func(list *auth.WAPSiteTypeList) (int, error) {
			n := len(list.Values)
			event("list-count", legacy.TextFromString(strconv.Itoa(n)))
			return n, nil
		},
		ListItem: func(list *auth.WAPSiteTypeList, index int) (*auth.WAPSiteTypeModel, error) {
			event("list-item", legacy.TextFromString(strconv.Itoa(index)))
			if index < 0 || index >= len(list.Values) {
				return nil, &WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}
			}
			return list.Values[index], nil
		},
		ListNumber: func(m *auth.WAPSiteTypeModel, name string) (int64, error) {
			event("type-number", legacy.TextFromString(name), legacy.TextFromString(strconv.FormatInt(m.ID, 10)))
			return m.ID, nil
		},
		ListText: func(m *auth.WAPSiteTypeModel, name string) (legacy.Text, error) {
			event("type-text", legacy.TextFromString(name), m.ClassName)
			return m.ClassName, nil
		},
	}
	return &basicSiteInfoRenderFixture{f: f, s: s, p: p}
}
func TestWAPBasicSiteInfoRenderOriginalCompleteTemplate(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_base_site_modify_wml_info_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "19F8C8ECBEAAAB9775C2033FD96ED1BEB53E951A2F08A11696F7AABF4A86F841" {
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
				Mixed      bool `json:"mixed_complete_template"`
				Unknown    int  `json:"unknown_calls"`
				Whitespace int  `json:"whitespace_expression_markers"`
				Handlers   int
				Before     legacy.Text `json:"before_utf16"`
				After      legacy.Text `json:"after_utf16"`
			}
		}
		Cases []basicSiteInfoRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	if m.Version != 1 || m.Cases != 22 || len(data.Cases) != 22 || m.Page != "basic-site-info" || m.Encoding != "UTF-8 BOM" || m.Template != "5AA38D03DB25EAF86271D982FC4F6215A9A17F76D8013AC4581C7FA5F6D738CB" || !m.Audit.Fragments || m.Audit.Contiguous || !m.Audit.Mixed || m.Audit.Unknown != 0 || m.Audit.Whitespace != 2 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("complete mixed template accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			f := newBasicSiteInfoRenderFixture(t, v)
			ended, err := RenderWAPBaseSiteModifyWMLInfo(f.s, f.p)
			gotException := ""
			if err != nil {
				if clr, ok := err.(interface{ CLRType() string }); ok {
					gotException = clr.CLRType()
				} else {
					t.Fatal(err)
				}
			}
			if ended != v.Ended || gotException != v.Exception {
				t.Fatal("render boundary differs", ended, err, v.Exception)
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
}
func basicSiteInfoPrepared(ver, info string) basicSiteInfoRenderCase {
	txt := legacy.TextFromString
	return basicSiteInfoRenderCase{profileRenderCase: profileRenderCase{Input: map[string]legacy.Text{"ver": txt(ver), "INFO": txt(info), "ERROR": txt(""), "siteid": txt("1000"), "sid": txt("SID"), "siteidlist": txt(""), "r": txt("R")}}, SiteText: map[string]legacy.Text{"siteVIP": txt("1")}, SiteNumber: map[string]int64{"isCheck": 1}, Types: []*basicSiteInfoRenderType{{ID: 7, ClassName: txt("original")}}}
}
func TestWAPBasicSiteInfoRenderRepeatedLiveModels(t *testing.T) {
	txt := legacy.TextFromString
	f := newBasicSiteInfoRenderFixture(t, basicSiteInfoPrepared("2", ""))
	get := f.p.ListNumber
	reads := 0
	f.p.ListNumber = func(m *auth.WAPSiteTypeModel, name string) (int64, error) {
		n, err := get(m, name)
		reads++
		if reads == 1 {
			f.s.ListVo = &auth.WAPSiteTypeList{Values: []*auth.WAPSiteTypeModel{{ID: 9, ClassName: txt("replacement")}}}
		}
		return n, err
	}
	vip := f.p.SiteVIP
	f.p.SiteVIP = func(value legacy.Text) (legacy.Text, error) {
		result, err := vip(value)
		f.s.Site = &struct{ Replacement bool }{true}
		return result, err
	}
	number := f.p.UserNumber
	f.p.UserNumber = func(owner any, name string) (int64, error) {
		if _, ok := owner.(*struct{ Replacement bool }); !ok {
			t.Fatal("isCheck did not re-read live Site after VIP")
		}
		return number(owner, name)
	}
	if _, err := RenderWAPBaseSiteModifyWMLInfo(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if reads != 2 || !strings.Contains(f.f.f.output.String(), "<option value=\"7\">9_replacement</option>") {
		t.Fatal("repeated list/model references were snapshotted", reads, f.f.f.output.String())
	}
}
func TestWAPBasicSiteInfoRenderHiddenFormsSkipDependencies(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, info := range []string{"OK", "NULL"} {
			f := newBasicSiteInfoRenderFixture(t, basicSiteInfoPrepared(ver, info))
			f.s.Site = nil
			f.s.ListVo = &auth.WAPSiteTypeList{Values: []*auth.WAPSiteTypeModel{nil}}
			f.p.UserText = nil
			f.p.UserNumber = nil
			f.p.SiteVIP = nil
			f.p.ListCount = nil
			f.p.ListItem = nil
			f.p.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("original template has no WEB"); return nil, nil }
			if _, err := RenderWAPBaseSiteModifyWMLInfo(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			output := f.f.f.output.String()
			if strings.Contains(output, "<form") || strings.Contains(output, "<postfield") || strings.Contains(output, "VIP[") {
				t.Fatal("hidden form consulted fields")
			}
		}
	}
}
func TestWAPBasicSiteInfoRenderPendingAndDefaultLists(t *testing.T) {
	if _, err := RenderWAPBaseSiteModifyWMLInfo(nil, WAPBaseSiteModifyWMLInfoRenderSteps{}); err == nil {
		t.Fatal("nil page accepted")
	}
	f := newBasicSiteInfoRenderFixture(t, basicSiteInfoPrepared("2", ""))
	f.p.SiteVIP = nil
	if _, err := RenderWAPBaseSiteModifyWMLInfo(f.s, f.p); !errors.Is(err, auth.ErrWAPBaseSiteModifyWMLInfoPending) {
		t.Fatal("missing callback was invented", err)
	}
	f = newBasicSiteInfoRenderFixture(t, basicSiteInfoPrepared("2", ""))
	f.p.ListCount = nil
	f.p.ListItem = nil
	f.p.ListNumber = nil
	f.p.ListText = nil
	if _, err := RenderWAPBaseSiteModifyWMLInfo(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.f.f.output.String(), "<option value=\"7\">7_original</option>") {
		t.Fatal("native prepared list defaults changed")
	}
}
