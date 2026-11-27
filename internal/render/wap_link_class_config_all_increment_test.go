package render

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Literal fixtures transcribed from the pinned original ASPX expressions,
// not from the Go renderer. Native compiled literal tail remains unqualified.
type linkClassConfigAllSourceWrite struct {
	line                     int
	branch, condition, value string
}

var linkClassConfigAllOriginalWrites = []linkClassConfigAllSourceWrite{
	{2, "shared-top", "", "TOP"},
	{5, "wml", "", "<p>"},
	{6, "wml", "", "<raw>&\r\n"},
	{9, "wml", "ok", "<b>"},
	{10, "wml", "ok", "Successfully saved"},
	{11, "wml", "ok", "</b><br/>"},
	{12, "wml", "ok", "<a href=\"http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw-page&amp;sid=raw-sid\">Back to list</a><br/>"},
	{16, "wml", "", "[0]\u70b9\u51fb\u6807\u9898\u540e*:<br/>"},
	{17, "wml", "", "<select name=\"top0_r\" value=\"raw0\">"},
	{18, "wml", "", "<option value=\"0\">0_\u76f4\u63a5\u8fdb\u5165\u5bf9\u65b9\u7f51\u7ad9</option>"},
	{19, "wml", "", "<option value=\"1\">1_\u663e\u793a\u7f51\u7ad9\u4ecb\u7ecd</option>"},
	{20, "wml", "", "</select><br/>"},
	{21, "wml", "", "[1]\u81ea\u52a8\u5ba1\u6838*:<br/>"},
	{22, "wml", "", "<select name=\"top1_r\" value=\"raw1\">"},
	{23, "wml", "", "<option value=\"0\">0_\u662f</option>"},
	{24, "wml", "", "<option value=\"1\">1_\u5426</option>"},
	{25, "wml", "", "</select><br/>"},
	{26, "wml", "", "[2]\u663e\u793a\u94fe\u5165\u94fe\u51fa\u91cf*:<br/>"},
	{27, "wml", "", "<select name=\"top2_r\" value=\"raw2\">"},
	{28, "wml", "", "<option value=\"0\">0_\u4e0d\u663e\u793a</option>"},
	{29, "wml", "", "<option value=\"1\">1_\u663e\u793a</option>"},
	{30, "wml", "", "</select><br/>"},
	{31, "wml", "", "[3]\u663e\u793a\u6295\u7968\u529f\u80fd*:<br/>"},
	{32, "wml", "", "<select name=\"top3_r\" value=\"raw3\">"},
	{33, "wml", "", "<option value=\"0\">0_\u663e\u793a</option>"},
	{34, "wml", "", "<option value=\"1\">1_\u4e0d\u663e\u793a</option>"},
	{35, "wml", "", "</select><br/>"},
	{36, "wml", "", "[4]\u9ed8\u8ba4\u663e\u793a\u6392\u5e8f\u65b9\u5f0f*:<br/>"},
	{37, "wml", "", "<select name=\"top4_r\" value=\"raw4\">"},
	{38, "wml", "", "<option value=\"\">\u9ed8\u8ba4_\u52a8\u6001\u6392\u884c</option>"},
	{39, "wml", "", "<option value=\"hot\">hot_\u4eba\u6c14\u6392\u884c</option>"},
	{40, "wml", "", "<option value=\"new\">new_\u6700\u65b0\u6392\u884c</option>"},
	{41, "wml", "", "<option value=\"back\">back_\u94fe\u5165\u6392\u884c</option>"},
	{42, "wml", "", "<option value=\"smalltype\">smalltype_\u6295\u7968\u6392\u884c</option>"},
	{43, "wml", "", "<option value=\"good\">good_\u63a8\u8350\u6392\u884c</option>"},
	{44, "wml", "", "<option value=\"checking\">checking_\u5ba1\u6838\u4e2d\u7f51\u7ad9</option>"},
	{45, "wml", "", "</select><br/>"},
	{46, "wml", "", "[5]\u5916\u7ad9\u94fe\u5165\u540e\u8fdb\u5165*:<br/>"},
	{47, "wml", "", "<select name=\"top5_r\" value=\"raw5\">"},
	{48, "wml", "", "<option value=\"0\">0_\u8fdb\u5165\u9996\u9875</option>"},
	{49, "wml", "", "<option value=\"1\">1_\u8fdb\u5165\u53cb\u94fe\u680f\u76ee</option>"},
	{50, "wml", "", "</select><br/>"},
	{52, "wml", "", "[6]\u4e8c\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>"},
	{53, "wml", "", "<input type=\"text\" name=\"top6_r\" value=\"raw6\"/><br/>"},
	{54, "wml", "", "\u4f8b:<input type=\"text\" name=\"infos_r\" value=\"[url=/wapindex.aspx?siteid=[siteid]&amp;classid=[parentid]&amp;sid=[sid]]\u8fd4\u56de\u4e0a\u7ea7[/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"},
	{56, "wml", "", "[7]\u4e09\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>"},
	{57, "wml", "", "<input type=\"text\" name=\"top7_r\" value=\"raw7\"/><br/>"},
	{58, "wml", "", "\u4f8b:<input type=\"text\" name=\"inos_r\" value=\"[url=/link/book_list.aspx?siteid=[siteid]&amp;classid=[classid]&amp;sid=[sid]]\u8fd4\u56de[classname][/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"},
	{62, "wml", "admin", "<br/>------------<br/>"},
	{63, "wml", "admin", "\u662f\u5426\u66f4\u65b0\u6240\u6709\u53cb\u94fe\u680f\u76ee\uff1f"},
	{64, "wml", "admin", "<br/><input type=\"text\"  name=\"chkall_r\" size=\"3\" value=\"no\"/>\u5982\u679c\u662f\u8f93\u5165yes"},
	{65, "wml", "admin", "<br/>------------<br />"},
	{68, "wml", "", "<anchor><go href=\"http://fixture/link/classconfigall.aspx\" method=\"post\" accept-charset=\"utf-8\">"},
	{69, "wml", "", "<postfield name=\"action\" value=\"gomod\"/>"},
	{70, "wml", "", "<postfield name=\"classid\" value=\"41\"/>"},
	{71, "wml", "", "<postfield name=\"siteid\" value=\"1000\"/>"},
	{72, "wml", "", "<postfield name=\"page\" value=\"raw-page\"/>"},
	{73, "wml", "", "<postfield name=\"top0\" value=\"$(top0_r)\"/>"},
	{74, "wml", "", "<postfield name=\"top1\" value=\"$(top1_r)\"/>"},
	{75, "wml", "", "<postfield name=\"top2\" value=\"$(top2_r)\"/>"},
	{76, "wml", "", "<postfield name=\"top3\" value=\"$(top3_r)\"/>"},
	{77, "wml", "", "<postfield name=\"top4\" value=\"$(top4_r)\"/>"},
	{78, "wml", "", "<postfield name=\"top5\" value=\"$(top5_r)\"/>"},
	{79, "wml", "", "<postfield name=\"top6\" value=\"$(top6_r)\"/>"},
	{80, "wml", "", "<postfield name=\"top7\" value=\"$(top7_r)\"/>"},
	{81, "wml", "", "<postfield name=\"chkall\" value=\"$(chkall_r)\"/>"},
	{82, "wml", "", "<postfield name=\"sid\" value=\"raw-sid\"/>"},
	{83, "wml", "", "</go>Save</anchor><br/><br/>"},
	{86, "wml", "", "\u8bf4\u660e:\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u8bf7\u5728\u9875\u9762\u7efc\u5408\u6392\u7248\u4fee\u6539\u680f\u76ee\uff01<br/>"},
	{87, "wml", "", "<br/><a href=\"http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw-page&amp;sid=raw-sid\">Back to list</a>"},
	{88, "wml", "", "VS"},
	{89, "wml", "", "</p>"},
	{94, "modern", "", "<div class=\"title\">Manage Ads</div>"},
	{95, "modern", "", "<div class=\"tip\">"},
	{96, "modern", "", "<raw>&\r\n"},
	{99, "modern", "ok", "<b>"},
	{100, "modern", "ok", "Successfully saved"},
	{101, "modern", "ok", "</b><br/>"},
	{102, "modern", "ok", "<a href=\"http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw-page&amp;sid=raw-sid\">Back to list</a><br/>"},
	{104, "modern", "", "</div>"},
	{105, "modern", "", "<div class=\"content\">"},
	{106, "modern", "", "<form name=\"go\" action=\"http://fixture/link/classconfigall.aspx\" method=\"post\">"},
	{107, "modern", "", "[0]\u70b9\u51fb\u6807\u9898\u540e*:<br/>"},
	{108, "modern", "", "<select name=\"top0\">"},
	{109, "modern", "", "<option value=\"raw0\">raw0</option>"},
	{110, "modern", "", "<option value=\"0\">0_\u76f4\u63a5\u8fdb\u5165\u5bf9\u65b9\u7f51\u7ad9</option>"},
	{111, "modern", "", "<option value=\"1\">1_\u663e\u793a\u7f51\u7ad9\u4ecb\u7ecd</option>"},
	{112, "modern", "", "</select><br/>"},
	{113, "modern", "", "[1]\u81ea\u52a8\u5ba1\u6838*:<br/>"},
	{114, "modern", "", "<select name=\"top1\">"},
	{115, "modern", "", "<option value=\"raw1\">raw1</option>"},
	{116, "modern", "", "<option value=\"0\">0_\u662f</option>"},
	{117, "modern", "", "<option value=\"1\">1_\u5426</option>"},
	{118, "modern", "", "</select><br/>"},
	{119, "modern", "", "[2]\u663e\u793a\u94fe\u5165\u94fe\u51fa\u91cf*:<br/>"},
	{120, "modern", "", "<select name=\"top2\">"},
	{121, "modern", "", "<option value=\"raw2\">raw2</option>"},
	{122, "modern", "", "<option value=\"0\">0_\u4e0d\u663e\u793a</option>"},
	{123, "modern", "", "<option value=\"1\">1_\u663e\u793a</option>"},
	{124, "modern", "", "</select><br/>"},
	{125, "modern", "", "[3]\u663e\u793a\u6295\u7968\u529f\u80fd*:<br/>"},
	{126, "modern", "", "<select name=\"top3\">"},
	{127, "modern", "", "<option value=\"raw3\">raw3</option>"},
	{128, "modern", "", "<option value=\"0\">0_\u663e\u793a</option>"},
	{129, "modern", "", "<option value=\"1\">1_\u4e0d\u663e\u793a</option>"},
	{130, "modern", "", "</select><br/>"},
	{131, "modern", "", "[4]\u9ed8\u8ba4\u663e\u793a\u6392\u5e8f\u65b9\u5f0f*:<br/>"},
	{132, "modern", "", "<select name=\"top4\">"},
	{133, "modern", "", "<option value=\"raw4\">raw4</option>"},
	{134, "modern", "", "<option value=\"\">\u9ed8\u8ba4_\u52a8\u6001\u6392\u884c</option>"},
	{135, "modern", "", "<option value=\"hot\">hot_\u4eba\u6c14\u6392\u884c</option>"},
	{136, "modern", "", "<option value=\"new\">new_\u6700\u65b0\u6392\u884c</option>"},
	{137, "modern", "", "<option value=\"back\">back_\u94fe\u5165\u6392\u884c</option>"},
	{138, "modern", "", "<option value=\"smalltype\">smalltype_\u6295\u7968\u6392\u884c</option>"},
	{139, "modern", "", "<option value=\"good\">good_\u63a8\u8350\u6392\u884c</option>"},
	{140, "modern", "", "<option value=\"checking\">checking_\u5ba1\u6838\u4e2d\u7f51\u7ad9</option>"},
	{141, "modern", "", "</select><br/>"},
	{142, "modern", "", "[5]\u5916\u7ad9\u94fe\u5165\u540e\u8fdb\u5165*:<br/>"},
	{143, "modern", "", "<select name=\"top5\">"},
	{144, "modern", "", "<option value=\"raw5\">raw5</option>"},
	{145, "modern", "", "<option value=\"0\">0_\u8fdb\u5165\u9996\u9875</option>"},
	{146, "modern", "", "<option value=\"1\">1_\u8fdb\u5165\u53cb\u94fe\u680f\u76ee</option>"},
	{147, "modern", "", "</select><br/>"},
	{149, "modern", "", "[6]\u4e8c\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>"},
	{150, "modern", "", "<input type=\"text\" name=\"top6\" value=\"raw6\"/><br/>"},
	{151, "modern", "", "\u4f8b:<input type=\"text\" name=\"infos_r\" value=\"[url=/wapindex.aspx?siteid=[siteid]&amp;classid=[parentid]&amp;sid=[sid]]\u8fd4\u56de\u4e0a\u7ea7[/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"},
	{153, "modern", "", "[7]\u4e09\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>"},
	{154, "modern", "", "<input type=\"text\" name=\"top7\" value=\"raw7\"/><br/>"},
	{155, "modern", "", "\u4f8b:<input type=\"text\" name=\"inos_r\" value=\"[url=/link/book_list.aspx?siteid=[siteid]&amp;classid=[classid]&amp;sid=[sid]]\u8fd4\u56de[classname][/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"},
	{160, "modern", "admin", "<hr/>"},
	{161, "modern", "admin", "\u662f\u5426\u66f4\u65b0\u6240\u6709\u53cb\u94fe\u680f\u76ee\uff1f"},
	{162, "modern", "admin", "<br/><input type=\"text\"  name=\"chkall\" size=\"3\" value=\"no\"/>\u5982\u679c\u662f\u8f93\u5165yes"},
	{163, "modern", "admin", "<hr/>"},
	{165, "modern", "", "<input type=\"hidden\" name=\"action\" value=\"gomod\"/>"},
	{166, "modern", "", "<input type=\"hidden\" name=\"classid\" value=\"41\"/>"},
	{167, "modern", "", "<input type=\"hidden\" name=\"siteid\" value=\"1000\"/>"},
	{168, "modern", "", "<input type=\"hidden\" name=\"page\" value=\"raw-page\"/>"},
	{169, "modern", "", "<input type=\"hidden\" name=\"sid\" value=\"raw-sid\"/>"},
	{170, "modern", "", "<input type=\"submit\" name=\"bt\" value=\"Save\"/><br/>"},
	{171, "modern", "", "\u8bf4\u660e:\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u8bf7\u5728\u9875\u9762\u7efc\u5408\u6392\u7248\u4fee\u6539\u680f\u76ee\uff01<br/>"},
	{172, "modern", "", "</form></div>"},
	{173, "modern", "", "<div class=\"mylink\">"},
	{174, "modern", "", "<br/><a href=\"http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw-page&amp;sid=raw-sid\">Back to list</a>"},
	{175, "modern", "", "VS"},
	{176, "modern", "", "</div>"},
	{183, "shared-down", "", "DOWN"},
}

type linkClassConfigAllResponse struct {
	writeString func(legacy.Text) error
	writeObject func(*auth.WAPTextBuffer) error
}

func (r *linkClassConfigAllResponse) WriteString(v legacy.Text) error { return r.writeString(v) }
func (r *linkClassConfigAllResponse) WriteObject(v *auth.WAPTextBuffer) error {
	return r.writeObject(v)
}
func (*linkClassConfigAllResponse) End() error { panic("ClassConfigAll has no Response.End") }

type linkClassConfigAllRenderFixture struct {
	s                        *auth.WAPLinkClassConfigAllState
	p                        WAPLinkClassConfigAllRenderSteps
	response                 *linkClassConfigAllResponse
	top, down                *auth.WAPTextBuffer
	writes                   []legacy.Text
	kinds, events, resources []string
	body                     legacy.Text
}

func newLinkClassConfigAllRenderFixture(t *testing.T) *linkClassConfigAllRenderFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := auth.NewWAPLinkClassConfigAllState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	f := &linkClassConfigAllRenderFixture{s: s, body: x("")}
	f.s.Ver, f.s.Lang, f.s.R = x("2"), x("3"), x("_r")
	f.s.HTTPStart, f.s.SiteID, f.s.ClassID, f.s.Page, f.s.SID = x("http://fixture/"), x("1000"), x("41"), x("raw-page"), x("raw-sid")
	f.s.ERROR, f.s.User, f.s.Class = x("<raw>&\r\n"), &auth.WAPUserModel{ManagerLevel: x("03")}, nil
	for i := range f.s.Top {
		f.s.Top[i] = x("raw" + string(rune('0'+i)))
	}
	f.top, f.down = &auth.WAPTextBuffer{Text: x("TOP")}, &auth.WAPTextBuffer{Text: x("DOWN")}
	commit := func(value legacy.Text, kind string) {
		f.events = append(f.events, "write:"+kind)
		f.writes = append(f.writes, value)
		f.kinds = append(f.kinds, kind)
		f.body = append(f.body, value...)
	}
	f.response = &linkClassConfigAllResponse{
		writeString: func(value legacy.Text) error { commit(value, "string"); return nil },
		writeObject: func(value *auth.WAPTextBuffer) error {
			if value != f.top && value != f.down {
				t.Fatal("lost object identity", value)
			}
			commit(value.Text, "object")
			return nil
		},
	}
	f.p = WAPLinkClassConfigAllRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) {
			f.events = append(f.events, "response")
			return f.response, nil
		},
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			f.resources = append(f.resources, value.String())
			f.events = append(f.events, "lang")
			parts := strings.Split(value.String(), "|")
			if len(parts) != 3 {
				t.Fatal(value)
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if title.String() != "Manage Ads" || context != f.s.WML {
				t.Fatal(title, context)
			}
			f.events = append(f.events, "top")
			return f.top, nil
		},
		Down: func(context *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if context != f.s.WML {
				t.Fatal(context)
			}
			f.events = append(f.events, "down")
			return f.down, nil
		},
		VS: func(context *auth.WAPWMLContext) (legacy.Text, error) {
			if context != f.s.WML {
				t.Fatal(context)
			}
			f.events = append(f.events, "vs")
			return x("VS"), nil
		},
		UserText: func(user any, name string) (legacy.Text, error) {
			if user != f.s.User || name != "managerlvl" {
				t.Fatal(user, name)
			}
			f.events = append(f.events, "role")
			return user.(*auth.WAPUserModel).ManagerLevel, nil
		},
	}
	return f
}

func linkClassConfigAllExpected(wml, ok, admin bool) []linkClassConfigAllSourceWrite {
	var out []linkClassConfigAllSourceWrite
	for _, row := range linkClassConfigAllOriginalWrites {
		if row.branch == "wml" && !wml || row.branch == "modern" && wml {
			continue
		}
		if row.condition == "ok" && !ok || row.condition == "admin" && !admin {
			continue
		}
		out = append(out, row)
	}
	return out
}

func TestWAPLinkClassConfigAllTypedNilResponseIncrement(t *testing.T) {
	for _, position := range []string{"object", "string"} {
		t.Run(position, func(t *testing.T) {
			f := newLinkClassConfigAllRenderFixture(t)
			calls := 0
			f.p.Response = func() (auth.WAPMessageResponse, error) {
				calls++
				if position == "object" || calls == 2 {
					var response *linkClassConfigAllResponse
					return response, nil
				}
				return f.response, nil
			}
			ended, err := RenderWAPLinkClassConfigAll(f.s, f.p)
			var clr *WAPPersonalRenderError
			if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" {
				t.Fatal(ended, err)
			}
			if position == "object" && (!slices.Contains(f.events, "top") || len(f.body) != 0 || len(f.resources) != 1) {
				t.Fatal("object RHS must finish before null receiver check", f.events, f.body)
			}
			if position == "string" && (f.body.String() != "TOP" || len(f.resources) != 2) {
				t.Fatal("string RHS must finish before null receiver check", f.events, f.body)
			}
		})
	}
}

func TestWAPLinkClassConfigAllRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("original-146-site-transcription-complete-wml-modern-write-order", func(t *testing.T) {
		for _, ver := range []legacy.Text{x("1"), x("2"), x(" 1"), nil} {
			for _, info := range []legacy.Text{x("OK"), x("ok"), x("OK "), nil} {
				for _, role := range []string{"00", "01", "03", "00 "} {
					f := newLinkClassConfigAllRenderFixture(t)
					f.s.Ver, f.s.INFO = ver, info
					f.s.User.(*auth.WAPUserModel).ManagerLevel = x(role)
					ended, err := RenderWAPLinkClassConfigAll(f.s, f.p)
					wml, ok, admin := ver != nil && ver.String() == "1", info != nil && info.String() == "OK", role == "00" || role == "01"
					want := linkClassConfigAllExpected(wml, ok, admin)
					if err != nil || ended || len(f.writes) != len(want) {
						t.Fatal(ver, info, role, ended, err, len(f.writes), len(want))
					}
					for i, row := range want {
						if !slices.Equal(f.writes[i], x(row.value)) {
							t.Fatalf("source line %d write %d: got %q want %q", row.line, i, f.writes[i].String(), row.value)
						}
						kind := "string"
						if row.branch == "shared-top" || row.branch == "shared-down" {
							kind = "object"
						}
						if f.kinds[i] != kind {
							t.Fatal(row.line, f.kinds[i])
						}
					}
					responseCount, roleCount := 0, 0
					for _, e := range f.events {
						if e == "response" {
							responseCount++
						}
						if e == "role" {
							roleCount++
						}
					}
					wantRole := 2
					if role == "00" {
						wantRole = 1
					}
					if responseCount != len(want) || roleCount != wantRole || !slices.Equal(f.events[:4], []string{"response", "lang", "top", "write:object"}) {
						t.Fatal(f.events)
					}
				}
			}
		}
	})
	t.Run("unconditional-wml-chkall-postfield-without-lower-manager-input", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.s.Ver = x("1")
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); err != nil || ended || !strings.Contains(f.body.String(), "<postfield name=\"chkall\" value=\"$(chkall_r)\"/>") || strings.Contains(f.body.String(), "name=\"chkall_r\" size=") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("modern-current-value-option-kept-before-fixed-options-without-dedup", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.s.Top[0] = x("0")
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); err != nil || ended || !strings.Contains(f.body.String(), "<select name=\"top0\"><option value=\"0\">0</option><option value=\"0\">") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("raw-and-null-error-passed-as-write-string-not-escaped", func(t *testing.T) {
		for _, errorText := range []legacy.Text{nil, {0xd800, '<', '&'}} {
			f := newLinkClassConfigAllRenderFixture(t)
			f.s.Ver, f.s.ERROR = x("1"), errorText
			if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); err != nil || ended || (f.writes[2] == nil) != (errorText == nil) || !slices.Equal(f.writes[2], errorText) {
				t.Fatal(ended, err, f.writes)
			}
		}
	})
	t.Run("role-second-getter-uses-current-replacement-user", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		first, n := f.s.User, 0
		f.p.UserText = func(user any, name string) (legacy.Text, error) {
			n++
			if name != "managerlvl" {
				t.Fatal(name)
			}
			if n == 1 {
				if user != first {
					t.Fatal(user)
				}
				f.s.User = &auth.WAPUserModel{ManagerLevel: x("01")}
				return x("03"), nil
			}
			if user != f.s.User {
				t.Fatal("stale user")
			}
			return x("01"), nil
		}
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); err != nil || ended || n != 2 || !strings.Contains(f.body.String(), "name=\"chkall\"") {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("null-user-fails-after-controls-and-before-form-tail", func(t *testing.T) {
		for _, user := range []any{nil, (*auth.WAPUserModel)(nil)} {
			f := newLinkClassConfigAllRenderFixture(t)
			f.s.User = user
			ended, err := RenderWAPLinkClassConfigAll(f.s, f.p)
			var clr *WAPPersonalRenderError
			if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" || !strings.Contains(f.body.String(), "name=\"inos_r\"") || strings.Contains(f.body.String(), "name=\"action\"") || slices.Contains(f.events, "role") || slices.Contains(f.events, "down") {
				t.Fatal(ended, err, f.body.String(), f.events)
			}
		}
	})
	t.Run("saved-response-before-top-language-mutation-next-receiver-is-live", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		original := f.p.GetLang
		current := f.response
		failure := errors.New("next receiver fails")
		replacement := &linkClassConfigAllResponse{writeString: func(legacy.Text) error { return failure }, writeObject: func(*auth.WAPTextBuffer) error { t.Fatal("saved Top receiver replaced"); return nil }}
		f.p.Response = func() (auth.WAPMessageResponse, error) { return current, nil }
		f.p.GetLang = func(v legacy.Text) (legacy.Text, error) { current = replacement; return original(v) }
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || err != failure || f.body.String() != "TOP" {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("null-response-rhs-language-failure-precedes-null-check", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		failure := errors.New("GetLang failed")
		f.p.Response = func() (auth.WAPMessageResponse, error) { return nil, nil }
		f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return x("not-written"), failure }
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || err != failure || len(f.writes) != 0 {
			t.Fatal(ended, err)
		}
	})
	t.Run("null-response-checks-after-successful-top-rhs", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.p.Response = func() (auth.WAPMessageResponse, error) { return nil, nil }
		ended, err := RenderWAPLinkClassConfigAll(f.s, f.p)
		var clr *WAPPersonalRenderError
		if ended || !errors.As(err, &clr) || !slices.Equal(f.events, []string{"lang", "top"}) || len(f.body) != 0 {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("backlink-prefix-captured-before-label-mutation-later-fields-live", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.s.INFO = x("OK")
		original := f.p.GetLang
		count := 0
		f.p.GetLang = func(value legacy.Text) (legacy.Text, error) {
			if strings.HasSuffix(value.String(), "|Back to list") {
				count++
				if count == 1 {
					f.s.HTTPStart, f.s.SiteID, f.s.ClassID, f.s.Page, f.s.SID = x("new/"), x("new-site"), x("new-class"), x("new-page"), x("new-sid")
				}
			}
			return original(value)
		}
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); err != nil || ended || count != 2 || !strings.Contains(f.body.String(), "http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw-page&amp;sid=raw-sid") || !strings.Contains(f.body.String(), "new/link/admin_userlistWAP.aspx?siteid=new-site&amp;classid=new-class&amp;page=new-page&amp;sid=new-sid") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("every-original-write-failure-preserves-exact-committed-prefix", func(t *testing.T) {
		for _, wml := range []bool{false, true} {
			want := linkClassConfigAllExpected(wml, true, true)
			for stop := range want {
				f := newLinkClassConfigAllRenderFixture(t)
				if wml {
					f.s.Ver = x("1")
				}
				f.s.INFO = x("OK")
				f.s.User.(*auth.WAPUserModel).ManagerLevel = x("00")
				failure, n := errors.New("Write failed"), 0
				oldString, oldObject := f.response.writeString, f.response.writeObject
				f.response.writeString = func(value legacy.Text) error {
					at := n
					n++
					if at == stop {
						return failure
					}
					return oldString(value)
				}
				f.response.writeObject = func(value *auth.WAPTextBuffer) error {
					at := n
					n++
					if at == stop {
						return failure
					}
					return oldObject(value)
				}
				ended, err := RenderWAPLinkClassConfigAll(f.s, f.p)
				if ended || err != failure || len(f.writes) != stop || n != stop+1 {
					t.Fatal(wml, stop, ended, err, len(f.writes), n)
				}
				for i := range f.writes {
					if !slices.Equal(f.writes[i], x(want[i].value)) {
						t.Fatal(wml, stop, want[i].line, f.writes[i])
					}
				}
			}
		}
	})
	t.Run("vs-failure-after-backlink-before-close-and-down", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		failure := errors.New("GetVS failed")
		f.p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("not-written"), failure }
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || err != failure || !strings.HasSuffix(f.body.String(), "Back to list</a>") || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("missing-vs-stays-pending-not-empty-fallback", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.p.VS = nil
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPLinkPending) || !strings.HasSuffix(f.body.String(), "Back to list</a>") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("down-failure-keeps-all-original-string-writes", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		failure := errors.New("Down failed")
		f.p.Down = func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error) { return f.down, failure }
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || err != failure || len(f.writes) != len(linkClassConfigAllExpected(false, false, false))-1 || !strings.HasSuffix(f.body.String(), "VS</div>") {
			t.Fatal(ended, err, f.body.String())
		}
	})
	t.Run("default-user-model-accessors-and-invalid-frame-boundaries", func(t *testing.T) {
		f := newLinkClassConfigAllRenderFixture(t)
		f.p.UserText = nil
		if ended, err := RenderWAPLinkClassConfigAll(f.s, f.p); ended || err != nil {
			t.Fatal(ended, err)
		}
		for _, s := range []*auth.WAPLinkClassConfigAllState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
			f = newLinkClassConfigAllRenderFixture(t)
			ended, err := RenderWAPLinkClassConfigAll(s, f.p)
			var clr *WAPPersonalRenderError
			if ended || !errors.As(err, &clr) || len(f.events) != 0 {
				t.Fatal(ended, err, f.events)
			}
		}
	})
}
