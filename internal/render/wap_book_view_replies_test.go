package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func replyRenderState() *auth.WAPBookViewState {
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	text := legacy.TextFromString
	body, previous := text("prefix"), text("")
	s.HTML, s.PreNextTitle = &body, &previous
	s.SiteID, s.ClassID, s.ID, s.SID, s.HTTPStart, s.LPage = text("1000"), text("42"), text("101"), text("sid"), text("/"), text("1")
	s.Book = &auth.WAPBBSModel{BookRe: 1, IsLock: 1}
	s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 8, UserID: 7, Nickname: text("name"), Content: text("reply")}}}
	return s
}

func TestWAPBookViewRepliesInt32ReachedDomainAndUncheckedK(t *testing.T) {
	for _, wml := range []bool{false, true} {
		for _, value := range []int64{-2147483649, 2147483648} {
			for _, field := range []string{"k", "current"} {
				s := replyRenderState()
				if field == "k" {
					s.K = value
				} else {
					s.CurrentPage = value
				}
				builder, book, list := s.HTML, s.Book, s.ReplyList
				if err := AppendWAPBookViewReplies(s, wml, WAPBookViewReplyRenderSteps{}); !errors.Is(err, auth.ErrWAPBookViewPending) || s.HTML != builder || s.Book != book || s.ReplyList != list {
					t.Fatal("unrepresentable original Int32 field accepted", field, value, err)
				}
				if !strings.HasPrefix(s.HTML.String(), "prefix") {
					t.Fatal("pending replaced completed prefix")
				}
				// No reply row reaches these fields; do not preflight them.
				s = replyRenderState()
				s.K, s.CurrentPage = value, value
				s.ReplyList = &auth.WAPBBSReplyList{}
				if err := AppendWAPBookViewReplies(s, wml, WAPBookViewReplyRenderSteps{}); err != nil || s.K != value {
					t.Fatal("unreached numeric field was read", err)
				}
			}
		}
		s := replyRenderState()
		s.K, s.CurrentPage = 2147483647, -2147483648
		if err := AppendWAPBookViewReplies(s, wml, WAPBookViewReplyRenderSteps{}); err != nil || s.K != -2147483648 {
			t.Fatal("original unchecked Int32 increment changed", s.K, err)
		}
	}
}

func TestWAPBookViewRepliesCallbacksFailWithoutLosingPrefix(t *testing.T) {
	stop := errors.New("callback failed")
	for _, wml := range []bool{false, true} {
		s := replyRenderState()
		calls := 0
		steps := WAPBookViewReplyRenderSteps{FormatDate: func(value legacy.CLRDateTimeValue) (legacy.Text, error) { calls++; return nil, stop }}
		if err := AppendWAPBookViewReplies(s, wml, steps); err != stop || calls != 1 || s.K != 0 || !strings.HasSuffix(s.HTML.String(), ":reply") {
			t.Fatal("date failure prefix/counter changed", err, s.HTML.String(), s.K, calls)
		}
		s = replyRenderState()
		s.Book.IsLock = 0
		s.Lang = nil
		calls = 0
		steps = WAPBookViewReplyRenderSteps{GetLang: func(legacy.Text) (legacy.Text, error) { calls++; return nil, stop }}
		if err := AppendWAPBookViewReplies(s, wml, steps); err != stop || calls != 1 || s.K != 0 || strings.Contains(s.HTML.String(), "book_re_addfile") || strings.Contains(s.HTML.String(), "prefix<div class=\"content\"></div>") {
			t.Fatal("GetLang failure/default getter/prefix changed", err, calls)
		}
	}
}

func TestWAPBookViewRepliesOverridesDoNotExecuteDefaults(t *testing.T) {
	s := replyRenderState()
	s.Book.IsLock = 0
	s.Lang = nil
	s.ReplyList.(*auth.WAPBBSReplyList).Rows[0].ReDate = legacy.CLRDateTimeValue{Ticks: -1, Kind: 99}
	lang, date := 0, 0
	err := AppendWAPBookViewReplies(s, false, WAPBookViewReplyRenderSteps{
		GetLang:    func(legacy.Text) (legacy.Text, error) { lang++; return legacy.TextFromString("label"), nil },
		FormatDate: func(legacy.CLRDateTimeValue) (legacy.Text, error) { date++; return legacy.TextFromString("date"), nil },
	})
	if err != nil || lang != 1 || date != 1 || !strings.Contains(s.HTML.String(), ">label</a>") || !strings.Contains(s.HTML.String(), "(date)<br/>") || s.K != 1 {
		t.Fatal("callback defaults ran or output changed", err, lang, date, s.K)
	}
}
