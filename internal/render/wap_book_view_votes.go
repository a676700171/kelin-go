package render

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookViewVotesRenderError struct{ Kind string }

func (e *WAPBookViewVotesRenderError) Error() string   { return e.Kind }
func (e *WAPBookViewVotesRenderError) CLRType() string { return e.Kind }

// The two WML and two HTML vote blocks append to the original shared builder.
// This fragment neither loads votes nor catches Page_Load/rendering failures.
func AppendWAPBookViewVotes(s *auth.WAPBookViewState, wml bool) error {
	null := func() error { return &WAPBookViewVotesRenderError{"System.NullReferenceException"} }
	if s == nil || s.Book == nil {
		return null()
	}
	if s.Book.IsVote != 1 {
		return nil
	}
	if s.HTML == nil {
		return null()
	}
	text := legacy.TextFromString
	appendText := func(parts ...legacy.Text) {
		for _, part := range parts {
			*s.HTML = append(*s.HTML, part...)
		}
	}
	if !wml {
		appendText(text("<div class=\"content\">"))
	}
	appendText(text("----------<br/>"), text("\u6295\u7968\u9009\u9879\uff1a<br/>"))
	var list *auth.WAPBBSVoteList
	if s.VoteList != nil {
		var ok bool
		list, ok = s.VoteList.(*auth.WAPBBSVoteList)
		if !ok {
			return auth.ErrWAPBookViewPending
		}
	}
	for i := int32(0); list != nil && int64(i) < int64(len(list.Rows)); i++ {
		row := list.Rows[i]
		if row == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
			return null()
		}
		if s.CurrentPage < -2147483648 || s.CurrentPage > 2147483647 {
			return auth.ErrWAPBookViewPending
		}
		number := func(n int64) legacy.Text { return text(strconv.FormatInt(n, 10)) }
		appendText(text("[<a href=\""), s.HTTPStart, text("bbs/book_view_toVote.aspx?siteid="), s.SiteID, text("&amp;classid="), s.ClassID,
			text("&amp;vid="), number(row.VID), text("&amp;vpage="), number(s.CurrentPage), text("&amp;lpage="), s.LPage,
			text("&amp;id="), s.ID, text("&amp;sid="), s.SID, text("\">\u6295</a>]"), number(int64(i+1)), text("."), row.VoteTitle,
			text("("), number(row.VoteClick), text(")<br/>"))
	}
	appendText(text("----------<br/>"))
	if !wml {
		appendText(text("</div>"))
	}
	return nil
}
