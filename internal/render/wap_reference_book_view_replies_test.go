package render

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceRepliesFixture() (*auth.WAPBookViewState, WAPReferenceBookViewReplySteps) {
	s, _ := referenceContentFixture()
	t := legacy.TextFromString
	s.UserID, s.R = t("0"), t("go-value")
	s.Book.BookRe, s.Book.BookPub = 1, t("99")
	s.Class.Admin = t("admins")
	s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 7, UserID: 8, Nickname: t("raw-name"), Content: t("<filtered/>")}}}
	p := WAPReferenceBookViewReplySteps{
		Common: WAPBookViewUpperRenderSteps{
			Query:     func() (legacy.Text, error) { return t("page-query"), nil },
			URLEncode: func(legacy.Text) (legacy.Text, error) { return t("encoded"), nil },
		},
		HeadImage:     func(legacy.Text, legacy.Text) (legacy.Text, error) { return t("/avatar.png"), nil },
		ColorNickname: func(legacy.Text, legacy.Text) (legacy.Text, error) { return t("<color-name/>"), nil },
		ReplyText: func(_ *auth.WAPBBSReplyModel, field string) (legacy.Text, error) {
			switch field {
			case "headimg":
				return t("head"), nil
			case "sex", "isonline":
				return t("1"), nil
			}
			return nil, errors.New("unknown field")
		},
		CheckManager: func(legacy.Text, legacy.Text) (bool, error) { return false, nil },
		FormatDate:   func(legacy.CLRDateTimeValue) (legacy.Text, error) { return t("DATE"), nil },
	}
	return s, p
}

const referenceReplyRowStart = `<div id="bbsrelist"><div class="line4"><table><tbody><tr><td valign="top" align="center" style="width:50px;"><a href="/root/bbs/userinfo.aspx?siteid=1000&amp;touserid=8&amp;backurl=encoded"><div style="width:50px;height:50px;border-width: 0px;-moz-border-radius: 25px;-khtml-border-radius: 25px;-webkit-border-radius: 25px;border-radius: 25px;padding:0px; margin-top:5px; background:url(/avatar.png); background-size:100% 100%"></div></a><p align="center" style="font-size:14px">`
const referenceReplyRowName = `</p></td><td style="width:100%;padding-left:5px"><a href="/root/bbs/userinfo.aspx?siteid=1000&amp;touserid=8&amp;backurl=encoded"><color-name/></a>`
const referenceReplyMore = `<div class="btBox"><div class="bt2"><a href="/root/bbs/book_re.aspx?lpage=1&amp;getTotal=1&amp;id=568&amp;classid=873&amp;siteid=1000">` + "\u66f4\u591a\u56de\u5e16(1)</a> " + `<a href="/root/bbs/book_re.aspx?action=class&amp;id=568&amp;siteid=1000&amp;classid=873&amp;page=1&amp;lpage=1&amp;ot=&amp;mainuserid=99&amp;go=go-value">` + "\u53ea\u770b\u697c\u4e3b\u56de\u590d</a> </div></div>"

func TestWAPReferenceBookViewRepliesExactPreparedRow(t *testing.T) {
	s, p := referenceRepliesFixture()
	want := referenceReplyRowStart + "\u6c99\u53d1" + referenceReplyRowName +
		`<img class="Sex" src="/Template/default/useinfo/mr.png" alt="." /><span class="right">DATE</span><br><filtered/><p align="right">` +
		`<a class="urlbtn" href="/root/bbs/Book_re.aspx?siteid=1000&amp;classid=873&amp;lpage=1&amp;page=1&amp;reply=1&amp;replyid=7&amp;id=568&amp;touserid=8&amp;ot=0">` + "\u56de\u590d</a>" +
		`<a class="urlbtn" href="/root/bbs/book_re.aspx?action=class&amp;id=568&amp;siteid=1000&amp;classid=873&amp;mainuserid=8&go=go-value">` + "\u53ea\u770bTA</a></p></td></tr></tbody></table></div></div>" + referenceReplyMore
	if err := AppendWAPReferenceBookViewReplies(s, p); err != nil || s.HTML.String() != want || s.K != 1 {
		t.Fatal(err, s.K, s.HTML.String())
	}
}

func TestWAPReferenceBookViewRepliesNullEmptyLimitAndFloors(t *testing.T) {
	for _, null := range []bool{true, false} {
		s, _ := referenceRepliesFixture()
		s.ReplyList = &auth.WAPBBSReplyList{}
		want := `<div id="bbsrelist"></div>` + referenceReplyMore
		if null {
			s.ReplyList = nil
			want = `<div id="bbsrelist"></div><div class="tip">` + "\u6682\u65e0\u56de\u590d\uff01 </div>"
		}
		if err := AppendWAPReferenceBookViewReplies(s, WAPReferenceBookViewReplySteps{}); err != nil || s.HTML.String() != want || s.K != 0 {
			t.Fatal(null, err, s.HTML.String())
		}
	}
	s, p := referenceRepliesFixture()
	row := s.ReplyList.(*auth.WAPBBSReplyList).Rows[0]
	row.BookTop = 1
	s.CurrentPage, s.Book.BookRe = 2, 4
	s.ReplyList.(*auth.WAPBBSReplyList).Rows = []*auth.WAPBBSReplyModel{row, row, row, row, row, nil}
	if err := AppendWAPReferenceBookViewReplies(s, p); err != nil || s.K != 5 {
		t.Fatal(err, s.K)
	}
	got := s.HTML.String()
	for _, floor := range []string{"4\u697c", "\u5730\u677f", "\u6905\u5b50", "\u6c99\u53d1", "0\u697c"} {
		if !strings.Contains(got, `style="font-size:14px">`+floor+`</p>`) {
			t.Fatal("missing floor", floor)
		}
	}
	if strings.Contains(got, "\u9876\u697c") || strings.Count(got, `class="line4"`) != 3 || strings.Count(got, `class="line5"`) != 2 {
		t.Fatal("page-2 top or five-row limit", got)
	}
	s, p = referenceRepliesFixture()
	s.ReplyList.(*auth.WAPBBSReplyList).Rows[0].BookTop = 1
	if err := AppendWAPReferenceBookViewReplies(s, p); err != nil || !strings.Contains(s.HTML.String(), "\u9876\u697c</p>") {
		t.Fatal(err, s.HTML.String())
	}
}

func TestWAPReferenceBookViewRepliesProfilesPermissionsAndAttachments(t *testing.T) {
	for _, tc := range []struct{ sex, online, image string }{{"1", "1", "mr"}, {"1", "0", "mr-off"}, {"0", "1", "miss"}, {"?", "?", "miss-off"}} {
		s, p := referenceRepliesFixture()
		p.ReplyText = func(_ *auth.WAPBBSReplyModel, field string) (legacy.Text, error) {
			if field == "sex" {
				return legacy.TextFromString(tc.sex), nil
			}
			return legacy.TextFromString(tc.online), nil
		}
		if err := AppendWAPReferenceBookViewReplies(s, p); err != nil || !strings.Contains(s.HTML.String(), `/useinfo/`+tc.image+`.png`) {
			t.Fatal(tc, err)
		}
	}
	for _, tc := range []struct {
		manager, owner, top bool
		reward              int64
	}{{true, false, false, 0}, {true, false, true, 6}, {false, true, false, 0}, {false, false, false, 0}} {
		s, p := referenceRepliesFixture()
		row := s.ReplyList.(*auth.WAPBBSReplyList).Rows[0]
		row.IsDown, row.MyGetMoney = 2, tc.reward
		if tc.top {
			row.BookTop = 1
		}
		s.UserID, s.Book.BookPub, s.Book.SendMoney = legacy.TextFromString("99"), legacy.TextFromString("99"), 10
		if tc.owner {
			row.UserID = 99
		}
		p.CheckManager = func(levels, admin legacy.Text) (bool, error) {
			if levels.String() != "|00|01|03|04|" || admin.String() != "admins" {
				t.Fatal(levels, admin)
			}
			return tc.manager, nil
		}
		if err := AppendWAPReferenceBookViewReplies(s, p); err != nil {
			t.Fatal(err)
		}
		got := s.HTML.String()
		if !strings.Contains(got, `bbs/book_re_addfileshow.aspx?siteid=1000&amp;classid=873&amp;id=568&amp;reid=7&amp;lpage=1`) ||
			strings.Contains(got, "\u8d4f\u5206</a>") != (tc.reward == 0) || strings.Contains(got, "\u9001\u5e01</a>") != tc.manager ||
			strings.Contains(got, "\u5220\u6211</a>") != (!tc.manager && tc.owner) || strings.Contains(got, "<b>\u5f97\u91d1:6</b>") != (tc.reward > 0) {
			t.Fatal(tc, got)
		}
		if tc.manager && !strings.Contains(got, map[bool]string{true: "\u6d88\u9876</a>", false: "\u7f6e\u9876</a>"}[tc.top]) {
			t.Fatal(got)
		}
		if tc.owner && !strings.Contains(got, `Book_re_del.aspx?action=go&amp;siteid=1000&amp;classid=873&amp;lpage=1&amp;page=1&amp;reid=7&amp;id=568&amp;ot=0`) {
			t.Fatal(got)
		}
	}
}

func TestWAPReferenceBookViewRepliesReachedFailures(t *testing.T) {
	stop := errors.New("callback-stop")
	for _, name := range []string{"query", "encode", "head-field", "head-image", "nickname", "sex", "date", "manager"} {
		t.Run(name, func(t *testing.T) {
			s, p := referenceRepliesFixture()
			originalField := p.ReplyText
			switch name {
			case "query":
				p.Common.Query = func() (legacy.Text, error) { return nil, stop }
			case "encode":
				p.Common.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "head-field", "sex":
				p.ReplyText = func(row *auth.WAPBBSReplyModel, field string) (legacy.Text, error) {
					if name == "head-field" && field == "headimg" || name == "sex" && field == "sex" {
						return nil, stop
					}
					return originalField(row, field)
				}
			case "head-image":
				p.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop }
			case "nickname":
				p.ColorNickname = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop }
			case "date":
				p.FormatDate = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, stop }
			case "manager":
				p.CheckManager = func(legacy.Text, legacy.Text) (bool, error) { return false, stop }
			}
			if err := AppendWAPReferenceBookViewReplies(s, p); !errors.Is(err, stop) || s.K != 0 || strings.Contains(s.HTML.String(), "\u66f4\u591a\u56de\u5e16") {
				t.Fatal(err, s.K, s.HTML.String())
			}
			if name == "query" || name == "encode" || name == "head-field" || name == "head-image" {
				if s.HTML.String() != `<div id="bbsrelist"><div class="line4">` {
					t.Fatal(s.HTML.String())
				}
			}
		})
	}
	for _, name := range []string{"field", "head", "nickname", "manager"} {
		s, p := referenceRepliesFixture()
		switch name {
		case "field":
			p.ReplyText = nil
		case "head":
			p.HeadImage = nil
		case "nickname":
			p.ColorNickname = nil
		case "manager":
			p.CheckManager = nil
		}
		if err := AppendWAPReferenceBookViewReplies(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) {
			t.Fatal(name, err)
		}
	}
}

func TestWAPReferenceBookViewRepliesLiveFieldsAndAppendOwner(t *testing.T) {
	s, p := referenceRepliesFixture()
	old, next := s.HTML, legacy.TextFromString("next:")
	var trace []string
	p.Common.Query = func() (legacy.Text, error) { trace = append(trace, "query"); return legacy.TextFromString("q"), nil }
	p.Common.URLEncode = func(legacy.Text) (legacy.Text, error) {
		trace = append(trace, "encode")
		return legacy.TextFromString("encoded"), nil
	}
	p.HeadImage = func(start, head legacy.Text) (legacy.Text, error) {
		if start.String() != "/root/" || head.String() != "head" {
			t.Fatal(start, head)
		}
		s.HTML = &next
		s.Book.BookRe = 3
		return legacy.Text{0xd800}, nil
	}
	p.CheckManager = func(legacy.Text, legacy.Text) (bool, error) { s.Book.BookRe = 99; return false, nil }
	if err := AppendWAPReferenceBookViewReplies(s, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(*old, uint16(0xd800)) || !strings.HasPrefix(next.String(), "next:\u5730\u677f</p>") || !strings.Contains(next.String(), "&amp;reply=3&amp;replyid=7") || !strings.Contains(next.String(), "&amp;getTotal=99") || !reflect.DeepEqual(trace, []string{"query", "encode", "query", "encode"}) {
		t.Fatal(old.String(), next.String(), trace)
	}
}

func TestWAPReferenceBookViewRepliesListFailuresAndInt32K(t *testing.T) {
	for _, value := range []any{struct{}{}, &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{nil}}} {
		s, p := referenceRepliesFixture()
		s.ReplyList = value
		if err := AppendWAPReferenceBookViewReplies(s, p); err == nil {
			t.Fatal("unbound or null row accepted")
		}
	}
	s, p := referenceRepliesFixture()
	s.K = 2147483647
	if err := AppendWAPReferenceBookViewReplies(s, p); err != nil || s.K != -2147483648 {
		t.Fatal(err, s.K)
	}
	s, p = referenceRepliesFixture()
	s.K = 2147483648
	if err := AppendWAPReferenceBookViewReplies(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal(err)
	}
}
