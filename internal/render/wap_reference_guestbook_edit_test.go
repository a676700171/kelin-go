package render

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type guestbookEditRenderFixture struct {
	s         *auth.WAPReferenceGuestbookEditState
	p         WAPReferenceGuestbookEditRenderSteps
	out       legacy.Text
	converted []legacy.Text
	writes    []legacy.Text
	titles    []string
	events    []string
	before    func(string) error
}

func (f *guestbookEditRenderFixture) visit(name string) error {
	f.events = append(f.events, name)
	if f.before != nil {
		return f.before(name)
	}
	return nil
}

func guestbookEditSourceLang(value, lang string) string {
	parts := strings.Split(value, "|")
	index := 0
	if lang == "tw" {
		index = 1
	} else if lang == "en" {
		index = 2
	}
	return parts[index]
}

func newGuestbookEditRenderFixture(ver string) *guestbookEditRenderFixture {
	x := legacy.TextFromString
	f := &guestbookEditRenderFixture{s: auth.NewWAPReferenceGuestbookEditState(x("saved"), x("12"))}
	s := f.s
	s.Ver, s.Lang, s.SiteID, s.ClassID, s.ToUserID = x(ver), x("cn"), x("1000"), x("9"), x("73")
	s.HTTPStart, s.SID, s.R, s.Face, s.ReID, s.Page, s.LPage = x("/h/"), x("SID"), x("r7"), x("2"), x("11"), x("3"), x("8")
	s.Item = &auth.WAPReferenceGuestbookItem{Content: x("<b>raw&content</b>")}
	s.StrHTML = x("PREEXISTING")
	s.WML = &auth.WAPWMLContext{}
	context := func(w *auth.WAPWMLContext) error {
		if w != s.WML {
			return errors.New("wrong edit WML context")
		}
		return nil
	}
	f.p = WAPReferenceGuestbookEditRenderSteps{
		WAPReferenceGuestbookRenderSteps: WAPReferenceGuestbookRenderSteps{
			WAPBookLockRenderSteps: WAPBookLockRenderSteps{
				GetLang: func(v legacy.Text) (legacy.Text, error) {
					if err := f.visit("lang:" + v.String()); err != nil {
						return nil, err
					}
					return x(guestbookEditSourceLang(v.String(), s.Lang.String())), nil
				},
				Top: func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					if err := f.visit("top"); err != nil {
						return nil, err
					}
					f.titles = append(f.titles, title.String())
					return x("<TOP>"), context(w)
				},
				Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
					if err := f.visit("down"); err != nil {
						return nil, err
					}
					return x("<DOWN>"), context(w)
				},
				Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					if err := f.visit("convert"); err != nil {
						return nil, err
					}
					f.converted = append(f.converted, slices.Clone(v))
					return append(append(x("C{"), v...), '}'), context(w)
				},
				Response: func() (func(legacy.Text) error, error) {
					if err := f.visit("response"); err != nil {
						return nil, err
					}
					return func(v legacy.Text) error {
						if err := f.visit("write"); err != nil {
							return err
						}
						f.writes = append(f.writes, slices.Clone(v))
						f.out = append(f.out, v...)
						return nil
					}, nil
				},
				End: func() error { return f.visit("end") },
			},
		},
		GetReplyActionToken: func() (legacy.Text, error) {
			if err := f.visit("reply-token"); err != nil {
				return nil, err
			}
			return x("REPLY_TOKEN"), nil
		},
		GetDeleteActionToken: func() (legacy.Text, error) {
			if err := f.visit("delete-token"); err != nil {
				return nil, err
			}
			return x("DELETE_TOKEN"), nil
		},
	}
	return f
}

var guestbookEditRenderSurfaces = []struct {
	name   string
	render func(*auth.WAPReferenceGuestbookEditState, WAPReferenceGuestbookEditRenderSteps) (bool, error)
}{
	{"reply", RenderWAPReferenceGuestbookReply},
	{"delete", RenderWAPReferenceGuestbookDelete},
	{"face", RenderWAPReferenceGuestbookFace},
}

// Independent complete-output oracle transcribed from the three pinned CP936 ASPX files.
// It does not call the production renderer, concatenator, field or language helpers.
func guestbookEditSourceOutput(f *guestbookEditRenderFixture, kind string) string {
	s := f.s
	wml, info := s.Ver.String() == "1", s.INFO.String()
	h, site, class, target := s.HTTPStart.String(), s.SiteID.String(), s.ClassID.String(), s.ToUserID.String()
	page, ot, reid, nonce, face, sid := s.Page.String(), s.OT.String(), s.ReID.String(), s.R.String(), s.Face.String(), s.SID.String()
	lang := func(v string) string { return guestbookEditSourceLang(v, s.Lang.String()) }
	var b strings.Builder
	put := func(v ...string) {
		for _, part := range v {
			b.WriteString(part)
		}
	}
	put("<TOP>")
	if s.ERROR == nil || len(s.ERROR) != 0 {
		put(s.ERROR.String(), "<DOWN>")
		return b.String()
	}
	field := func(name, value string) {
		if wml {
			put("<postfield name=\"", name, "\" value=\"", value, "\"/>")
		} else {
			put("<input type=\"hidden\" name=\"", name, "\" value=\"", value, "\"/>")
		}
	}
	root := h + "bbs/userguessbook.aspx?action=class&amp;siteid=" + site + "&amp;classid=" + class
	switch kind {
	case "reply":
		if wml {
			put("<p>")
		} else {
			put("<div class=\"subtitle\">", lang("\u56de\u590d\u7559\u8a00|\u56de\u590d\u7559\u8a00|Replay"), "</div>")
		}
		put(s.ERROR.String())
		if !wml {
			put("<div class=\"tip\">")
		}
		if info == "OK" {
			if wml {
				put("<b>", lang("\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|\u56de\u590d\u7559\u8a00\u6210\u529f\uff01| successfully!"), "</b> <a href=\"", root, "&amp;page=", page, "&amp;ot=", ot, "&amp;touserid=", target, "\">")
			} else {
				put("<b>", lang("\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|\u56de\u590d\u7559\u8a00\u6210\u529f\uff01|replay successfully!"), "</b> <a href=\"", root, "&amp;touserid=", target, "&amp;page=", page, "&amp;ot=", ot, "\">")
			}
			put(lang("\u8fd4\u56de|\u8fd4\u56de|Back"), "</a><br/>")
		} else if info == "NULL" {
			put("<b>", lang("\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|\u5185\u5bb9\u8981\u5927\u4e8e2\u5b57\uff01|Content to more than 2 words!"), "</b><br/>")
		}
		if !wml {
			put("</div><div class=\"content\">")
		}
		put("C{", s.Item.Content.String(), "}")
		if wml {
			put("<br/>--------<br/>")
		} else {
			put("</div><div class=\"content\"><form name=\"f\" action=\"", h, "bbs/userguessbook_re.aspx\" method=\"post\">")
		}
		put(lang("\u56de\u590d\u5185\u5bb9|\u56de\u8907\u5167\u5bb9|Reply Content"), "*:<br/>")
		put("<a href=\"", h, "bbs/userguessbook_pic.aspx?action=class&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;touserid=", target, "&amp;ot=", ot, "&amp;go=", nonce, "&amp;reid=", reid, "\"><img src=\"", h, "bbs/face/", face, ".gif\" alt=\"\u8868\u60c5\"/></a>")
		if wml {
			put("<input type=\"text\"  name=\"content", nonce, "\" value=\"\" maxlength=\"1000\"/><br/><anchor><go href=\"", h, "bbs/userguessbook_re.aspx\" method=\"post\" accept-charset=\"utf-8\">")
		} else {
			put("<textarea name=\"content\" maxlength=\"1000\" rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
		}
		field("action", "gomod")
		field("actiontoken", "REPLY_TOKEN")
		if wml {
			for _, value := range [][2]string{{"reid", reid}, {"classid", class}, {"siteid", site}, {"page", page}, {"ot", ot}, {"face", face}, {"touserid", target}, {"content", "$(content" + nonce + ")"}, {"sid", sid}} {
				field(value[0], value[1])
			}
			put("</go>", lang("\u63d0 \u4ea4|\u63d0 \u4ea4|Submit"), "</anchor><br/><br/><a href=\"", root, "&amp;page=", page, "&amp;ot=", ot, "&amp;touserid=", target, "\">", lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"), "</a></p>")
		} else {
			for _, value := range [][2]string{{"ot", ot}, {"touserid", target}, {"reid", reid}, {"classid", class}, {"siteid", site}, {"page", page}, {"face", face}, {"sid", sid}} {
				field(value[0], value[1])
			}
			put("<input type=\"submit\" name=\"g\" class=\"btn\" value=\"", lang("\u63d0 \u4ea4|\u63d0 \u4ea4|Submit"), "\"/><br/></form></div><div class=\"btBox\"><div class=\"bt1\"><a href=\"", root, "&amp;touserid=", target, "&amp;page=", page, "&amp;ot=", ot, "\">", lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"), "</a></div></div>")
		}
	case "delete":
		if wml {
			put("<p>")
		} else {
			put("<div class=\"subtitle\">", lang("\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete"), "</div>")
		}
		put(s.ERROR.String())
		if s.INFO != nil && info == "" {
			if wml {
				put("<anchor><go href=\"", h, "bbs/userguessbook_del.aspx\" method=\"post\" accept-charset=\"utf-8\">")
			} else {
				put("<div class=\"content\"><form action=\"", h, "bbs/userguessbook_del.aspx\" method=\"post\">")
			}
			for _, value := range [][2]string{{"action", "godel"}, {"actiontoken", "DELETE_TOKEN"}, {"reid", reid}, {"siteid", site}, {"classid", class}, {"touserid", target}, {"page", page}, {"ot", ot}, {"sid", sid}} {
				field(value[0], value[1])
			}
			label := lang("\u786e\u5b9a\u8981\u5220\u9664\u6b64\u7559\u8a00\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u7559\u8a00\u55ce\uff1f\u662f\uff01|Are you sure? YES")
			if wml {
				put("</go>", label, "</anchor><br/>")
			} else {
				put("<input type=\"submit\" class=\"btn\" value=\"", label, "\"/></form></div>")
			}
		} else if info == "OK" {
			if !wml {
				put("<div class=\"tip\">")
			}
			put("<b>", lang("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"), "</b><br/>")
			if !wml {
				put("</div>")
			}
		}
		if wml {
			put("<br/>")
		} else {
			put("<div class=\"btBox\"><div class=\"bt1\">")
		}
		put("<a href=\"", root, "&amp;page=", page, "&amp;touserid=", target, "&amp;ot=", ot, "\">", lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"), "</a>")
		if wml {
			put("</p>")
		} else {
			put("</div></div>")
		}
	case "face":
		path := "userguessbook.aspx?"
		if s.ReID == nil || reid != "" {
			path = "userguessbook_re.aspx?reid=" + reid + "&amp;"
		}
		if wml {
			put("<p>")
		} else {
			put("<div class=\"subtitle\">", lang("\u9009\u62e9\u8868\u60c5|\u9009\u62e9\u8868\u60c5|select face"), "</div>")
		}
		put(s.ERROR.String())
		if !wml {
			put("<div class=\"content\">")
		}
		for i := 0; i < 21; i++ {
			n := strconv.Itoa(i)
			put("<a href=\"", h, "bbs/", path, "action=class&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;touserid=", target, "&amp;face=", n, "&amp;ot=", ot, "&amp;go=", nonce, "\"><img src=\"", h, "bbs/face/", n, ".gif\" alt=\"", n, ".gif\"/></a> ")
		}
		if wml {
			put("<br/>")
		} else {
			put("</div><div class=\"btBox\"><div class=\"bt1\">")
		}
		put("<a href=\"", h, "bbs/", path, "action=class&amp;siteid=", site, "&amp;classid=", class, "&amp;page=", page, "&amp;ot=", ot, "&amp;touserid=", target, "\">", lang("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ebf|Back to list"), "</a>")
		if wml {
			put("</p>")
		} else {
			put("</div></div>")
		}
	}
	put("<DOWN>\r\n\r\n\r\n")
	return b.String()
}

func TestWAPReferenceGuestbookEditRenderCompleteSourceBodies(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces {
		for _, ver := range []string{"1", "4"} {
			for _, lang := range []string{"cn", "tw", "en"} {
				for _, info := range []string{"", "OK", "NULL", "unknown", " "} {
					for _, reid := range []string{"", "11"} {
						for _, ot := range []string{"0", "1"} {
							t.Run(strings.Join([]string{surface.name, ver, lang, info, reid, ot}, "/"), func(t *testing.T) {
								f := newGuestbookEditRenderFixture(ver)
								f.s.Lang, f.s.INFO, f.s.ReID, f.s.OT = legacy.TextFromString(lang), legacy.TextFromString(info), legacy.TextFromString(reid), legacy.TextFromString(ot)
								want := guestbookEditSourceOutput(f, surface.name)
								ended, err := surface.render(f.s, f.p)
								if err != nil || ended || f.out.String() != want {
									t.Fatalf("complete source mismatch ended=%v err=%v\ngot=%q\nwant=%q", ended, err, f.out.String(), want)
								}
								if f.s.StrHTML.String() != "PREEXISTING" || f.s.LPage.String() != "8" {
									t.Fatal("direct-write template changed builder or lpage")
								}
								header := map[string]string{
									"reply":  "\u56de\u590d\u7559\u8a00|\u56de\u590d\u7559\u8a00| Reply",
									"delete": "\u5220\u9664\u7559\u8a00|\u5220\u9664\u7559\u8a00|delete guessbook",
									"face":   "\u9009\u62e9\u8868\u60c5|\u9009\u62e9\u8868\u60c5|select face",
								}[surface.name]
								if !slices.Equal(f.titles, []string{guestbookEditSourceLang(header, lang)}) {
									t.Fatal("header wording or leading space changed", f.titles)
								}
								conversions := 0
								if surface.name == "reply" {
									conversions = 1
								}
								if len(f.converted) != conversions || conversions == 1 && !slices.Equal(f.converted[0], f.s.Item.Content) {
									t.Fatal("content conversion scope changed")
								}
								for _, event := range f.events {
									if event == "end" {
										t.Fatal("normal page reached End")
									}
								}
								if !strings.HasPrefix(f.events[1], "lang:") || !slices.Equal([]string{f.events[0], f.events[2], f.events[3]}, []string{"response", "top", "write"}) {
									t.Fatal("Top receiver order changed", f.events)
								}
								if strings.Contains(f.out.String(), "&amp;sid=") || strings.Contains(f.out.String(), "&amp;lpage=") {
									t.Fatal("ordinary links gained fields")
								}
								if len(f.writes) == 0 || f.writes[len(f.writes)-1].String() != "\r\n\r\n\r\n" {
									t.Fatal("literal tail is not one exact ASPX suffix write")
								}
							})
						}
					}
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRenderErrorEndsBeforeBody(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces {
		for _, ver := range []string{"1", "4"} {
			for _, errorValue := range []legacy.Text{legacy.TextFromString("<RAW&ERROR>"), nil} {
				t.Run(surface.name+"/"+ver+"/"+fmt.Sprint(errorValue == nil), func(t *testing.T) {
					f := newGuestbookEditRenderFixture(ver)
					f.s.ERROR, f.s.Item = errorValue, nil
					f.p.Convert, f.p.GetReplyActionToken, f.p.GetDeleteActionToken = nil, nil, nil
					ended, err := surface.render(f.s, f.p)
					if err != nil || !ended || f.out.String() != "<TOP>"+errorValue.String()+"<DOWN>" || len(f.converted) != 0 || f.s.StrHTML.String() != "PREEXISTING" {
						t.Fatal("error did not terminate directly", err, ended, f.out.String())
					}
					want := []string{"response", f.events[1], "top", "write", "response", "write", "response", "down", "write", "response", "end"}
					if !slices.Equal(f.events, want) {
						t.Fatal("error callback order changed", f.events)
					}
				})
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRenderFailureAtEveryCallback(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces {
		for _, mode := range []string{"wml", "html", "error"} {
			fixture := func() *guestbookEditRenderFixture {
				ver := "4"
				if mode == "wml" {
					ver = "1"
				}
				f := newGuestbookEditRenderFixture(ver)
				if mode == "error" {
					f.s.ERROR = legacy.TextFromString("ERROR")
				}
				return f
			}
			baseline := fixture()
			if _, err := surface.render(baseline.s, baseline.p); err != nil {
				t.Fatal(err)
			}
			for failure := range baseline.events {
				t.Run(fmt.Sprintf("%s/%s/%d/%s", surface.name, mode, failure, baseline.events[failure]), func(t *testing.T) {
					f := fixture()
					sentinel := errors.New("edit callback failure")
					n := 0
					f.before = func(string) error {
						at := n
						n++
						if at == failure {
							return sentinel
						}
						return nil
					}
					_, err := surface.render(f.s, f.p)
					if err != sentinel || !slices.Equal(f.events, baseline.events[:failure+1]) {
						t.Fatal("failure did not stop at source boundary", err, f.events)
					}
					if len(f.writes) > len(baseline.writes) {
						t.Fatal("failed rendering gained writes")
					}
					for i, write := range f.writes {
						if !slices.Equal(write, baseline.writes[i]) {
							t.Fatal("failure changed committed prefix", i)
						}
					}
				})
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRenderTokenReadsLaterFieldsLive(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces[:2] {
		for _, ver := range []string{"1", "4"} {
			f := newGuestbookEditRenderFixture(ver)
			f.before = func(name string) error {
				if name == surface.name+"-token" {
					f.s.ReID, f.s.SiteID, f.s.ToUserID, f.s.Page, f.s.OT, f.s.Face, f.s.SID = legacy.TextFromString("99"), legacy.TextFromString("2000"), legacy.TextFromString("88"), legacy.TextFromString("7"), legacy.TextFromString("1"), legacy.TextFromString("20"), legacy.TextFromString("NEW_SID")
				}
				return nil
			}
			if _, err := surface.render(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			body := f.out.String()
			for _, field := range []string{"name=\"reid\" value=\"99\"", "name=\"siteid\" value=\"2000\"", "name=\"touserid\" value=\"88\"", "name=\"page\" value=\"7\"", "name=\"ot\" value=\"1\"", "name=\"sid\" value=\"NEW_SID\""} {
				if !strings.Contains(body, field) {
					t.Fatal("token-side field snapshotted", surface.name, ver, field)
				}
			}
			if surface.name == "reply" && (!strings.Contains(body, "&amp;reid=11\"><img") || !strings.Contains(body, "bbs/face/2.gif") || !strings.Contains(body, "name=\"face\" value=\"20\"")) {
				t.Fatal("pre-token face link or live hidden face changed", body)
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRenderReceiverAndLanguageCaptureOrder(t *testing.T) {
	f := newGuestbookEditRenderFixture("4")
	f.s.INFO = legacy.TextFromString("OK")
	f.before = func(name string) error {
		if strings.HasPrefix(name, "lang:\u56de\u590d\u7559\u8a00\u6210\u529f") {
			f.s.HTTPStart = legacy.TextFromString("/new/")
		}
		if name == "lang:\u8fd4\u56de|\u8fd4\u56de|Back" {
			f.s.HTTPStart = legacy.TextFromString("/later/")
			f.s.Page = legacy.TextFromString("7")
		}
		return nil
	}
	if _, err := RenderWAPReferenceGuestbookReply(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	body := f.out.String()
	if !strings.Contains(body, "</b> <a href=\"/new/bbs/userguessbook.aspx?action=class&amp;siteid=1000&amp;classid=9&amp;touserid=73&amp;page=3&amp;ot=0\">") || !strings.Contains(body, "<form name=\"f\" action=\"/later/") || !strings.Contains(body, "name=\"page\" value=\"7\"") {
		t.Fatal("language callback changed capture order", body)
	}
	f = newGuestbookEditRenderFixture("4")
	f.before = func(name string) error {
		if name == "response" && slices.Contains(f.events, "top") && !slices.Contains(f.events, "convert") {
			f.s.Item.Content = legacy.TextFromString("<RECEIVER_CHANGED>")
		}
		return nil
	}
	if _, err := RenderWAPReferenceGuestbookReply(f.s, f.p); err != nil || len(f.converted) != 1 || f.converted[0].String() != "<RECEIVER_CHANGED>" {
		t.Fatal("content read preceded Response getter", err, f.converted)
	}
}

func TestWAPReferenceGuestbookEditRenderFacePathCapturedBeforeSubtitle(t *testing.T) {
	f := newGuestbookEditRenderFixture("4")
	f.s.ReID = legacy.TextFromString("11")
	f.before = func(name string) error {
		if name == "lang:\u9009\u62e9\u8868\u60c5|\u9009\u62e9\u8868\u60c5|select face" && slices.Contains(f.events, "top") {
			f.s.ReID, f.s.ToUserID = legacy.TextFromString("99"), legacy.TextFromString("88")
		}
		return nil
	}
	if _, err := RenderWAPReferenceGuestbookFace(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	body := f.out.String()
	if strings.Count(body, "bbs/userguessbook_re.aspx?reid=11&amp;") != 22 || strings.Contains(body, "?reid=99") || strings.Count(body, "&amp;touserid=88") != 22 || strings.Count(body, "<img ") != 21 || strings.Contains(body, "/21.gif") {
		t.Fatal("face local path or exact 0..20 loop changed", body)
	}
}

func TestWAPReferenceGuestbookEditRenderRawUTF16AndNoInventedEncoding(t *testing.T) {
	f := newGuestbookEditRenderFixture("1")
	raw := legacy.Text{0xd800, '&', '<', '"', '$', 0xdc00}
	f.s.Item.Content, f.s.SID = slices.Clone(raw), slices.Clone(raw)
	if _, err := RenderWAPReferenceGuestbookReply(f.s, f.p); err != nil || len(f.converted) != 1 || !slices.Equal(f.converted[0], raw) {
		t.Fatal("ToWML argument lost raw code units", err)
	}
	if !slices.Contains(f.out, uint16(0xd800)) || !slices.Contains(f.out, uint16(0xdc00)) {
		t.Fatal("output lost lone surrogates")
	}
	f = newGuestbookEditRenderFixture("4")
	f.s.SID = legacy.TextFromString("<raw&\"sid>")
	if _, err := RenderWAPReferenceGuestbookDelete(f.s, f.p); err != nil || !strings.Contains(f.out.String(), "name=\"sid\" value=\"<raw&\"sid>\"") {
		t.Fatal("hidden field gained HTML encoding", err, f.out.String())
	}
}

func TestWAPReferenceGuestbookEditRenderNullAndReachedDependencies(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces {
		for _, state := range []*auth.WAPReferenceGuestbookEditState{nil, {}, {WAPReferenceGuestbookState: &auth.WAPReferenceGuestbookState{}}, {WAPReferenceGuestbookState: &auth.WAPReferenceGuestbookState{WAPLoadBodyState: &auth.WAPLoadBodyState{}}}} {
			_, err := surface.render(state, WAPReferenceGuestbookEditRenderSteps{})
			var null *WAPPersonalRenderError
			if !errors.As(err, &null) || null.Kind != "System.NullReferenceException" {
				t.Fatal("null frame changed", surface.name, err)
			}
		}
		for _, missing := range []string{"Top", "Down", "Response", "End"} {
			f := newGuestbookEditRenderFixture("4")
			switch missing {
			case "Top":
				f.p.Top = nil
			case "Down":
				f.p.Down = nil
			case "Response":
				f.p.Response = nil
			case "End":
				f.s.ERROR = legacy.TextFromString("ERROR")
				f.p.End = nil
			}
			if _, err := surface.render(f.s, f.p); !errors.Is(err, auth.ErrWAPReferenceGuestbookPending) {
				t.Fatal("reached dependency not pending", surface.name, missing, err)
			}
		}
		f := newGuestbookEditRenderFixture("4")
		f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
		_, err := surface.render(f.s, f.p)
		var null *WAPPersonalRenderError
		if !errors.As(err, &null) || len(f.events) != 2 || !strings.HasPrefix(f.events[0], "lang:") || f.events[1] != "top" {
			t.Fatal("null receiver skipped argument evaluation", surface.name, err, f.events)
		}
	}
	for _, missing := range []string{"ReplyToken", "DeleteToken", "Convert", "Item"} {
		f := newGuestbookEditRenderFixture("4")
		render := RenderWAPReferenceGuestbookReply
		switch missing {
		case "ReplyToken":
			f.p.GetReplyActionToken = nil
		case "DeleteToken":
			f.p.GetDeleteActionToken = nil
			render = RenderWAPReferenceGuestbookDelete
		case "Convert":
			f.p.Convert = nil
		case "Item":
			f.s.Item = nil
		}
		if _, err := render(f.s, f.p); err == nil {
			t.Fatal("missing reply/delete dependency admitted", missing)
		}
	}
	for _, surface := range guestbookEditRenderSurfaces[1:] {
		f := newGuestbookEditRenderFixture("4")
		f.s.INFO, f.s.Item, f.s.User, f.s.Site, f.s.Class = legacy.TextFromString("OK"), nil, nil, nil, nil
		f.p.GetReplyActionToken, f.p.GetDeleteActionToken, f.p.Convert, f.p.GetVS, f.p.ModelText, f.p.ModelNumber, f.p.IsUserManager, f.p.WEB, f.p.Clear = nil, nil, nil, nil, nil, nil, nil, nil, nil
		if _, err := surface.render(f.s, f.p); err != nil {
			t.Fatal("unreached inherited dependency required", surface.name, err)
		}
	}
}

func TestWAPReferenceGuestbookEditRenderNullInfoAndStrictVersion(t *testing.T) {
	for _, surface := range guestbookEditRenderSurfaces {
		for _, ver := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("01"), legacy.TextFromString("2")} {
			f := newGuestbookEditRenderFixture("4")
			f.s.Ver, f.s.INFO, f.s.ReID = ver, nil, nil
			want := guestbookEditSourceOutput(f, surface.name)
			if ended, err := surface.render(f.s, f.p); err != nil || ended || f.out.String() != want || strings.Contains(f.out.String(), "<postfield ") {
				t.Fatal("null INFO/ReID or nonliteral WML version changed", surface.name, ver, err, ended)
			}
			if surface.name == "delete" && slices.Contains(f.events, "delete-token") {
				t.Fatal("null INFO admitted confirmation")
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRenderPinnedSourceTemplates(t *testing.T) {
	for _, source := range []struct {
		name, hash string
		bytes      int
	}{
		{"userGuessbook_re.aspx", "F744FAC324CAB8E8F713A38D22EEB62F912414DBDEDEE4A62F8CA745EB792F13", 7005},
		{"userGuessBook_del.aspx", "D51962F37019D59047A9170D4E6FC79FE2D5D1DA2C1A8154B9F146E001C7BE97", 4838},
		{"userGuessbook_pic.aspx", "110C9EBF364A62C91944BD5AC4FE53978D0C5CADD79B049DFDEC6F8C2F1B4B0C", 3048},
	} {
		t.Run(source.name, func(t *testing.T) {
			data, err := os.ReadFile("../../reference/new-userguessbook-20261109/" + source.name)
			if err != nil {
				t.Fatal(err)
			}
			if len(data) != source.bytes || fmt.Sprintf("%X", sha256.Sum256(data)) != source.hash {
				t.Fatal("pinned CP936 template identity changed")
			}
			boundary := strings.LastIndex(string(data), "%>")
			if boundary < 0 || string(data[boundary+2:]) != "\r\n\r\n\r\n" || !strings.HasPrefix(string(data), "<%@ Page") {
				t.Fatal("source literal boundary changed")
			}
		})
	}
}
