package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeHorseCheckPage(total, size, page int64) (int64, error) {
	if size == 0 {
		return 0, errors.New("Attempted to divide by zero.")
	}
	pages := total / size
	if total%size != 0 {
		pages++
	}
	if page > pages {
		return pages, nil
	} else if page < 1 {
		return 1, nil
	}
	return page, nil
}
func nativeHorseInt32(value int64) error {
	if value < -2147483648 || value > 2147483647 {
		return legacy.ErrCLROverflow
	}
	return nil
}

func (s *NativeHorseService) bets(ctx context.Context, p NativeWaBaoRequest, raw map[string]string) (*frontend.HorseBetsPage, error) {
	user, err := p.Value("touserid")
	if err != nil {
		return nil, err
	}
	period, err := p.Value("toid")
	if err != nil {
		return nil, err
	}
	win, err := p.Value("towin")
	if err != nil {
		return nil, err
	}
	if !auth.WaBaoNumeric(user) {
		user = "0"
	}
	if !auth.WaBaoNumeric(period) {
		period = "0"
	}
	filter := auth.NativeHorseFilter{SiteID: p.Actor.SiteID}
	if user != "0" {
		n, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(user))
		if e != nil {
			return nil, e
		}
		filter.UserID = &n
	}
	if period != "0" {
		n, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(period))
		if e != nil {
			return nil, e
		}
		filter.PeriodID = &n
	}
	if win != "" {
		state := int64(2)
		if win == "1" {
			state = 1
		}
		filter.State = &state
	}
	form := frontend.HorseBinding{PendingReason: frontend.HorseOwnerMissing}
	if s.Bindings.Control(http.MethodGet, nativeHorsePath(frontend.HorseBets), nil, "").Bound {
		form = frontend.HorseBinding{Bound: true}
	}
	data := &frontend.HorseBetsPage{ToUserID: user, ToID: period, ToWin: win, ListConfirmed: true, Form: form, Return: s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p)), Center: s.link(frontend.NativeGamesDirectoryPath, nativeHorseQ(p))}
	size := p.PageSize
	if err = nativeHorseInt32(size); err != nil {
		return data, err
	}
	totalText, err := p.Value("getTotal")
	if err != nil {
		return data, err
	}
	total := int64(0)
	if totalText != "" && totalText != "0" {
		total, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(totalText))
		if err == nil {
			err = nativeHorseInt32(total)
		}
	} else {
		total, err = s.Repository.CountHorseBets(ctx, filter)
	}
	if err != nil {
		return data, err
	}
	page := int64(1)
	pageText, err := p.Value("page")
	if err != nil {
		return data, err
	}
	if pageText != "" {
		page, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(pageText))
		if err != nil {
			return data, err
		}
	}
	page, err = nativeHorseCheckPage(total, size, page)
	if err != nil {
		return data, err
	}
	window := auth.NativeWaBaoListWindow{Size: size, Page: page, Total: total}
	query := nativeHorseQ(p, "touserid", user, "toid", period, "towin", win, "getTotal", strconv.FormatInt(total, 10))
	pager, err := nativeHorsePaginationSource(p.Version, window, query)
	if err != nil {
		return data, err
	}
	if pager != "" {
		data.Pagination = nativeHorseRawSlot(raw, "pagination", pager)
	}
	rows, err := s.Repository.HorseBets(ctx, filter, window, true)
	if err != nil {
		return data, err
	}
	if rows != nil {
		data.Rows = make([]frontend.HorseBetRow, 0, len(rows))
	}
	index := size * (page - 1)
	for i, row := range rows {
		index += 1
		user := strconv.FormatInt(row.UserID, 10)
		item := frontend.HorseBetRow{Number: strconv.FormatInt(index, 10), PeriodID: strconv.FormatInt(row.PeriodID, 10), UserID: user, TypesName: row.TypesName, Money: strconv.FormatInt(row.Money, 10), GetMoney: strconv.FormatInt(row.GetMoney, 10), State: int(row.State)}
		if user != strconv.FormatInt(p.Actor.UserID, 10) {
			item.Nickname = nativeHorseRawSlot(raw, "bet-name-"+strconv.Itoa(i), row.Nickname)
			q := url.Values{"siteid": {p.Context.SiteID}, "touserid": {user}}
			if p.Version != "1" {
				q.Set("sid", p.Context.SID)
			}
			item.User = s.link("/bbs/userinfo.html", q)
		}
		data.Rows = append(data.Rows, item)
	}
	return data, nil
}

// The original six-argument GetPageLink, with its reached version branch,
// boundary links, local reclamp, source labels and native associated controls.
// This is still source input for one whole-page ToWML pass, never final HTML.
func nativeHorsePaginationSource(version string, w auth.NativeWaBaoListWindow, q url.Values) (string, error) {
	page, err := nativeHorseCheckPage(w.Total, w.Size, w.Page)
	if err != nil {
		return "", err
	}
	pages := w.Total / w.Size
	if w.Total%w.Size != 0 {
		pages++
	}
	number := func(n int64) string { return strconv.FormatInt(n, 10) }
	path := nativeHorsePath(frontend.HorseBets)
	link := func(n int64) string {
		copy, _ := url.ParseQuery(q.Encode())
		copy.Set("page", number(n))
		return html.EscapeString(path + "?" + copy.Encode())
	}
	var out strings.Builder
	inputs := func() {
		for _, key := range []string{"siteid", "classid", "touserid", "toid", "towin", "getTotal"} {
			out.WriteString(` <input type="hidden" name="` + key + `" value="` + html.EscapeString(q.Get(key)) + `" /> `)
		}
	}
	if version != "1" && version != "2" {
		out.WriteString(`<div class="pgs cl"><div class="pg">`)
		if page > 1 {
			out.WriteString(`<a href="` + link(page-1) + `" class="prev">&nbsp;&nbsp;</a>`)
		}
		start := ((page+7)/8-1)*8 + 1
		for n := start; n < start+8 && n <= pages; n++ {
			if n == page {
				out.WriteString(`<strong>` + number(n) + `</strong>`)
			} else {
				out.WriteString(`<a href="` + link(n) + `" >` + number(n) + `</a>`)
			}
		}
		out.WriteString(`<form name="go" method="get" action="` + path + `" style="display:inline"><label><input type="text" name="page" class="px" size="2" title="` + "\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c" + `" value="` + number(page+1) + `"><span title="` + "\u5171 " + number(pages) + " \u9875" + `"> / ` + number(pages) + " \u9875" + `</span></label>`)
		inputs()
		out.WriteString(`</form> <a href="` + link(page+1) + `" class="nxt">` + "\u4e0b\u4e00\u9875" + `</a></div></div>`)
		return out.String(), nil
	}
	if pages <= 0 {
		return "", nil
	}
	if version != "1" {
		out.WriteString(`<div class="btBox"><div class="bt2">`)
	}
	out.WriteString(`<a href="` + link(page+1) + `">` + "\u4e0b\u4e00\u9875" + `</a> <a href="` + link(page-1) + `">` + "\u4e0a\u4e00\u9875" + `</a> `)
	if version != "1" {
		out.WriteString(`</div></div>`)
	}
	out.WriteString(`<div class="showpage">` + "\u7b2c " + number(page) + "/" + number(pages) + " \u9875\uff0c\u5171 " + number(w.Total) + " \u6761 " + `<form name="go" method="get" action="` + path + `">`)
	if version == "1" {
		out.WriteString(`<input title="` + "\u8f93\u5165\u9875\u7801" + `" name="page" inputmode="numeric" size="3" maxlength="8" value="` + number(page) + `"/>`)
	} else {
		out.WriteString(`<input type="text" name="page" value="` + number(page) + `" style="width:30px" data-role="none"/>`)
	}
	inputs()
	out.WriteString(`<input type="submit" name="go" class="urlbtn" value="` + "\u7ffb\u9875" + `" data-role="none"/></form>`)
	if version == "1" {
		out.WriteString(`<br/>`)
	} else {
		out.WriteString(`</div>`)
	}
	return out.String(), nil
}
