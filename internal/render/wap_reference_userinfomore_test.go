package render

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type userInfoMoreRenderModel struct {
	name   string
	text   map[string]legacy.Text
	number map[string]int64
	date   map[string]legacy.CLRDateTimeValue
}

type userInfoMoreRenderFixture struct {
	t                    *testing.T
	s                    *auth.WAPReferenceUserInfoMoreState
	p                    WAPReferenceUserInfoMoreRenderSteps
	target, site, viewer *userInfoMoreRenderModel
	output               legacy.Text
	calls                []string
	rights               legacy.Text
	manager              bool
	days                 []int64
	daysCalls            int
	qq                   legacy.Text
}

func newUserInfoMoreRenderFixture(t *testing.T, ver string) *userInfoMoreRenderFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &userInfoMoreRenderFixture{t: t, rights: x("4"), days: []int64{1}}
	f.target = &userInfoMoreRenderModel{
		name: "target",
		text: map[string]legacy.Text{
			"remark": x("remark"), "headimg": x("head"), "idname": x("identity"),
			"moneyname": x("medals"), "city": x("city&"), "isonline": x("1"),
			"aihao": x("ski_876543"), "shenggao": x("height"), "tizhong": x("weight"),
			"xingzuo": x("star"), "fenfuo": x("marriage"), "zhiye": x("job"),
			"mobile": x("15566677788"), "email": x("a@b"),
		},
		number: map[string]int64{"userid": 7, "LoginTimes": 12, "expr": 15, "money": 99, "sex": 2, "LockUser": 0},
		date:   map[string]legacy.CLRDateTimeValue{"RegTime": {Ticks: 100}, "LastLoginTime": {Ticks: 200}},
	}
	f.site = &userInfoMoreRenderModel{
		name:   "site",
		text:   map[string]legacy.Text{"Version": x("version"), "lvlTimeImg": x("time-icons"), "lvlNumer": x("levels"), "sitemoneyname": x("coins")},
		number: map[string]int64{"siteid": 901},
	}
	f.viewer = &userInfoMoreRenderModel{
		name: "viewer", number: map[string]int64{"SessionTimeout": 3, "userid": 42},
		date: map[string]legacy.CLRDateTimeValue{"endTime": {Ticks: 300}},
	}
	f.s = &auth.WAPReferenceUserInfoMoreState{
		WAPLoadBodyState: &auth.WAPLoadBodyState{
			SIDReadState: &auth.SIDReadState{Ver: x(ver), Lang: x("cn"), SiteID: x("1000"), UserID: x("42"), MyUA: x("RAW_UA")},
			HTTPStart:    x("/x/"), SID: x("SID"), Site: f.site, User: f.viewer, WML: &auth.WAPWMLContext{},
		},
		ToUserID: x("7"), BackURL: x("back?x=1"), IDType: x("RAW_IDTYPE"), MyMobile: x("DERIVED_MOBILE"), Type: x("rank-type"), Target: f.target,
	}
	check := func(name string, got, want any) error {
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("%s args: got %v want %v", name, got, want)
		}
		return nil
	}
	pair := func(name, result, wantA, wantB string) func(legacy.Text, legacy.Text) (legacy.Text, error) {
		return func(a, b legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, name)
			return x(result), check(name, []string{a.String(), b.String()}, []string{wantA, wantB})
		}
	}
	f.p = WAPReferenceUserInfoMoreRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			GetLang: func(value legacy.Text) (legacy.Text, error) {
				f.calls = append(f.calls, "lang:"+value.String())
				return x(strings.Split(value.String(), "|")[0]), nil
			},
			Top: func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.calls = append(f.calls, "top")
				if wml != f.s.WML {
					return nil, errors.New("top WML identity")
				}
				return x("<TOP>"), check("top", title.String(), "\u4e2a\u4eba\u8d44\u6599")
			},
			Down: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.calls = append(f.calls, "down")
				if wml != f.s.WML {
					return nil, errors.New("down WML identity")
				}
				return x("<DOWN>"), nil
			},
			Convert: func(value legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				f.calls = append(f.calls, "convert")
				if wml != f.s.WML {
					return nil, errors.New("convert WML identity")
				}
				return x("CONVERT[" + value.String() + "]"), nil
			},
			Response: func() (func(legacy.Text) error, error) {
				f.calls = append(f.calls, "response")
				return func(value legacy.Text) error {
					f.output = append(f.output, value...)
					return nil
				}, nil
			},
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			m, ok := model.(*userInfoMoreRenderModel)
			if !ok || m == nil {
				return nil, errors.New("fixture text model")
			}
			f.calls = append(f.calls, "text:"+m.name+":"+name)
			value, ok := m.text[name]
			if !ok {
				return nil, fmt.Errorf("unexpected text %s.%s", m.name, name)
			}
			return slices.Clone(value), nil
		},
		UserNumber: func(model any, name string) (int64, error) {
			m, ok := model.(*userInfoMoreRenderModel)
			if !ok || m == nil {
				return 0, errors.New("fixture number model")
			}
			f.calls = append(f.calls, "number:"+m.name+":"+name)
			value, ok := m.number[name]
			if !ok {
				return 0, fmt.Errorf("unexpected number %s.%s", m.name, name)
			}
			return value, nil
		},
		UserDate: func(model any, name string) (legacy.CLRDateTimeValue, error) {
			m, ok := model.(*userInfoMoreRenderModel)
			if !ok || m == nil {
				return legacy.CLRDateTimeValue{}, errors.New("fixture date model")
			}
			f.calls = append(f.calls, "date:"+m.name+":"+name)
			value, ok := m.date[name]
			if !ok {
				return value, fmt.Errorf("unexpected date %s.%s", m.name, name)
			}
			return value, nil
		},
		SetUserText: func(model any, name string, value legacy.Text) error {
			if model != f.target || name != "aihao" {
				return errors.New("setter identity/property")
			}
			f.calls = append(f.calls, "set:target:aihao")
			f.target.text[name] = slices.Clone(value)
			return nil
		},
		DisplayNickname: func() (legacy.Text, error) { f.calls = append(f.calls, "nickname"); return x("NICK"), nil },
		MoneyText: func() (legacy.Text, error) {
			f.calls = append(f.calls, "money")
			if f.s.CanViewSensitiveInfo {
				return x("99"), nil
			}
			return x("M_HIDDEN"), nil
		},
		AgeText: func() (legacy.Text, error) {
			f.calls = append(f.calls, "age")
			if f.s.CanViewSensitiveInfo {
				return x("18"), nil
			}
			return x("A_HIDDEN"), nil
		},
		HTMLText: func(value legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "html:"+value.String())
			return x("H[" + value.String() + "]"), nil
		},
		QQText: func(value legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "qq")
			f.qq = slices.Clone(value)
			return x("QMASK[" + value.String() + "]"), nil
		},
		MobileText: func(value legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "mobile")
			return x("MMASK[" + value.String() + "]"), nil
		},
		EmailText: func(value legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "email")
			return x("EMASK[" + value.String() + "]"), nil
		},
		HeadImage:     pair("head", "<HEAD>", "/x/", "head"),
		MyID:          pair("identity", "IDENTITY", "identity", "cn"),
		Medal:         pair("medal", "<MEDAL>", "medals", "/x/"),
		SiteMoneyName: pair("coin-name", "COINS", "coins", "cn"),
		OLTimePic: func(start, images legacy.Text, times int64) (legacy.Text, error) {
			f.calls = append(f.calls, "time-pic")
			return x("<TIMEPIC>"), check("time-pic", []any{start.String(), images.String(), times}, []any{"/x/", "time-icons", int64(12)})
		},
		Level: func(levels legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "level")
			return x("LEVEL"), check("level", []any{levels.String(), expr, money, typ.String()}, []any{"levels", int64(15), int64(99), "rank-type"})
		},
		Handle: func(levels legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "handle")
			return x("HANDLE"), check("handle", []any{levels.String(), expr, money, typ.String()}, []any{"levels", int64(15), int64(99), "rank-type"})
		},
		SiteDefault: func(version legacy.Text, index int32) (legacy.Text, error) {
			f.calls = append(f.calls, "site-default")
			return slices.Clone(f.rights), check("site-default", []any{version.String(), index}, []any{"version", int32(35)})
		},
		IsCheckManager: func(levels, empty legacy.Text) (bool, error) {
			f.calls = append(f.calls, "manager")
			return f.manager, check("manager", []string{levels.String(), empty.String()}, []string{"|00|01|", ""})
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			f.calls = append(f.calls, "index:"+value.String())
			return strings.Index(source.String(), value.String()), nil
		},
		Online: func(start, flag, sex legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "online")
			return x("ONLINE"), check("online", []string{start.String(), flag.String(), sex.String()}, []string{"/x/", "1", strconv.FormatInt(f.target.number["sex"], 10)})
		},
		DurationText: func(times int64, lang legacy.Text, kind int32) (legacy.Text, error) {
			f.calls = append(f.calls, "duration")
			return x("DURATION"), check("duration", []any{times, lang.String(), kind}, []any{int64(12), "cn", int32(0)})
		},
		DateText: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
			f.calls = append(f.calls, "date-text:"+strconv.FormatInt(value.Ticks, 10))
			return x("DATE" + strconv.FormatInt(value.Ticks, 10)), nil
		},
		IDDays: func(site, user int64, end legacy.CLRDateTimeValue) (int64, error) {
			f.calls = append(f.calls, "id-days")
			i := f.daysCalls
			f.daysCalls++
			if i >= len(f.days) {
				i = len(f.days) - 1
			}
			return f.days[i], check("id-days", []int64{site, user, end.Ticks}, []int64{901, 42, 300})
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			f.calls = append(f.calls, "url-encode")
			return x("BACK_ENCODED"), check("url", value.String(), "back?x=1")
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			f.calls = append(f.calls, "vs")
			if wml != f.s.WML {
				return nil, errors.New("VS WML identity")
			}
			return x("<VS>"), nil
		},
	}
	return f
}

func (f *userInfoMoreRenderFixture) render() error {
	f.t.Helper()
	ended, err := RenderWAPReferenceUserInfoMore(f.s, f.p)
	if ended {
		f.t.Error("original details renderer must not end the response")
	}
	return err
}

func (f *userInfoMoreRenderFixture) count(name string) int {
	n := 0
	for _, call := range f.calls {
		if call == name {
			n++
		}
	}
	return n
}

func userInfoMoreGolden(ver string, qq, mobile, email string) string {
	prefix := "<TOP><div class=\"subtitle\">\u4e2a\u4eba\u8d44\u6599</div><div class=\"content\">"
	suffix := "</div><div class=\"btBox\"><div class=\"bt2\"><a href=\"javascript:window.history.back();\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"/x/wapindex.aspx?siteid=1000\">\u8fd4\u56de\u9996\u9875</a>\t</div></div>"
	if ver == "1" {
		prefix = "<TOP><p><a href=\"/x/bbs/userinfo.aspx?siteid=1000&amp;touserid=7&amp;backurl=BACK_ENCODED\">\u8fd4\u56de\u4e0a\u7ea7</a><br/>"
		suffix = "<br/><a href=\"/x/bbs/userinfo.aspx?siteid=1000&amp;touserid=7&amp;backurl=BACK_ENCODED&amp;sid=SID\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"/x/wapindex.aspx?siteid=1000&amp;sid=SID\">\u8fd4\u56de\u9996\u9875</a>\t<VS></p>"
	}
	return prefix + "CONVERT[remark]<br/><HEAD><br/>" +
		"\u3010\u7528\u6237ID\u3011:7<TIMEPIC><br/>\u3010\u6635\u79f0\u3011:NICK<br/>\u3010COINS\u3011:M_HIDDEN<br/>" +
		"\u3010\u7ecf\u9a8c\u3011:15<br/>\u3010\u7b49\u7ea7\u3011:LEVEL<br/>\u3010\u5934\u8854\u3011:HANDLE<br/>" +
		"\u3010\u8eab\u4efd\u3011:IDENTITY<br/>\u3010\u6743\u9650\u3011:RAW_IDTYPE<br/>\u3010\u52cb\u7ae0\u3011:<MEDAL><br/>" +
		"\u3010\u6027\u522b\u3011:\u5973<br/>\u3010\u5e74\u9f84\u3011:A_HIDDEN<br/>\u3010\u5730\u533a\u3011:H[city&]<br/>" +
		"\u3010\u72b6\u6001\u3011:ONLINE<br/>\u3010\u79ef\u65f6\u3011:DURATION<br/>\u3010\u6ce8\u518c\u65f6\u95f4\u3011:DATE100<br/>" +
		"\u3010\u6700\u540e\u6d3b\u52a8\u65f6\u95f4\u3011:DATE200<br/>\u3010QQ\u3011:" + qq + "<br/>" +
		"\u3010\u8eab\u9ad8\u3011:H[height]<br/>\u3010\u4f53\u91cd\u3011:H[weight]<br/>\u3010\u661f\u5ea7\u3011:H[star]<br/>" +
		"\u3010\u7231\u597d\u3011:H[ski]<br/>\u3010\u5a5a\u5426\u3011:H[marriage]<br/>\u3010\u804c\u4e1a\u3011:H[job]<br/>\u3010\u57ce\u5e02\u3011:H[city&]<br/>" +
		"\u3010\u624b\u673a\u3011:" + mobile + "<br/>\u3010\u578b\u53f7\u3011:RAW_UA<br/>\u3010Email\u3011:" + email + "<br/>\u3010\u72b6\u6001\u3011:\u6b63\u5e38" + suffix + "<DOWN>\r\n\r\n\r\n"
}

const userInfoMoreDenied = "<a href=\"/x/bbs/toGroupInfo.aspx?siteid=1000&amp;sid=SID\">\u5347\u7ea7VIP\u4f1a\u5458\u67e5\u770b</a>"

func TestWAPReferenceUserInfoMoreCompleteOriginalOutput(t *testing.T) {
	for _, ver := range []string{"1", "2", "", "01"} {
		t.Run("ver="+ver, func(t *testing.T) {
			f := newUserInfoMoreRenderFixture(t, ver)
			if err := f.render(); err != nil {
				t.Fatal(err)
			}
			want := legacy.TextFromString(userInfoMoreGolden(ver, userInfoMoreDenied, userInfoMoreDenied, userInfoMoreDenied))
			if !slices.Equal(f.output, want) {
				t.Fatalf("complete output differs\ngot: %q\nwant: %q", f.output.String(), want.String())
			}
			if f.target.text["aihao"].String() != "ski_876543__" || f.count("set:target:aihao") != 1 {
				t.Fatal("selected branch must mutate aihao once")
			}
			if f.count("html:city&") != 2 || f.count("duration") != 1 || f.count("date-text:100") != 1 || f.count("date-text:200") != 1 {
				t.Fatal("duplicate city/date formatting contract")
			}
			if f.count("qq")+f.count("mobile")+f.count("email")+f.daysCalls != 0 {
				t.Fatal("denied sensitive helpers must not execute")
			}
			if f.count("vs") != map[bool]int{true: 1, false: 0}[ver == "1"] {
				t.Fatal("VS is WML-only")
			}
			if f.count("url-encode") != map[bool]int{true: 2, false: 0}[ver == "1"] {
				t.Fatal("only the two WML return links encode backurl")
			}
			if f.count("lang:\u4e2a\u4eba\u8d44\u6599|\u500b\u4eba\u8cc7\u6599|Personal Information") != map[bool]int{true: 1, false: 2}[ver == "1"] {
				t.Fatal("title/subtitle language calls")
			}
		})
	}
}

func TestWAPReferenceUserInfoMoreVisibilityAndShortCircuit(t *testing.T) {
	for _, tc := range []struct {
		name, rights                                                          string
		self, manager                                                         bool
		days                                                                  []int64
		wantManager, wantDays, wantQQ, wantMobile, wantEmail, wantViewerReads int
	}{
		{"public-zero", "0", false, false, []int64{1}, 1, 0, 1, 1, 1, 0},
		{"self", "4", true, false, []int64{1}, 0, 0, 1, 1, 1, 0},
		{"manager", "4", false, true, []int64{1}, 1, 0, 1, 1, 1, 0},
		{"vip", "3", false, false, []int64{1}, 1, 3, 1, 1, 1, 3},
		{"expired", "3", false, false, []int64{0}, 1, 3, 0, 0, 0, 3},
		{"changes-per-field", "3", false, false, []int64{1, 0, 1}, 1, 3, 1, 0, 1, 3},
		{"spaces-not-normalized", " 3", false, false, []int64{1}, 1, 0, 0, 0, 0, 3},
		{"wrong-tier", "4", false, false, []int64{1}, 1, 0, 0, 0, 0, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserInfoMoreRenderFixture(t, "2")
			f.rights = legacy.TextFromString(tc.rights)
			f.manager = tc.manager
			f.days = tc.days
			if tc.self {
				f.s.UserID = slices.Clone(f.s.ToUserID)
			}
			if err := f.render(); err != nil {
				t.Fatal(err)
			}
			got := []int{f.count("manager"), f.daysCalls, f.count("qq"), f.count("mobile"), f.count("email"), f.count("number:viewer:SessionTimeout")}
			want := []int{tc.wantManager, tc.wantDays, tc.wantQQ, tc.wantMobile, tc.wantEmail, tc.wantViewerReads}
			if !slices.Equal(got, want) {
				t.Fatalf("short circuit callbacks got %v want %v", got, want)
			}
			qq, mobile, email := userInfoMoreDenied, userInfoMoreDenied, userInfoMoreDenied
			if tc.wantQQ != 0 {
				qq = "QMASK[876543]"
			}
			if tc.wantMobile != 0 {
				mobile = "MMASK[15566677788]"
			}
			if tc.wantEmail != 0 {
				email = "EMASK[a@b]"
			}
			if !slices.Equal(f.output, legacy.TextFromString(userInfoMoreGolden("2", qq, mobile, email))) {
				t.Fatalf("visibility output differs: %q", f.output.String())
			}
			if f.count("date:viewer:endTime") != tc.wantDays {
				t.Fatal("VIP date must be read separately for each matched field")
			}
		})
	}
	t.Run("sensitive-state-cannot-bypass-tier-gate", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.s.CanViewSensitiveInfo = true
		if err := f.render(); err != nil {
			t.Fatal(err)
		}
		want := userInfoMoreGolden("2", userInfoMoreDenied, userInfoMoreDenied, userInfoMoreDenied)
		want = strings.ReplaceAll(strings.ReplaceAll(want, "M_HIDDEN", "99"), "A_HIDDEN", "18")
		if !slices.Equal(f.output, legacy.TextFromString(want)) || f.count("qq")+f.count("mobile")+f.count("email") != 0 {
			t.Fatal("independent sensitive/tier gates collapsed")
		}
	})
}

func TestWAPReferenceUserInfoMoreAihaoMutationAndUTF16(t *testing.T) {
	for _, tc := range []struct {
		name          string
		input, wantQQ legacy.Text
	}{
		{"null", nil, legacy.Text{}},
		{"empty-middle", legacy.TextFromString("hobby__last"), legacy.Text{}},
		{"second-not-last", legacy.TextFromString("hobby_qq_extra"), legacy.TextFromString("qq")},
		{"raw-utf16", legacy.Text{0xd800, '_', 0xdc00, '_', 'x'}, legacy.Text{0xdc00}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserInfoMoreRenderFixture(t, "1")
			f.rights = legacy.TextFromString("0")
			f.target.text["aihao"] = slices.Clone(tc.input)
			if err := f.render(); err != nil {
				t.Fatal(err)
			}
			wantMutation := append(slices.Clone(tc.input), '_', '_')
			if !slices.Equal(f.target.text["aihao"], wantMutation) || !slices.Equal(f.qq, tc.wantQQ) {
				t.Fatalf("UTF16 mutation/split mismatch: mutation=%v QQ=%v", f.target.text["aihao"], f.qq)
			}
			if f.count("text:target:aihao") != 2 || f.count("set:target:aihao") != 1 {
				t.Fatal("getter, setter, getter must remain separate")
			}
		})
	}
	t.Run("setter-value-must-be-reread", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.rights = legacy.TextFromString("0")
		f.p.SetUserText = func(model any, name string, value legacy.Text) error {
			f.target.text[name] = legacy.TextFromString("changed_SECOND_")
			return nil
		}
		if err := f.render(); err != nil {
			t.Fatal(err)
		}
		if f.qq.String() != "SECOND" || !strings.Contains(f.output.String(), "H[changed]") {
			t.Fatal("split used pre-setter local value")
		}
	})
}

func TestWAPReferenceUserInfoMoreReceiverAndArgumentCaptures(t *testing.T) {
	t.Run("setter-receiver-before-getter", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.rights = legacy.TextFromString("0")
		replacement := &userInfoMoreRenderModel{name: "replacement", text: make(map[string]legacy.Text), number: f.target.number, date: f.target.date}
		for name, value := range f.target.text {
			replacement.text[name] = slices.Clone(value)
		}
		replacement.text["aihao"] = legacy.TextFromString("changed_SECOND_")
		originalRead := f.p.UserText
		f.p.UserText = func(model any, name string) (legacy.Text, error) {
			if model == f.target && name == "aihao" {
				f.s.Target = replacement
			}
			return originalRead(model, name)
		}
		if err := f.render(); err != nil {
			t.Fatal(err)
		}
		if f.target.text["aihao"].String() != "ski_876543__" || f.qq.String() != "SECOND" {
			t.Fatal("setter receiver or post-setter current Target was not captured in source order")
		}
	})
	for _, property := range []string{"lvlTimeImg", "isonline"} {
		t.Run("HTTPStart-before-"+property, func(t *testing.T) {
			f := newUserInfoMoreRenderFixture(t, "2")
			originalRead := f.p.UserText
			f.p.UserText = func(model any, name string) (legacy.Text, error) {
				if name == property {
					f.s.HTTPStart = legacy.TextFromString("/changed/")
				}
				return originalRead(model, name)
			}
			if property == "lvlTimeImg" {
				original := f.p.OLTimePic
				f.p.OLTimePic = func(start, images legacy.Text, times int64) (legacy.Text, error) {
					f.s.HTTPStart = legacy.TextFromString("/x/")
					return original(start, images, times)
				}
			} else {
				original := f.p.Online
				f.p.Online = func(start, flag, sex legacy.Text) (legacy.Text, error) {
					f.s.HTTPStart = legacy.TextFromString("/x/")
					return original(start, flag, sex)
				}
			}
			if err := f.render(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPReferenceUserInfoMoreFailurePrefixes(t *testing.T) {
	boom := errors.New("userinfo-more sentinel")
	golden := userInfoMoreGolden("2", userInfoMoreDenied, userInfoMoreDenied, userInfoMoreDenied)
	prefixBefore := func(marker string) string { return golden[:strings.Index(golden, marker)] }
	for _, tc := range []struct {
		name, want string
		configure  func(*userInfoMoreRenderFixture)
		absent     string
	}{
		{"top", "", func(f *userInfoMoreRenderFixture) {
			f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
		}, "site-default"},
		{"site-default", "<TOP>", func(f *userInfoMoreRenderFixture) {
			f.p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, boom }
		}, "manager"},
		{"head", prefixBefore("<HEAD>"), func(f *userInfoMoreRenderFixture) {
			f.p.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, boom }
		}, "time-pic"},
		{"registration-date", prefixBefore("\u3010\u6ce8\u518c\u65f6\u95f4\u3011:"), func(f *userInfoMoreRenderFixture) {
			f.p.DateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, boom }
		}, "set:target:aihao"},
		{"setter", prefixBefore("\u3010QQ\u3011:"), func(f *userInfoMoreRenderFixture) {
			f.p.SetUserText = func(any, string, legacy.Text) error { return boom }
		}, "index:,0,"},
		{"privacy-index", prefixBefore("\u3010QQ\u3011:") + "\u3010QQ\u3011:", func(f *userInfoMoreRenderFixture) {
			f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, boom }
		}, "qq"},
		{"vip-expiry", prefixBefore("\u3010QQ\u3011:") + "\u3010QQ\u3011:", func(f *userInfoMoreRenderFixture) {
			f.rights = legacy.TextFromString("3")
			f.p.IDDays = func(int64, int64, legacy.CLRDateTimeValue) (int64, error) { return 0, boom }
		}, "qq"},
		{"qq", prefixBefore("\u3010QQ\u3011:") + "\u3010QQ\u3011:", func(f *userInfoMoreRenderFixture) {
			f.rights = legacy.TextFromString("0")
			f.p.QQText = func(legacy.Text) (legacy.Text, error) { return nil, boom }
		}, "html:height"},
		{"down", prefixBefore("<DOWN>"), func(f *userInfoMoreRenderFixture) {
			f.p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, boom }
		}, "vs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserInfoMoreRenderFixture(t, "2")
			tc.configure(f)
			if err := f.render(); !errors.Is(err, boom) {
				t.Fatalf("got error %v", err)
			}
			if !slices.Equal(f.output, legacy.TextFromString(tc.want)) {
				t.Fatalf("failure prefix got %q want %q", f.output.String(), tc.want)
			}
			if f.count(tc.absent) != 0 {
				t.Fatalf("later callback %s ran after failure", tc.absent)
			}
		})
	}
	t.Run("response-before-sensitive-expression", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.rights = legacy.TextFromString("0")
		original := f.p.Response
		f.p.Response = func() (func(legacy.Text) error, error) {
			if strings.HasSuffix(f.output.String(), "\u3010QQ\u3011:") {
				return nil, boom
			}
			return original()
		}
		if err := f.render(); !errors.Is(err, boom) || f.count("qq") != 0 {
			t.Fatalf("receiver/expression evaluation order: %v", err)
		}
		if !slices.Equal(f.output, legacy.TextFromString(prefixBefore("\u3010QQ\u3011:")+"\u3010QQ\u3011:")) {
			t.Fatal("receiver failure did not preserve only written prefix")
		}
	})
}

func TestWAPReferenceUserInfoMoreRawModelNullAndEmptyMarkup(t *testing.T) {
	t.Run("nil-site", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.s.Site = (*userInfoMoreRenderModel)(nil)
		if err := f.render(); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
			t.Fatalf("typed nil site error %v", err)
		}
		if f.output.String() != "<TOP>" || f.count("site-default") != 0 {
			t.Fatal("typed nil site prefix")
		}
	})
	t.Run("nil-isonline", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.target.text["isonline"] = nil
		if err := f.render(); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
			t.Fatalf("null ToString error %v", err)
		}
		if f.count("online") != 0 || !strings.HasSuffix(f.output.String(), "\u3010\u5730\u533a\u3011:H[city&]<br/>") {
			t.Fatal("null online must fail before writing its line")
		}
	})
	t.Run("empty-head-and-remark-still-have-breaks", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil }
		f.p.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
		if err := f.render(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.output.String(), "<div class=\"content\"><br/><br/>\u3010\u7528\u6237ID\u3011:") {
			t.Fatal("empty blocks lost unconditional breaks")
		}
	})
	t.Run("male-and-locked-template-branches", func(t *testing.T) {
		f := newUserInfoMoreRenderFixture(t, "2")
		f.target.number["sex"] = 1
		f.target.number["LockUser"] = 1
		if err := f.render(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.output.String(), "\u3010\u6027\u522b\u3011:\u7537<br/>") || !strings.Contains(f.output.String(), "\u3010\u72b6\u6001\u3011:\u9501\u5b9a</div>") {
			t.Fatal("inline sex/lock branches")
		}
	})
}
