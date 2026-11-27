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

type albumListRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPAlbumListState
	p WAPAlbumListRenderSteps
}

func newAlbumListRenderFixture(ver, web string, reference bool) *albumListRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPAlbumListState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("/root/"), x("1000"), x("42"), x("SID<&>")
	s.UserID, s.ToUserID, s.SmallTypeID = x("55"), x("55"), x("20")
	s.Key, s.BackURL, s.ERROR = x("key\"<&>"), x("back?x=1&amp;y=2"), x("ERROR<&>")
	s.LinkTOP, s.LinkURL = x("TOPLINK<raw>"), x("PAGELINK<raw>")
	s.Index, s.KK, s.CurrentPage = 7, 2, 3
	s.Book = &auth.WAPAlbumListSubject{ID: 20, Name: x("category<&>")}
	s.List = []*auth.WAPMyAlbumPhoto{
		{ID: 3, ClassID: 91, SmallType: 21, IsHidden: 1, Clicks: 8, Replies: 4,
			Title: x("one<&>"), Image: x("upload/thumb1.jpg"), File: x("| upload/one.jpg || \t |upload/'two<&.png|"), Date: legacy.CLRDateTimeValue{Ticks: 13}},
		{ID: 2, ClassID: 92, SmallType: 22, Title: x("two"), Image: x("upload/thumb2.jpg"), File: x(""), Date: legacy.CLRDateTimeValue{Ticks: 23}},
	}
	f := &albumListRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPAlbumListRenderSteps{
		WAPBookLockRenderSteps: b.p,
		ReferenceTemplate:      reference,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{slices.Clone(v)}})
			return bookReplyRenderConcat(x("ENC["), v, x("]")), nil
		},
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "vs"})
			return x("VS"), nil
		},
		DateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "date"})
			return x("DATE(" + strconv.FormatInt(v.Ticks, 10) + ")"), nil
		},
	}
	return f
}

const albumListCopyScript = "<input id=\"copy_content\" type=\"text\" value=\"\"  style=\"position: absolute;top: 0;left: 0;opacity: 0;z-index: -10;\"/>" +
	"<script type=\"text/javascript\">function copyContent(ElementObj){var clickContent = ElementObj;  " +
	"var inputElement =  document.getElementById(\"copy_content\");inputElement.value = clickContent;" +
	"inputElement.select();document.execCommand(\"Copy\");alert('\u5df2\u590d\u5236'); }</script>"

func albumListExpectedBody(reference, wml, owner, custom bool, listKind string) string {
	sid := "&amp;sid=SID<&>"
	if reference {
		sid = ""
	}
	body := "<p align=\"left\">"
	if !wml {
		body = "<div class=\"title\">category<&></div><div class=\"subtitle\">"
		if reference {
			body = "<div class=\"subtitle\">category<&></div><div class=\"content\">"
		}
	}
	if owner {
		if reference && !wml {
			body += "<div class=\"bt1\">"
		}
		body += "<a href=\"/root/album/admin_WAPadd.aspx?siteid=1000&amp;classid=0&amp;smalltypeid=20" + sid + "\">\u4e0a\u4f20\u672c\u5206\u7c7b\u76f8\u7247</a>"
		if reference && !wml {
			body += "</div>"
		}
		body += "<br/>"
	}
	if !wml {
		body += "<form name=\"f\" action=\"/root/album/albumlist.aspx\" method=\"post\">"
	}
	body += "\u5173\u952e\u5b57:<input type=\"text\" name=\"key\" value=\"key\"<&>\" size=\"5\"/>"
	if wml {
		body += "<anchor><go href=\"/root/album/albumlist.aspx\" method=\"get\" accept-charset=\"utf-8\">"
	}
	fields := [][2]string{{"action", "class"}, {"siteid", "1000"}, {"classid", "42"}, {"touserid", "55"}}
	if wml {
		fields = append(fields, [2]string{"key", "$(key)"})
	}
	fields = append(fields, [2]string{"backurl", "back?x=1&amp;y=2"}, [2]string{"smalltypeid", "20"}, [2]string{"sid", "SID<&>"})
	for _, field := range fields {
		prefix := "<input type=\"hidden\""
		if wml {
			prefix = "<postfield"
		}
		body += prefix + " name=\"" + field[0] + "\" value=\"" + field[1] + "\" />"
	}
	if wml {
		body += "</go>L[\u641c\u7d22|\u641c\u7d22|Search]</anchor><br/>---------<br/>"
	} else {
		body += "<input type=\"submit\" name=\"f\" value=\"L[\u641c\u7d22|\u641c\u7d22|Search]\"/></form></div>"
	}
	body += "TOPLINK<raw>"
	if listKind == "rows" {
		for i, row := range [][7]string{{"3", "91", "21", "one<&>", "8", "4", "13"}, {"2", "92", "22", "two", "0", "0", "23"}} {
			if !wml {
				body += "<div class=\"line" + strconv.Itoa(i+1) + "\">"
			}
			body += strconv.Itoa(9+i*2) + "."
			if i == 0 {
				body += "[\u9690]"
			}
			body += "<a href=\"/root/album/book_view.aspx?siteid=1000&amp;classid=" + row[1] + "&amp;id=" + row[0] + sid + "\">" + row[3] + "(" + row[4] + "\u9605/" + row[5] + "\u8bc4)</a><br/>"
			if owner {
				open, next, move, modify, remove, close := "[<a href=\"", "<a href=\"", "\u8f6c", "\u4fee", "\u5220", "]<br/>"
				if reference && !wml {
					open, next = "<a class=\"urlbtn\" href=\"", "<a class=\"urlbtn\" href=\""
					move, modify, remove, close = "\u8f6c\u79fb", "\u4fee\u6539", "\u5220\u9664", " "
				}
				body += open + "/root/album/albumlist_change.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;smalltypeid=" + row[2] + "&amp;id=" + row[0] + "&amp;toclassid=" + row[1] + "&amp;page=3&amp;backurl=ENC[back?x=1&amp;y=2]" + sid + "\">" + move + "</a>." +
					next + "/root/album/albumlist_mod.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;smalltypeid=20&amp;id=" + row[0] + "&amp;backurl=&amp;page=3" + sid + "\">" + modify + "</a>." +
					next + "/root/album/albumlist_del.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;smalltypeid=20&amp;id=" + row[0] + "&amp;backurl=ENC[back?x=1&amp;y=2]&amp;page=3" + sid + "\">" + remove + "</a>" + close
				if reference && !wml {
					body += "<span class=\"right\">\u4e0a\u4f20\u4e8eDATE(" + row[6] + ")</span>"
				}
			}
			if reference && !wml {
				if i == 0 {
					for _, file := range []string{" upload/one.jpg ", "upload/'two<&.png"} {
						body += "<input type='text' value='/album/" + file + "' style='width:180px'>&nbsp;&nbsp;<a href=\"javascript:copyContent('/album/" + file + "');\" >\u70b9\u51fb\u590d\u5236</a><br/>" +
							"<p align=\"left\"><img width=\"300px\" height=\"300px\" src=\"/root/album/" + file + "\" alt=\"load...\"/></p>"
					}
				}
				body += " </div>"
			} else {
				body += "<img src=\"/root/album/upload/thumb" + strconv.Itoa(i+1) + ".jpg\" alt=\"load...\"/><br/>\u4e0a\u4f20\u4e8eDATE(" + row[6] + ")"
				if wml {
					body += "<br/>"
				} else {
					body += "</div>"
				}
			}
		}
	} else if listKind == "nil" {
		if wml {
			body += "\u6ca1\u6709\u8bb0\u5f55<br/>"
		} else {
			body += "<div class=\"tip\">\u6ca1\u6709\u8bb0\u5f55</div>"
		}
	}
	body += "PAGELINK<raw>"
	if !wml {
		if reference {
			body += albumListCopyScript + "<div class=\"btBox\"><div class=\"bt2\">"
		} else {
			body += "<div class=\"mylink\">"
		}
	}
	body += "<a href=\"/root/album/myalbum.aspx?siteid=1000&amp;classid=0&amp;touserid=55&amp;backurl=ENC[back?x=1&amp;y=2]" + sid + "\">\u8fd4\u56de\u4e0a\u7ea7</a> "
	if wml || reference || !custom {
		body += "<a href=\"/root/wapindex.aspx?siteid=1000&amp;classid=0" + sid + "\">\u8fd4\u56de\u9996\u9875</a>"
		if wml || !reference {
			body += "VS"
		}
	}
	if wml {
		return body + "</p>"
	}
	if reference {
		return body + "</div></div>"
	}
	return body + "</div>"
}

func TestWAPAlbumListRenderProfilesFullBody(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2", "5"} {
			for _, kind := range []string{"rows", "nil", "empty"} {
				for _, owner := range []bool{false, true} {
					name := strconv.FormatBool(reference) + "/" + ver + "/" + kind + "/" + strconv.FormatBool(owner)
					t.Run(name, func(t *testing.T) {
						f := newAlbumListRenderFixture(ver, "", reference)
						if !owner {
							f.s.UserID = legacy.TextFromString("56")
						}
						if kind == "nil" {
							f.s.List = nil
						} else if kind == "empty" {
							f.s.List = []*auth.WAPMyAlbumPhoto{}
						}
						ended, err := RenderWAPAlbumList(f.s, f.p)
						want := "response-prefix:TOP[category<&>]" + albumListExpectedBody(reference, ver == "1", owner, false, kind) + "ERROR<&>DOWN\r\n\r\n\r\n"
						if ended || err != nil || !slices.Equal(f.output, legacy.TextFromString(want)) {
							t.Fatalf("ended=%v err=%v\ngot %q\nwant %q", ended, err, f.output.String(), want)
						}
						wantIndex, dates, encodes := int64(7), 0, 1
						if kind == "rows" {
							wantIndex = 11
							if ver == "1" || !reference || owner {
								dates = 2
							}
							if owner {
								encodes = 5
							}
						}
						counts := map[string]int{}
						for _, e := range f.events {
							counts[e.Stage]++
							if e.Stage == "web" && e.Values[0].String() != "42" {
								t.Fatal("ShowWEB_list receives current classid", e)
							}
						}
						if f.s.Index != wantIndex || counts["date"] != dates || counts["encode"] != encodes {
							t.Fatal("index/date/encoding boundaries", f.s.Index, counts)
						}
					})
				}
			}
		}
	}
}

func TestWAPAlbumListRenderTitleBeforeResponseAndCached(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, small string
		book        *auth.WAPAlbumListSubject
		want        legacy.Text
	}{
		{"default", "0", &auth.WAPAlbumListSubject{Name: x("ignored")}, x("L[\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709||]")},
		{"missing", "20", nil, x("")},
		{"null-name", "20", &auth.WAPAlbumListSubject{}, nil},
		{"leading-zero", "00", &auth.WAPAlbumListSubject{Name: x("category")}, x("category")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumListRenderFixture("2", "", false)
			f.s.SmallTypeID, f.s.Book, f.s.List = x(tc.small), tc.book, []*auth.WAPMyAlbumPhoto{}
			top := f.p.Top
			f.p.Top = func(title legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if !reflect.DeepEqual(title, tc.want) {
					t.Fatal("title null/empty/default distinction", title, tc.want)
				}
				f.s.Book = &auth.WAPAlbumListSubject{Name: x("MUTATED")}
				return top(title, wml)
			}
			if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err != nil {
				t.Fatal(ended, err)
			}
			if !strings.Contains(f.output.String(), "<div class=\"title\">"+tc.want.String()+"</div>") || strings.Contains(f.output.String(), "MUTATED") {
				t.Fatal("HTML must reuse the title local", f.output.String())
			}
			if tc.small == "0" && (f.events[0].Stage != "lang" || f.events[0].Values[0].String() != "\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709||" || f.events[1].Stage != "response") {
				t.Fatal("title translation with empty alternatives precedes Response", f.events[:2])
			}
		})
	}
}

func TestWAPAlbumListRenderCustomWEBReplaceBeforeToWML(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
			f := newAlbumListRenderFixture("2", web, reference)
			f.p.GetVS, f.p.Down = nil, nil
			body := albumListExpectedBody(reference, false, true, true, "rows")
			wantInput := x(strings.ReplaceAll(web, "[view]", body))
			f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
				if !slices.Equal(v, wantInput) || wml != f.s.WML || len(f.output) != 0 {
					t.Fatal("Clear then replace all original slots before ToWML", v.String())
				}
				return bookReplyRenderConcat(x("CONVERTED[view]"), v), nil
			}
			ended, err := RenderWAPAlbumList(f.s, f.p)
			if !ended || err != nil || !slices.Equal(f.output, bookReplyRenderConcat(x("CONVERTED[view]"), wantInput)) {
				t.Fatal("conversion-created slots must not be replaced", ended, err, f.output.String())
			}
			if strings.Contains(f.output.String(), "ERROR") || strings.Contains(f.output.String(), "DOWN") || strings.Contains(f.output.String(), "TOP[") {
				t.Fatal("custom Clear/End boundary", f.output.String())
			}
		}
		f := newAlbumListRenderFixture("2", "[view]/[view]", reference)
		raw := legacy.Text{0xd800, '<', '&', 0xdc00}
		f.s.List[0].Title = bookReplyRenderConcat(raw, x("[view]"))
		f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			if !myAlbumContainsText(v, raw) || strings.Count(v.String(), "[view]") != 2 {
				t.Fatal("inserted raw UTF16 and slots must not be escaped or recursively replaced")
			}
			return slices.Clone(v), nil
		}
		if ended, err := RenderWAPAlbumList(f.s, f.p); !ended || err != nil {
			t.Fatal(ended, err)
		}
	}
}

func TestWAPAlbumListRenderOwnerExactEquality(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		user, target legacy.Text
		owner        bool
	}{
		{x("55"), x("55"), true}, {x("055"), x("55"), false}, {x("A"), x("a"), false},
		{nil, nil, true}, {nil, x(""), false}, {x(""), x(""), true},
	} {
		for _, reference := range []bool{false, true} {
			for _, ver := range []string{"1", "2"} {
				f := newAlbumListRenderFixture(ver, "", reference)
				f.s.UserID, f.s.ToUserID = tc.user, tc.target
				if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err != nil {
					t.Fatal(ended, err)
				}
				if strings.Contains(f.output.String(), "album/admin_WAPadd.aspx") != tc.owner || strings.Contains(f.output.String(), "album/albumlist_del.aspx") != tc.owner ||
					strings.Contains(f.output.String(), "DATE(13)") != (ver == "1" || !reference || tc.owner) {
					t.Fatal("owner-only controls and reference HTML date", f.output.String())
				}
			}
		}
	}
}

func TestWAPAlbumListRenderFileSplitAndNullBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name  string
		file  legacy.Text
		count int
		null  bool
	}{
		{"null", nil, 0, true}, {"empty", x(""), 0, false}, {"empty-parts", x("| ||\t|\u00a0|"), 0, false},
		{"spaces-retained", x(" a || b |"), 2, false}, {"raw-utf16", legacy.Text{0xd800, '\'', '<', '&', 0xdc00}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumListRenderFixture("2", "", true)
			f.s.UserID, f.s.List = x("other"), f.s.List[:1]
			f.s.List[0].File, f.p.DateText = tc.file, nil
			ended, err := RenderWAPAlbumList(f.s, f.p)
			if ended || (err != nil) != tc.null || f.s.Index != 9 {
				t.Fatal("null file versus split entries", ended, err, f.s.Index)
			}
			if tc.null {
				var clr *WAPPersonalRenderError
				if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || f.output.String() != "response-prefix:TOP[category<&>]" {
					t.Fatal("File.Split null fails before body write", err, f.output.String())
				}
				return
			}
			out := f.output.String()
			if strings.Count(out, "<img ") != tc.count || strings.Contains(out, "thumb1.jpg") || !strings.Contains(out, albumListCopyScript) {
				t.Fatal("no fallback and unconditional script", out)
			}
			if tc.name == "spaces-retained" && (!strings.Contains(out, "value='/album/ a '") || !strings.Contains(out, "copyContent('/album/ b ')") || !strings.Contains(out, "src=\"/root/album/ a \"")) {
				t.Fatal("Trim must not replace displayed fragment", out)
			}
			if tc.name == "raw-utf16" && !myAlbumContainsText(f.output, tc.file) {
				t.Fatal("file UTF16 must remain raw")
			}
		})
	}
	for _, tc := range []struct {
		ver       string
		reference bool
	}{{"1", false}, {"1", true}, {"2", false}} {
		f := newAlbumListRenderFixture(tc.ver, "", tc.reference)
		f.s.List[0].File = nil
		if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err != nil || !strings.Contains(f.output.String(), "thumb1.jpg") {
			t.Fatal("first HTML and all WML use book_img, not File", ended, err)
		}
	}
}

func TestWAPAlbumListRenderFailureOrderAndReachedCallbacks(t *testing.T) {
	sentinel := errors.New("date-error")
	for _, tc := range []struct {
		name  string
		alter func(*albumListRenderFixture)
		want  error
		index int64
	}{
		{"nil-row", func(f *albumListRenderFixture) { f.s.List[0] = nil }, nil, 9},
		{"owner-date-before-null-file", func(f *albumListRenderFixture) {
			f.s.List[0].File = nil
			f.p.DateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, sentinel }
		}, sentinel, 9},
		{"owner-encode-before-date", func(f *albumListRenderFixture) { f.p.URLEncode, f.p.DateText = nil, nil }, auth.ErrWAPAlbumListPending, 9},
		{"owner-date-pending", func(f *albumListRenderFixture) { f.p.DateText = nil }, auth.ErrWAPAlbumListPending, 9},
		{"WEB", func(f *albumListRenderFixture) { f.p.WEB = nil }, auth.ErrWAPAlbumListPending, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumListRenderFixture("2", "", true)
			tc.alter(f)
			ended, err := RenderWAPAlbumList(f.s, f.p)
			if ended || err == nil || f.s.Index != tc.index || f.output.String() != "response-prefix:TOP[category<&>]" {
				t.Fatal("buffered body and mutation boundary", ended, err, f.s.Index, f.output.String())
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatal("wrong reached failure", err, tc.want)
			}
			if tc.want == nil {
				var clr *WAPPersonalRenderError
				if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
					t.Fatal("nil row CLR error", err)
				}
			}
		})
	}
	for _, state := range []*auth.WAPAlbumListState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if ended, err := RenderWAPAlbumList(state, WAPAlbumListRenderSteps{}); ended || err == nil {
			t.Fatal("null frame", ended, err)
		}
	}
	for _, reference := range []bool{false, true} {
		f := newAlbumListRenderFixture("2", "", reference)
		f.web = nil
		f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			t.Fatal("null WEB.Replace must precede ToWML")
			return nil, nil
		}
		if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err == nil || len(f.output) != 0 {
			t.Fatal("Clear before null Replace", ended, err, f.output)
		}
		f = newAlbumListRenderFixture("2", "[view]", reference)
		f.p.End = func() error { return sentinel }
		if ended, err := RenderWAPAlbumList(f.s, f.p); !ended || !errors.Is(err, sentinel) || strings.Contains(f.output.String(), "ERROR") || strings.Contains(f.output.String(), "DOWN") {
			t.Fatal("End error still skips trailing writes", ended, err)
		}
		f = newAlbumListRenderFixture("1", "", reference)
		f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil, nil
		if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err != nil {
			t.Fatal("WML must not require HTML callbacks", ended, err)
		}
	}
}

func TestWAPAlbumListRenderURLReadsAcrossEncodingCallbacks(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumListRenderFixture("2", "", false)
	encode, calls := f.p.URLEncode, 0
	f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		calls++
		if calls == 1 {
			f.s.List = []*auth.WAPMyAlbumPhoto{{ID: 99, ClassID: 93, SmallType: 29, Title: x("later"), Image: x("changed.jpg"), Date: legacy.CLRDateTimeValue{Ticks: 99}}}
			f.s.HTTPStart, f.s.SiteID, f.s.SID, f.s.CurrentPage = x("/next/"), x("2000"), x("NEXT"), 4
		} else if calls == 2 {
			f.s.CurrentPage = 5
		}
		return encode(v)
	}
	if ended, err := RenderWAPAlbumList(f.s, f.p); ended || err != nil || calls != 3 || f.s.Index != 9 {
		t.Fatal(ended, err, calls, f.s.Index)
	}
	for _, want := range []string{
		"album/albumlist_change.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;smalltypeid=21&amp;id=3&amp;toclassid=91&amp;page=3&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=NEXT",
		"/next/album/albumlist_mod.aspx?action=del&amp;siteid=2000&amp;classid=0&amp;smalltypeid=20&amp;id=99&amp;backurl=&amp;page=4&amp;sid=NEXT",
		"album/albumlist_del.aspx?action=del&amp;siteid=2000&amp;classid=0&amp;smalltypeid=20&amp;id=99&amp;backurl=ENC[back?x=1&amp;y=2]&amp;page=5&amp;sid=NEXT",
		"src=\"/next/album/changed.jpg\"", "DATE(99)",
	} {
		if !strings.Contains(f.output.String(), want) {
			t.Fatal("pre/post-encoder field evaluation changed", want, f.output.String())
		}
	}
}
