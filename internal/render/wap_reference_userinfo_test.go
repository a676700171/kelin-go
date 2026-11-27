package render

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type referenceUserInfoRenderCall struct {
	name string
	args []legacy.Text
}

type referenceUserInfoRenderHarness struct {
	s             *auth.WAPReferenceUserInfoState
	p             WAPReferenceUserInfoRenderSteps
	calls         []referenceUserInfoRenderCall
	body          legacy.Text
	failAt        int
	failure       error
	nicknames     []legacy.Text
	nicknameReads int
	session       map[string]any
}

func (h *referenceUserInfoRenderHarness) record(name string, args ...legacy.Text) error {
	copyArgs := make([]legacy.Text, len(args))
	for i, value := range args {
		if value != nil {
			copyArgs[i] = append(legacy.Text{}, value...)
		}
	}
	h.calls = append(h.calls, referenceUserInfoRenderCall{name, copyArgs})
	if h.failAt > 0 && len(h.calls) == h.failAt {
		return h.failure
	}
	return nil
}

func (h *referenceUserInfoRenderHarness) count(name string) int {
	n := 0
	for _, call := range h.calls {
		if call.name == name {
			n++
		}
	}
	return n
}

func (h *referenceUserInfoRenderHarness) find(name string) referenceUserInfoRenderCall {
	for _, call := range h.calls {
		if call.name == name {
			return call
		}
	}
	return referenceUserInfoRenderCall{}
}

func referenceUserInfoRenderNew(t *testing.T) *referenceUserInfoRenderHarness {
	t.Helper()
	txt := legacy.TextFromString
	s, err := auth.NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return txt("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ToUserID, s.UserID, s.ClassID = txt("1000"), txt("42"), txt("0"), txt("9")
	s.SID, s.HTTPStart, s.Lang, s.BackURL = txt("viewer-sid"), txt("https://fixture/"), txt("1"), txt("bbs/book_view.aspx?siteid=1000&x=a b")
	s.Site = &auth.WAPUserModel{Version: txt("site-version"), LvlTimeImg: txt("time-images"), LvlNumer: txt("levels")}
	s.Target = &auth.WAPUserModel{UserID: 42, Nickname: txt("target"), Sex: 1, IsOnline: txt("1"), ZoneCount: 66, Expr: 123, Money: 456, Age: 21, LoginTimes: 789, HeadImg: txt("head.png"), Remark: txt("raw-remark"), IDName: txt("identity"), MoneyName: txt("a.png|b.png")}
	s.IDType, s.Type, s.AdminClass = txt("target-role"), txt("type27"), txt("")
	s.Summary = &auth.WAPReferenceUserInfoSummary{Fans: 7, AlbumCount: 8, RizhiCount: 9, GuessBookCount: 10, ShowClan: txt("<a>clan</a>")}
	h := &referenceUserInfoRenderHarness{s: s, body: legacy.Text{}, failure: errors.New("reference UserInfo render failure"), session: map[string]any{"ActionToken:bbs_guestbook_add:42:1000:9": txt("session-token")}}
	access := auth.WAPUserModelAccessors()
	num := func(n int64) legacy.Text { return txt(strconv.FormatInt(n, 10)) }
	write := func(value legacy.Text) error {
		if err := h.record("Write", value); err != nil {
			return err
		}
		h.body = append(h.body, value...)
		return nil
	}
	h.p = WAPReferenceUserInfoRenderSteps{
		WAPBookLockRenderSteps: WAPBookLockRenderSteps{
			GetLang: func(value legacy.Text) (legacy.Text, error) {
				if err := h.record("GetLang", value); err != nil {
					return nil, err
				}
				parts := strings.Split(value.String(), "|")
				return txt(parts[len(parts)-1]), nil
			},
			Top: func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				if w != h.s.WML {
					t.Fatal("Top context replaced")
				}
				return bookReplyRenderConcat(txt("TOP("), title, txt(")")), h.record("Top", title)
			},
			Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
				if w != h.s.WML {
					t.Fatal("Down context replaced")
				}
				return txt("DOWN"), h.record("Down")
			},
			Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				if w != h.s.WML {
					t.Fatal("ToWML context replaced")
				}
				return bookReplyRenderConcat(txt("WML("), value, txt(")")), h.record("ToWML", value)
			},
			Response: func() (func(legacy.Text) error, error) { return write, h.record("Response") },
			Write:    write,
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			if err := h.record("Text:" + name); err != nil {
				return nil, err
			}
			return access.UserText(model, name)
		},
		UserNumber: func(model any, name string) (int64, error) {
			if model != h.s.Target {
				t.Fatal("number read from viewer/site instead of target")
			}
			if err := h.record("Number:" + name); err != nil {
				return 0, err
			}
			if name == "bbsCount" {
				return 11, nil
			}
			if name == "bbsReCount" {
				return 22, nil
			}
			return access.UserNumber(model, name)
		},
		DisplayNickname: func() (legacy.Text, error) {
			if err := h.record("Nickname"); err != nil {
				return nil, err
			}
			h.nicknameReads++
			if len(h.nicknames) >= h.nicknameReads {
				return h.nicknames[h.nicknameReads-1], nil
			}
			return txt("target"), nil
		},
		MoneyText: func() (legacy.Text, error) {
			if err := h.record("MoneyText"); err != nil {
				return nil, err
			}
			return auth.WAPReferenceUserInfoMoneyText(h.s, auth.WAPReferenceUserInfoPageSteps{})
		},
		AgeText: func() (legacy.Text, error) {
			if err := h.record("AgeText"); err != nil {
				return nil, err
			}
			return auth.WAPReferenceUserInfoAgeText(h.s, auth.WAPReferenceUserInfoPageSteps{})
		},
		MoneyActions: func() (legacy.Text, error) { return txt("BOUND-MONEY-ACTIONS"), h.record("MoneyActions") },
		GuestbookToken: func() (legacy.Text, error) {
			if err := h.record("GuestbookToken"); err != nil {
				return nil, err
			}
			return auth.WAPReferenceUserInfoGuestbookToken(h.s, auth.WAPReferenceActionTokenSteps{
				Get: func(key legacy.Text) (any, error) { return h.session[key.String()], h.record("Session.Get", key) },
				Set: func(key legacy.Text, value any) error {
					if err := h.record("Session.Set", key); err != nil {
						return err
					}
					h.session[key.String()] = value
					return nil
				},
				NewToken: func() (legacy.Text, error) { return txt("new-session-token"), h.record("Guid.NewGuid") },
				ToString: func(value any) (legacy.Text, error) {
					token, ok := value.(legacy.Text)
					if !ok {
						t.Fatal("token not retained as UTF16")
					}
					return token, h.record("Session.ToString")
				},
			})
		},
		HTMLText: func(value legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(txt("HTML("), value, txt(")")), h.record("HTMLText", value)
		},
		Background: func(site, target legacy.Text) (legacy.Text, error) {
			return txt("/bg/target.jpg"), h.record("Background", site, target)
		},
		HeadImage: func(start, head legacy.Text) (legacy.Text, error) {
			return txt("<img src=\"bound-head\"/>"), h.record("HeadImage", start, head)
		},
		MyID: func(id, lang legacy.Text) (legacy.Text, error) { return txt("MY-ID"), h.record("MyID", id, lang) },
		OLTimePic: func(start, levels legacy.Text, times int64) (legacy.Text, error) {
			return txt("OL-IMAGE"), h.record("OLTimePic", start, levels, num(times))
		},
		Level: func(levels legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			return txt("LEVEL"), h.record("Level", levels, num(expr), num(money), typ)
		},
		Handle: func(levels legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
			return txt("HANDLE"), h.record("Handle", levels, num(expr), num(money), typ)
		},
		Medal: func(id, names, limit legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != h.s.WML {
				t.Fatal("Medal context replaced")
			}
			return txt("MEDALS"), h.record("Medal", id, names, limit)
		},
		SiteDefault: func(version legacy.Text, index int32) (legacy.Text, error) {
			return txt("5"), h.record("SiteDefault", version, num(int64(index)))
		},
		DateText: func(date legacy.CLRDateTimeValue, lang legacy.Text, typ int32) (legacy.Text, error) {
			return txt("DATE"), h.record("DateText", num(date.Ticks), lang, num(int64(typ)))
		},
	}
	return h
}

func referenceUserInfoRenderRun(t *testing.T, h *referenceUserInfoRenderHarness) {
	t.Helper()
	ended, err := RenderWAPReferenceUserInfo(h.s, h.p)
	if err != nil || ended {
		t.Fatalf("render = ended %v, error %v", ended, err)
	}
}

func referenceUserInfoRenderContains(t *testing.T, h *referenceUserInfoRenderHarness, want string) {
	t.Helper()
	if !strings.Contains(h.body.String(), want) {
		t.Fatalf("missing rendered fragment %q", want)
	}
}

func TestWAPReferenceUserInfoRenderSourceLiterals(t *testing.T) {
	path := filepath.Join("..", "..", "reference", "new-userinfo-20261109", "UserInfo.aspx")
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("saved reference ASPX is not installed")
	}
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "90640D2DFE1AA3E8EC83DFBFDB791B4B529807DB677589D77B8F9DF88A217033" {
		t.Fatal("reference ASPX differs from pinned source")
	}
	// Decode the UTF-8 signature only after verifying the original source bytes.
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	blocks := regexp.MustCompile(`(?s)<%.*?%>`).FindAllIndex(raw, -1)
	literals, start := []string{}, 0
	for _, block := range blocks {
		literals = append(literals, string(raw[start:block[0]]))
		start = block[1]
	}
	literals = append(literals, string(raw[start:]))
	if !reflect.DeepEqual(literals, wapReferenceUserInfoLiterals[:]) {
		for i := range literals {
			if i >= len(wapReferenceUserInfoLiterals) || literals[i] != wapReferenceUserInfoLiterals[i] {
				t.Fatalf("ASPX literal %d = %q, Go = %q", i, literals[i], wapReferenceUserInfoLiterals[i])
			}
		}
		t.Fatal("ASPX literal count differs")
	}
}

func TestWAPReferenceUserInfoRenderDynamicFieldsAndForms(t *testing.T) {
	h := referenceUserInfoRenderNew(t)
	referenceUserInfoRenderRun(t, h)
	for _, want := range []string{
		"TOP(target Zome)\r\n\r\n\r\n<link",
		"background-image:url(/bg/target.jpg);", "<y>\u7c89\u4e1d:7<br/>\r\n\u4eba\u6c14:66</y>",
		"<a href=\"https://fixture/bbs/userinfomore.aspx?siteid=1000&touserid=42\">target</a>  ",
		"/Template/default/useinfo/mr.png", "WML(raw-remark)",
		"bbs/book_list.aspx?action=search&amp;siteid=1000&amp;classid=0&amp;key=42&amp;type=pub\">11</a>",
		"bbs/book_re_my.aspx?action=class&amp;siteid=1000&amp;classid=0&amp;touserid=42\">22</a>",
		"album/myalbum.aspx?siteid=1000&amp;classid=0&amp;touserid=42\">8</a>",
		"rizhi/book_list.aspx?siteid=1000&classid=0&myfriends=0&touserid=42\">9</a>",
		"bbs/userguessbook.aspx?action=search&amp;siteid=1000&amp;classid=9&amp;touserid=42\">10</a>",
		"42OL-IMAGE", "MEDALS", "123(LEVEL  <a href=\"https://fixture/bbs/tolvlInfo.aspx?siteid=1000&backurl=bbs%2fuserinfo.aspx%3fsiteid%3d1000%26amp%3btouserid%3d0\">HANDLE</a>)",
		"<span>\u5df2\u9690\u85cfBOUND-MONEY-ACTIONS</span>", "target-role", "<a href=\"#\"><a>clan</a></a>",
		"yuehui/book_list.aspx?key=0&type=touserid&action=search&siteid=1000&classid=9",
		"/bbs/messagelist_add.aspx?action=gomod&touseridlist=42&siteid=1000&classid=9",
		"<form name=\"f5\" action=\"https://fixture/bbs/userguessbook.aspx\" method=\"post\">",
		"name=\"content\" maxlength=\"300\"", "name=\"action\" value=\"add\"", "name=\"actiontoken\" value=\"session-token\"",
		"name=\"touserid\" value=\"42\"", "name=\"siteid\" value=\"1000\"", "name=\"classid\" value=\"9\"", "name=\"sid\" value=\"viewer-sid\"",
		"</script>\n\nDOWN\r\n\r\n\r\n",
	} {
		referenceUserInfoRenderContains(t, h, want)
	}
	if h.count("Nickname") != 5 || h.count("MoneyText") != 1 || h.count("MoneyActions") != 1 || h.count("AgeText") != 1 || h.count("GuestbookToken") != 1 {
		t.Fatal("dynamic helpers cached/omitted")
	}
	for name, want := range map[string][]string{
		"Background": {"1000", "42"}, "HeadImage": {"https://fixture/", "head.png"},
		"OLTimePic": {"https://fixture/", "time-images", "789"}, "Level": {"levels", "123", "456", "type27"},
		"Handle": {"levels", "123", "456", "type27"}, "Medal": {"42", "a.png|b.png", "5"},
		"SiteDefault": {"site-version", "47"}, "MyID": {"identity", "1"},
	} {
		call := h.find(name)
		if len(call.args) != len(want) {
			t.Fatal(call)
		}
		for i, value := range want {
			if !slices.Equal(call.args[i], legacy.TextFromString(value)) {
				t.Fatalf("%s arg%d = %v", name, i, call.args[i])
			}
		}
	}
}

func TestWAPReferenceUserInfoRenderNicknameEvaluationOrder(t *testing.T) {
	h := referenceUserInfoRenderNew(t)
	h.nicknames = []legacy.Text{legacy.TextFromString("one"), legacy.TextFromString("two"), legacy.TextFromString("three"), legacy.TextFromString("four"), legacy.TextFromString("five")}
	referenceUserInfoRenderRun(t, h)
	if !slices.Equal(h.find("GetLang").args[0], legacy.TextFromString("one\u7a7a\u95f4|two\u7a7a\u95f4|three Zome")) {
		t.Fatal("showTop precomputed nickname once")
	}
	wantCalls := []string{"Response", "Nickname", "Nickname", "Nickname", "GetLang", "Top", "Write"}
	if len(h.calls) < len(wantCalls) {
		t.Fatal("first Top call prefix is incomplete")
	}
	for i, name := range wantCalls {
		if h.calls[i].name != name {
			t.Fatalf("first Top call %d = %s, want %s", i, h.calls[i].name, name)
		}
	}
	if !strings.HasPrefix(h.body.String(), "TOP(three Zome)") {
		t.Fatal("directive-only whitespace leaked into original HTTP prefix")
	}
	referenceUserInfoRenderContains(t, h, "four\u7684\u4e2a\u4eba\u7a7a\u95f4")
	referenceUserInfoRenderContains(t, h, "\">five</a>  ")
	for i, call := range h.calls {
		if call.name == "Nickname" && i > 0 && h.calls[i-1].name == "Response" {
			return
		}
	}
	t.Fatal("Response receiver was not acquired before expression helpers")
}

func TestWAPReferenceUserInfoRenderLiveFrameReadOrder(t *testing.T) {
	t.Run("self-after-Top", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		original := h.p.Top
		h.p.Top = func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			value, err := original(title, w)
			h.s.UserID = legacy.TextFromString("42")
			return value, err
		}
		referenceUserInfoRenderRun(t, h)
		referenceUserInfoRenderContains(t, h, "\u6211\u7684\u52a8\u6001")
		referenceUserInfoRenderContains(t, h, "onclick=\"window.open('https://fixture/background/book_list.aspx")
	})
	t.Run("background-rechecks-literal-self", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		h.s.UserID = legacy.TextFromString("42")
		original := h.p.DisplayNickname
		h.p.DisplayNickname = func() (legacy.Text, error) {
			value, err := original()
			if h.nicknameReads == 4 {
				h.s.UserID = legacy.TextFromString("17")
			}
			return value, err
		}
		referenceUserInfoRenderRun(t, h)
		referenceUserInfoRenderContains(t, h, "\u6211\u7684\u52a8\u6001")
		if strings.Contains(h.body.String(), "background/book_list.aspx") {
			t.Fatal("later background branch reused earlier self decision")
		}
	})
	t.Run("field-read-after-Response-receiver", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		original := h.p.Response
		changed := false
		h.p.Response = func() (func(legacy.Text) error, error) {
			if !changed && strings.HasSuffix(h.body.String(), wapReferenceUserInfoLiterals[41]) {
				h.s.IDType, changed = legacy.TextFromString("late-role"), true
			}
			return original()
		}
		referenceUserInfoRenderRun(t, h)
		if !changed {
			t.Fatal("field boundary not exercised")
		}
		referenceUserInfoRenderContains(t, h, "<span>late-role</span>")
	})
}

func TestWAPReferenceUserInfoRenderViewerIsolationAndStyle(t *testing.T) {
	shared := referenceUserInfoRenderNew(t).s.Summary
	for _, tc := range []struct {
		name, viewer           string
		admin, sensitive, self bool
	}{
		{"guest", "0", false, false, false}, {"member", "17", false, false, false},
		{"self", "42", false, true, true}, {"admin", "17", true, true, false},
		{"numeric-self-not-literal", "00042", false, true, false},
	} {
		for _, unified := range []bool{false, true} {
			t.Run(tc.name+"-unified-"+strconv.FormatBool(unified), func(t *testing.T) {
				h := referenceUserInfoRenderNew(t)
				h.s.UserID, h.s.IsAdmin, h.s.CanViewSensitiveInfo, h.s.Summary = legacy.TextFromString(tc.viewer), tc.admin, tc.sensitive, shared
				h.p.UnifiedStyle = unified
				h.session["ActionToken:bbs_guestbook_add:42:1000:9"] = legacy.TextFromString(tc.name + "-token")
				referenceUserInfoRenderRun(t, h)
				body := h.body.String()
				if strings.Contains(body, "xinzhang/book_view_my.aspx") != tc.admin {
					t.Fatal("admin links not scoped to current viewer")
				}
				if strings.Contains(body, "background/book_list.aspx") != tc.self || strings.Contains(body, "bbs/ModifyNick.aspx") != tc.self {
					t.Fatal("numeric self replaced literal template branch")
				}
				if tc.sensitive {
					referenceUserInfoRenderContains(t, h, "<span>456BOUND-MONEY-ACTIONS</span>")
				} else {
					referenceUserInfoRenderContains(t, h, "<span>\u5df2\u9690\u85cfBOUND-MONEY-ACTIONS</span>")
				}
				if tc.self {
					referenceUserInfoRenderContains(t, h, "\u6211\u7684\u52a8\u6001")
				} else {
					referenceUserInfoRenderContains(t, h, "\u4ed6\u7684\u52a8\u6001")
				}
				referenceUserInfoRenderContains(t, h, "name=\"actiontoken\" value=\""+tc.name+"-token\"")
				for _, modern := range []string{"cdnjs.cloudflare.com", "modern/modern.css", "modern/integration.css", "kl-runtime-topbar", "kl-modern-userinfo", "modern/modern.js"} {
					if strings.Contains(body, modern) == unified {
						t.Fatalf("modern asset %s opt-in isolation", modern)
					}
				}
				if h.s.Summary != shared {
					t.Fatal("render replaced shared public summary")
				}
			})
		}
	}
}

func TestWAPReferenceUserInfoRenderSexAndOnlineBranches(t *testing.T) {
	for _, tc := range []struct {
		sex                   int64
		online, icon, pronoun string
		sexReads, onlineReads int
	}{
		{1, "1", "mr.png", "\u4ed6", 3, 1}, {1, "0", "mr-off.png", "\u4ed6", 4, 2},
		{0, "1", "miss.png", "\u5979", 6, 1}, {0, "0", "miss-off.png", "\u5979", 6, 1},
		{2, "1", "miss-off.png", "TA", 6, 0},
	} {
		t.Run(fmt.Sprintf("%d-%s", tc.sex, tc.online), func(t *testing.T) {
			h := referenceUserInfoRenderNew(t)
			model := h.s.Target.(*auth.WAPUserModel)
			model.Sex, model.IsOnline = tc.sex, legacy.TextFromString(tc.online)
			referenceUserInfoRenderRun(t, h)
			referenceUserInfoRenderContains(t, h, "/Template/default/useinfo/"+tc.icon)
			referenceUserInfoRenderContains(t, h, tc.pronoun+"\u7684\u52a8\u6001")
			if h.count("Number:sex") != tc.sexReads || h.count("Text:isonline") != tc.onlineReads {
				t.Fatalf("sex/online reads = %d/%d", h.count("Number:sex"), h.count("Text:isonline"))
			}
		})
	}
}

func TestWAPReferenceUserInfoRenderListsNullEmptyAndDeadBuilder(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run("empty-"+strconv.FormatBool(empty), func(t *testing.T) {
			h := referenceUserInfoRenderNew(t)
			if empty {
				h.s.Summary.Logs, h.s.Summary.Rizhi, h.s.Summary.Album, h.s.Summary.Guestbook = []auth.WAPReferenceUserInfoItem{}, []auth.WAPReferenceUserInfoItem{}, []auth.WAPReferenceUserInfoItem{}, []auth.WAPReferenceUserInfoItem{}
			}
			referenceUserInfoRenderRun(t, h)
			for _, text := range []string{"(\u6682\u65e0\u52a8\u6001)", "(\u6682\u65e0\u5fae\u535a)", "(\u6682\u65e0\u76f8\u7247)<br/>"} {
				if strings.Contains(h.body.String(), text) == empty {
					t.Fatal("nil/empty placeholder changed")
				}
			}
			if strings.Contains(h.body.String(), "(\u6682\u65e0\u7559\u8a00)") {
				t.Fatal("dead StringBuilder guestbook text added to Response")
			}
			if empty {
				if len(h.s.StrHTML) != 0 || h.count("ToWML") != 2 {
					t.Fatal("empty guestbook must still convert empty string")
				}
			} else if !slices.Equal(h.s.StrHTML, legacy.TextFromString("(\u6682\u65e0\u7559\u8a00)<br/>")) || h.count("ToWML") != 1 {
				t.Fatal("null guestbook builder side effect")
			}
		})
	}
	t.Run("populated", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		txt := legacy.TextFromString
		longTitle := append(txt(strings.Repeat("x", 19)), 0xD83D, 0xDE00)
		h.s.Summary.Logs = []auth.WAPReferenceUserInfoItem{{LogInfo: txt("<a href='[sid]'>raw</a>[sid]"), OperTime: legacy.CLRDateTimeValue{Ticks: 123}}}
		h.s.Summary.Rizhi = []auth.WAPReferenceUserInfoItem{{ID: 71, ClassID: 3, Title: longTitle}, {ID: 72, ClassID: 4, Title: nil}}
		h.s.Summary.Album = []auth.WAPReferenceUserInfoItem{{ID: 81, ClassID: 5, Image: txt("../raw.png")}}
		h.s.Summary.Guestbook = []auth.WAPReferenceUserInfoItem{{Content: txt("<b>raw</b>")}, {Content: nil}}
		referenceUserInfoRenderRun(t, h)
		referenceUserInfoRenderContains(t, h, "DATE\u524d<a href='viewer-sid'>raw</a>viewer-sid<br/>")
		if !slices.Equal(h.find("HTMLText").args[0], longTitle[:20]) {
			t.Fatal("microblog title not UTF16 truncated before HTMLText")
		}
		if !slices.Equal(h.s.Summary.Rizhi[0].Title, longTitle) || h.s.Summary.Rizhi[1].Title != nil {
			t.Fatal("cached summary title mutated")
		}
		referenceUserInfoRenderContains(t, h, "rizhi/book_view.aspx?siteid=1000&amp;classid=4&amp;id=72\">HTML()</a><br/>")
		referenceUserInfoRenderContains(t, h, "album/book_view.aspx?siteid=1000&amp;classid=5&amp;id=81\"><img src=\"https://fixture/album/../raw.png\" alt=\"load...\"/></a> \r\n")
		referenceUserInfoRenderContains(t, h, "WML(<div class=\"userinfoliuyan\"><b>raw</b></div><div class=\"userinfoliuyan\"></div>)")
		if !slices.Equal(h.s.StrHTML, txt("<br/>")) {
			t.Fatal("album dead builder append lost")
		}
	})
}

func TestWAPReferenceUserInfoRenderHelperFailurePrefixes(t *testing.T) {
	configure := func(h *referenceUserInfoRenderHarness) {
		h.s.IsAdmin, h.s.CanViewSensitiveInfo, h.s.AdminClass = true, true, legacy.TextFromString("admin-links")
		h.s.Summary.Logs = []auth.WAPReferenceUserInfoItem{{LogInfo: legacy.TextFromString("[sid]")}}
		h.s.Summary.Rizhi = []auth.WAPReferenceUserInfoItem{{ID: 1, Title: legacy.TextFromString("title")}}
		h.s.Summary.Album = []auth.WAPReferenceUserInfoItem{{ID: 2, Image: legacy.TextFromString("img")}}
		h.s.Summary.Guestbook = []auth.WAPReferenceUserInfoItem{{Content: legacy.TextFromString("message")}}
	}
	baseline := referenceUserInfoRenderNew(t)
	configure(baseline)
	referenceUserInfoRenderRun(t, baseline)
	for index, call := range baseline.calls {
		if call.name == "Response" || call.name == "Write" {
			continue
		}
		t.Run(strconv.Itoa(index+1)+"-"+call.name, func(t *testing.T) {
			h := referenceUserInfoRenderNew(t)
			configure(h)
			h.failAt = index + 1
			ended, err := RenderWAPReferenceUserInfo(h.s, h.p)
			if ended || !errors.Is(err, h.failure) {
				t.Fatalf("render callback failure = %v, %v", ended, err)
			}
			if !reflect.DeepEqual(h.calls, baseline.calls[:index+1]) {
				t.Fatal("failed helper continued/reordered")
			}
			prefix := legacy.Text{}
			for _, previous := range baseline.calls[:index] {
				if previous.name == "Write" {
					prefix = append(prefix, previous.args[0]...)
				}
			}
			if !slices.Equal(h.body, prefix) {
				t.Fatal("earlier output cleared/failed helper wrote")
			}
		})
	}
}

func TestWAPReferenceUserInfoRenderSessionTokenIsNotSummaryCached(t *testing.T) {
	h := referenceUserInfoRenderNew(t)
	h.session = map[string]any{}
	referenceUserInfoRenderRun(t, h)
	referenceUserInfoRenderContains(t, h, "name=\"actiontoken\" value=\"new-session-token\"")
	if h.count("Guid.NewGuid") != 1 || h.count("Session.Set") != 1 {
		t.Fatal("missing token was not stored in real bound Session helper")
	}
	key := h.find("Session.Set").args[0]
	if !slices.Equal(key, legacy.TextFromString("ActionToken:bbs_guestbook_add:42:1000:9")) {
		t.Fatal("guestbook namespace/object order changed")
	}
	for _, fail := range []string{"Guid.NewGuid", "Session.Set"} {
		t.Run(fail, func(t *testing.T) {
			f := referenceUserInfoRenderNew(t)
			f.session = map[string]any{}
			for index, call := range h.calls {
				if call.name == fail {
					f.failAt = index + 1
					break
				}
			}
			_, err := RenderWAPReferenceUserInfo(f.s, f.p)
			if !errors.Is(err, f.failure) {
				t.Fatal(err)
			}
			if strings.Contains(f.body.String(), "new-session-token") {
				t.Fatal("token rendered after its failed creation/write")
			}
		})
	}
}

func TestWAPReferenceUserInfoRenderNullModelsAndPendingHelpers(t *testing.T) {
	for name, state := range map[string]*auth.WAPReferenceUserInfoState{"nil": nil, "no-base": {}, "no-sid": {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		t.Run(name, func(t *testing.T) {
			_, err := RenderWAPReferenceUserInfo(state, WAPReferenceUserInfoRenderSteps{})
			var clr *WAPPersonalRenderError
			if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
				t.Fatal(err)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		clear func(*WAPReferenceUserInfoRenderSteps)
	}{
		{"Nickname", func(p *WAPReferenceUserInfoRenderSteps) { p.DisplayNickname = nil }},
		{"Top", func(p *WAPReferenceUserInfoRenderSteps) { p.Top = nil }},
		{"Background", func(p *WAPReferenceUserInfoRenderSteps) { p.Background = nil }},
		{"HeadImage", func(p *WAPReferenceUserInfoRenderSteps) { p.HeadImage = nil }},
		{"Convert", func(p *WAPReferenceUserInfoRenderSteps) { p.Convert = nil }},
		{"OLTimePic", func(p *WAPReferenceUserInfoRenderSteps) { p.OLTimePic = nil }},
		{"SiteDefault", func(p *WAPReferenceUserInfoRenderSteps) { p.SiteDefault = nil }},
		{"Medal", func(p *WAPReferenceUserInfoRenderSteps) { p.Medal = nil }},
		{"Level", func(p *WAPReferenceUserInfoRenderSteps) { p.Level = nil }},
		{"Handle", func(p *WAPReferenceUserInfoRenderSteps) { p.Handle = nil }},
		{"MoneyText", func(p *WAPReferenceUserInfoRenderSteps) { p.MoneyText = nil }},
		{"MoneyActions", func(p *WAPReferenceUserInfoRenderSteps) { p.MoneyActions = nil }},
		{"MyID", func(p *WAPReferenceUserInfoRenderSteps) { p.MyID = nil }},
		{"AgeText", func(p *WAPReferenceUserInfoRenderSteps) { p.AgeText = nil }},
		{"Token", func(p *WAPReferenceUserInfoRenderSteps) { p.GuestbookToken = nil }},
		{"Down", func(p *WAPReferenceUserInfoRenderSteps) { p.Down = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := referenceUserInfoRenderNew(t)
			tc.clear(&h.p)
			if _, err := RenderWAPReferenceUserInfo(h.s, h.p); !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
				t.Fatal(err)
			}
		})
	}
	t.Run("dead-list-helpers-not-required", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		h.p.DateText, h.p.HTMLText = nil, nil
		referenceUserInfoRenderRun(t, h)
	})
	t.Run("typed-null-target", func(t *testing.T) {
		h := referenceUserInfoRenderNew(t)
		h.s.Target = (*auth.WAPUserModel)(nil)
		_, err := RenderWAPReferenceUserInfo(h.s, h.p)
		var clr *WAPPersonalRenderError
		if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
			t.Fatal(err)
		}
	})
}
