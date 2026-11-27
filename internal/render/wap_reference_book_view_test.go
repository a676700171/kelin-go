package render

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceWholeFixture() (*auth.WAPBookViewState, WAPReferenceBookViewRenderSteps, *[]string) {
	s, content := referenceContentFixture()
	authorState, author, _ := referenceAuthorFixture()
	replyState, replies := referenceRepliesFixture()
	tailState, tail, trace := referenceTailFixture()
	s.ToUser, s.WML, s.Site = authorState.ToUser, authorState.WML, authorState.Site
	s.ReplyList, s.UserID, s.R = replyState.ReplyList, replyState.UserID, replyState.R
	s.Book.BookRe, s.Book.BookPub, s.Book.ID = 1, legacy.TextFromString("99"), 568
	s.Ad.ThreeShowDown, s.DownLink = tailState.Ad.ThreeShowDown, tailState.DownLink
	response := func() (func(legacy.Text) error, error) {
		return func(value legacy.Text) error { *trace = append(*trace, "top-write:"+value.String()); return nil }, nil
	}
	p := WAPReferenceBookViewRenderSteps{
		Begin: WAPBookViewBeginRenderSteps{Response: response, Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			return legacy.TextFromString("<top/>"), nil
		}},
		Content: content, Author: author, Replies: replies, Tail: tail,
		Actions: WAPReferenceBookViewActionsSteps{
			Common: replies.Common, CheckManager: replies.CheckManager,
			IsNeedSecret: func(*auth.WAPBookViewState) (bool, error) { return true, nil },
			ReplyActionToken: func(*auth.WAPBookViewState) (legacy.Text, error) {
				return legacy.TextFromString("controlled-token"), nil
			},
			ShowAjax:         func(*auth.WAPBookViewState) (legacy.Text, error) { return legacy.TextFromString("0"), nil },
			ReplyBeforeLogin: func(*auth.WAPBookViewState) (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		},
	}
	return s, p, trace
}

func TestWAPReferenceBookViewWholeComposition(t *testing.T) {
	for _, ver := range []string{"2", "5"} {
		for _, locked := range []int64{0, 1} {
			s, p, trace := referenceWholeFixture()
			s.Ver, s.Book.IsLock = legacy.TextFromString(ver), locked
			book, builder, replyList := s.Book, s.HTML, s.ReplyList
			ended, err := RenderWAPReferenceBookView(s, p)
			if err != nil || ended || s.Book != book || s.HTML != builder || s.ReplyList != replyList || s.K != 1 {
				t.Fatal(ver, locked, err, ended)
			}
			got := s.HTML.String()
			last := -1
			for _, marker := range []string{`<!--web-->`, `class="titleview"`, `class="bbslouzhu"`, `id="bbsviewinfo"`, `class="share-area"`, `id="Money"`, `id="bbsrelist"`, `<filtered/>`, `function myfileShow`} {
				next := strings.Index(got, marker)
				if next <= last {
					t.Fatal("stage missing or out of order", marker, got)
				}
				last = next
			}
			if strings.Contains(got, "MUST NOT RENDER RAW SECRET") || strings.Contains(got, `name="actiontoken"`) != (locked == 0) || strings.Contains(got, "<span>already gated</span>") != (locked == 0) || strings.Count(got, `<form name="f"`) != int(1-locked) {
				t.Fatal(locked, got)
			}
			if (*trace)[0] != "top-write:<top/>" || (*trace)[len(*trace)-1] != "write:<down/>" {
				t.Fatal(*trace)
			}
		}
	}
}

func TestWAPReferenceBookViewWholeFailuresDoNotRenderLaterStages(t *testing.T) {
	stop := errors.New("stop")
	for _, stage := range []string{"begin", "content", "author", "actions", "replies", "tail"} {
		s, p, _ := referenceWholeFixture()
		absent := ""
		switch stage {
		case "begin":
			p.Begin.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			absent = "<!--web-->"
		case "content":
			p.Content.MyGetMoney = func(*auth.WAPBBSModel) (int64, error) { return 0, stop }
			absent = `class="bbslouzhu"`
		case "author":
			p.Author.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop }
			absent = `class="share-area"`
		case "actions":
			p.Actions.ReplyActionToken = func(*auth.WAPBookViewState) (legacy.Text, error) { return nil, stop }
			absent = `id="bbsrelist"`
		case "replies":
			p.Replies.ReplyText = func(*auth.WAPBBSReplyModel, string) (legacy.Text, error) { return nil, stop }
			absent = "function myfileShow"
		case "tail":
			p.Tail.Common.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
			absent = "function myfileShow"
		}
		if ended, err := RenderWAPReferenceBookView(s, p); ended || !errors.Is(err, stop) || strings.Contains(s.HTML.String(), absent) {
			t.Fatal(stage, ended, err, s.HTML.String())
		}
	}
}

func TestWAPReferenceBookViewWholeWEBDoesNotAppendFooter(t *testing.T) {
	s, p, trace := referenceWholeFixture()
	p.Content.Common.ShowWEBView = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("<web>[view]</web>"), nil }
	p.Tail.Common.Web = legacy.TextFromString("WRONG PRESET")
	p.Tail.Common.GetVS = nil
	p.Tail.Common.Down = nil
	p.Tail.Rewrite = nil
	ended, err := RenderWAPReferenceBookView(s, p)
	if err != nil || !ended || (*trace)[len(*trace)-1] != "end" || strings.Contains(s.HTML.String(), "function myfileShow") {
		t.Fatal(ended, err, *trace)
	}
	var written string
	for _, item := range *trace {
		if strings.HasPrefix(item, "write:") {
			written = item
		}
	}
	if !strings.HasPrefix(written, "write:<web><!--web-->") || !strings.HasSuffix(written, "</web>") || strings.Contains(written, "WRONG PRESET") || !strings.Contains(written, "<filtered/>") {
		t.Fatal(written)
	}
}

func TestWAPReferenceBookViewWholeDoesNotSelectWMLOrMutateOnRejectedInput(t *testing.T) {
	s, p, trace := referenceWholeFixture()
	s.Ver = legacy.TextFromString("1")
	before := slices.Clone(*s.HTML)
	if ended, err := RenderWAPReferenceBookView(s, p); ended || !errors.Is(err, auth.ErrWAPBookViewPending) || !slices.Equal(before, *s.HTML) || len(*trace) != 0 {
		t.Fatal(err, ended, *trace)
	}
}
