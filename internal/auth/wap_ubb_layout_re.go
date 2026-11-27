package auth

import (
	"regexp"

	"kelin-go/internal/legacy"
)

const wapLayoutRePattern = `(\[re=(.[^\]]*)_(.[^\]]*)\])([\s\S]*?)(\[\/re\])`

// This fixed source pattern has a possibly empty, multiline body. It must not
// be inserted into the original regex catalog and shift its ordinal contract.
var wapLayoutReRegex = &WAPUBBRegex{regex: regexp.MustCompile(wapLayoutRePattern)}

type WAPLayoutReLinkSteps struct {
	IndexOf WAPCultureIndexOf
	Rewrite func() (legacy.Text, error)
}

func RewriteWAPLayoutReLink(source legacy.Text, w *WAPWMLContext, p WAPLayoutReLinkSteps) (legacy.Text, error) {
	if source == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return nil, ErrWAPUBBPending
	}
	t := legacy.TextFromString
	index, err := p.IndexOf(source, t("[/re]"))
	if err != nil {
		return nil, err
	}
	if index <= 0 {
		return source, nil
	}
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	url := concatWAPGateText(w.HTTPStart, t("$2/book_list.aspx?action=re&amp;siteid="), w.SiteID, t("&amp;classid=$3"))
	if textEqual(w.Ver, "0") {
		return wapLayoutReRegex.Replace(source, concatWAPGateText(t("<a href=\"javascript:alert('UBB\u94fe\u63a5\u81f3:"), url, t("');\">$4</a>")), -1)
	}
	if p.Rewrite == nil {
		return nil, ErrWAPUBBPending
	}
	rewrite, err := p.Rewrite()
	if err != nil {
		return nil, err
	}
	if textEqual(rewrite, "1") {
		url = concatWAPGateText(w.HTTPStart, t("$2list-$3-1.html?action=re"))
	}
	return wapLayoutReRegex.Replace(source, concatWAPGateText(t("<a href=\""), url, t("\">$4</a>")), -1)
}
