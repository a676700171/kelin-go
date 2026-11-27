package auth

import "kelin-go/internal/legacy"

// The reference content pager emits its raw load-more arguments before the
// four-page threshold and clamp. It does not own the content's append container.
func WAPReferenceGetPageContentLink(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	t, n, c := legacy.TextFromString, wapPaginationNumber, concatWAPGateText
	wml := textEqual(version, "1")
	out := t("")
	appendText := func(parts ...legacy.Text) { out = c(out, c(parts...)) }
	if !wml && total > 1 {
		appendText(t("<div class=\"btBox\"><div class=\"bt1\"><a id=\"KL_loadmore\" href=\"javascript:;\" onclick=\"KL_show_next('"),
			n(total), t("','"), n(size), t("','"), n(page), t("','"), url,
			t("','vpage')\"><span id=\"KL_show_loadimg\" ></span> <span id=\"KL_show_tip\">\u52a0\u8f7d\u66f4\u591a("),
			n(page), t("/"), n(total), t(")</span></a></div></div>"))
		appendText(t("<script src=\"/NetCSS/KL_common.js\" language=\"javascript\"></script>"))
	}
	if total < 4 {
		return out, nil
	}
	if !wml {
		appendText(t("<div class=\"showpage\">"))
	}
	if page > total {
		page = total
	} else if page < 1 {
		page = 1
	}
	// Signed arithmetic deliberately retains the source's unchecked Int64 wrap.
	appendText(t("<a class=\"urlbtn\" href=\""), url, t("&amp;vpage="), n(page+1), t("\">\u4e0b\u9875</a> &nbsp;&nbsp;&nbsp;"))
	appendText(t("<a class=\"urlbtn\" href=\""), url, t("&amp;vpage="), n(page-1), t("\">\u4e0a\u9875</a> &nbsp;&nbsp;&nbsp;"))
	appendText(t("<a class=\"urlbtn\" href=\""), url, t("&amp;view=all&amp;vpage="), n(page), t("\">\u5168\u90e8</a> &nbsp;&nbsp;&nbsp;"))
	appendText(t("<a class=\"urlbtn\" href=\""), url, t("&amp;viewleave="), n(page), t("&amp;vpage="), n(page), t("\">\u4f59\u4e0b</a> &nbsp;&nbsp;&nbsp;"))
	if wml {
		appendText(t("<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" format=\"*N\" size=\"3\" maxlength=\"8\" value=\""),
			n(page), t("\"/><anchor><go href=\""), url,
			t("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"vpage\" value=\"$(page)\"/></go>GO</anchor><br/>"))
		return out, nil
	}
	if url == nil {
		return nil, legacy.ErrCLRNullString
	}
	url = url.Replace("&amp;", "&")
	parts := wapPaginationSplit(url, '?')
	if len(parts) < 2 {
		return nil, &WAPPaginationIndexError{}
	}
	appendText(t("<form name=\"go\" method=\"get\" action=\""), parts[0],
		t("\"><input type=\"text\" name=\"vpage\" value=\""), n(page), t("\" style=\"width:30px\" data-role=\"none\"/>"))
	for _, parameter := range wapPaginationSplit(parts[1], '&') {
		pair := wapPaginationSplit(parameter, '=')
		if len(pair) < 2 {
			return nil, &WAPPaginationIndexError{}
		}
		appendText(t("<input type=\"hidden\" name=\""), pair[0], t("\" value=\""), pair[1], t("\" />"))
	}
	appendText(t(" &nbsp;<input type=\"submit\" name=\"go\" value=\"\u7ffb\u9875\" data-role=\"none\"/></form>"), t("</div>"))
	return out, nil
}
