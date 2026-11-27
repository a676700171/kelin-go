package auth

import "kelin-go/internal/legacy"

type WAPLinkVoteSteps struct {
	QueryGet, Trim func(legacy.Text) (legacy.Text, error)
	IsNumeric      func(legacy.Text) (bool, error)
	ViewPath       legacy.Text
	Transfer       func(legacy.Text) error
}

type WAPLinkVoteIndexError struct{}

func (*WAPLinkVoteIndexError) Error() string   { return "System.IndexOutOfRangeException" }
func (*WAPLinkVoteIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

// Vote derives from Page, not PageWap. It transfers GET without inventing a
// vote=yes field; the target retains the original Form collection.
func LoadWAPLinkVote(p WAPLinkVoteSteps) (err error) {
	defer wapBookActionRecover(&err)
	x, cat := legacy.TextFromString, concatWAPGateText
	wapLinkNeed(p.QueryGet != nil && p.Trim != nil, "Vote QueryString/Trim")
	parts := wapPaginationSplit(cat(wapBookActionMust(p.QueryGet(x("id"))), x("-")), '-')
	var values [3]legacy.Text
	for i := range values {
		if i >= len(parts) {
			return &WAPLinkVoteIndexError{}
		}
		values[i] = wapBookActionMust(p.Trim(parts[i]))
	}
	wapLinkNeed(p.IsNumeric != nil, "Vote IsNumeric")
	for i := range values {
		if !wapBookActionMust(p.IsNumeric(values[i])) {
			values[i] = x("0")
		}
	}
	wapLinkNeed(p.Transfer != nil, "Vote Server.Transfer")
	viewPath := p.ViewPath
	if viewPath == nil || len(viewPath) == 0 {
		viewPath = x("/link/book_view.aspx")
	} else if viewPath[0] != '/' {
		viewPath = cat(x("/"), viewPath)
	}
	return p.Transfer(cat(viewPath, x("?action=smalltype&siteid="), values[0], x("&classid="), values[1], x("&id="), values[2]))
}
