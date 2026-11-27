package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPLayoutPaginationPending = errors.New("layout pagination dependency is pending")

type WAPLayoutPaginationInput struct {
	Version, Language, URL, Style, HTMLURL legacy.Text
	Total, PageSize, CurrentPage           int64
	Rewrite                                bool
}

type WAPLayoutPaginationSteps struct {
	AppString func(legacy.Text) (legacy.Text, error)
	IndexOf   WAPCultureIndexOf
}

// These are the new package's seven/eight-argument pagination overloads.
// The original pagination leaves and their callers remain unchanged.
func RenderWAPLayoutPagination(in WAPLayoutPaginationInput, p WAPLayoutPaginationSteps) (legacy.Text, error) {
	t, n, c := legacy.TextFromString, wapPaginationNumber, concatWAPGateText
	if p.AppString == nil {
		return nil, fmt.Errorf("%w: AppString", ErrWAPLayoutPaginationPending)
	}
	appStyle, err := p.AppString(t("KL_Default_PageType"))
	if err != nil {
		return nil, err
	}
	if in.Style == nil {
		return nil, legacy.ErrCLRNullString
	}
	style := in.Style
	if textEqual(style.Trim(), "") {
		style = t("3")
		if in.Rewrite {
			style = t("1")
		}
	}
	// CLR null != empty: a null configuration value still overrides Style.
	if !textEqual(appStyle, "") {
		style = appStyle
	}
	count, err := wapPaginationPageCount(in.Total, in.PageSize)
	if err != nil {
		return nil, err
	}
	page := in.CurrentPage
	if page < 1 {
		page = 1
	}
	out := legacy.Text{}
	if count < 2 {
		return out, nil
	}
	appendText := func(parts ...legacy.Text) { out = append(out, c(parts...)...) }
	pageURL := func(number int64) (legacy.Text, error) {
		if !in.Rewrite {
			return c(in.URL, t("&amp;page="), n(number)), nil
		}
		if in.HTMLURL == nil {
			return nil, legacy.ErrCLRNullString
		}
		return in.HTMLURL.Replace("[lpage]", n(number).String()), nil
	}
	if textEqual(style, "3") || textEqual(in.Version, "3") {
		appendText(t("<div class=\"pgs cl\"><div class=\"pg\">"))
		if page > 1 {
			url, err := pageURL(page - 1)
			if err != nil {
				return nil, err
			}
			appendText(t("<a href=\""), url, t("\" class=\"prev\">&nbsp;&nbsp;</a>"))
		}
		group := (page+7)/8 - 1
		start := group*8 + 1
		end := start + 8
		if textEqual(in.Version, "2") {
			group = (page+2)/3 - 1
			start = group*3 + 1
			end = start + 3
		}
		for number := start; number < end && number <= count; number++ {
			if page == number {
				appendText(t("<strong>"), n(number), t("</strong>"))
				continue
			}
			url, err := pageURL(number)
			if err != nil {
				return nil, err
			}
			appendText(t("<a href=\""), url, t("\" >"), n(number), t("</a>"))
		}
		appendText(t("<label><input type=\"text\" name=\"custompage\" class=\"px\" size=\"2\" title=\"\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c\" value=\""), n(page+1), t("\" onkeydown=\"if(event.keyCode==13) {window.location='"))
		if in.Rewrite {
			appendText(in.HTMLURL, t("'.replace(/\\[lpage\\]/,this.value);; doane(event);}\">"))
		} else {
			appendText(in.URL, t("&amp;page=' + this.value;; doane(event);}\">"))
		}
		appendText(t("<span title=\"\u5171 "), n(count), t(" \u9875\"> / "), n(count), t(" \u9875</span></label>"))
		url, err := pageURL(page + 1)
		if err != nil {
			return nil, err
		}
		appendText(t(" <a href=\""), url, t("\" class=\"nxt\">\u4e0b\u4e00\u9875</a></div></div>"))
		return out, nil
	}
	if textEqual(style, "2") {
		// The HTML overload deliberately keeps ordinary URLs in this branch.
		appendText(t("<div class=\"pgs cl\"><div class=\"pg\"><a href=\""), in.URL, t("&amp;page="), n(page-1), t("\" class=\"nxt\">\u4e0a\u4e00\u9875</a><a><select class=\"px\" name=\"lp\" onChange=\"window.location='"), in.URL, t("&amp;page=' + this.value;\">"))
		for number := int64(1); number <= count; number++ {
			appendText(t("<option value='"), n(number))
			if page == number {
				appendText(t("' selected>\u7b2c"))
			} else {
				appendText(t("'>\u7b2c"))
			}
			appendText(n(number), t("\u9875</option>"))
		}
		appendText(t("</select></a> <a href=\""), in.URL, t("&amp;page="), n(page+1), t("\" class=\"nxt\">\u4e0b\u4e00\u9875</a></div></div>"))
		return out, nil
	}
	wml := textEqual(in.Version, "1")
	if (textEqual(style, "0") || textEqual(style, "1")) && !wml {
		appendText(t("<div id=\"KL_show_next_list\" style=\"display:none\"></div>"),
			t("<div class=\"btBox\"><div class=\"bt1\"><a id=\"KL_loadmore\" href=\"javascript:;\" onclick=\"KL_show_next('"), n(count), t("','"), n(in.PageSize), t("','"), n(page), t("','"), in.URL,
			t("','page')\"><span id=\"KL_show_loadimg\" ></span> <span id=\"KL_show_tip\">\u52a0\u8f7d\u66f4\u591a("), n(page), t("/"), n(count), t(")</span></a></div></div>"),
			t("<script src=\"/NetCSS/KL_common.js\" language=\"javascript\"></script>"))
	}
	if !textEqual(style, "1") {
		if in.URL == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return nil, fmt.Errorf("%w: IndexOf", ErrWAPLayoutPaginationPending)
		}
		index, err := p.IndexOf(in.URL, t("classid=0"))
		if err != nil {
			return nil, err
		}
		if index < 0 {
			return out, nil
		}
	}
	if !wml {
		appendText(t("<div class=\"btBox\"><div class=\"bt2\">"))
	}
	next, err := pageURL(page + 1)
	if err != nil {
		return nil, err
	}
	prev, err := pageURL(page - 1)
	if err != nil {
		return nil, err
	}
	appendText(t("<a href=\""), next, t("\">\u4e0b\u4e00\u9875</a> <a href=\""), prev, t("\">\u4e0a\u4e00\u9875</a> "))
	if !wml {
		appendText(t("</div></div>"))
	}
	if count > 0 {
		appendText(t("<div class=\"showpage\">\u7b2c "), n(page), t("/"), n(count), t(" \u9875\uff0c\u5171 "), n(in.Total), t(" \u6761 "))
		if wml {
			appendText(t("<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" format=\"*N\" size=\"3\" maxlength=\"8\" value=\""), n(page), t("\"/><anchor><go href=\""), in.URL,
				t("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"page\" value=\"$(page)\"/></go>\u7ffb\u9875</anchor><br/>"))
		} else {
			if in.URL == nil {
				return nil, legacy.ErrCLRNullString
			}
			url := in.URL.Replace("&amp;", "&")
			parts := wapPaginationSplit(url, '?')
			if len(parts) < 2 {
				return nil, &WAPPaginationIndexError{}
			}
			appendText(t("<form name=\"go\" method=\"get\" action=\""), parts[0], t("\"><input type=\"text\" name=\"page\" value=\""), n(page), t("\" style=\"width:30px\" data-role=\"none\"/>"))
			for _, parameter := range wapPaginationSplit(parts[1], '&') {
				pair := wapPaginationSplit(parameter, '=')
				if len(pair) < 2 {
					return nil, &WAPPaginationIndexError{}
				}
				appendText(t(" <input type=\"hidden\" name=\""), pair[0], t("\" value=\""), pair[1], t("\" /> "))
			}
			appendText(t("<input type=\"submit\" name=\"go\" class=\"urlbtn\" value=\"\u7ffb\u9875\" data-role=\"none\"/></form>"))
		}
		appendText(t("</div>"))
	}
	return out, nil
}
