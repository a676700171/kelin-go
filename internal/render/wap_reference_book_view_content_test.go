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

func referenceContentFixture() (*auth.WAPBookViewState, WAPReferenceBookViewContentSteps) {
	x := legacy.TextFromString
	builder := x("")
	s := &auth.WAPBookViewState{
		WAPLoadBodyState: &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{}},
		HTML:             &builder, ID: x("568"), LPage: x("1"), CurrentPage: 1,
		Content: x("<span>already gated</span>"), LinkURL: x("<page/>"),
		Book: &auth.WAPBBSModel{BookTitle: x("title"), BookClick: 42, BookContent: x("MUST NOT RENDER RAW SECRET"), WhyLock: x("")},
		Ad:   &auth.WAPAdShowModel{ThreeShowTop: x("")}, ThreePageType: x("0"),
	}
	s.Ver, s.SiteID, s.ClassID, s.HTTPStart, s.SID = x("2"), x("1000"), x("873"), x("/root/"), x("identity-2-266-0-ua-390")
	s.Class = &auth.WAPClassModel{Name: x("board")}
	s.Site = &auth.WAPUserModel{SiteMoneyName: x("coins")}
	p := WAPReferenceBookViewContentSteps{Common: WAPBookViewUpperRenderSteps{
		ShowWEBView: func(legacy.Text) (legacy.Text, error) { return x(""), nil },
		Date:        func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("DATE"), nil },
	}, MyGetMoney: func(*auth.WAPBBSModel) (int64, error) { return 0, nil }}
	return s, p
}

const referenceContentStart = `<!--web--><div class="content2"><div class="bbsvivetop"><h2 class="titleview">title</h2> <span class="subtitleview2">DATE&nbsp;&nbsp;` + "\u4eba\u6c14 42" + `&nbsp;&nbsp;&nbsp;&nbsp;<a href="/root/bbs/book_list.aspx?siteid=1000&amp;classid=873&amp;">board</a>&nbsp;&nbsp;</div><div class="bbscontent">`

func TestWAPReferenceBookViewContentUsesPreparedDataAndSourceMarkup(t *testing.T) {
	for _, pageType := range []string{"0", "1", "2"} {
		s, p := referenceContentFixture()
		s.ThreePageType = legacy.TextFromString(pageType)
		bookBefore, contentBefore := *s.Book, slices.Clone(s.Content)
		web, err := AppendWAPReferenceBookViewContent(s, p)
		want := referenceContentStart + "<span>already gated</span><page/></div>"
		if err != nil || web.String() != "" || s.HTML.String() != want || !reflect.DeepEqual(bookBefore, *s.Book) || !slices.Equal(contentBefore, s.Content) {
			t.Fatal("reference body or prepared state differs", pageType, err, s.HTML.String())
		}
	}
}

func TestWAPReferenceBookViewContentConditionalBlocks(t *testing.T) {
	s, p := referenceContentFixture()
	x := legacy.TextFromString
	s.Ad.ThreeShowTop, s.Book.IsCheck = x("<ad/>"), 2
	s.Book.Topic, s.Book.SendMoney, s.Book.HasMoney = 8, 20, 3
	s.Book.FreeMoney, s.Book.FreeLeftMoney, s.Book.FreeRule = 9, 4, x("1|3_2|4")
	s.Book.IsVote, s.Book.WhyLock = 1, x("{first}<br/>second|third")
	s.VoteList = &auth.WAPBBSVoteList{Rows: []*auth.WAPBBSVoteModel{{VID: 9, VoteTitle: x("option"), VoteClick: 2}}}
	var trace []string
	p.Common.SmallType = func(site, topic legacy.Text) (legacy.Text, error) {
		trace = append(trace, site.String()+"/"+topic.String())
		return x("topic"), nil
	}
	p.MyGetMoney = func(book *auth.WAPBBSModel) (int64, error) {
		if book != s.Book {
			t.Fatal("wrong live reward receiver")
		}
		trace = append(trace, "reward")
		return 7, nil
	}
	_, err := AppendWAPReferenceBookViewContent(s, p)
	if err != nil {
		t.Fatal(err)
	}
	want := `<div class="con">` + "\u4e13\u9898\uff1a" + `<a href="/root/bbs/book_list.aspx?siteid=1000&amp;classid=873&amp;stype=8">topic</a> </div>` +
		`<div class="con">` + "\u60ac\u8d4f:20 \u5df2\u8d4f:3<br/></div>" +
		`<div class="con">` + "\u603b\u793c\u91d1:9 \u5df2\u6d3e:5(\u4f594)<br/>\u65b9\u5f0f:<br/>\u697c\u5c42:1\u6d3e\u793c:2<br/>\u697c\u5c42:3\u6d3e\u793c:4</div>" +
		`<div class="con"><br/>[` + "\u5956\u52b1]: <b>7 coins</b></div><span>already gated</span><page/>" +
		`<div class="fujian">` + "\u6295\u7968\u9009\u9879\uff1a<br/>" + `[<a href="/root/bbs/book_view_toVote.aspx?siteid=1000&amp;classid=873&amp;vid=9&amp;vpage=1&amp;lpage=1&amp;id=568">` + "\u6295</a>]1.option(2)<br/></div>" +
		`<div class="Record">first&nbsp;&nbsp;&nbsp;<a href="/root/bbs/Book_View_log.aspx?siteid=1000&amp;classid=873&amp;id=568&amp;lpage=1">` + "\u66f4\u591a</a></div></div>"
	if !strings.HasSuffix(s.HTML.String(), want) || !strings.HasPrefix(s.HTML.String(), "<ad/><!--web--><div class=\"tip\"><b>\u6b64\u5e16\u5df2\u5728\u56de\u6536\u7ad9\uff01</b></div>") || s.Book.WhyLock.String() != "{first}" || !reflect.DeepEqual(trace, []string{"1000/8", "reward", "reward"}) {
		t.Fatal("conditional source blocks or mutation differ", s.HTML.String(), trace, s.Book.WhyLock)
	}
}

func TestWAPReferenceBookViewContentKeepsReachedFailuresAndPrefixes(t *testing.T) {
	stop := errors.New("stopped")
	t.Run("web", func(t *testing.T) {
		s, p := referenceContentFixture()
		p.Common.ShowWEBView = func(legacy.Text) (legacy.Text, error) { return nil, stop }
		if _, err := AppendWAPReferenceBookViewContent(s, p); !errors.Is(err, stop) || len(*s.HTML) != 0 {
			t.Fatal(err, s.HTML)
		}
	})
	t.Run("missing reward", func(t *testing.T) {
		s, p := referenceContentFixture()
		p.MyGetMoney = nil
		if _, err := AppendWAPReferenceBookViewContent(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) || s.HTML.String() != referenceContentStart {
			t.Fatal(err, s.HTML.String())
		}
	})
	t.Run("bad free rule before reward", func(t *testing.T) {
		s, p := referenceContentFixture()
		s.Book.FreeMoney = 1
		s.Book.FreeRule = legacy.TextFromString("1|2_3")
		p.MyGetMoney = func(*auth.WAPBBSModel) (int64, error) { t.Fatal("reward after malformed rule"); return 0, nil }
		_, err := AppendWAPReferenceBookViewContent(s, p)
		if err == nil || err.Error() != "System.IndexOutOfRangeException" || !strings.HasSuffix(s.HTML.String(), "<br/>\u697c\u5c42:1\u6d3e\u793c:3") {
			t.Fatal(err, s.HTML.String())
		}
	})
	t.Run("unknown vote list", func(t *testing.T) {
		s, p := referenceContentFixture()
		s.Book.IsVote = 1
		s.VoteList = struct{}{}
		if _, err := AppendWAPReferenceBookViewContent(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) || !strings.HasSuffix(s.HTML.String(), "<page/><div class=\"fujian\">\u6295\u7968\u9009\u9879\uff1a<br/>") {
			t.Fatal(err, s.HTML.String())
		}
	})
}

func TestWAPReferenceBookViewContentCapturesAppendBeforeLiveDate(t *testing.T) {
	s, p := referenceContentFixture()
	old := s.HTML
	next := legacy.TextFromString("next:")
	p.Common.Date = func(legacy.CLRDateTimeValue) (legacy.Text, error) {
		s.HTML = &next
		s.Book.BookClick = 55
		return legacy.Text{0xd800}, nil
	}
	_, err := AppendWAPReferenceBookViewContent(s, p)
	if err != nil || !slices.Contains(*old, uint16(0xd800)) || !strings.HasSuffix(old.String(), "&nbsp;&nbsp;\u4eba\u6c14 55&nbsp;&nbsp;&nbsp;&nbsp;") || !strings.HasPrefix(next.String(), `next:<a href="/root/bbs/book_list.aspx`) {
		t.Fatal(err, *old, next)
	}
}

func TestWAPReferenceBookViewPreludeKeepsNullAuthorAndLockOrdering(t *testing.T) {
	for _, author := range []any{nil, (*auth.WAPUserModel)(nil), &auth.WAPUserModel{City: legacy.TextFromString(" \t ")}} {
		s, _ := referenceContentFixture()
		s.ToUser = author
		s.Book.IsLock = 1
		var trace []string
		p := WAPBookViewBeginRenderSteps{
			Response: func() (func(legacy.Text) error, error) {
				trace = append(trace, "response")
				return func(v legacy.Text) error { trace = append(trace, "write:"+v.String()); return nil }, nil
			},
			Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				trace = append(trace, "top")
				return legacy.TextFromString("HEADER"), nil
			},
		}
		if err := BeginWAPReferenceBookViewRender(s, p); err != nil || len(s.Content) != 0 || !reflect.DeepEqual(trace, []string{"response", "top", "write:HEADER"}) {
			t.Fatal(err, trace, s.Content)
		}
		if user, ok := author.(*auth.WAPUserModel); ok && user != nil && user.City.String() != "\u4ea4\u53cb" {
			t.Fatal(user.City)
		}
	}
}

func TestWAPReferenceBookViewPreparedContentAndAuthorComposition(t *testing.T) {
	for _, locked := range []int64{0, 1} {
		s, author, _ := referenceAuthorFixture()
		x := legacy.TextFromString
		s.Book.BookTitle, s.Book.WhyLock, s.Book.IsLock = x("title"), x(""), locked
		s.Book.BookContent = x("RAW PROTECTED CONTENT")
		s.Content, s.LinkURL, s.LPage, s.ID = x("<span>visibility checked</span>"), x(""), x("1"), x("568")
		s.Class, s.Ad = &auth.WAPClassModel{Name: x("board")}, &auth.WAPAdShowModel{ThreeShowTop: x("")}
		_, content := referenceContentFixture()
		owner, originalBook, originalUser := s.HTML, s.Book, s.ToUser
		writes := 0
		prelude := WAPBookViewBeginRenderSteps{
			Response: func() (func(legacy.Text) error, error) {
				return func(v legacy.Text) error {
					writes++
					if v.String() != "TOP" {
						t.Fatal(v)
					}
					return nil
				}, nil
			},
			Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("TOP"), nil },
		}
		if err := BeginWAPReferenceBookViewRender(s, prelude); err != nil {
			t.Fatal(err)
		}
		if _, err := AppendWAPReferenceBookViewContent(s, content); err != nil {
			t.Fatal(err)
		}
		if err := AppendWAPReferenceBookViewAuthor(s, author); err != nil {
			t.Fatal(err)
		}
		body := s.HTML.String()
		if strings.Contains(body, "RAW PROTECTED CONTENT") || strings.Contains(body, "visibility checked") != (locked == 0) ||
			strings.Index(body, `class="bbscontent"`) >= strings.Index(body, `class="bbslouzhu"`) ||
			!strings.Contains(body, `id="bbsviewinfo"`) || !strings.HasSuffix(body, "</div></div>") ||
			writes != 1 || s.HTML != owner || s.Book != originalBook || s.ToUser != originalUser {
			t.Fatal("prepared pipeline lost content gate, ordering or object identity", locked, body)
		}
	}
}
