package auth

import (
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPAlbumListLayoutSteps struct {
	IsNumeric     func(legacy.Text) (bool, error)
	IndexOf       WAPCultureIndexOf
	GetWMLContent func(ver, id, sid, site legacy.Text) (legacy.Text, error)
}

// This is Page_Layout's type 6 album branch, not the unrelated shop layout or
// a pre-rendered substitute. Image substitutions mutate the original items.
func RenderWAPAlbumListLayout(items []*WAPListLayoutItem, layout legacy.Text, w *WAPWMLContext, function legacy.Text, p WAPAlbumListLayoutSteps) (out legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	x, c := legacy.TextFromString, concatWAPGateText
	if layout == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := wapPaginationSplit(layout, '*')
	if !textEqual(parts[0], "6") || !textEqual(function, "album") {
		return nil, fmt.Errorf("%w: Page_Layout type6 album only", ErrWAPAlbumBookListPending)
	}
	width, height := int32(111), int32(140)
	if len(parts) >= 3 {
		albumBookListNeed(p.IsNumeric != nil, "Page_Layout.IsNumeric(width)")
		if wapBookActionMust(p.IsNumeric(parts[1])) {
			width = wapBookActionMust(wapBookViewParseInt32(parts[1]))
		}
		if wapBookActionMust(p.IsNumeric(parts[2])) {
			height = wapBookActionMust(wapBookViewParseInt32(parts[2]))
		}
	}
	if width == 0 {
		width = 130
	}
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	out = x("")
	row := func(i int) *WAPListLayoutItem {
		if items[i] == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		return items[i]
	}
	if textEqual(w.Ver, "1") {
		for i := range items {
			out = c(out, x("<a href=\""), row(i).LinkURL, x("\"><img src=\""), row(i).ImageURL, x("\" alt=\""), row(i).Title, x("\"/></a><br/>"))
			out = c(out, x("<a href=\""), row(i).LinkURL, x("\">"), row(i).Title, x("</a><br/>--------<br/>"))
		}
		return out, nil
	}
	out = x("<div class=\"list6\"><ul>")
	index := func(source legacy.Text, needle string) int {
		if source == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		albumBookListNeed(p.IndexOf != nil, "Page_Layout.IndexOf")
		return wapBookActionMust(p.IndexOf(source, x(needle)))
	}
	for i := range items {
		if index(row(i).ImageURL, "getwml=") > 0 {
			start := index(row(i).ImageURL, "getwml=")
			end := index(row(i).ImageURL, "]")
			id := wapBookActionMust(wapBookViewContentSubstring(row(i).ImageURL, int32(start+7), int32(end-start-7)))
			albumBookListNeed(p.GetWMLContent != nil, "Page_Layout.GetWMLContent")
			content := wapBookActionMust(p.GetWMLContent(w.Ver, id, w.SID, w.SiteID))
			current := row(i)
			if current.ImageURL == nil {
				return nil, legacy.ErrCLRNullString
			}
			current.ImageURL = replaceWAPMidText(current.ImageURL, c(x("[getwml="), id, x("]")), content)
		}
		heightText := x("")
		if height != 0 {
			heightText = x("height=\"" + strconv.FormatInt(int64(height), 10) + "\"")
		}
		current := row(i)
		if current.ImageURL == nil {
			return nil, legacy.ErrCLRNullString
		}
		if textEqual(current.ImageURL.Trim(), "") || index(current.ImageURL, ".") < 0 {
			row(i).ImageURL = x("/NetImages/null.gif")
		}
		widthText := x(strconv.FormatInt(int64(width), 10))
		out = c(out, x("<li><a href=\""), row(i).LinkURL, x("\"><img src=\""), row(i).ImageURL, x("\" width=\""), widthText, x("\" "), heightText,
			x(" alt=\""), row(i).Title, x("\"/><p style=\"width:"), widthText, x("px\">"), row(i).Title, x("</p></a>"), x("</li>"))
	}
	return c(out, x("</ul></div><div style=\"clear:both; margin:0; padding:0; border:none; \"></div>")), nil
}
