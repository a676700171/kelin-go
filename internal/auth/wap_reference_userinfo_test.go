package auth

import (
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE: reference/new-userinfo-20261109/UserInfo.cs, Page_Load and display
// helpers. ASCII culture/encoding callbacks expose ordering, not native NLS.
type referenceUserInfoTestCall struct {
	name string
	args []legacy.Text
}

type referenceUserInfoTestHarness struct {
	s                         *WAPReferenceUserInfoState
	p                         WAPReferenceUserInfoPageSteps
	calls                     []referenceUserInfoTestCall
	query, form               map[string]legacy.Text
	target                    any
	friend                    any
	flag                      legacy.Text
	admin                     bool
	failAt                    int
	failure                   error
	saved, updated, visited   bool
	updatedFlag, visitMessage legacy.Text
	toHTML                    func(legacy.Text) legacy.Text
}

func (h *referenceUserInfoTestHarness) record(name string, args ...legacy.Text) error {
	copyArgs := make([]legacy.Text, len(args))
	for i, value := range args {
		if value != nil {
			copyArgs[i] = append(legacy.Text{}, value...)
		}
	}
	h.calls = append(h.calls, referenceUserInfoTestCall{name, copyArgs})
	if h.failAt > 0 && len(h.calls) == h.failAt {
		return h.failure
	}
	return nil
}

func (h *referenceUserInfoTestHarness) count(name string) int {
	n := 0
	for _, call := range h.calls {
		if call.name == name {
			n++
		}
	}
	return n
}

func (h *referenceUserInfoTestHarness) first(name string) int {
	for i, call := range h.calls {
		if call.name == name {
			return i
		}
	}
	return -1
}

func referenceUserInfoTestHarnessNew(t *testing.T) *referenceUserInfoTestHarness {
	t.Helper()
	txt := legacy.TextFromString
	s, err := NewWAPReferenceUserInfoState(func(key legacy.Text) (legacy.Text, error) {
		if !slices.Equal(key, txt("InstanceName")) {
			t.Fatalf("constructor config key = %v", key)
		}
		return txt("saved-instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.ClassID = txt("1000"), txt("0"), txt("9")
	s.HTTPStart, s.SID, s.IP, s.Lang = txt("https://fixture/"), txt("viewer-sid"), txt("192.0.2.7"), txt("lang")
	s.Site = &WAPUserModel{Version: txt("version")}
	s.User = &WAPUserModel{UserID: 17, Nickname: txt("viewer")}
	s.Nickname = txt("viewer-base")
	h := &referenceUserInfoTestHarness{
		s: s, query: map[string]legacy.Text{"backurl": txt("index.aspx"), "touserid": txt("42")},
		form: map[string]legacy.Text{}, target: &WAPUserModel{UserID: 42, ManagerLevel: txt("04"), Nickname: txt("target"), Money: 1234, Age: 21},
		friend: new(int), flag: txt("OLD,"), failure: errors.New("userinfo callback failure"),
	}
	userOwner, friendsOwner := new(int), new(int)
	access := WAPUserModelAccessors()
	number := func(value int64) legacy.Text { return txt(strconv.FormatInt(value, 10)) }
	h.p = WAPReferenceUserInfoPageSteps{
		Query: func(key legacy.Text) (legacy.Text, error) {
			return h.query[key.String()], h.record("Query:" + key.String())
		},
		Form: func(key legacy.Text) (legacy.Text, error) {
			return h.form[key.String()], h.record("Form:" + key.String())
		},
		ToHtm: func(value legacy.Text) (legacy.Text, error) {
			if err := h.record("ToHtm", value); err != nil {
				return nil, err
			}
			if h.toHTML != nil {
				return h.toHTML(value), nil
			}
			return value, nil
		},
		URLDecode: func(value legacy.Text) (legacy.Text, error) {
			if err := h.record("URLDecode", value); err != nil {
				return nil, err
			}
			decoded, err := url.QueryUnescape(value.String())
			return txt(decoded), err
		},
		URLtoWAP: func(value legacy.Text) (legacy.Text, error) { return value, h.record("URLtoWAP", value) },
		LowerInvariant: func(value legacy.Text) (legacy.Text, error) {
			return txt(strings.ToLower(value.String())), h.record("LowerInvariant", value)
		},
		StartsWith: func(value, prefix legacy.Text) (bool, error) {
			return strings.HasPrefix(value.String(), prefix.String()), h.record("StartsWith", value, prefix)
		},
		IndexOf: func(value, part legacy.Text) (int, error) {
			return strings.Index(value.String(), part.String()), h.record("IndexOf", value, part)
		},
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			if err := h.record("GetLang", value); err != nil {
				return nil, err
			}
			parts := strings.Split(value.String(), "|")
			return txt(parts[len(parts)-1]), nil
		},
		SiteDefault: func(version legacy.Text, index int32) (legacy.Text, error) {
			return txt("level-type"), h.record("SiteDefault", version, number(int64(index)))
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			if err := h.record("Text:" + name); err != nil {
				return nil, err
			}
			return access.UserText(model, name)
		},
		UserNumber: func(model any, name string) (int64, error) {
			if err := h.record("Number:" + name); err != nil {
				return 0, err
			}
			return access.UserNumber(model, name)
		},
		IsCheckManager: func(level, password legacy.Text) (bool, error) { return h.admin, h.record("Manager", level, password) },
		NewUser:        func(instance legacy.Text) (any, error) { return userOwner, h.record("NewUser", instance) },
		GetUser: func(owner any, target, site legacy.Text) (any, error) {
			if owner != userOwner {
				t.Fatal("user BLL owner changed")
			}
			return h.target, h.record("GetUser", target, site)
		},
		IDName: func(site, target, manager, lang legacy.Text) (legacy.Text, error) {
			return txt("target-role"), h.record("IDName", site, target, manager, lang)
		},
		LoadSummary: func(state *WAPReferenceUserInfoState, site, target int64) error {
			if state != h.s {
				t.Fatal("summary received copied frame")
			}
			if err := h.record("LoadSummary", number(site), number(target)); err != nil {
				return err
			}
			state.Summary = &WAPReferenceUserInfoSummary{Fans: 5}
			return nil
		},
		ClassAdmin: func(start, sid, site, target legacy.Text) (legacy.Text, error) {
			return txt("class-links"), h.record("ClassAdmin", start, sid, site, target)
		},
		SaveVisitZone: func(viewer, target int64) error {
			if err := h.record("SaveVisitZone", number(viewer), number(target)); err != nil {
				return err
			}
			h.saved = true
			return nil
		},
		TodayZoneCount: func(site, target int64) (int64, error) {
			return 7, h.record("TodayZoneCount", number(site), number(target))
		},
		FcountFlag: func(site, viewer, ip legacy.Text) (legacy.Text, error) {
			return h.flag, h.record("FcountFlag", site, viewer, ip)
		},
		UpdateZoneCount: func(flag legacy.Text) error {
			if err := h.record("UpdateZoneCount", flag); err != nil {
				return err
			}
			h.updated, h.updatedFlag = true, flag
			return nil
		},
		NewFriends: func(instance legacy.Text) (any, error) { return friendsOwner, h.record("NewFriends", instance) },
		GetFriend: func(owner any, site, viewer int64, kind int32, target int64) (any, error) {
			if owner != friendsOwner {
				t.Fatal("friends BLL owner changed")
			}
			return h.friend, h.record("GetFriend", number(site), number(viewer), number(int64(kind)), number(target))
		},
		FriendUsername: func(model any) (legacy.Text, error) {
			if model != h.friend {
				t.Fatal("remark model changed")
			}
			return txt("private-remark"), h.record("FriendUsername")
		},
		Left: func(value legacy.Text, length int32) (legacy.Text, error) {
			if err := h.record("Left", value, number(int64(length))); err != nil {
				return nil, err
			}
			if len(value) > int(length) {
				value = value[:length]
			}
			return value, nil
		},
		Visit: func(value legacy.Text) error {
			if err := h.record("Visit", value); err != nil {
				return err
			}
			h.visited, h.visitMessage = true, value
			return nil
		},
		ActionUserDo: func(id int32) error { return h.record("Action4", number(int64(id))) },
		ShowTip:      func(message, back legacy.Text) error { return h.record("ShowTip", message, back) },
	}
	return h
}

func referenceUserInfoAssertText(t *testing.T, got legacy.Text, want string) {
	t.Helper()
	if !slices.Equal(got, legacy.TextFromString(want)) {
		t.Fatalf("text = %v (%q), want %q", got, got.String(), want)
	}
}

func referenceUserInfoAssertNames(t *testing.T, calls []referenceUserInfoTestCall, want ...string) {
	t.Helper()
	got := make([]string, len(calls))
	for i, call := range calls {
		got[i] = call.name
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func TestWAPReferenceUserInfoConstructorAndNullFrames(t *testing.T) {
	h := referenceUserInfoTestHarnessNew(t)
	for _, field := range []legacy.Text{h.s.ToUserID, h.s.INFO, h.s.ERROR, h.s.BackURL, h.s.IDType, h.s.MyMobile, h.s.AdminClass, h.s.Type, h.s.StrHTML, h.s.ToUserIDRemark} {
		if field == nil || len(field) != 0 {
			t.Fatalf("derived empty default = %v", field)
		}
	}
	if h.s.Target == nil || h.s.Target == h.s.User || h.s.Summary != nil || h.s.Remark != nil || h.s.TodayZoneCount != 0 || h.s.IsAdmin || h.s.CanViewSensitiveInfo {
		t.Fatal("derived constructor aliases/defaults")
	}
	t.Run("missing-config", func(t *testing.T) {
		s, err := NewWAPReferenceUserInfoState(nil)
		if !errors.Is(err, ErrWAPReferenceUserInfoPending) || s == nil || s.WAPLoadBodyState != nil {
			t.Fatalf("constructor = %#v, %v", s, err)
		}
	})
	t.Run("config-error", func(t *testing.T) {
		s, err := NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return nil, h.failure })
		if !errors.Is(err, h.failure) || s.Target != nil || s.WAPLoadBodyState != nil {
			t.Fatalf("partial constructor = %#v, %v", s, err)
		}
	})
	for name, state := range map[string]*WAPReferenceUserInfoState{"nil": nil, "no-base": {}, "no-sid": {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		t.Run(name, func(t *testing.T) {
			if err := LoadWAPReferenceUserInfoPage(state, h.p); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			if len(h.calls) != 0 {
				t.Fatal("null frame reached derived callbacks")
			}
		})
	}
	if err := LoadWAPReferenceUserInfo(nil, WAPHomepageSteps{}, h.p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPReferenceUserInfoRequestOrder(t *testing.T) {
	h := referenceUserInfoTestHarnessNew(t)
	h.form["touserid"], h.query["touserid"] = legacy.TextFromString(" \t+00042\r\n"), legacy.TextFromString("99")
	h.form["backurl"] = legacy.TextFromString("ignored-form.aspx")
	if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
		t.Fatal(err)
	}
	referenceUserInfoAssertNames(t, h.calls,
		"Query:backurl", "ToHtm", "URLDecode", "URLtoWAP", "LowerInvariant",
		"StartsWith", "StartsWith", "StartsWith", "StartsWith", "IndexOf", "IndexOf",
		"Text:Version", "SiteDefault", "Form:touserid", "Manager", "NewUser", "GetUser",
		"Number:LockUser", "Text:managerlvl", "IDName", "LoadSummary", "ClassAdmin")
	referenceUserInfoAssertText(t, h.s.ToUserID, "42")
	referenceUserInfoAssertText(t, h.s.Type, "level-type")
	referenceUserInfoAssertText(t, h.s.IDType, "target-role")
	referenceUserInfoAssertText(t, h.s.AdminClass, "class-links")
	for name, args := range map[string][]string{
		"SiteDefault": {"version", "27"}, "Manager": {"|00|01|", ""},
		"NewUser": {"saved-instance"}, "GetUser": {"42", "1000"},
		"IDName": {"1000", "42", "04", "lang"}, "LoadSummary": {"1000", "42"},
		"ClassAdmin": {"https://fixture/", "viewer-sid", "1000", "42"},
	} {
		call := h.calls[h.first(name)]
		if len(call.args) != len(args) {
			t.Fatal(call)
		}
		for i, value := range args {
			referenceUserInfoAssertText(t, call.args[i], value)
		}
	}
	if h.s.User == h.s.Target || h.s.UserID.String() != "0" || h.s.Nickname.String() != "viewer-base" {
		t.Fatal("target lookup changed viewer frame")
	}
}

func TestWAPReferenceUserInfoBackURL(t *testing.T) {
	txt := legacy.TextFromString
	for _, tc := range []struct {
		name        string
		query, form legacy.Text
		want        string
		readsForm   bool
	}{
		{"query-first", txt("safe.aspx"), txt("form.aspx"), "safe.aspx", false},
		{"null-to-form", nil, txt("form.aspx"), "form.aspx", true},
		{"empty-to-form", txt(""), txt("form.aspx"), "form.aspx", true},
		{"both-null", nil, nil, "myfile.aspx?siteid=1000", true},
		{"both-empty", txt(""), txt(""), "myfile.aspx?siteid=1000", true},
		{"spaces-preserved", txt("  safe.aspx  "), nil, "  safe.aspx  ", false},
		{"spaces-not-form-fallback", txt(" \t "), txt("form.aspx"), "myfile.aspx?siteid=1000", false},
		{"encoded-safe", txt("safe.aspx%3Fx%3D1"), nil, "safe.aspx?x=1", false},
		{"javascript", txt(" JaVaScRiPt:go() "), nil, "myfile.aspx?siteid=1000", false},
		{"vbscript", txt("VBSCRIPT:go()"), nil, "myfile.aspx?siteid=1000", false},
		{"data", txt("data:text/plain,a"), nil, "myfile.aspx?siteid=1000", false},
		{"network-path", txt("//fixture/path"), nil, "myfile.aspx?siteid=1000", false},
		{"encoded-line", txt("safe.aspx%0Aother"), nil, "myfile.aspx?siteid=1000", false},
		{"carriage-return", txt("safe.aspx\rother"), nil, "myfile.aspx?siteid=1000", false},
		{"absolute-https-allowed", txt("https://fixture/path"), nil, "https://fixture/path", false},
		{"colon-not-scheme", txt("x/javascript:go()"), nil, "x/javascript:go()", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.query["backurl"], h.form["backurl"] = tc.query, tc.form
			if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
				t.Fatal(err)
			}
			referenceUserInfoAssertText(t, h.s.BackURL, tc.want)
			if (h.count("Form:backurl") == 1) != tc.readsForm {
				t.Fatal("backurl fallback read changed")
			}
			if h.first("ToHtm") >= h.first("URLDecode") || h.first("URLDecode") >= h.first("URLtoWAP") {
				t.Fatal("backurl transform order")
			}
		})
	}
	t.Run("safety-after-transform", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.p.URLtoWAP = func(legacy.Text) (legacy.Text, error) { return txt("data:transformed"), h.record("URLtoWAP") }
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, h.s.BackURL, "myfile.aspx?siteid=1000")
	})
}

func TestWAPReferenceUserInfoTargetParsingAndEarlyTips(t *testing.T) {
	txt := legacy.TextFromString
	for _, tc := range []struct {
		name        string
		form, query legacy.Text
		valid       bool
		want        string
	}{
		{"query-after-null", nil, txt("0042"), true, "42"},
		{"query-after-empty", txt(""), txt("+42"), true, "42"},
		{"form-wins", txt("43"), txt("42"), true, "43"},
		{"unicode-trim", txt("\u00a0+0042\u00a0"), nil, true, "42"},
		{"maximum", txt("9223372036854775807"), nil, true, "9223372036854775807"},
		{"missing", nil, nil, false, ""}, {"zero", txt("0"), txt("42"), false, ""},
		{"negative", txt("-1"), nil, false, ""}, {"spaces-do-not-fallback", txt(" \t"), txt("42"), false, ""},
		{"decimal", txt("42.0"), nil, false, ""}, {"hex", txt("0x2A"), nil, false, ""},
		{"overflow", txt("9223372036854775808"), nil, false, ""},
		{"fullwidth", txt("\uff14\uff12"), nil, false, ""},
		{"markup", txt("<42>"), nil, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.form["touserid"], h.query["touserid"] = tc.form, tc.query
			if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
				t.Fatal(err)
			}
			referenceUserInfoAssertText(t, h.s.ToUserID, tc.want)
			if tc.valid {
				if h.count("ShowTip") != 0 || h.count("GetUser") != 1 || h.count("Query:backurl") != 1 {
					t.Fatal("valid target stopped/re-normalized")
				}
			} else {
				if h.count("Manager") != 0 || h.count("NewUser") != 0 || h.count("Query:backurl") != 2 || h.count("ShowTip") != 1 {
					t.Fatal("invalid target continued/missed second NormalizeBackUrl")
				}
				tip := h.calls[len(h.calls)-1]
				referenceUserInfoAssertText(t, tip.args[0], "Invalid parameter!")
				referenceUserInfoAssertText(t, tip.args[1], "index.aspx")
				if h.first("GetLang") >= len(h.calls)-1 || h.calls[h.first("GetLang")+1].name != "Query:backurl" {
					t.Fatal("invalid tip evaluation order")
				}
			}
		})
	}
	for _, tc := range []struct {
		name   string
		target any
		locked bool
	}{
		{"missing", nil, false}, {"typed-null", (*WAPUserModel)(nil), false},
		{"locked", &WAPUserModel{LockUser: 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.UserID, h.target = txt("17"), tc.target
			if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
				t.Fatal(err)
			}
			if h.count("LoadSummary") != 0 || h.count("IDName") != 0 || h.count("NewFriends") != 0 || h.count("Visit") != 0 {
				t.Fatal("terminal tip continued")
			}
			tip := h.calls[len(h.calls)-1]
			if tip.name != "ShowTip" {
				t.Fatal("tip not terminal")
			}
			if tc.locked {
				referenceUserInfoAssertText(t, tip.args[0], "\u6b64\u7528\u6237\u5df2\u88ab\u9501\u5b9a\u3002")
				if h.count("GetLang") != 0 || h.count("Number:LockUser") != 1 {
					t.Fatal("locked tip translated/repeated getter")
				}
			} else {
				referenceUserInfoAssertText(t, tip.args[0], "No data records, may be anonymous, may be deleted!")
				if h.count("Number:LockUser") != 0 || h.count("GetLang") != 1 {
					t.Fatal("missing target dereferenced")
				}
			}
			referenceUserInfoAssertText(t, tip.args[1], "index.aspx")
		})
	}
}

func TestWAPReferenceUserInfoViewerBranches(t *testing.T) {
	for _, tc := range []struct {
		name, viewer                          string
		admin, sensitive, zone, remark, visit bool
		parseErr                              error
	}{
		{"guest", "0", false, false, false, false, false, nil},
		{"guest-admin", "0", true, true, false, false, false, nil},
		{"self", "42", false, true, false, true, true, nil},
		{"numeric-self-literal-different", "00042", false, true, false, true, true, nil},
		{"member", "17", false, false, true, true, true, nil},
		{"member-admin", "17", true, true, true, true, true, nil},
		{"signed-member", "+0017", false, false, true, true, true, nil},
		{"double-zero", "00", false, false, false, true, false, nil},
		{"signed-zero", "+0", false, false, false, true, false, nil},
		{"negative", "-1", false, false, false, true, false, nil},
		{"invalid-viewer", "abc", false, false, false, false, false, legacy.ErrCLRFormat},
		{"overflow-viewer", "9223372036854775808", false, false, false, false, false, legacy.ErrCLROverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.UserID, h.admin = legacy.TextFromString(tc.viewer), tc.admin
			err := LoadWAPReferenceUserInfoPage(h.s, h.p)
			if tc.parseErr != nil {
				if !errors.Is(err, tc.parseErr) || h.count("NewFriends") != 1 || h.count("GetFriend") != 0 {
					t.Fatalf("literal remark parse: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if h.s.IsAdmin != tc.admin || h.s.CanViewSensitiveInfo != tc.sensitive {
				t.Fatal("viewer sensitivity")
			}
			if h.saved != tc.zone || h.updated != tc.zone || h.visited != tc.visit || (h.count("GetFriend") == 1) != tc.remark || (h.count("Action4") == 1) != tc.visit {
				t.Fatalf("branch calls = %#v", h.calls)
			}
			if h.s.Target != h.target || h.s.UserID.String() != tc.viewer || h.s.Nickname.String() != "viewer-base" {
				t.Fatal("viewer/target identity lost")
			}
			if tc.zone {
				if h.s.TodayZoneCount != 7 {
					t.Fatal("today count missing")
				}
			} else if h.s.TodayZoneCount != 0 {
				t.Fatal("guest/self today count")
			}
			if tc.parseErr == nil {
				money, err := WAPReferenceUserInfoMoneyText(h.s, h.p)
				if err != nil {
					t.Fatal(err)
				}
				age, err := WAPReferenceUserInfoAgeText(h.s, h.p)
				if err != nil {
					t.Fatal(err)
				}
				if tc.sensitive {
					referenceUserInfoAssertText(t, money, "1234")
					referenceUserInfoAssertText(t, age, " 21\u5c81")
				} else {
					referenceUserInfoAssertText(t, money, "\u5df2\u9690\u85cf")
					referenceUserInfoAssertText(t, age, " \u5df2\u9690\u85cf")
				}
			}
		})
	}
}

func TestWAPReferenceUserInfoMemberOrderAndNoRollback(t *testing.T) {
	h := referenceUserInfoTestHarnessNew(t)
	h.s.UserID = legacy.TextFromString("17")
	h.target.(*WAPUserModel).ZoneCount = 10
	h.toHTML = func(value legacy.Text) legacy.Text {
		if value.String() == "target" {
			return legacy.TextFromString("encoded-target")
		}
		return value
	}
	if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
		t.Fatal(err)
	}
	referenceUserInfoAssertNames(t, h.calls[h.first("SaveVisitZone"):],
		"SaveVisitZone", "TodayZoneCount", "FcountFlag", "IndexOf", "UpdateZoneCount", "NewFriends", "GetFriend", "FriendUsername", "Text:nickname", "ToHtm", "Left", "Visit", "Action4")
	referenceUserInfoAssertText(t, h.updatedFlag, "OLD,ZONE42,")
	referenceUserInfoAssertText(t, h.s.ToUserIDRemark, "private-remark")
	referenceUserInfoAssertText(t, h.visitMessage, "\u6d4f\u89c8<a href=\"https://fixture/bbs/userinfo.aspx?siteid=1000&amp;classid=9&amp;touserid=42\">encoded-target\u7a7a\u95f4</a>")
	for name, args := range map[string][]string{
		"SaveVisitZone": {"17", "42"}, "TodayZoneCount": {"1000", "42"},
		"FcountFlag": {"1000", "17", "192.0.2.7"}, "GetFriend": {"1000", "17", "0", "42"},
		"Left": {"encoded-target", "20"}, "Action4": {"4"},
	} {
		for i, value := range args {
			referenceUserInfoAssertText(t, h.calls[h.first(name)].args[i], value)
		}
	}
	if h.target.(*WAPUserModel).ZoneCount != 10 || h.s.Target != h.target {
		t.Fatal("loaded target refreshed/incremented")
	}

	baseline := referenceUserInfoTestHarnessNew(t)
	baseline.s.UserID = legacy.TextFromString("17")
	if err := LoadWAPReferenceUserInfoPage(baseline.s, baseline.p); err != nil {
		t.Fatal(err)
	}
	for index, call := range baseline.calls {
		t.Run(strconv.Itoa(index+1)+"-"+call.name, func(t *testing.T) {
			f := referenceUserInfoTestHarnessNew(t)
			f.s.UserID, f.failAt = legacy.TextFromString("17"), index+1
			err := LoadWAPReferenceUserInfoPage(f.s, f.p)
			if !errors.Is(err, f.failure) {
				t.Fatalf("callback failure swallowed/wrapped incorrectly: %v", err)
			}
			if !reflect.DeepEqual(f.calls, baseline.calls[:index+1]) {
				t.Fatalf("failure prefix = %#v, want %#v", f.calls, baseline.calls[:index+1])
			}
			if f.saved != (index > baseline.first("SaveVisitZone")) || f.updated != (index > baseline.first("UpdateZoneCount")) || f.visited != (index > baseline.first("Visit")) {
				t.Fatal("partial success rolled back/failure committed")
			}
			if (f.s.Summary != nil) != (index > baseline.first("LoadSummary")) {
				t.Fatal("summary assignment timing")
			}
			if index > baseline.first("TodayZoneCount") && f.s.TodayZoneCount != 7 {
				t.Fatal("successful today count rolled back")
			}
			if index <= baseline.first("TodayZoneCount") && f.s.TodayZoneCount != 0 {
				t.Fatal("failed today count assigned")
			}
			if index > baseline.first("FriendUsername") && f.s.ToUserIDRemark.String() != "private-remark" {
				t.Fatal("remark rolled back")
			}
		})
	}
}

func TestWAPReferenceUserInfoMarkerSubstringAndCultureSeam(t *testing.T) {
	for _, tc := range []struct {
		flag   string
		update bool
	}{
		{"", true}, {"OLD,", true}, {"zone42,", true}, {"ZONE4,", true},
		{"ZONE42", false}, {"ZONE420,", false}, {"prefixZONE42suffix", false}, {"ZONE142,", true},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.UserID, h.flag = legacy.TextFromString("17"), legacy.TextFromString(tc.flag)
			if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
				t.Fatal(err)
			}
			if h.updated != tc.update || !h.saved || h.s.TodayZoneCount != 7 || h.count("Action4") != 1 {
				t.Fatal("marker tokenized/visit skipped")
			}
			if tc.update {
				referenceUserInfoAssertText(t, h.updatedFlag, tc.flag+"ZONE42,")
			}
		})
	}
	t.Run("culture-result-not-ordinal-recomputed", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.UserID, h.flag = legacy.TextFromString("17"), legacy.TextFromString("Z\u00adONE42,")
		original := h.p.IndexOf
		h.p.IndexOf = func(value, part legacy.Text) (int, error) {
			if slices.Equal(part, legacy.TextFromString("ZONE42")) {
				return 0, h.record("IndexOf", value, part)
			}
			return original(value, part)
		}
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		if h.updated || !h.visited {
			t.Fatal("supplied culture result ignored")
		}
	})
	t.Run("null-flag-stops-after-today", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.UserID, h.flag = legacy.TextFromString("17"), nil
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if !h.saved || h.s.TodayZoneCount != 7 || h.updated || h.count("NewFriends") != 0 || h.visited {
			t.Fatal("null flag swallowed/rolled back")
		}
	})
}

func TestWAPReferenceUserInfoNicknameAndSensitiveGetterOrder(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run("nickname-missing-"+strconv.FormatBool(missing), func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.Target = h.target
			if missing {
				h.s.Target = (*WAPUserModel)(nil)
			}
			value, err := WAPReferenceUserInfoDisplayNickname(h.s, h.p)
			if err != nil {
				t.Fatal(err)
			}
			if missing {
				if value == nil || len(value) != 0 || len(h.calls) != 0 {
					t.Fatal("null target nickname")
				}
			} else {
				referenceUserInfoAssertText(t, value, "target")
				referenceUserInfoAssertNames(t, h.calls, "Text:nickname", "ToHtm")
			}
		})
	}
	t.Run("null-nickname-still-passes-ToHtm", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.Target = h.target
		h.p.UserText = func(any, string) (legacy.Text, error) { return nil, h.record("Text:nickname") }
		value, err := WAPReferenceUserInfoDisplayNickname(h.s, h.p)
		if err != nil || value != nil || len(h.calls) != 2 || h.calls[1].args[0] != nil {
			t.Fatalf("nil nickname = %v, %v", value, err)
		}
	})
	for _, tc := range []struct {
		name               string
		sensitive, missing bool
		first, second      int64
		money, age         string
		reads              int
	}{
		{"hidden", false, false, 21, 21, "\u5df2\u9690\u85cf", " \u5df2\u9690\u85cf", 0},
		{"missing", true, true, 21, 21, "\u5df2\u9690\u85cf", " \u5df2\u9690\u85cf", 0},
		{"shown", true, false, 21, 21, "1234", " 21\u5c81", 2},
		{"zero", true, false, 0, 21, "1234", " \u5df2\u9690\u85cf", 1},
		{"negative", true, false, -1, 21, "1234", " \u5df2\u9690\u85cf", 1},
		{"repeated-getter", true, false, 1, 8, "1234", " 8\u5c81", 2},
		{"no-second-positivity-check", true, false, 1, -5, "1234", " -5\u5c81", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.Target, h.s.CanViewSensitiveInfo = h.target, tc.sensitive
			if tc.missing {
				h.s.Target = (*WAPUserModel)(nil)
			}
			original := h.p.UserNumber
			ageReads := 0
			h.p.UserNumber = func(model any, name string) (int64, error) {
				if name != "age" {
					return original(model, name)
				}
				ageReads++
				if err := h.record("Number:age"); err != nil {
					return 0, err
				}
				if ageReads == 1 {
					return tc.first, nil
				}
				return tc.second, nil
			}
			money, err := WAPReferenceUserInfoMoneyText(h.s, h.p)
			if err != nil {
				t.Fatal(err)
			}
			age, err := WAPReferenceUserInfoAgeText(h.s, h.p)
			if err != nil {
				t.Fatal(err)
			}
			referenceUserInfoAssertText(t, money, tc.money)
			referenceUserInfoAssertText(t, age, tc.age)
			if ageReads != tc.reads {
				t.Fatalf("age reads = %d, want %d", ageReads, tc.reads)
			}
			wantMoneyReads := 0
			if tc.sensitive && !tc.missing {
				wantMoneyReads = 1
			}
			if h.count("Number:money") != wantMoneyReads || h.count("ToHtm") != 0 {
				t.Fatal("sensitive read/format branch")
			}
		})
	}
	for name, fn := range map[string]func(*WAPReferenceUserInfoState, WAPReferenceUserInfoPageSteps) (legacy.Text, error){
		"nickname": WAPReferenceUserInfoDisplayNickname, "money": WAPReferenceUserInfoMoneyText, "age": WAPReferenceUserInfoAgeText,
	} {
		t.Run(name+"-nil-frame", func(t *testing.T) {
			if _, err := fn(nil, WAPReferenceUserInfoPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPReferenceUserInfoPendingDependencies(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(*WAPReferenceUserInfoPageSteps)
	}{
		{"Query", func(p *WAPReferenceUserInfoPageSteps) { p.Query = nil }},
		{"Form", func(p *WAPReferenceUserInfoPageSteps) { p.Form = nil }},
		{"ToHtm", func(p *WAPReferenceUserInfoPageSteps) { p.ToHtm = nil }},
		{"URLDecode", func(p *WAPReferenceUserInfoPageSteps) { p.URLDecode = nil }},
		{"URLtoWAP", func(p *WAPReferenceUserInfoPageSteps) { p.URLtoWAP = nil }},
		{"LowerInvariant", func(p *WAPReferenceUserInfoPageSteps) { p.LowerInvariant = nil }},
		{"StartsWith", func(p *WAPReferenceUserInfoPageSteps) { p.StartsWith = nil }},
		{"IndexOf", func(p *WAPReferenceUserInfoPageSteps) { p.IndexOf = nil }},
		{"SiteDefault", func(p *WAPReferenceUserInfoPageSteps) { p.SiteDefault = nil }},
		{"Manager", func(p *WAPReferenceUserInfoPageSteps) { p.IsCheckManager = nil }},
		{"NewUser", func(p *WAPReferenceUserInfoPageSteps) { p.NewUser = nil }},
		{"GetUser", func(p *WAPReferenceUserInfoPageSteps) { p.GetUser = nil }},
		{"IDName", func(p *WAPReferenceUserInfoPageSteps) { p.IDName = nil }},
		{"LoadSummary", func(p *WAPReferenceUserInfoPageSteps) { p.LoadSummary = nil }},
		{"ClassAdmin", func(p *WAPReferenceUserInfoPageSteps) { p.ClassAdmin = nil }},
		{"SaveVisitZone", func(p *WAPReferenceUserInfoPageSteps) { p.SaveVisitZone = nil }},
		{"TodayZoneCount", func(p *WAPReferenceUserInfoPageSteps) { p.TodayZoneCount = nil }},
		{"FcountFlag", func(p *WAPReferenceUserInfoPageSteps) { p.FcountFlag = nil }},
		{"UpdateZoneCount", func(p *WAPReferenceUserInfoPageSteps) { p.UpdateZoneCount = nil }},
		{"NewFriends", func(p *WAPReferenceUserInfoPageSteps) { p.NewFriends = nil }},
		{"GetFriend", func(p *WAPReferenceUserInfoPageSteps) { p.GetFriend = nil }},
		{"FriendUsername", func(p *WAPReferenceUserInfoPageSteps) { p.FriendUsername = nil }},
		{"Left", func(p *WAPReferenceUserInfoPageSteps) { p.Left = nil }},
		{"Visit", func(p *WAPReferenceUserInfoPageSteps) { p.Visit = nil }},
		{"Action4", func(p *WAPReferenceUserInfoPageSteps) { p.ActionUserDo = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.UserID = legacy.TextFromString("17")
			tc.remove(&h.p)
			if err := LoadWAPReferenceUserInfoPage(h.s, h.p); !errors.Is(err, ErrWAPReferenceUserInfoPending) {
				t.Fatalf("missing %s = %v", tc.name, err)
			}
			if h.count("ShowTip") != 0 {
				t.Fatal("pending dependency converted to business tip")
			}
		})
	}
}

func TestWAPReferenceUserInfoTerminalTipFailurePrefixes(t *testing.T) {
	for _, scenario := range []string{"invalid", "missing", "locked"} {
		t.Run(scenario, func(t *testing.T) {
			configure := func(h *referenceUserInfoTestHarness) {
				switch scenario {
				case "invalid":
					h.form["touserid"] = legacy.TextFromString("bad")
				case "missing":
					h.target = nil
				case "locked":
					h.target = &WAPUserModel{LockUser: 1}
				}
			}
			baseline := referenceUserInfoTestHarnessNew(t)
			configure(baseline)
			if err := LoadWAPReferenceUserInfoPage(baseline.s, baseline.p); err != nil {
				t.Fatal(err)
			}
			for index, call := range baseline.calls {
				t.Run(strconv.Itoa(index+1)+"-"+call.name, func(t *testing.T) {
					h := referenceUserInfoTestHarnessNew(t)
					configure(h)
					h.failAt = index + 1
					if err := LoadWAPReferenceUserInfoPage(h.s, h.p); !errors.Is(err, h.failure) {
						t.Fatalf("tip failure = %v", err)
					}
					if !reflect.DeepEqual(h.calls, baseline.calls[:index+1]) {
						t.Fatal("tip error continued or reordered")
					}
					if h.saved || h.updated || h.visited || h.s.Summary != nil {
						t.Fatal("terminal path reached writes/summary")
					}
				})
			}
			for _, dependency := range []string{"GetLang", "ShowTip"} {
				if dependency == "GetLang" && scenario == "locked" {
					continue
				}
				t.Run("missing-"+dependency, func(t *testing.T) {
					h := referenceUserInfoTestHarnessNew(t)
					configure(h)
					if dependency == "GetLang" {
						h.p.GetLang = nil
					} else {
						h.p.ShowTip = nil
					}
					if err := LoadWAPReferenceUserInfoPage(h.s, h.p); !errors.Is(err, ErrWAPReferenceUserInfoPending) {
						t.Fatal(err)
					}
				})
			}
		})
	}
	t.Run("invalid-tip-rereads-backurl-without-overwriting-first-field", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.form["touserid"] = legacy.TextFromString("bad")
		original := h.p.Query
		h.p.Query = func(key legacy.Text) (legacy.Text, error) {
			value, err := original(key)
			if key.String() == "backurl" && h.count("Query:backurl") == 2 {
				value = legacy.TextFromString("second.aspx")
			}
			return value, err
		}
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, h.s.BackURL, "index.aspx")
		referenceUserInfoAssertText(t, h.calls[len(h.calls)-1].args[1], "second.aspx")
	})
}

func TestWAPReferenceUserInfoDisplayFailurePrefixes(t *testing.T) {
	for name, fn := range map[string]func(*WAPReferenceUserInfoState, WAPReferenceUserInfoPageSteps) (legacy.Text, error){
		"nickname": WAPReferenceUserInfoDisplayNickname, "money": WAPReferenceUserInfoMoneyText, "age": WAPReferenceUserInfoAgeText,
	} {
		t.Run(name, func(t *testing.T) {
			baseline := referenceUserInfoTestHarnessNew(t)
			baseline.s.Target, baseline.s.CanViewSensitiveInfo = baseline.target, true
			if _, err := fn(baseline.s, baseline.p); err != nil {
				t.Fatal(err)
			}
			for index, call := range baseline.calls {
				t.Run(strconv.Itoa(index+1)+"-"+call.name, func(t *testing.T) {
					h := referenceUserInfoTestHarnessNew(t)
					h.s.Target, h.s.CanViewSensitiveInfo, h.failAt = h.target, true, index+1
					value, err := fn(h.s, h.p)
					if !errors.Is(err, h.failure) || value != nil {
						t.Fatalf("display failure = %v, %v", value, err)
					}
					if !reflect.DeepEqual(h.calls, baseline.calls[:index+1]) {
						t.Fatal("getter failure continued/repeated")
					}
				})
			}
		})
	}
	t.Run("default-model-accessors", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.Target, h.s.CanViewSensitiveInfo = h.target, true
		h.p.UserText, h.p.UserNumber = nil, nil
		value, err := WAPReferenceUserInfoDisplayNickname(h.s, h.p)
		if err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, value, "target")
		value, err = WAPReferenceUserInfoMoneyText(h.s, h.p)
		if err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, value, "1234")
		value, err = WAPReferenceUserInfoAgeText(h.s, h.p)
		if err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, value, " 21\u5c81")
	})
	t.Run("nullable-friend-no-getter", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.UserID, h.friend = legacy.TextFromString("17"), (*int)(nil)
		h.p.FriendUsername = nil
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		if h.count("FriendUsername") != 0 || h.s.ToUserIDRemark == nil || len(h.s.ToUserIDRemark) != 0 || !h.visited {
			t.Fatal("null remark branch")
		}
	})
	t.Run("nickname-UTF16-left-after-encoding", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.UserID = legacy.TextFromString("17")
		encoded := append(legacy.TextFromString(strings.Repeat("x", 19)), 0xD83D, 0xDE00)
		h.toHTML = func(value legacy.Text) legacy.Text {
			if value.String() == "target" {
				return encoded
			}
			return value
		}
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		left := h.calls[h.first("Left")]
		if !slices.Equal(left.args[0], encoded) {
			t.Fatal("nickname shortened before ToHtm")
		}
		want := append(legacy.TextFromString("\u6d4f\u89c8<a href=\"https://fixture/bbs/userinfo.aspx?siteid=1000&amp;classid=9&amp;touserid=42\">"), encoded[:20]...)
		want = append(want, legacy.TextFromString("\u7a7a\u95f4</a>")...)
		if !slices.Equal(h.visitMessage, want) {
			t.Fatal("UTF16 visit nickname repaired/truncated as runes")
		}
	})
}

func TestWAPReferenceUserInfoBaseStopsDerivedPage(t *testing.T) {
	t.Run("base-error", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		err := LoadWAPReferenceUserInfo(h.s, WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{
			CloseTip: func() (legacy.Text, error) { return nil, h.failure },
		}}, h.p)
		if !errors.Is(err, h.failure) || len(h.calls) != 0 {
			t.Fatalf("base error = %v, calls %#v", err, h.calls)
		}
	})
	t.Run("base-close", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		response := &WAPPageResponse{
			Set:   func(WAPResponseProperty) error { return nil },
			Write: func(legacy.Text) error { return nil },
			End:   func() error { return nil },
		}
		err := LoadWAPReferenceUserInfo(h.s, WAPHomepageSteps{
			Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }},
			Body:      WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) { return response, nil }},
		}, h.p)
		if err != nil || len(h.calls) != 0 {
			t.Fatalf("base-close = %v, calls %#v", err, h.calls)
		}
	})
}

func TestWAPReferenceUserInfoRawSiteConversionBoundary(t *testing.T) {
	t.Run("raw-site-retained-numeric-summary", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.SiteID, h.s.UserID = legacy.TextFromString("01000"), legacy.TextFromString("17")
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); err != nil {
			t.Fatal(err)
		}
		referenceUserInfoAssertText(t, h.calls[h.first("GetUser")].args[1], "01000")
		referenceUserInfoAssertText(t, h.calls[h.first("LoadSummary")].args[0], "1000")
		referenceUserInfoAssertText(t, h.calls[h.first("FcountFlag")].args[0], "01000")
		referenceUserInfoAssertText(t, h.calls[h.first("GetFriend")].args[0], "1000")
	})
	t.Run("parse-after-target-role", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.SiteID = legacy.TextFromString("invalid")
		if err := LoadWAPReferenceUserInfoPage(h.s, h.p); !errors.Is(err, legacy.ErrCLRFormat) {
			t.Fatal(err)
		}
		if h.count("GetUser") != 1 || h.count("IDName") != 1 || h.count("LoadSummary") != 0 || h.count("ShowTip") != 0 {
			t.Fatal("site parse reordered/converted to target tip")
		}
	})
}

func TestWAPReferenceUserInfoGuestbookSessionToken(t *testing.T) {
	txt := legacy.TextFromString
	for _, tc := range []struct {
		name      string
		value     any
		first     legacy.Text
		generated bool
	}{
		{"existing", new(int), txt("stored-token"), false},
		{"missing", nil, nil, true}, {"typed-null", (*int)(nil), nil, true},
		{"empty-object-string", new(int), txt(""), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoTestHarnessNew(t)
			h.s.ToUserID = txt("42")
			stored, reads := tc.value, 0
			key := txt("ActionToken:bbs_guestbook_add:42:1000:9")
			p := WAPReferenceActionTokenSteps{
				Get: func(actual legacy.Text) (any, error) {
					if !slices.Equal(actual, key) {
						t.Fatalf("Session key = %v", actual)
					}
					return stored, h.record("Session.Get", actual)
				},
				Set: func(actual legacy.Text, value any) error {
					if !slices.Equal(actual, key) {
						t.Fatal("Session write namespace changed")
					}
					stored = value
					return h.record("Session.Set", actual)
				},
				NewToken: func() (legacy.Text, error) { return txt("new-token"), h.record("Guid.NewGuid") },
				ToString: func(value any) (legacy.Text, error) {
					reads++
					if err := h.record("ToString"); err != nil {
						return nil, err
					}
					if token, ok := value.(legacy.Text); ok {
						return token, nil
					}
					if reads == 1 {
						return tc.first, nil
					}
					return txt("second-read-token"), nil
				},
			}
			value, err := WAPReferenceUserInfoGuestbookToken(h.s, p)
			if err != nil {
				t.Fatal(err)
			}
			if tc.generated {
				referenceUserInfoAssertText(t, value, "new-token")
				if h.count("Guid.NewGuid") != 1 || h.count("Session.Set") != 1 {
					t.Fatal("missing token not saved")
				}
			} else {
				referenceUserInfoAssertText(t, value, "second-read-token")
				referenceUserInfoAssertNames(t, h.calls, "Session.Get", "ToString", "ToString")
			}
		})
	}
	t.Run("object-UTF16-cap", func(t *testing.T) {
		h := referenceUserInfoTestHarnessNew(t)
		h.s.ToUserID, h.s.ClassID = txt("42"), append(txt(strings.Repeat("x", 171)), 0xD83D, 0xDE00)
		object := append(txt("42:1000:"), h.s.ClassID...)
		want := append(txt("ActionToken:bbs_guestbook_add:"), object[:180]...)
		_, err := WAPReferenceUserInfoGuestbookToken(h.s, WAPReferenceActionTokenSteps{
			Get: func(key legacy.Text) (any, error) {
				if !slices.Equal(key, want) {
					t.Fatalf("key UTF16 = %v, want %v", key, want)
				}
				return new(int), nil
			},
			ToString: func(any) (legacy.Text, error) { return txt("existing"), nil },
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	for name, state := range map[string]*WAPReferenceUserInfoState{"nil": nil, "no-base": {}, "no-sid": {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		t.Run(name, func(t *testing.T) {
			if _, err := WAPReferenceUserInfoGuestbookToken(state, WAPReferenceActionTokenSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		})
	}
}
