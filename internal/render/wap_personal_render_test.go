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
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type personalRenderCase struct {
	Name, Mode, Exception, RMB string
	Input                      map[string]legacy.Text
	Role, Web, Output          legacy.Text
	StrHTML                    legacy.Text `json:"str_html"`
	ClassAdmin                 bool        `json:"class_admin"`
	Events                     []bookLockRenderEvent
	Ended                      bool
}

type personalRenderFixture struct {
	f      *bookLockRenderFixture
	myfile *auth.WAPMyFileState
	logout *auth.WAPLogoutState
	mp     WAPMyFileRenderSteps
	lp     WAPLogoutRenderSteps
}

func personalRenderOrdinalIndex(source, find legacy.Text) (int, error) {
	for i := 0; i+len(find) <= len(source); i++ {
		if slices.Equal(source[i:i+len(find)], find) {
			return i, nil
		}
	}
	return -1, nil
}

func newPersonalRenderFixture(t *testing.T, v personalRenderCase) *personalRenderFixture {
	t.Helper()
	txt, cat := legacy.TextFromString, bookReplyRenderConcat
	f := newBookLockRenderFixture("", "", "", "")
	s, i := f.s.WAPLoadBodyState, v.Input
	s.Ver, s.HTTPStart, s.SiteID, s.ClassID = i["ver"], i["http_start"], i["siteid"], i["classid"]
	s.UserID, s.SID, s.Lang = i["userid"], i["sid"], i["lang"]
	s.User, s.Site = nil, nil
	model := func() *auth.WAPUserModel {
		m := auth.NewWAPUserModel()
		m.Nickname, m.Username, m.IDName, m.ManagerLevel = append(txt("nick<&"), 0xdc00, '>'), txt("username<&>"), txt("VIP<&>"), v.Role
		m.MoneyName, m.SiteMoneyName, m.LvlTimeImg, m.LvlNumer = txt("medal.gif|XinZhang/x.gif"), txt("money|\u91d1\u5e01|coin"), txt("0_day.gif"), txt("0_title_level")
		m.UserID, m.SiteID, m.Money, m.MyBankMoney, m.Expr, m.LoginTimes = 1001, 1000, 123, 456, 789, 90000
		rmb := v.RMB
		if rmb == "" {
			rmb = "12.345"
		}
		var err error
		m.RMB, err = legacy.ParseDecimal(rmb)
		if err != nil {
			t.Fatal(err)
		}
		m.EndTime = time.Date(2026, 11, 3, 12, 0, 0, 0, legacy.Shanghai())
		return m
	}
	if !strings.HasPrefix(v.Mode, "null-user") {
		s.User = model()
	}
	if v.Mode != "null-site-marker" {
		s.Site = model()
	}
	c := &personalRenderFixture{f: f,
		myfile: &auth.WAPMyFileState{WAPLoadBodyState: s, StrHTML: i["strHtml"], MessageCount: i["messagecount"], MessageAll: i["messageAll"], GoodFriend: i["goodfriend"], Type: i["type"]},
		logout: &auth.WAPLogoutState{WAPLoadBodyState: s},
	}
	event := func(stage string, values ...legacy.Text) {
		args := make([]legacy.Text, len(values))
		copy(args, values)
		f.events = append(f.events, bookLockRenderEvent{stage, args})
	}
	num := func(v int64) legacy.Text { return txt(strconv.FormatInt(v, 10)) }
	label := func(model any) (string, *auth.WAPUserModel, error) {
		m, ok := model.(*auth.WAPUserModel)
		if !ok || m == nil {
			return "", nil, &WAPPersonalRenderError{"System.NullReferenceException"}
		}
		name := "user"
		if model == s.Site {
			name = "site"
		}
		return name, m, nil
	}
	c.mp = WAPMyFileRenderSteps{WAPBookLockRenderSteps: f.p, IndexOf: personalRenderOrdinalIndex}
	c.mp.WEB = func(v legacy.Text) (legacy.Text, error) { event("web-list", v); return c.f.web, nil }
	c.mp.UserText = func(model any, property string) (legacy.Text, error) {
		name, m, err := label(model)
		if err != nil {
			return nil, err
		}
		var value legacy.Text
		if property == "nickname" {
			value = m.Nickname
		} else {
			v, err := m.Get(property)
			if err != nil {
				return nil, err
			}
			value = v.(legacy.Text)
		}
		event("model-text", txt(name), txt(property), value)
		return value, nil
	}
	c.mp.UserNumber = func(model any, property string) (int64, error) {
		name, m, err := label(model)
		if err != nil {
			return 0, err
		}
		v, err := m.Get(property)
		if err != nil {
			return 0, err
		}
		value := v.(int64)
		event("model-number", txt(name), txt(property), num(value))
		return value, nil
	}
	c.mp.UserDate = func(model any, property string) (legacy.CLRDateTimeValue, error) {
		name, _, err := label(model)
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		date, err := legacy.ParseCLRVisitGeneralDateZhCN(txt("2026/11/3 12:00:00"))
		if err != nil {
			return date, err
		}
		event("model-date", txt(name), txt(property), num(date.Ticks))
		return date, nil
	}
	c.mp.UserDecimal = func(model any, property string) (legacy.Decimal, error) {
		name, m, err := label(model)
		if err != nil {
			return legacy.Decimal{}, err
		}
		event("model-decimal", txt(name), txt(property), txt(m.RMB.String()))
		return m.RMB, nil
	}
	c.mp.DecimalText = func(v legacy.Decimal, format legacy.Text) (legacy.Text, error) {
		if format.String() != "f2" {
			t.Fatal("original decimal format changed", format)
		}
		return legacy.FormatCLRDecimalFixed2ZhCN(v)
	}
	helper := func(name string, values ...legacy.Text) legacy.Text {
		event("helper:"+name, values...)
		return cat(txt("H[" + name + "]"))
	}
	c.mp.OLTimePic = func(http, level legacy.Text, times int64) (legacy.Text, error) {
		return helper("GetOLtimePic", http, level, num(times)), nil
	}
	c.mp.SiteMoneyName = func(name, lang legacy.Text) (legacy.Text, error) { return helper("GetSiteMoneyName", name, lang), nil }
	c.mp.Level = func(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
		return helper("GetLevl", level, num(expr), num(money), typ), nil
	}
	c.mp.Handle = func(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
		return helper("GetHandle", level, num(expr), num(money), typ), nil
	}
	c.mp.MyID = func(id, lang legacy.Text) (legacy.Text, error) { return helper("GetMyID", id, lang), nil }
	c.mp.Medal = func(names, http legacy.Text) (legacy.Text, error) { return helper("GetMedal", names, http), nil }
	c.mp.IDName = func(site, user, role, lang legacy.Text) (legacy.Text, error) {
		return helper("GetIDName", site, user, role, lang), nil
	}
	c.mp.IDEndTime = func(site, user int64, end legacy.CLRDateTimeValue, lang legacy.Text) (legacy.Text, error) {
		return helper("showIDEndTime", num(site), num(user), num(end.Ticks), lang), nil
	}
	c.mp.IsClassAdmin = func(site, user legacy.Text) (bool, error) { event("class-admin", site, user); return v.ClassAdmin, nil }
	c.lp = f.p
	c.lp.WEB = func(v legacy.Text) (legacy.Text, error) { event("web-view", v); return c.f.web, nil }
	c.f.web = v.Web
	return c
}

func standardPersonalRenderCase(ver, layout, web string) personalRenderCase {
	t := legacy.TextFromString
	return personalRenderCase{Mode: "normal", Role: t("02"), Web: t(web), RMB: "12.345", Input: map[string]legacy.Text{
		"ver": t(ver), "http_start": t("/root/"), "siteid": t("1000"), "classid": t("42"), "userid": t("1001"), "sid": append(t("SID<&"), 0xd800, '>'), "lang": t("0"), "type": t("0"), "strHtml": t(layout), "messagecount": t("3"), "messageAll": t("7"), "goodfriend": t("2"),
	}}
}

func (c *personalRenderFixture) render(kind string) (bool, error) {
	if kind == "myfile" {
		return RenderWAPMyFile(c.myfile, c.mp)
	}
	return RenderWAPLogout(c.logout, c.lp)
}

func checkPersonalOriginalRender(t *testing.T, kind, hash, template, encoding string, count int, after string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_" + kind + "_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("pinned personal receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page, Encoding string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Verbatim bool `json:"verbatim_inline"`
				Unknown  int  `json:"unknown_calls"`
				Handlers int
				Before   legacy.Text `json:"before_utf16"`
				After    legacy.Text `json:"after_utf16"`
			}
		}
		Cases []personalRenderCase
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != count || len(data.Cases) != count || data.Manifest.Page != kind || data.Manifest.Encoding != encoding || data.Manifest.Template != template || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || len(data.Manifest.Audit.Before) != 0 || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString(after)) {
		t.Fatal("whole inline/encoding/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newPersonalRenderFixture(t, v)
			ended, err := c.render(kind)
			clr := ""
			if err != nil {
				if typed, ok := err.(interface{ CLRType() string }); ok {
					clr = typed.CLRType()
				} else {
					t.Fatal(err)
				}
			}
			if ended != v.Ended || clr != v.Exception {
				t.Fatal("original completion/exception differs", ended, clr, v.Ended, v.Exception)
			}
			if kind == "myfile" && !reflect.DeepEqual(c.myfile.StrHTML, v.StrHTML) {
				t.Fatal("original field replacement state differs")
			}
			if !reflect.DeepEqual(c.f.output, v.Output) {
				for i := 0; i < len(c.f.output) && i < len(v.Output); i++ {
					if c.f.output[i] != v.Output[i] {
						t.Fatalf("first original output difference %d got=%04X want=%04X", i, c.f.output[i], v.Output[i])
					}
				}
				t.Fatalf("output length got=%d want=%d", len(c.f.output), len(v.Output))
			}
			if !reflect.DeepEqual(c.f.events, v.Events) {
				for i := 0; i < len(c.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(c.f.events[i], v.Events[i]) {
						t.Fatalf("first original event difference %d got=%v want=%v", i, c.f.events[i], v.Events[i])
					}
				}
				t.Fatalf("event count got=%d want=%d", len(c.f.events), len(v.Events))
			}
		})
	}
}

func TestWAPMyFileRenderOriginalFullInline(t *testing.T) {
	checkPersonalOriginalRender(t, "myfile", "7675A16D8CBAAC7990EF467518FC5C0EA4A4503C6A5A3B63E6F7D8B7D63B4489", "3D9BEE4636B09A59B3FF59640CD7BDA700F9603A29BCABC59385D4EDBEC0FCB2", "CP936", 64, "\r\n")
}

func TestWAPLogoutRenderOriginalFullInline(t *testing.T) {
	checkPersonalOriginalRender(t, "logout", "D2CCD19ECB04485756800E54D8FECEABA9F2F4D92B279EDD8ED07E0D6F0ACCD9", "D5C0138A587DC3F039F24D6E8D27FE975D8118B63FD083F46492E1828F2C82E5", "UTF-8 BOM", 12, "")
}

func TestWAPMyFileRenderMarkerLazinessAndDefaultAdminLinks(t *testing.T) {
	c := newPersonalRenderFixture(t, standardPersonalRenderCase("2", "manual<&>", ""))
	c.myfile.Site = nil
	c.myfile.User = &auth.WAPUserModel{ManagerLevel: legacy.TextFromString("03")}
	c.mp.UserText, c.mp.UserNumber = nil, nil
	c.mp.UserDate = func(any, string) (legacy.CLRDateTimeValue, error) {
		t.Fatal("no body marker must not read date")
		return legacy.CLRDateTimeValue{}, nil
	}
	c.mp.UserDecimal = func(any, string) (legacy.Decimal, error) {
		t.Fatal("no body marker must not read RMB")
		return legacy.Decimal{}, nil
	}
	if ended, err := c.render("myfile"); ended || err != nil {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if !strings.Contains(out, "C[manual<&>]") || !strings.Contains(out, "admin/loginwap.aspx?siteid=1000") || !strings.Contains(out, "admin/admin_waplist.aspx?siteid=1000") || strings.Contains(out, "\u6b22\u8fce\u60a8") || !strings.Contains(out, "wapstyle/lang.html?") || !strings.Contains(out, "backurl=myfile.aspx%3fsiteid%3d1000%26amp%3bclassid%3d42") || !strings.HasSuffix(out, "DOWN\r\n") {
		t.Fatal("manual layout/admin/style query/literal behavior changed")
	}
	c = newPersonalRenderFixture(t, standardPersonalRenderCase("2", "manual", "no-slot"))
	c.myfile.User, c.myfile.Site = nil, nil
	c.mp.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) {
		t.Fatal("custom End must skip default admin menu")
		return false, nil
	}
	if ended, err := c.render("myfile"); !ended || err != nil || c.f.output.String() != "C[no-slot]" {
		t.Fatal("custom marker-free layout reached unrelated user/site/admin dependencies", ended, err)
	}
}

func TestWAPMyFileRenderReplaceBeforeConvertAndSavedWrappers(t *testing.T) {
	c := newPersonalRenderFixture(t, standardPersonalRenderCase("1", "[myfile]", "[view]/[view]"))
	old := c.mp.WEB
	c.mp.WEB = func(v legacy.Text) (legacy.Text, error) {
		c.myfile.Ver = legacy.TextFromString("2")
		return old(v)
	}
	c.mp.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if strings.Contains(v.String(), "[view]") || strings.Count(v.String(), "\u6b22\u8fce\u60a8") != 2 || strings.Contains(v.String(), "<div class=\"welcome\">") || strings.Contains(v.String(), "<p>") {
			t.Fatal("MyFile must replace WEB first and keep pre-WEB wrapper variables")
		}
		return bookReplyRenderConcat(legacy.Text{0xd800}, v, legacy.Text{0xdc00}), nil
	}
	if ended, err := c.render("myfile"); !ended || err != nil {
		t.Fatal(ended, err)
	}
	if c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Contains(c.f.output.String(), "DOWN") || strings.Contains(c.f.output.String(), "response-prefix") {
		t.Fatal("custom Clear/rawUTF16/End boundary changed")
	}
}

func TestWAPMyFileRenderLiveModelAndDefaultHelperLeaves(t *testing.T) {
	c := newPersonalRenderFixture(t, standardPersonalRenderCase("2", "[myfile]", ""))
	c.mp.UserText, c.mp.UserNumber, c.mp.UserDecimal = nil, nil, nil
	c.mp.OLTimePic, c.mp.SiteMoneyName, c.mp.Level, c.mp.Handle, c.mp.MyID, c.mp.Medal = nil, nil, nil, nil, nil, nil
	if _, err := c.render("myfile"); err != nil {
		t.Fatal(err)
	}
	out := c.f.output.String()
	if !strings.Contains(out, "nick<\uff06") || !strings.Contains(out, "bbs/medal/day.gif") || !strings.Contains(out, "\u6211\u7684\u7b49\u7ea7:level") || !strings.Contains(out, "\u6211\u7684\u5934\u8854:title") || !strings.Contains(out, "VIP<&>") || !strings.Contains(out, "bbs/medal/medal.gif") || !strings.Contains(out, "XinZhang/x.gif") || !strings.Contains(out, "\u6211\u7684RMB:\uffe512.35") || !strings.Contains(out, "&amp;&amp;sid=") {
		t.Fatal("existing leaf/raw link/native nickname semantics changed")
	}
	c = newPersonalRenderFixture(t, standardPersonalRenderCase("2", "[myfile]", ""))
	old := c.mp.UserText
	c.mp.UserText = func(model any, property string) (legacy.Text, error) {
		if property == "nickname" {
			c.myfile.SID = legacy.TextFromString("LIVE<&>")
		}
		return old(model, property)
	}
	if _, err := c.render("myfile"); err != nil || !strings.Contains(c.f.output.String(), "&amp;sid=LIVE<&>") {
		t.Fatal("body/query fields were snapshotted before live getter", err)
	}
}

func TestWAPLogoutRenderFormAndConvertBeforeReplace(t *testing.T) {
	for _, ver := range []string{"1", "2", "0"} {
		c := newPersonalRenderFixture(t, standardPersonalRenderCase(ver, "", ""))
		c.logout.User, c.logout.Site, c.logout.Class, c.logout.IsGO = nil, nil, nil, legacy.TextFromString("must not affect confirmation")
		if ended, err := c.render("logout"); ended || err != nil {
			t.Fatal(ver, ended, err)
		}
		out := c.f.output.String()
		if strings.Contains(out, "must not affect confirmation") || !strings.HasSuffix(out, "DOWN") {
			t.Fatal("confirmation reused Page_Load operation or invented trailing literal")
		}
		if ver == "1" {
			if !strings.Contains(out, "<go href=\"/root/waplogout.aspx\" method=\"post\">") || !strings.Contains(out, "name=\"isGO\" value=\"OK\"") || strings.Count(out, "<postfield") != 3 || strings.Contains(out, "accept-charset") || !strings.Contains(out, "wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=") {
				t.Fatal("original WML fields/form/home link changed")
			}
		} else if !strings.Contains(out, "waplogout.aspx?siteid=1000&amp;isGO=OK&amp;sid=") || strings.Contains(out, "wapindex.aspx") || strings.Contains(out, "<postfield") {
			t.Fatal("HTML confirmation GET differs from WML")
		}
	}
	c := newPersonalRenderFixture(t, standardPersonalRenderCase("2", "", "no-slot"))
	c.lp.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v.String() != "no-slot" {
			t.Fatal("Logout inserted body before ToWML")
		}
		return bookReplyRenderConcat(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]"), legacy.Text{0xdc00}), nil
	}
	if ended, err := c.render("logout"); !ended || err != nil || strings.Count(c.f.output.String(), "<div class=\"title\">") != 2 || c.f.output[0] != 0xd800 || c.f.output[len(c.f.output)-1] != 0xdc00 || strings.Contains(c.f.output.String(), "DOWN") {
		t.Fatal("Logout Convert->raw Replace/Clear/End changed", ended, err)
	}
}

func TestWAPMyFileRenderMissingReachedDependenciesAndSavedResponse(t *testing.T) {
	for _, missing := range []string{"web", "index", "date", "decimal", "identity", "class-admin", "down"} {
		c := newPersonalRenderFixture(t, standardPersonalRenderCase("2", "[myfile]", ""))
		switch missing {
		case "web":
			c.mp.WEB = nil
		case "index":
			c.mp.IndexOf = nil
		case "date":
			c.mp.UserDate = nil
		case "decimal":
			c.mp.DecimalText = nil
		case "identity":
			c.mp.IDName = nil
		case "class-admin":
			c.mp.IsClassAdmin = nil
		case "down":
			c.mp.Down = nil
		}
		if _, err := c.render("myfile"); !errors.Is(err, auth.ErrWAPMyFilePending) {
			t.Fatal("missing reached dependency fabricated output", missing, err)
		}
	}
	c := newPersonalRenderFixture(t, standardPersonalRenderCase("2", "manual", ""))
	writer := 1
	var writers []int
	c.mp.Response = func() (func(legacy.Text) error, error) {
		saved := writer
		return func(v legacy.Text) error {
			writers = append(writers, saved)
			c.f.output = append(c.f.output, v...)
			return nil
		}, nil
	}
	old := c.mp.Top
	c.mp.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { writer = 2; return old(v, w) }
	if _, err := c.render("myfile"); err != nil || len(writers) < 2 || writers[0] != 1 || writers[1] != 2 {
		t.Fatal("Response was selected after Top argument", writers, err)
	}
}
