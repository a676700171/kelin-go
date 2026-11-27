package auth

import "kelin-go/internal/legacy"

// Unlike GetPageLink, total is already a page count; size and language are
// unused original arguments. Keep the raw URL splitting and vpage fields.
func WAPGetPageContentLink(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	if total < 2 {
		return legacy.TextFromString(""), nil
	}
	page = wapPaginationClamp(total, page)
	t := legacy.TextFromString
	wml := textEqual(version, "1")
	output := t("")
	if !wml {
		output = t("<div class=\"showpage\">")
	}
	output = concatWAPGateText(output, t("\u7b2c "), wapPaginationNumber(page), t("/"), wapPaginationNumber(total),
		t(" \u9875,\u5171 "), wapPaginationNumber(total), t(" \u9875<br/>"))
	link := func(value int64, label string) {
		output = concatWAPGateText(output, t("<a href=\""), url, t("&amp;vpage="), wapPaginationNumber(value), t("\">"+label+"</a> "))
	}
	if page != total {
		link(page+1, "\u4e0b\u9875")
	}
	if page > 1 {
		link(page-1, "\u4e0a\u9875")
	}
	output = concatWAPGateText(output, t("<a href=\""), url, t("&amp;view=all&amp;vpage="), wapPaginationNumber(page), t("\">\u5168\u90e8</a> "),
		t("<a href=\""), url, t("&amp;viewleave="), wapPaginationNumber(page), t("&amp;vpage="), wapPaginationNumber(page), t("\">\u4f59\u4e0b</a> "))
	if wml {
		return concatWAPGateText(output, t("<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" format=\"*N\" size=\"3\" maxlength=\"8\" value=\""),
			wapPaginationNumber(page), t("\"/><anchor><go href=\""), url,
			t("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"vpage\" value=\"$(page)\"/></go>GO</anchor><br/>")), nil
	}
	if url == nil {
		return nil, legacy.ErrCLRNullString
	}
	url = url.Replace("&amp;", "&")
	parts := wapPaginationSplit(url, '?')
	if len(parts) < 2 {
		return nil, &WAPPaginationIndexError{}
	}
	output = concatWAPGateText(output, t("<form name=\"go\" method=\"get\" action=\""), parts[0],
		t("\"><input type=\"text\" name=\"vpage\" value=\""), wapPaginationNumber(page), t("\" size=\"3\"/>"))
	for _, parameter := range wapPaginationSplit(parts[1], '&') {
		pair := wapPaginationSplit(parameter, '=')
		if len(pair) < 2 {
			return nil, &WAPPaginationIndexError{}
		}
		output = concatWAPGateText(output, t("<input type=\"hidden\" name=\""), pair[0], t("\" value=\""), pair[1], t("\" />"))
	}
	return concatWAPGateText(output, t("<input type=\"submit\" name=\"go\" value=\"\u7ffb\u9875\"/></form></div>")), nil
}

func WAPGetSystemAndMyConfig(system, mine legacy.Text) legacy.Text {
	if textEqual(system, "1") || textEqual(mine, "1") {
		return legacy.TextFromString("1")
	}
	return legacy.TextFromString("0")
}
