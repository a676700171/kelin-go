package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"strings"
	"testing"
)

func myRepliesRenderStateCandidate20261107() *auth.WAPMyRepliesState {
	x := legacy.TextFromString
	s := auth.NewWAPMyRepliesState(x("a"))
	s.SiteID = x("1000")
	s.ClassID = x("42")
	s.ToUserID = x("17")
	s.SID = x("sid")
	s.HTTPStart = x("http://owned/")
	s.Ver = x("4")
	s.Lang = x("0")
	s.Class = &auth.WAPClassModel{Position: x("left")}
	s.Total = 5
	s.PageSize = 2
	s.CurrentPage = 2
	s.OT = x("0")
	s.LinkTOP = x("TOPPAGER")
	s.LinkURL = x("BOTTOMPAGER")
	return s
}
func TestMyRepliesOriginalRawRenderCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	s := myRepliesRenderStateCandidate20261107()
	s.List = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{
		{UserID: 17, Nickname: x("raw<nick>"), Content: x("<b>reply-one</b>"), ClassID: 43, BookID: 701},
		{UserID: 17, Nickname: x("other"), Content: x("reply-two"), ClassID: 44, BookID: 702},
	}}
	var out strings.Builder
	managerCalls := 0
	_, err := RenderWAPMyReplies(s, WAPMyRepliesRenderSteps{
		GetLang: func(v legacy.Text) (legacy.Text, error) { return v, nil }, Top: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
		Down: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil }, GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil },
		Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil }, Write: func(v legacy.Text) error { out.WriteString(v.String()); return nil },
		CheckManager: func(a, b legacy.Text) (bool, error) {
			managerCalls++
			if a.String() != "04" || b.String() != "" {
				t.Fatal(a.String(), b.String())
			}
			return false, nil
		},
		FormatDate: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("11-07 10:00"), nil },
	})
	if err != nil || managerCalls != 1 {
		t.Fatal(err, managerCalls)
	}
	for _, fragment := range []string{"<div class=\"line1\">3.<a", "<div class=\"line2\">2.<a", "raw<nick>", "<b>reply-one</b>", "&amp;classid=43&amp;id=701", "&amp;classid=44&amp;id=702", "myfile.aspx?siteid=1000&amp;classid=0", "BOTTOMPAGER", "\u67e5\u770b+this.touserid+\u56de\u8907"} {
		if !strings.Contains(out.String(), fragment) {
			t.Fatal(fragment, out.String())
		}
	}
	if strings.Contains(out.String(), "Book_re_delmy") {
		t.Fatal("Ordinary member must not receive clear link")
	}
}

func TestMyRepliesOriginalNullVersusEmptyListCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	for _, nullList := range []bool{true, false} {
		s := myRepliesRenderStateCandidate20261107()
		if !nullList {
			s.List = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{}}
		}
		var out strings.Builder
		_, err := RenderWAPMyReplies(s, WAPMyRepliesRenderSteps{Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
			Down: func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil }, GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
			Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil }, Write: func(v legacy.Text) error { out.WriteString(v.String()); return nil }, CheckManager: func(legacy.Text, legacy.Text) (bool, error) { return false, nil }})
		if err != nil || strings.Contains(out.String(), "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") != nullList {
			t.Fatal(err, nullList, out.String())
		}
	}
}

func TestMyRepliesOriginalWMLEarliestAdminLinkCandidate20261107(t *testing.T) {
	x := legacy.TextFromString
	s := myRepliesRenderStateCandidate20261107()
	s.Ver = x("1")
	s.OT = x("1")
	s.List = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{UserID: 17, Nickname: x("n"), Content: x("c"), ClassID: 43, BookID: 701}}}
	var out strings.Builder
	_, err := RenderWAPMyReplies(s, WAPMyRepliesRenderSteps{
		Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil }, Down: func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil }, Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
		Write: func(v legacy.Text) error { out.WriteString(v.String()); return nil }, CheckManager: func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
		FormatDate: func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("11-07 10:00"), nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"<p align=\"left\">", "3.<a href=", "Book_re_delmy.aspx?action=go", "&amp;classid=43&amp;id=701", "VS</p>"} {
		if !strings.Contains(out.String(), fragment) {
			t.Fatal(fragment, out.String())
		}
	}
	if strings.Contains(out.String(), "<div") {
		t.Fatal("WML branch must not adopt HTML row wrappers")
	}
}
