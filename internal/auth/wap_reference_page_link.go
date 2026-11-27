package auth

import "kelin-go/internal/legacy"

// The latest reference top pager retains both boundary links when multi-page.
func WAPReferenceGetPageLinkShowTOP(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	if count <= 1 {
		return legacy.Text{}, nil
	}
	out := legacy.Text{}
	wml := textEqual(version, "1")
	if !wml {
		out = legacy.TextFromString("<div class=\"btBox\"><div class=\"bt2\">")
	}
	out = wapPaginationAppendLink(out, url, page+1, "\u4e0b\u4e00\u9875")
	out = wapPaginationAppendLink(out, url, page-1, "\u4e0a\u4e00\u9875")
	if wml {
		return concatWAPGateText(out, legacy.TextFromString("<br/>")), nil
	}
	return concatWAPGateText(out, legacy.TextFromString("</div></div>")), nil
}

// The reference six-argument overload is distinct from the configurable
// seven/eight-argument layout pager and from the retained first-package pager.
func WAPReferenceGetPageLink(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	t, n, cat := legacy.TextFromString, wapPaginationNumber, concatWAPGateText
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	out := legacy.Text{}
	put := func(v ...legacy.Text) { out = append(out, cat(v...)...) }
	if !textEqual(version, "1") && !textEqual(version, "2") {
		put(t("<div class=\"pgs cl\"><div class=\"pg\">"))
		if page > 1 {
			put(t("<a href=\""), url, t("&amp;page="), n(page-1), t("\" class=\"prev\">&nbsp;&nbsp;</a>"))
		}
		group := (page+7)/8 - 1
		start := group*8 + 1
		end := start + 8
		for i := start; i < end && i <= count; i++ {
			if page == i {
				put(t("<strong>"), n(i), t("</strong>"))
			} else {
				put(t("<a href=\""), url, t("&amp;page="), n(i), t("\" >"), n(i), t("</a>"))
			}
		}
		put(t("<label><input type=\"text\" name=\"custompage\" class=\"px\" size=\"2\" title=\"\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c\" value=\""), n(page+1),
			t("\" onkeydown=\"if(event.keyCode==13) {window.location='"), url, t("&amp;page=' + this.value;; doane(event);}\">"),
			t("<span title=\"\u5171 "), n(count), t(" \u9875\"> / "), n(count), t(" \u9875</span></label>"),
			t(" <a href=\""), url, t("&amp;page="), n(page+1), t("\" class=\"nxt\">\u4e0b\u4e00\u9875</a></div></div>"))
		return out, nil
	}
	if count <= 0 {
		return out, nil
	}
	wml := textEqual(version, "1")
	if !wml {
		put(t("<div class=\"btBox\"><div class=\"bt2\">"))
	}
	put(t("<a href=\""), url, t("&amp;page="), n(page+1), t("\">\u4e0b\u4e00\u9875</a> "),
		t("<a href=\""), url, t("&amp;page="), n(page-1), t("\">\u4e0a\u4e00\u9875</a> "))
	if !wml {
		put(t("</div></div>"))
	}
	put(t("<div class=\"showpage\">\u7b2c "), n(page), t("/"), n(count), t(" \u9875\uff0c\u5171 "), n(total), t(" \u6761 "))
	if wml {
		put(t("<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" format=\"*N\" size=\"3\" maxlength=\"8\" value=\""), n(page),
			t("\"/><anchor><go href=\""), url, t("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"page\" value=\"$(page)\"/></go>\u7ffb\u9875</anchor><br/>"))
		return out, nil
	}
	if url == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := wapPaginationSplit(url.Replace("&amp;", "&"), '?')
	if len(parts) < 2 {
		return nil, &WAPPaginationIndexError{}
	}
	put(t("<form name=\"go\" method=\"get\" action=\""), parts[0], t("\"><input type=\"text\" name=\"page\" value=\""), n(page), t("\" style=\"width:30px\" data-role=\"none\"/>"))
	for _, parameter := range wapPaginationSplit(parts[1], '&') {
		pair := wapPaginationSplit(parameter, '=')
		if len(pair) < 2 {
			return nil, &WAPPaginationIndexError{}
		}
		put(t(" <input type=\"hidden\" name=\""), pair[0], t("\" value=\""), pair[1], t("\" /> "))
	}
	put(t("<input type=\"submit\" name=\"go\" class=\"urlbtn\" value=\"\u7ffb\u9875\" data-role=\"none\"/></form></div>"))
	return out, nil
}
