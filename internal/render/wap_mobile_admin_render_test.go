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

type mobileAdminRenderCase struct {
	Name, Mode, Exception string
	Input                 map[string]legacy.Text
	Role, Output          legacy.Text
	ClassAdmin            bool `json:"class_admin"`
	Rows                  []struct {
		ClassID int64       `json:"classid"`
		Name    legacy.Text `json:"classname"`
		Total   int64       `json:"total"`
	}
	Events []bookLockRenderEvent
	Ended  bool
}

type mobileAdminRenderFixture struct {
	f       *bookLockRenderFixture
	login   *auth.WAPLoginWapState
	list    *auth.WAPAdminWAPListState
	classes *auth.WAPAdminWAPClassListState
	lp      WAPLoginWapRenderSteps
	mp      WAPAdminWAPListRenderSteps
	cp      WAPAdminWAPClassListRenderSteps
}

func newMobileAdminRenderFixture(t *testing.T, v mobileAdminRenderCase) *mobileAdminRenderFixture {
	t.Helper()
	txt := legacy.TextFromString
	f := newBookLockRenderFixture("", "", "", "")
	s, i := f.s.WAPLoadBodyState, v.Input
	s.Ver, s.HTTPStart, s.SiteID, s.UserID, s.SID = i["ver"], i["http_start"], i["siteid"], i["userid"], i["sid"]
	u := auth.NewWAPUserModel()
	u.ManagerLevel = v.Role
	s.User = u
	list := auth.WAPClassListFromRows(nil)
	if v.Rows != nil {
		list = &auth.WAPClassList{Rows: []*auth.WAPClassModel{}}
		for _, row := range v.Rows {
			list.Rows = append(list.Rows, &auth.WAPClassModel{ClassID: row.ClassID, Name: row.Name, Total: row.Total})
		}
	}
	c := &mobileAdminRenderFixture{f: f,
		login:   &auth.WAPLoginWapState{WAPLoadBodyState: s, BackURL: i["backurl"]},
		list:    &auth.WAPAdminWAPListState{WAPLoadBodyState: s},
		classes: &auth.WAPAdminWAPClassListState{WAPLoadBodyState: s, GoPath: i["gopath"], GoPathName: i["gopathname"], ClassList: list},
	}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.events = append(f.events, bookLockRenderEvent{stage, args})
	}
	base := WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: f.p, VS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
		var w legacy.Text
		if wml != nil {
			w = txt("wml")
		}
		event("vs", w)
		return txt("VS"), nil
	}}
	base.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("original has no WEB call"); return nil, nil }
	base.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("original has no Convert call")
		return nil, nil
	}
	base.Clear = func() error { t.Fatal("original has no Clear call"); return nil }
	base.End = func() error { t.Fatal("original has no End call"); return nil }
	c.lp = base
	c.mp = WAPAdminWAPListRenderSteps{WAPMobileAdminRenderSteps: base,
		UserText: func(model any, name string) (legacy.Text, error) {
			m, ok := model.(*auth.WAPUserModel)
			if !ok || m == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			if name != "managerlvl" {
				t.Fatal("unexpected user getter", name)
			}
			event("user-text", txt(name), m.ManagerLevel)
			return m.ManagerLevel, nil
		},
		IsClassAdmin: func(site, user legacy.Text) (bool, error) {
			event("class-admin", site, user)
			return v.ClassAdmin, nil
		},
	}
	c.cp = WAPAdminWAPClassListRenderSteps{WAPMobileAdminRenderSteps: base,
		Classes: func() (*auth.WAPClassList, error) {
			var size legacy.Text
			if c.classes.ClassList != nil {
				size = txt(strconv.Itoa(len(c.classes.ClassList.Rows)))
			}
			event("class-list", size)
			return c.classes.ClassList, nil
		},
		ClassText: func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			if model == nil {
				return nil, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			if name != "classname" {
				t.Fatal("unexpected class text getter", name)
			}
			event("class-text", txt(name), model.Name)
			return model.Name, nil
		},
		ClassNumber: func(model *auth.WAPClassModel, name string) (int64, error) {
			if model == nil {
				return 0, &WAPPersonalRenderError{"System.NullReferenceException"}
			}
			value := model.ClassID
			if name == "total" {
				value = model.Total
			} else if name != "classid" {
				t.Fatal("unexpected class number getter", name)
			}
			event("class-number", txt(name), txt(strconv.FormatInt(value, 10)))
			return value, nil
		},
	}
	return c
}

func TestWAPMobileAdminRenderOriginalFragments(t *testing.T) {
	pages := []struct{ kind, file, hash, template string }{
		{"login", "csharp_wap_login_wap_render.json", "8C476E7C028026A8DDE7433A76B677CC9F4C1B4A3AB106ADEAACDC2250DA4859", "E8A97D253FBF4B67C5AE7DBD66D27BE904C6383361FC505FA2BFC9A26E4AADA1"},
		{"list", "csharp_wap_admin_wap_list_render.json", "BEA8E79DE203CE6E0BDEC8CA16C4A80162342FA6A4AC8908DBDC89A42A9A0297", "9AEF61B1414C5BD609983D9CBC5B093E85E103C916840E705B42C404C9BDE3D2"},
		{"classes", "csharp_wap_admin_wap_class_list_render.json", "4158D6D02A862138913996690F28EFAC4C8FA1CB5D6A497425B0E5CCAC331D29", "A96750950A13F42048FD4EADE790CA8AC2B541C95E14919738F05E37914EEF01"},
	}
	for _, page := range pages {
		t.Run(page.kind, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/" + page.file)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%X", sha256.Sum256(raw)) != page.hash {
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
				Cases []mobileAdminRenderCase
			}
			if err = json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			encoding := "UTF-8 BOM"
			if page.kind == "login" {
				encoding = "CP936"
			}
			m := data.Manifest
			if m.Version != 1 || m.Cases != 6 || len(data.Cases) != 6 || m.Page != page.kind || m.Encoding != encoding || m.Template != page.template || !m.Audit.Fragments || m.Audit.Contiguous != (page.kind == "classes") || m.Audit.Unknown != 0 || m.Audit.Handlers != 0 || len(m.Audit.Before) != 0 || !slices.Equal(m.Audit.After, legacy.TextFromString("\r\n")) {
				t.Fatal("original fragment/literal accounting changed")
			}
			for _, v := range data.Cases {
				t.Run(v.Name, func(t *testing.T) {
					f := newMobileAdminRenderFixture(t, v)
					var ended bool
					var err error
					switch page.kind {
					case "login":
						ended, err = RenderWAPLoginWap(f.login, f.lp)
					case "list":
						ended, err = RenderWAPAdminWAPList(f.list, f.mp)
					case "classes":
						ended, err = RenderWAPAdminWAPClassList(f.classes, f.cp)
					}
					if ended != v.Ended || err != nil || v.Exception != "" {
						t.Fatal("normal render boundary differs", ended, err)
					}
					if !slices.Equal(f.f.output, v.Output) {
						for i := 0; i < len(f.f.output) && i < len(v.Output); i++ {
							if f.f.output[i] != v.Output[i] {
								t.Fatalf("first UTF-16 output difference %d: got=%04x want=%04x", i, f.f.output[i], v.Output[i])
							}
						}
						t.Fatal("UTF-16 output length differs", len(f.f.output), len(v.Output))
					}
					if !reflect.DeepEqual(f.f.events, v.Events) {
						for i := 0; i < len(f.f.events) && i < len(v.Events); i++ {
							if !reflect.DeepEqual(f.f.events[i], v.Events[i]) {
								t.Fatalf("first event difference %d: got=%+v want=%+v", i, f.f.events[i], v.Events[i])
							}
						}
						t.Fatal("event count differs", len(f.f.events), len(v.Events))
					}
				})
			}
		})
	}
}

func mobileAdminBoundaryCase() mobileAdminRenderCase {
	txt := legacy.TextFromString
	return mobileAdminRenderCase{Input: map[string]legacy.Text{"ver": txt("2"), "http_start": txt("/saved/"), "siteid": txt("1000"), "userid": txt("1001"), "sid": txt("SID-old"), "backurl": txt("myfile.aspx?siteid=1000"), "gopath": txt("bbs/index.aspx"), "gopathname": txt("Forum")}, Role: txt("03")}
}

func TestWAPMobileAdminRenderClassURLSavedBeforeTop(t *testing.T) {
	f := newMobileAdminRenderFixture(t, mobileAdminBoundaryCase())
	txt := legacy.TextFromString
	f.cp.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
		f.classes.HTTPStart, f.classes.SiteID, f.classes.SID = txt("/live/"), txt("2000"), txt("SID-new")
		f.classes.GoPath, f.classes.GoPathName = txt("other/index.aspx"), txt("Changed")
		return txt("TOP"), nil
	}
	if _, err := RenderWAPAdminWAPClassList(f.classes, f.cp); err != nil {
		t.Fatal(err)
	}
	output := f.f.output.String()
	if !strings.Contains(output, "/saved/bbs/index.aspx?action=wapAdmin&amp;sid=SID-old&amp;siteid=1000&amp;classid=0") || !strings.Contains(output, "\u6240\u6709Changed\u680f\u76ee") || !strings.Contains(output, "/live/admin/admin_waplist.aspx?siteid=2000&amp;userid=1001&amp;sid=SID-new") {
		t.Fatal("saved class URL or live footer changed", output)
	}
}

func TestWAPMobileAdminRenderClassItemReread(t *testing.T) {
	f := newMobileAdminRenderFixture(t, mobileAdminBoundaryCase())
	txt := legacy.TextFromString
	a := &auth.WAPClassModel{ClassID: 42, Name: txt("first"), Total: 1}
	b := &auth.WAPClassModel{ClassID: 9, Name: txt("replacement"), Total: 7}
	f.classes.ClassList = &auth.WAPClassList{Rows: []*auth.WAPClassModel{a}}
	reads := 0
	readNumber := f.cp.ClassNumber
	f.cp.ClassNumber = func(model *auth.WAPClassModel, name string) (int64, error) {
		value, err := readNumber(model, name)
		reads++
		if reads == 1 {
			f.classes.ClassList.Rows[0] = b
		}
		return value, err
	}
	if _, err := RenderWAPAdminWAPClassList(f.classes, f.cp); err != nil {
		t.Fatal(err)
	}
	output := f.f.output.String()
	if !strings.Contains(output, "42_<a href=\"/saved/bbs/index.aspx?action=wapAdmin&amp;sid=SID-old&amp;siteid=1000&amp;classid=9\">replacement(7\u6761)") || reads != 3 {
		t.Fatal("original four item reads were snapshotted", output, reads)
	}
	listReads := 0
	for _, event := range f.f.events {
		if event.Stage == "class-list" {
			listReads++
		}
	}
	if listReads != 8 {
		t.Fatal("guard null/Count or four item list accesses changed", listReads)
	}
}

func TestWAPMobileAdminRenderEditorShortCircuitAndResponse(t *testing.T) {
	f := newMobileAdminRenderFixture(t, mobileAdminBoundaryCase())
	f.mp.IsClassAdmin = nil
	if _, err := RenderWAPAdminWAPList(f.list, f.mp); err != nil {
		t.Fatal("03 must not require ClassAdmin", err)
	}
	for _, event := range f.f.events {
		if event.Stage == "class-admin" {
			t.Fatal("editor did not short circuit")
		}
	}
	f = newMobileAdminRenderFixture(t, mobileAdminBoundaryCase())
	errStop := errors.New("response receiver boundary")
	f.lp.Response = func() (func(legacy.Text) error, error) { return nil, errStop }
	f.lp.GetLang = func(legacy.Text) (legacy.Text, error) { t.Fatal("argument executed before receiver"); return nil, nil }
	if _, err := RenderWAPLoginWap(f.login, f.lp); !errors.Is(err, errStop) || len(f.f.events) != 0 {
		t.Fatal("receiver-before-argument changed", err, f.f.events)
	}
}
