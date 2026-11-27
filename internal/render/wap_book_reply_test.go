package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func bookReplyRenderFixture(t *testing.T) (*auth.WAPBookReplyState, WAPBookReplyRenderSteps, *legacy.Text) {
	t.Helper()
	s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.INFO, s.Ver = legacy.TextFromString("unknown"), legacy.TextFromString("1")
	s.SiteID, s.ClassID, s.ID, s.LPage = legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("41"), legacy.TextFromString("2")
	s.Site = auth.NewWAPUserModel()
	s.Book = auth.NewWAPBBSModel()
	output := legacy.Text{}
	p := WAPBookReplyRenderSteps{
		Top:           func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("TOP"), nil },
		Down:          func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("DOWN"), nil },
		GetVS:         func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("VS"), nil },
		WEB:           func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil },
		Convert:       func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return value, nil },
		CheckManager:  func(legacy.Text, legacy.Text) (bool, error) { return false, nil },
		SiteMoneyName: func(legacy.Text, legacy.Text) (legacy.Text, error) { return legacy.TextFromString("COIN"), nil },
		Write:         func(value legacy.Text) error { output = append(output, value...); return nil },
		Clear:         func() error { output = legacy.Text{}; return nil },
		End:           func() error { return nil },
		IndexOf: func(value, needle legacy.Text) (int, error) {
			for at := 0; at+len(needle) <= len(value); at++ {
				if bookReplyRenderEqual(value[at:at+len(needle)], needle) {
					return at, nil
				}
			}
			return -1, nil
		},
	}
	return s, p, &output
}

func TestBookReplyRenderMissingHelpersNeverBecomeEmptySuccess(t *testing.T) {
	for _, helper := range []string{"response", "top", "web", "vs", "convert", "down", "manager", "money", "web-index", "clear", "end"} {
		t.Run(helper, func(t *testing.T) {
			s, p, output := bookReplyRenderFixture(t)
			switch helper {
			case "response":
				p.Write = nil
			case "top":
				p.Top = nil
			case "web":
				s.Ver = legacy.TextFromString("2")
				p.WEB = nil
			case "vs":
				p.GetVS = nil
			case "convert":
				p.Convert = nil
			case "down":
				p.Down = nil
			case "manager":
				s.INFO = legacy.TextFromString("")
				s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{}}}
				p.CheckManager = nil
			case "money":
				s.INFO = legacy.TextFromString("OK")
				p.SiteMoneyName = nil
			case "web-index", "clear", "end":
				s.Ver = legacy.TextFromString("2")
				p.WEB = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("[view]"), nil }
				if helper == "web-index" {
					p.IndexOf = nil
				} else if helper == "clear" {
					p.Clear = nil
				} else {
					p.End = nil
				}
			}
			ended, err := RenderWAPBookReply(s, p)
			if !errors.Is(err, auth.ErrWAPBookReplyPending) || ended {
				t.Fatal("missing renderer helper defaulted or falsely Ended", helper, ended, err)
			}
			if helper == "response" || helper == "top" {
				if len(*output) != 0 {
					t.Fatal("failed prelude published body")
				}
			} else if helper != "end" && helper != "clear" && helper != "web-index" && !strings.HasPrefix(output.String(), "TOP") {
				t.Fatal("missing helper rolled back prior top response", output.String())
			}
			if s.ERROR.String() != "" {
				t.Fatal("ASPX dependency was put through a business catch", s.ERROR)
			}
		})
	}
}

func TestBookReplyRenderNullVersusEmptyListAndModelReceivers(t *testing.T) {
	for _, rows := range []any{nil, (*auth.WAPBBSReplyList)(nil), &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{}}} {
		s, p, _ := bookReplyRenderFixture(t)
		s.INFO = legacy.TextFromString("")
		s.ReplyList = rows
		if _, err := RenderWAPBookReply(s, p); err != nil {
			t.Fatal(err)
		}
		wantNull := rows == nil || rows == (*auth.WAPBBSReplyList)(nil)
		if strings.Contains(s.HTML.String(), "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") != wantNull {
			t.Fatal("null and empty original List were conflated", rows, s.HTML.String())
		}
	}
	for _, model := range []any{nil, (*auth.WAPUserModel)(nil)} {
		s, p, _ := bookReplyRenderFixture(t)
		s.INFO, s.Site = legacy.TextFromString("OK"), model
		p.SiteNumber = func(any, string) (int64, error) { t.Fatal("null site reached a getter adapter"); return 1, nil }
		_, err := RenderWAPBookReply(s, p)
		var typed *WAPBookReplyRenderError
		if !errors.As(err, &typed) || typed.CLRType() != "System.NullReferenceException" {
			t.Fatal("null original site became successful getter data", err)
		}
	}
	s, p, _ := bookReplyRenderFixture(t)
	s.INFO, s.ReplyList = legacy.TextFromString(""), struct{}{}
	if _, err := RenderWAPBookReply(s, p); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("unmapped list type treated as an original List", err)
	}
}

func TestBookReplyRenderSoftEndDoesNotRunFooterOrLiteral(t *testing.T) {
	s, p, output := bookReplyRenderFixture(t)
	s.Ver = legacy.TextFromString("2")
	p.WEB = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("WEB[view]"), nil }
	p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("footer followed Response.End")
		return nil, nil
	}
	p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("normal VS followed WEB override End")
		return nil, nil
	}
	ended, err := RenderWAPBookReply(s, p)
	if err != nil || !ended || !strings.HasPrefix(output.String(), "WEB<div class=\"title\">") || strings.HasSuffix(output.String(), "\r\n") || strings.Contains(output.String(), "mylink") {
		t.Fatal("returning End was not treated as the terminal HTTP boundary", ended, err, output.String())
	}
}

func TestBookReplyRenderPropertyReceiverAndUnrelatedPanic(t *testing.T) {
	s, p, output := bookReplyRenderFixture(t)
	initial := s.HTML
	changed := legacy.TextFromString("replacement:")
	p.ClassText = func(_ *auth.WAPClassModel, property string) (legacy.Text, error) {
		if property != "position" {
			t.Fatal("unexpected getter", property)
		}
		s.HTML = &changed
		return legacy.TextFromString("left"), nil
	}
	if _, err := RenderWAPBookReply(s, p); err != nil {
		t.Fatal(err)
	}
	if initial.String() != "<p align=\"left\">" || !strings.HasPrefix(changed.String(), "replacement:") || strings.Contains(changed.String(), "<p align=") || !strings.HasPrefix(output.String(), "TOP") {
		t.Fatal("Append loaded its receiver after the property helper", initial.String(), changed.String())
	}
	defer func() {
		if caught := recover(); caught != "unrelated renderer panic" {
			t.Fatal("renderer swallowed an unrelated panic", caught)
		}
	}()
	s, p, _ = bookReplyRenderFixture(t)
	p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { panic("unrelated renderer panic") }
	_, _ = RenderWAPBookReply(s, p)
}
