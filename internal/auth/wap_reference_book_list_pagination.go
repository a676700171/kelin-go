package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceBookListPaginationSteps struct {
	Rewrite   func() (legacy.Text, error)
	ArrayPart func(legacy.Text, uint16, int) (legacy.Text, error)
	PageLink  func(WAPLayoutPaginationInput) (legacy.Text, error)
}

// Replace only the presentation leaves of the retained actions. Their count,
// current-page validation, permissions and query continuations remain intact.
func BindWAPReferenceBookListPagination(s *WAPBookListState, p WAPBookListNewSteps, r WAPReferenceBookListPaginationSteps) WAPBookListNewSteps {
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPLayoutPaginationPending) || errors.Is(err, ErrWAPReferenceChromePending) || prior != nil && prior(err)
	}
	// The root non-WML template comments out the old upper pager.
	p.LinkTOP = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
		return legacy.Text{}, nil
	}
	p.Link = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
		if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.Rewrite == nil || r.PageLink == nil {
			return nil, wapBookListPending("reference list pagination adapters")
		}
		// Every retained action appends this exact terminal SID expression.
		// Do not strip an earlier occurrence in an encoded search key.
		suffix := concatWAPGateText(legacy.TextFromString("&amp;sid="), s.SID)
		if len(url) < len(suffix) || !slices.Equal(url[len(url)-len(suffix):], suffix) {
			return nil, wapBookListPending("reference list retained URL suffix")
		}
		url = slices.Clone(url[:len(url)-len(suffix)])
		rewrite, err := r.Rewrite()
		if err != nil {
			return nil, err
		}
		var htmlURL legacy.Text
		if textEqual(rewrite, "1") {
			action := s.Action.String()
			switch action {
			case "new", "hot", "good", "search":
			default:
				action = "class" // Same fallback as the retained dispatcher.
			}
			htmlURL = concatWAPGateText(s.HTTPStart, legacy.TextFromString("bbslist-"), s.ClassID, legacy.TextFromString("-[lpage].html?action="+action))
			if action == "search" {
				htmlURL = concatWAPGateText(htmlURL, legacy.TextFromString("&amp;type="), s.Type,
					legacy.TextFromString("&amp;key="+legacy.URLEncode(s.Key)))
			}
			htmlURL = concatWAPGateText(htmlURL, legacy.TextFromString("&amp;getTotal="+strconv.FormatInt(s.Total, 10)), s.STypeLink)
		}
		if s.Class == nil {
			return nil, legacy.ErrCLRNullString
		}
		part := r.ArrayPart
		if part == nil {
			part = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
				return BasePageArrayPart(v, delimiter, index), nil
			}
		}
		style, err := part(s.Class.SmallImg, '|', 40)
		if err != nil {
			return nil, err
		}
		return r.PageLink(WAPLayoutPaginationInput{Version: ver, Language: lang, Total: total, PageSize: size, CurrentPage: page, URL: url, HTMLURL: htmlURL, Style: style, Rewrite: textEqual(rewrite, "1")})
	}
	return p
}
