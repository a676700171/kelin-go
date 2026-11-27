package render

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type albumBookViewRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPAlbumBookViewState
	p WAPAlbumBookViewRenderSteps
}

func newAlbumBookViewRenderFixture(ver string, reference bool, web string) *albumBookViewRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPAlbumBookViewState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.ID, s.LPage = x("/root/"), x("10"), x("20"), x("30"), x("4")
	s.SID, s.UserID, s.R = x("SID"), x("55"), x("R17")
	s.Class = &auth.WAPClassModel{Position: x("right")}
	s.Book = &auth.WAPAlbumBook{Title: x("TITLE<&>"), Author: x("AUTHOR<&>"), MakerID: 55,
		Clicks: 9, Replies: 5, SmallType: 8, Date: legacy.CLRDateTimeValue{Ticks: 101}}
	s.Files = []*auth.WAPAlbumBook{{File: x("one.jpg"), Ext: x("jpg")}, {File: x("two.png"), Ext: x("png")}}
	s.Ad = &auth.WAPAdShowModel{ThreeShowTop: x("ADTOP"), ThreeShowDown: x("ADDOWN")}
	s.Content, s.LinkURL, s.ERROR, s.INFO = x("INTRO<&>"), x("PAGE"), x("ERROR"), x("OK")
	*s.PreNextTitle = x("PRE")
	s.K = 1
	s.Replies = []*auth.WAPAlbumReply{
		{ID: 71, UserID: 61, Nickname: x("NICK1"), Content: x("12345678901"), Date: legacy.CLRDateTimeValue{Ticks: 201}},
		{ID: 72, UserID: 62, Nickname: x("NICK2"), Content: x("short"), Date: legacy.CLRDateTimeValue{Ticks: 202}},
	}
	f := &albumBookViewRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPAlbumBookViewRenderSteps{
		WAPBookLockRenderSteps: b.p,
		ReferenceTemplate:      reference,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{slices.Clone(v)}})
			return bookReplyRenderConcat(x("ENC["), v, x("]")), nil
		},
		DateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "date"})
			return x("DATE(" + strconv.FormatInt(v.Ticks, 10) + ")"), nil
		},
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "vs"})
			return x("VS"), nil
		},
		RewriteOpen: func() (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "rewrite"})
			return x("0"), nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			b.events = append(b.events, bookLockRenderEvent{"index", []legacy.Text{slices.Clone(source), slices.Clone(value)}})
			// This fixture's ASCII marker has no culture-specific equivalences.
			for i := 0; i+len(value) <= len(source); i++ {
				if slices.Equal(source[i:i+len(value)], value) {
					return i, nil
				}
			}
			return -1, nil
		},
	}
	return f
}

func (f *albumBookViewRenderFixture) stages() []string {
	result := make([]string, len(f.events))
	for i, event := range f.events {
		result[i] = event.Stage
	}
	return result
}

func albumBookViewExpectedBody(wml, reference, owner, info bool, rows string, custom bool) string {
	var b strings.Builder
	put := func(value string) { b.WriteString(value) }
	sid, modern := "&amp;sid=SID", reference && !wml
	if reference {
		sid = ""
	}
	back1 := "ENC[album/book_view.aspx?siteid=10&classid=20&id=30]"
	back2 := "ENC[album/book_view.aspx?siteid=10&classid=20&amp;id=30]"
	if wml {
		put("<p align=\"right\">ADTOP<br/>")
	} else if reference {
		put("<!--web-->ADTOP")
	} else {
		put("ADTOP")
	}
	if info {
		if wml {
			put("<b>\u5c06\u7b2c\u4e00\u5f20\u56fe\u7247\u8bbe\u7f6e\u6210\u6211\u7684\u5934\u50cf\u6210\u529f\uff01</b><br/>")
		} else {
			put("<div class=\"tip\">\u5c06\u7b2c\u4e00\u5f20\u56fe\u7247\u8bbe\u7f6e\u6210\u6211\u7684\u5934\u50cf\u6210\u529f\uff01</div>")
		}
	}
	if wml {
		put("<b>TITLE<&></b><br/>")
	} else if reference {
		put("<div class=\"subtitle\">TITLE<&></div><div class=\"content\">")
	} else {
		put("<div class=\"title\">TITLE<&></div><div class=\"subtitle\">")
	}
	if modern {
		put("<a class=\"urlbtn\" href=\"/root/bbs/userinfo.aspx?siteid=10&amp;touserid=55&amp;backurl=" + back1 + "\">AUTHOR<&></a> \u4e0a\u4f20\u4e8eDATE(101) ")
		put("&nbsp;&nbsp; (9)<span class=\"right\"><a class=\"urlbtn\" href=\"/root/album/myalbum.aspx?siteid=10&amp;classid=0&amp;touserid=55&amp;backurl=" + back2 + "\">TA\u7684\u76f8\u518c</a></span><br/>")
		put("INTRO<&><br/>PAGE<div id=\"KL_margin\"style=\"margin:8px;\"></div>")
	} else {
		put("<a href=\"/root/bbs/userinfo.aspx?siteid=10&amp;touserid=55&amp;backurl=" + back1 + sid + "\">AUTHOR<&></a>\u4e0a\u4f20\u4e8eDATE(101)<br/>")
		put("[<a href=\"/root/album/myalbum.aspx?siteid=10&amp;classid=0&amp;touserid=55&amp;backurl=" + back2 + sid + "\">TA\u7684\u76f8\u518c</a>] \u4eba\u6c14:9<br/>\u7b80\u4ecb:INTRO<&><br/>")
		if !wml {
			put("</div>")
		}
		put("PAGE")
		if !wml {
			put("<div class=\"content\">")
		}
	}
	for i, file := range []string{"one.jpg", "two.png"} {
		avatar := "<a href=\"/root/album/book_view.aspx?siteid=10&amp;classid=20&amp;id=30&amp;action=addhead" + sid + "\">\u8bbe\u4e3a\u6211\u7684\u5934\u50cf</a>"
		if i == 0 && owner && !modern {
			put("[" + avatar + "]<br/>")
		}
		put("<img src=\"/root/album/" + file + "\" alt=\"load...\"/><br/>")
		if modern {
			put("<div class=\"btBox\"><div class=\"bt1\">")
		}
		put("<a href=\"/root/album/picDIY.aspx?siteid=10&amp;classid=20&amp;id=30&amp;path=ENC[album\\" + file + "]" + sid + "\">\u81ea\u5b9a\u4e49\u4e0b\u8f7d(" + file[4:] + ")</a><br/><br/>")
		if modern {
			put("</div></div>")
			if i == 0 && owner {
				put("<div class=\"btBox\"><div class=\"bt1\">" + avatar + "<br/></div></div>")
			}
		}
	}
	if !wml {
		put("</div>")
	}
	put("PRE")
	if modern {
		put("<div class=\"subtitle\">\u6211\u8981\u8bc4\u8bba</div><div class=\"content\"><form name=\"re\" action=\"/root/album/book_re.aspx\" method=\"post\">")
		put("<textarea name=\"content\"  rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
	} else if wml {
		put("\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/><input type=\"text\" name=\"conR17tent\" value=\"\" maxlength=\"200\"/><br/>")
		put("<anchor><go href=\"/root/album/book_re.aspx\" method=\"post\" accept-charset=\"utf-8\">")
	} else {
		put("<div class=\"topre\"><form name=\"re\" action=\"/root/album/book_re.aspx\" method=\"post\">\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/><input type=\"text\" name=\"content\" value=\"\"/><br/>")
	}
	field := func(name, value string) {
		prefix := "<input type=\"hidden\""
		if wml {
			prefix = "<postfield"
		}
		put(prefix + " name=\"" + name + "\" value=\"" + value + "\"/>")
	}
	field("action", "add")
	field("id", "30")
	field("siteid", "10")
	field("lpage", "4")
	if wml {
		field("content", "$(conR17tent)")
	}
	field("classid", "20")
	field("sid", "SID")
	field("backurl", back1)
	if wml {
		put("</go>\u53d1\u8868\u8bc4\u8bba</anchor><br/>")
	} else if modern {
		put("<input type=\"submit\" name=\"go\" class=\"btn\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form><br/>")
	} else {
		put("<input type=\"submit\" name=\"go\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form><br/>")
	}
	if rows == "rows" {
		if modern {
			put("<div class=\"line1\">[4\u697c] <a href=\"/root/bbs/userinfo.aspx?siteid=10&amp;touserid=61&amp;id=71&amp;backurl=\">NICK1</a>:12345678901<span class=\"right\">DATE(201)</span></div>")
			put("<div class=\"line2\">[3\u697c] <a href=\"/root/bbs/userinfo.aspx?siteid=10&amp;touserid=62&amp;id=72&amp;backurl=\">NICK2</a>:short<span class=\"right\">DATE(202)</span></div>")
		} else {
			put("[4\u697c]123456789...(DATE(201))<br/>[3\u697c]short(DATE(202))<br/>")
		}
	}
	if rows == "nil" {
		if modern {
			put("<div class=\"tip\">\u6682\u65e0\u8bc4\u8bba\uff01</div>")
		} else {
			put("\u6682\u65e0\u8bc4\u8bba\uff01<br/>")
		}
	} else {
		if modern {
			put("<div class=\"bt1\">")
		}
		put("<a href=\"/root/album/book_re.aspx?pageback=&amp;getTotal=5&amp;id=30&amp;classid=20&amp;siteid=10" + sid + "\">\u66f4\u591a\u8bc4\u8bba(5)</a>")
		if modern {
			put("</div>")
		} else {
			put("<br/>")
		}
	}
	if !wml {
		put("</div>")
	}
	if custom {
		return b.String()
	}
	put("ADDOWN")
	if wml {
		put("<br/>")
	} else if !reference {
		put("<div class=\"mylink\">")
	}
	if owner {
		if modern {
			put("<div class=\"btBox\"><div class=\"bt2\">")
		}
		put("<a href=\"/root/album/myalbum.aspx?siteid=10&amp;classid=0&amp;touserid=55" + sid + "\">\u6211\u7684\u76f8\u518c</a> ")
		put("<a href=\"/root/album/albumlist.aspx?siteid=10&amp;classid=0&amp;touserid=55&amp;smalltypeid=8" + sid + "\">\u5217\u8868\u7ba1\u7406</a><br/>")
		if modern {
			put("</div></div>")
		}
	}
	if modern {
		put("<div class=\"btBox\"><div class=\"bt2\">")
	}
	put("<a href=\"/root/album/book_list.aspx?siteid=10&amp;classid=20&amp;page=4" + sid + "\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
	put("<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=0" + sid + "\">\u8fd4\u56de\u9996\u9875</a>")
	if !modern {
		put("VS")
	}
	if modern {
		put("</div></div>")
	} else if !wml {
		put("</div>")
	}
	put("ERROR")
	if wml {
		put("</p>")
	}
	return b.String()
}

func TestWAPAlbumBookViewRenderFullTemplates(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, owner := range []bool{false, true} {
				for _, info := range []bool{false, true} {
					for _, rows := range []string{"rows", "nil", "empty"} {
						name := strconv.FormatBool(reference) + "/" + ver + "/" + strconv.FormatBool(owner) + "/" + strconv.FormatBool(info) + "/" + rows
						t.Run(name, func(t *testing.T) {
							f := newAlbumBookViewRenderFixture(ver, reference, "")
							if !owner {
								f.s.UserID = x("055")
							}
							if !info {
								f.s.INFO = nil
							}
							if rows == "nil" {
								f.s.Replies = nil
							} else if rows == "empty" {
								f.s.Replies = []*auth.WAPAlbumReply{}
							}
							body := albumBookViewExpectedBody(ver == "1", reference, owner, info, rows, false)
							ended, err := RenderWAPAlbumBookView(f.s, f.p)
							want := "response-prefix:TOP[TITLE<&>]C[" + body + "]DOWN\r\n"
							if ended || err != nil || f.output.String() != want || f.s.HTML.String() != body {
								t.Fatal("template/body/write boundary", ended, err, f.output.String(), want)
							}
							wantK, wantDates := int32(1), 1
							if rows == "rows" {
								wantK, wantDates = 3, 3
							}
							counts := map[string]int{}
							var encoded []string
							for _, event := range f.events {
								counts[event.Stage]++
								if event.Stage == "encode" {
									encoded = append(encoded, event.Values[0].String())
								}
							}
							wantEncoded := []string{"album/book_view.aspx?siteid=10&classid=20&id=30", "album/book_view.aspx?siteid=10&classid=20&amp;id=30", "album\\one.jpg", "album\\two.png", "album/book_view.aspx?siteid=10&classid=20&id=30"}
							if !reflect.DeepEqual(encoded, wantEncoded) || counts["date"] != wantDates || f.s.K != wantK || counts["write"] != 4 || counts["convert"] != 1 || counts["lang"] != 0 {
								t.Fatal("exact encodings and callback counts", encoded, counts, f.s.K)
							}
							if (counts["rewrite"] == 1) != (reference && ver != "1") || (counts["vs"] == 0) != (reference && ver != "1") || (counts["web"] == 1) != (ver != "1") {
								t.Fatal("only reached version dependencies", counts)
							}
						})
					}
				}
			}
		}
	}
}

func TestWAPAlbumBookViewRenderCustomReplaceAndFirstMarker(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
			f := newAlbumBookViewRenderFixture("2", reference, web)
			marker := "<div class=\"title\">"
			if reference {
				marker = "<!--web-->"
			}
			*f.s.HTML = x("SEED" + marker + "EARLY")
			body := marker + "EARLY" + albumBookViewExpectedBody(false, reference, true, true, "rows", true)
			want := x(strings.ReplaceAll(web, "[view]", body))
			f.p.GetVS, f.p.RewriteOpen, f.p.Down = nil, nil, nil
			f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if !slices.Equal(v, want) || wml != f.s.WML || len(f.output) != 0 {
					t.Fatal("first marker, then Clear, replace all slots, then ToWML", v.String())
				}
				return bookReplyRenderConcat(x("CONVERTED[view]"), v), nil
			}
			ended, err := RenderWAPAlbumBookView(f.s, f.p)
			if !ended || err != nil || !slices.Equal(f.output, bookReplyRenderConcat(x("CONVERTED[view]"), want)) {
				t.Fatal("custom termination and no recursive replacement", ended, err, f.output.String())
			}
			if !strings.HasSuffix(strings.Join(f.stages(), ","), "web,index,response,clear,response,write,response,end") || strings.Contains(f.s.HTML.String(), "ADDOWN") || strings.Contains(f.s.HTML.String(), "ERROR") {
				t.Fatal("custom must stop before footer/error/down", f.stages(), f.s.HTML.String())
			}
		}
		f := newAlbumBookViewRenderFixture("2", reference, "[view]")
		*f.s.HTML = x("CULTURAL-PREFIX")
		f.p.IndexOf = func(source, marker legacy.Text) (int, error) {
			if !strings.HasPrefix(source.String(), "CULTURAL-PREFIX") {
				t.Fatal("IndexOf receives the builder snapshot")
			}
			changed := x("CHANGED")
			f.s.HTML = &changed
			return 0, nil
		}
		if ended, err := RenderWAPAlbumBookView(f.s, f.p); !ended || err != nil || !strings.HasPrefix(f.output.String(), "C[CULTURAL-PREFIX") || strings.Contains(f.output.String(), "CHANGED") {
			t.Fatal("use supplied cultural index and pre-index snapshot", ended, err, f.output.String())
		}
	}
}

func TestWAPAlbumBookViewRenderCustomFailureBoundaries(t *testing.T) {
	sentinel := errors.New("index-error")
	for _, tc := range []struct {
		name  string
		alter func(*albumBookViewRenderFixture)
		want  error
		clear bool
	}{
		{"missing-index", func(f *albumBookViewRenderFixture) { f.p.IndexOf = nil }, auth.ErrWAPAlbumBookViewPending, false},
		{"index-error", func(f *albumBookViewRenderFixture) {
			f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, sentinel }
		}, sentinel, false},
		{"negative-index", func(f *albumBookViewRenderFixture) {
			f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
		}, nil, false},
		{"past-end-index", func(f *albumBookViewRenderFixture) {
			f.p.IndexOf = func(v legacy.Text, _ legacy.Text) (int, error) { return len(v) + 1, nil }
		}, nil, false},
		{"null-web", func(f *albumBookViewRenderFixture) { f.web = nil }, nil, true},
		{"null-builder", func(f *albumBookViewRenderFixture) {
			f.p.WEB = func(legacy.Text) (legacy.Text, error) { f.s.HTML = nil; return f.web, nil }
		}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumBookViewRenderFixture("2", true, "[view]")
			tc.alter(f)
			f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				t.Fatal("failed substring or Replace must precede ToWML")
				return nil, nil
			}
			ended, err := RenderWAPAlbumBookView(f.s, f.p)
			if ended || err == nil || f.s.K != 3 || (len(f.output) == 0) != tc.clear {
				t.Fatal("custom exception/response prefix", ended, err, f.s.K, f.output.String())
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("reached pending/helper error", err, tc.want)
			}
			if tc.want == nil {
				var clr *WAPPersonalRenderError
				if !errors.As(err, &clr) {
					t.Fatal("CLR null/substring failure", err)
				}
			}
		})
	}
	f := newAlbumBookViewRenderFixture("2", false, "[view]")
	f.p.End = func() error { return sentinel }
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); !ended || !errors.Is(err, sentinel) || strings.Contains(f.output.String(), "DOWN") {
		t.Fatal("End callback error still terminates", ended, err)
	}
}

func TestWAPAlbumBookViewRenderAppendReceiverAndLateReads(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookViewRenderFixture("2", false, "")
	old, replacement := f.s.HTML, x("REPLACEMENT")
	encode, calls := f.p.URLEncode, 0
	f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		calls++
		if calls == 1 {
			if v.String() != "album/book_view.aspx?siteid=10&classid=20&id=30" {
				t.Fatal("pre-callback backurl", v.String())
			}
			f.s.HTML = &replacement
			f.s.HTTPStart, f.s.SiteID, f.s.SID = x("/next/"), x("11"), x("NEXT")
			f.s.Book.Author, f.s.Book.Date = x("LATER-AUTHOR"), legacy.CLRDateTimeValue{Ticks: 999}
		}
		return encode(v)
	}
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil || f.s.HTML != &replacement || calls != 5 {
		t.Fatal(ended, err, calls)
	}
	want := "<a href=\"/root/bbs/userinfo.aspx?siteid=10&amp;touserid=55&amp;backurl=ENC[album/book_view.aspx?siteid=10&classid=20&id=30]&amp;sid=NEXT\">LATER-AUTHOR</a>\u4e0a\u4f20\u4e8eDATE(999)<br/>"
	if !strings.HasSuffix(old.String(), want) || !strings.HasPrefix(replacement.String(), "REPLACEMENT[<a href=\"/next/album/myalbum.aspx?siteid=11") || strings.Contains(f.output.String(), "LATER-AUTHOR") {
		t.Fatal("Append uses old receiver but subsequent statements use new builder", old.String(), replacement.String(), f.output.String())
	}

	f = newAlbumBookViewRenderFixture("1", false, "")
	old, replacement = f.s.HTML, x("VS-REPLACEMENT")
	f.p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) {
		f.s.HTML = &replacement
		return x("LATE-VS"), nil
	}
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil || !strings.HasSuffix(old.String(), "LATE-VS") || replacement.String() != "VS-REPLACEMENTERROR</p>" || !strings.Contains(f.output.String(), "C[VS-REPLACEMENTERROR</p>]") {
		t.Fatal("GetVS append receiver and later ERROR builder", ended, err, old.String(), replacement.String())
	}
}

func TestWAPAlbumBookViewRenderUTF16AndReplyFailureProgress(t *testing.T) {
	x := legacy.TextFromString
	long := append(x("12345678"), 0xd83d, 0xde00, 'X')
	short := append(x("12345678"), 0xd83d, 0xde00)
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			f := newAlbumBookViewRenderFixture(ver, reference, "")
			f.s.Replies[0].Content, f.s.Replies[1].Content = long, short
			if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil {
				t.Fatal(ended, err)
			}
			want := bookReplyRenderConcat(long[:9], x("...("))
			if reference && ver != "1" {
				want = bookReplyRenderConcat(long, x("<span"))
			}
			if !myAlbumContainsText(f.output, want) || !myAlbumContainsText(f.output, short) {
				t.Fatal("truncate only >10 UTF16 units, retain raw surrogate split", f.output)
			}
			f = newAlbumBookViewRenderFixture(ver, reference, "")
			f.s.Replies[0].Content = nil
			ended, err := RenderWAPAlbumBookView(f.s, f.p)
			if reference && ver != "1" {
				if ended || err != nil || f.s.K != 3 {
					t.Fatal("second HTML concatenates null content", ended, err, f.s.K)
				}
			} else if ended || err == nil || f.s.K != 1 || !strings.HasSuffix(f.s.HTML.String(), "[4\u697c]") {
				t.Fatal("Length null throws after floor append and before k++", ended, err, f.s.K, f.s.HTML.String())
			}
		}
	}
	sentinel := errors.New("second-reply-date")
	for _, reference := range []bool{false, true} {
		f := newAlbumBookViewRenderFixture("2", reference, "")
		date := f.p.DateText
		f.p.DateText = func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			if v.Ticks == 202 {
				return nil, sentinel
			}
			return date(v)
		}
		if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || !errors.Is(err, sentinel) || f.s.K != 2 || strings.Contains(f.s.HTML.String(), "short") || f.output.String() != "response-prefix:TOP[TITLE<&>]" {
			t.Fatal("only complete rows advance k; failing Append contributes no content", ended, err, f.s.K, f.s.HTML.String())
		}
	}
}

func TestWAPAlbumBookViewRenderContentNullWhitespaceAndPreNext(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, content := range []legacy.Text{nil, x(""), x(" \t\u00a0")} {
				f := newAlbumBookViewRenderFixture(ver, reference, "")
				f.s.Content, f.s.PreNextTitle, f.s.Files = content, nil, nil
				ended, err := RenderWAPAlbumBookView(f.s, f.p)
				if ver == "1" && content == nil {
					if ended || err == nil {
						t.Fatal("WML Trim null must fail", ended, err)
					}
					continue
				}
				if ended || err != nil || strings.Contains(f.output.String(), "PRE") || strings.Contains(f.output.String(), "<img ") || strings.Contains(f.output.String(), "action=addhead") {
					t.Fatal("null Append(object) and null file list", ended, err, f.output.String())
				}
				if (strings.Contains(f.output.String(), "PAGE")) != (ver != "1") || strings.Contains(f.output.String(), "\u7b80\u4ecb:") != (ver != "1" && !reference && (content == nil || len(content) > 0)) {
					t.Fatal("Trim versus != empty versus unconditional content", f.output.String())
				}
			}
		}
	}
	f := newAlbumBookViewRenderFixture("1", false, "")
	f.s.PreNextTitle, f.s.Files = f.s.HTML, nil
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil || strings.Count(f.s.HTML.String(), "<p align=\"right\">") != 2 {
		t.Fatal("Append self builder uses snapshot", ended, err, f.s.HTML.String())
	}
}

func TestWAPAlbumBookViewRenderRewriteAtFooterAndReachedDependencies(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookViewRenderFixture("2", true, "")
	f.p.GetVS = nil
	f.p.RewriteOpen = func() (legacy.Text, error) {
		if !strings.HasSuffix(f.s.HTML.String(), "<div class=\"btBox\"><div class=\"bt2\">") || !strings.Contains(f.s.HTML.String(), "ADDOWN") || !strings.Contains(f.s.HTML.String(), "smalltypeid=8") || strings.Contains(f.s.HTML.String(), "ERROR") {
			t.Fatal("rewrite must remain between owner footer and return links", f.s.HTML.String())
		}
		f.s.ClassID, f.s.LPage, f.s.SiteID = x("21"), x("6"), x("11")
		return x("1"), nil
	}
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil || !strings.Contains(f.output.String(), "/root/albumlist-21-6.html") || !strings.Contains(f.output.String(), "/root/wapindex-11-0.html") {
		t.Fatal("late static rewrite read and late URL fields", ended, err, f.output.String())
	}
	for _, reference := range []bool{false, true} {
		f = newAlbumBookViewRenderFixture("1", reference, "")
		f.p.WEB, f.p.IndexOf, f.p.RewriteOpen, f.p.Clear, f.p.End = nil, nil, nil, nil, nil
		if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil {
			t.Fatal("WML must not require HTML-only dependencies", ended, err)
		}
	}
	f = newAlbumBookViewRenderFixture("2", false, "")
	f.p.RewriteOpen, f.p.IndexOf, f.p.Clear, f.p.End = nil, nil, nil, nil
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil {
		t.Fatal("first normal HTML does not read rewrite/custom helpers", ended, err)
	}
	f = newAlbumBookViewRenderFixture("2", true, "")
	f.p.RewriteOpen = nil
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPAlbumBookViewPending) || !strings.HasSuffix(f.s.HTML.String(), "<div class=\"btBox\"><div class=\"bt2\">") || f.output.String() != "response-prefix:TOP[TITLE<&>]" {
		t.Fatal("missing rewrite fails only at reached footer", ended, err, f.s.HTML.String())
	}
}

func TestWAPAlbumBookViewRenderResponseOrderAndBufferedERROR(t *testing.T) {
	x := legacy.TextFromString
	sentinel := errors.New("response-error")
	f := newAlbumBookViewRenderFixture("2", false, "")
	f.s.Book = nil
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, sentinel }
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || !errors.Is(err, sentinel) {
		t.Fatal("Response getter precedes book title dereference", ended, err)
	}
	f = newAlbumBookViewRenderFixture("2", false, "")
	topCalled := false
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { topCalled = true; return nil, nil }
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err == nil || !topCalled {
		t.Fatal("null Response receiver is checked after showTop", ended, err, topCalled)
	}
	f = newAlbumBookViewRenderFixture("2", false, "")
	top := f.p.Top
	f.p.Top = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		f.s.Ver, f.s.Book.Title = x("1"), x("LATER-TITLE")
		return top(v, wml)
	}
	f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if !strings.HasPrefix(v.String(), "<p align=\"right\">") || !strings.Contains(v.String(), "LATER-TITLE") || !strings.HasSuffix(v.String(), "ERROR</p>") {
			t.Fatal("late branch/title plus ERROR within the whole converted body", v.String())
		}
		return nil, sentinel
	}
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || !errors.Is(err, sentinel) || f.output.String() != "response-prefix:TOP[TITLE<&>]" || slices.Contains(f.stages(), "down") {
		t.Fatal("body conversion failure preserves only the immediate header", ended, err, f.output.String())
	}
	for _, state := range []*auth.WAPAlbumBookViewState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if ended, err := RenderWAPAlbumBookView(state, WAPAlbumBookViewRenderSteps{}); ended || err == nil {
			t.Fatal("null render frame", ended, err)
		}
	}
}

func TestWAPAlbumBookViewRenderOwnerAndNullModelBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, user := range []legacy.Text{nil, x(""), x("055"), x("55 "), x("55")} {
				f := newAlbumBookViewRenderFixture(ver, reference, "")
				f.s.UserID = user
				ended, err := RenderWAPAlbumBookView(f.s, f.p)
				owner := user != nil && user.String() == "55"
				if ended || err != nil || strings.Contains(f.output.String(), "action=addhead") != owner || strings.Contains(f.output.String(), "smalltypeid=8") != owner || !strings.Contains(f.output.String(), "\u5934\u50cf\u6210\u529f") {
					t.Fatal("exact MakerID.ToString owner comparison independent from INFO", user, ended, err, f.output.String())
				}
			}
			f := newAlbumBookViewRenderFixture(ver, reference, "")
			f.s.Ad.ThreeShowTop, f.s.Ad.ThreeShowDown = nil, nil
			if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err != nil {
				t.Fatal("null ad strings are concatenated, not dereferenced", ended, err)
			}
			if ver == "1" && !strings.HasPrefix(f.s.HTML.String(), "<p align=\"right\"><br/>") {
				t.Fatal("null != empty preserves WML ad break", f.s.HTML.String())
			}
			f = newAlbumBookViewRenderFixture(ver, reference, "")
			f.s.Ad = nil
			if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err == nil || f.output.String() != "response-prefix:TOP[TITLE<&>]" {
				t.Fatal("null ad model fails after immediate header", ended, err)
			}
			f = newAlbumBookViewRenderFixture(ver, reference, "")
			f.s.Files[0] = nil
			if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err == nil || strings.Contains(f.s.HTML.String(), "action=addhead") != !(reference && ver != "1") {
				t.Fatal("avatar-before-image versus image-before-avatar null row", ended, err, f.s.HTML.String())
			}
		}
	}
	f := newAlbumBookViewRenderFixture("2", false, "")
	old := f.s.HTML
	f.s.HTML = nil
	if ended, err := RenderWAPAlbumBookView(f.s, f.p); ended || err == nil || len(*old) != 0 || f.output.String() != "response-prefix:TOP[TITLE<&>]" {
		t.Fatal("null builder is not preflighted before showTop", ended, err)
	}
}
