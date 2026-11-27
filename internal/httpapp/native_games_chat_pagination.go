package httpapp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

// Original six-argument GetPageLink expressed as a typed native builder. This
// is not a prior formatter/DOM pass and is inserted into the full source once.
func nativeGamesChatPagination(s *NativeGamesChatService, p NativeWaBaoRequest, w auth.NativeWaBaoListWindow, q url.Values) *frontend.HomepageContent {
	if w.Size == 0 {
		return nil
	}
	number := func(n int64) string { return strconv.FormatInt(n, 10) }
	pages := w.Total / w.Size
	if w.Total%w.Size != 0 {
		pages++
	}
	// GetPageLink clamps its own local page again after CheckCurrpage. At
	// total=0 the DAL page stays 0 but the reference display page becomes 1.
	page := w.Page
	if page > pages {
		page = pages
	} else if page < 1 {
		page = 1
	}
	link := func(page int64) frontend.GamesChatControl {
		query, _ := url.ParseQuery(q.Encode())
		query.Set("page", number(page))
		return s.control(http.MethodGet, nativeGamesChatConversationPath, query)
	}
	previous, next := link(page-1), link(page+1)
	content := &frontend.HomepageContent{Values: map[string]string{"current": number(page), "pages": number(pages), "total": number(w.Total), "next-value": number(page + 1), "previous": previous.URL, "next": next.URL, "path": nativeGamesChatConversationPath, "base": nativeGamesChatConversationPath + "?" + q.Encode()}, Lists: map[string][]frontend.HomepageItem{}}
	var inputs strings.Builder
	for _, key := range []string{"action", "siteid", "classid", "nid", "lpage", "getTotal"} {
		content.Values["parameter-"+key] = q.Get(key)
		inputs.WriteString(` <input type="hidden" name="` + key + `" value="{{index .Values "parameter-` + key + `"}}" /> `)
	}
	if p.Version != "1" && p.Version != "2" {
		start := ((page+7)/8-1)*8 + 1
		for itemPage := start; itemPage < start+8 && itemPage <= pages; itemPage++ {
			c := link(itemPage)
			key := number(itemPage)
			item := frontend.HomepageItem{Key: key, Label: key, URL: c.URL, PendingReason: c.UnavailableReason}
			if itemPage == page {
				item.Detail = "current"
			}
			content.Lists["pages"] = append(content.Lists["pages"], item)
		}
		prior := ""
		if page > 1 {
			prior = `<a href="{{index .Values "previous"}}" class="prev">&nbsp;&nbsp;</a>`
		}
		content.Values["jump-title"] = "\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c"
		content.Values["pages-title"] = "\u5171 " + number(pages) + " \u9875"
		content.Values["pages-label"] = " / " + number(pages) + " \u9875"
		content.Values["next-label"] = "\u4e0b\u4e00\u9875"
		// The old onkeydown/doane event is a platform widget, not stored code
		// to execute. Inline native GET preserves the same Enter navigation,
		// input appearance and query values without broadening DOM event scope.
		content.Template = `<div class="pgs cl"><div class="pg">` + prior + `{{range .Lists.pages}}{{if eq .Detail "current"}}<strong>{{.Label}}</strong>{{else}}<a href="{{.URL}}">{{.Label}}</a>{{end}}{{end}}<form name="go" method="get" action="{{index .Values "path"}}" style="display:inline"><label><input type="text" name="page" class="px" size="2" title="{{index .Values "jump-title"}}" value="{{index .Values "next-value"}}"><span title="{{index .Values "pages-title"}}">{{index .Values "pages-label"}}</span></label>` + inputs.String() + `</form> <a href="{{index .Values "next"}}" class="nxt">{{index .Values "next-label"}}</a></div></div>`
		return content
	}
	if pages <= 0 {
		return nil
	}
	content.Values["next-label"], content.Values["previous-label"] = "\u4e0b\u4e00\u9875", "\u4e0a\u4e00\u9875"
	content.Values["page-label"], content.Values["total-label"], content.Values["row-label"], content.Values["jump-label"] = "\u9875\uff0c\u5171", "\u7b2c", "\u6761", "\u7ffb\u9875"
	content.Template = `<div class="btBox"><div class="bt2"><a href="{{index .Values "next"}}">{{index .Values "next-label"}}</a> <a href="{{index .Values "previous"}}">{{index .Values "previous-label"}}</a> </div></div><div class="showpage">{{index .Values "total-label"}} {{index .Values "current"}}/{{index .Values "pages"}} {{index .Values "page-label"}} {{index .Values "total"}} {{index .Values "row-label"}} <form name="go" method="get" action="{{index .Values "path"}}"><input type="text" name="page" value="{{index .Values "current"}}" style="width:30px" data-role="none"/>` + inputs.String() + `<input type="submit" name="go" class="urlbtn" value="{{index .Values "jump-label"}}" data-role="none"/></form></div>`
	return content
}
