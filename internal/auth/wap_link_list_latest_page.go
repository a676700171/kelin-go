package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkListLatestPageSteps struct {
	WAPLinkListPageSteps
	Config         WAPLinkListLatestConfigSteps
	Rewrite        func() (legacy.Text, error)
	PageLinkLatest func(WAPLayoutPaginationInput) (legacy.Text, error)
	// NativeHTMLURL maps the existing native list route to an HTML-overload
	// page template. It receives the full ordinary URL, including search state.
	NativeHTMLURL func(legacy.Text) (legacy.Text, error)
}

type WAPLinkListLatestState struct {
	*WAPLinkListState
	Display *WAPLinkListLatestDisplay
}

func LoadWAPLinkListLatest(s *WAPLinkListLatestState, base WAPHomepageSteps, p WAPLinkListLatestPageSteps) error {
	if s == nil || s.WAPLinkListState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkListLatestPage(s, p)
}

func LoadWAPLinkListLatestPage(s *WAPLinkListLatestState, p WAPLinkListLatestPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLinkListState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	b := s.WAPLinkListState
	q := p.WAPLinkListPageSteps
	action := wapLinkPageRequest(q, "action")
	wapLinkPageStore(b, q, "action", action, func() { b.Action = action })
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	part := func(index int) legacy.Text {
		return wapLinkPageOp(q, "array-part", []any{s.Class.SmallImg, index}, func() (legacy.Text, error) {
			wapLinkNeed(q.ArrayPart != nil, "latest List array part")
			return q.ArrayPart(s.Class.SmallImg, '|', index)
		})
	}
	down := part(6)
	down = wapLinkPageOp(q, "trim-down", []any{down}, func() (legacy.Text, error) { wapLinkNeed(q.Trim != nil, "latest List Trim"); return q.Trim(down) })
	wapLinkPageStore(b, q, "downLink", down, func() { b.DownLink = down })
	if textEqual(wapLinkPageRequest(q, "go"), "first") {
		action = part(4)
		wapLinkPageStore(b, q, "action", action, func() { b.Action = action })
	}
	// Real config runs after class lifecycle and go=first, before any action
	// condition, count or list query. It never hydrates a synthetic Class.
	d := linkLayoutMust(ResolveWAPLinkListLatestDisplay(s.ClassID, s.Class.SmallImg, p.Config))
	d.DownLink = down
	s.Display = d
	if textEqual(s.ClassID, "0") {
		s.Class.Introduce = legacy.Text{}
		s.Class.DownTip = legacy.Text{}
	}
	mode := "class"
	for _, name := range []string{"new", "hot", "class", "smalltype", "search", "back", "good", "checking"} {
		if textEqual(action, name) {
			mode = name
			break
		}
	}
	return showWAPLinkListLatestAction(s, mode, p)
}

func showWAPLinkListLatestAction(s *WAPLinkListLatestState, mode string, p WAPLinkListLatestPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	b := s.WAPLinkListState
	q := p.WAPLinkListPageSteps
	x, c := legacy.TextFromString, concatWAPGateText
	visible := c(x(" ishidden=0 and userid="), s.SiteID)
	if mode == "checking" {
		visible = c(x(" userid="), s.SiteID)
	}
	var key, kind legacy.Text
	if mode == "search" {
		key = wapLinkPageRequest(q, "key")
		kind = wapLinkPageRequest(q, "type")
		if key == nil {
			return legacy.ErrCLRNullString
		}
		key = key.Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
	}
	titles := map[string][2]string{"class": {".动态排行", "所有动态排行"}, "new": {".最新内容", "所有最新内容"}, "hot": {".最热内容", "所有最热内容"}, "smalltype": {".支持率排行", "所有排行"}, "back": {".链入排行", "所有链入排行"}, "good": {".推荐", "所有推荐"}, "checking": {".审核中", "所有审核中"}, "search": {":", "查询内容:"}}
	if textEqual(s.ClassID, "0") {
		s.Condition = visible
		s.Class.ClassID = 0
		s.Class.Position = x("left")
		s.Class.Name = x(titles[mode][1])
		s.Class.SiteImg = x("NetImages/no.gif")
		if mode == "search" {
			s.Class.Name = c(s.Class.Name, key)
		}
	} else {
		s.Condition = c(visible, x(" and   book_classid in (select classid from [class] where childid="), s.ClassID, x(" union select '"), s.ClassID, x("') "))
		if mode != "class" {
			s.Class.Name = c(s.Class.Name, x(titles[mode][0]))
			if mode == "search" {
				s.Class.Name = c(s.Class.Name, key)
			}
		}
	}
	if mode == "good" {
		s.Condition = c(s.Condition, x(" and book_good=1 "))
	}
	if mode == "checking" {
		s.Condition = c(s.Condition, x(" and ishidden=1 "))
	}
	if mode == "search" {
		trim := wapLinkPageOp(q, "trim-key", []any{key}, func() (legacy.Text, error) { wapLinkNeed(q.Trim != nil, "latest List key.Trim"); return q.Trim(key) })
		if !textEqual(trim, "") {
			switch {
			case textEqual(kind, "title"):
				s.Condition = c(s.Condition, x(" and book_title like '%"), key, x("%' "))
			case textEqual(kind, "author"):
				s.Condition = c(s.Condition, x(" and book_author like '%"), key, x("%' "))
			case textEqual(kind, "days"):
				wapLinkNeed(q.IsNumeric != nil, "latest List IsNumeric")
				if !linkLayoutMust(q.IsNumeric(key)) {
					key = x("0")
				}
				s.Condition = c(s.Condition, x(" and  (DATEDIFF(dd, book_date, GETDATE()) < "), key, x(") "))
			}
		}
	}
	if q.AfterStore != nil {
		linkLayoutMust(true, q.AfterStore(b, "condition", s.Condition))
	}
	return runWAPLinkListLatestQuery(s, mode, kind, key, p)
}

func runWAPLinkListLatestQuery(s *WAPLinkListLatestState, mode string, kind, key legacy.Text, p WAPLinkListLatestPageSteps) (err error) {
	q := p.WAPLinkListPageSteps
	b := s.WAPLinkListState
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(wapBookActionFailure)
			if !ok {
				panic(v)
			}
			err = f.err
		}
		if err == nil || errors.Is(err, ErrWAPLinkPending) || (q.IsPending != nil && q.IsPending(err)) || (q.IsTerminal != nil && q.IsTerminal(err)) {
			return
		}
		if q.ExceptionString == nil || q.ErrorToString == nil {
			err = fmt.Errorf("%w: latest List diagnostic owner: %w", ErrWAPLinkPending, err)
			return
		}
		raw, e := q.ExceptionString(err)
		if e != nil {
			err = e
			return
		}
		value, e := q.ErrorToString(raw)
		if e != nil {
			err = e
			return
		}
		s.ERROR, err = value, nil
		if q.AfterStore != nil {
			err = q.AfterStore(b, "ERROR", value)
		}
	}()
	x, c := legacy.TextFromString, concatWAPGateText
	opNumber := func(stage string, args []any, fn func() (int64, error)) int64 {
		return wapLinkPageOp(q, stage, args, fn)
	}
	size := s.Class.IsModel
	if size < 1 {
		size = opNumber("site-page-size", nil, func() (int64, error) {
			if wapNullModelReference(s.Site) {
				return 0, legacy.ErrCLRNullString
			}
			wapLinkNeed(q.SiteNumber != nil, "latest List site size")
			return q.SiteNumber(s.Site, "MaxPerPage_Default")
		})
	}
	wapLinkPageStore(b, q, "pageSize", size, func() { s.PageSize = size })
	owner := wapLinkPageOp(q, "new-link", []any{s.InstanceName}, func() (any, error) {
		wapLinkNeed(q.NewLink != nil, "latest List BLL")
		return q.NewLink(s.InstanceName)
	})
	var total int64
	if !textEqual(wapLinkPageRequest(q, "getTotal"), "") {
		raw := wapLinkPageRequest(q, "getTotal")
		total = opNumber("parse-total", []any{raw}, func() (int64, error) {
			wapLinkNeed(q.ParseInt64 != nil, "latest List long.Parse")
			return q.ParseInt64(raw)
		})
	} else {
		total = int64(wapLinkPageOp(q, "count", []any{owner, s.Condition}, func() (int32, error) {
			if wapNullModelReference(owner) {
				return 0, legacy.ErrCLRNullString
			}
			wapLinkNeed(q.Count != nil, "latest List Count")
			return q.Count(owner, s.Condition)
		}))
	}
	wapLinkPageStore(b, q, "total", total, func() { s.Total = total })
	if !textEqual(wapLinkPageRequest(q, "page"), "") {
		raw := wapLinkPageRequest(q, "page")
		page := opNumber("parse-page", []any{raw, mode}, func() (int64, error) {
			if mode == "hot" || mode == "search" {
				wapLinkNeed(q.ParseInt32 != nil, "latest List int.Parse")
				n, e := q.ParseInt32(raw)
				return int64(n), e
			}
			wapLinkNeed(q.ParseInt64 != nil, "latest List long.Parse")
			return q.ParseInt64(raw)
		})
		wapLinkPageStore(b, q, "CurrentPage", page, func() { s.CurrentPage = page })
	}
	if mode == "class" {
		wapLinkPageOp(q, "check-function", []any{x("lin"), s.CurrentPage}, func() (bool, error) {
			wapLinkNeed(q.CheckFunction != nil, "latest List CheckFunction")
			return true, q.CheckFunction(x("lin"), s.CurrentPage)
		})
	}
	page := opNumber("check-current", []any{s.Total, s.PageSize, s.CurrentPage}, func() (int64, error) {
		wapLinkNeed(q.CheckCurrent != nil, "latest List CheckCurrpage")
		return q.CheckCurrent(s.Total, s.PageSize, s.CurrentPage)
	})
	wapLinkPageStore(b, q, "CurrentPage", page, func() { s.CurrentPage = page })
	index := s.PageSize * (page - 1)
	wapLinkPageStore(b, q, "index", index, func() { s.Index = index })
	action, order := mode, "id"
	switch mode {
	case "class":
		order = "book_top desc,last_time"
	case "hot":
		order = "book_click"
	case "smalltype":
		order = "smalltype"
	case "back":
		action, order = "new", "book_re"
	}
	url := c(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?action="+action+"&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID)
	if mode == "search" {
		encoded := wapLinkPageOp(q, "url-encode", []any{key}, func() (legacy.Text, error) {
			wapLinkNeed(q.UrlEncode != nil, "latest List UrlEncode")
			return q.UrlEncode(key)
		})
		url = c(url, x("&amp;type="), kind, x("&amp;key="), encoded)
	}
	number := wapLinkPageOp(q, "total-text", []any{total}, func() (legacy.Text, error) {
		wapLinkNeed(q.Int64Text != nil, "latest List total text")
		return q.Int64Text(total)
	})
	url = c(url, x("&amp;getTotal="), number)
	wapLinkPageStore(b, q, "linkURL", url, func() { s.LinkURL = url })
	links := wapLinkPageOp(q, "page-link-latest", []any{url}, func() (legacy.Text, error) {
		wapLinkNeed(p.Rewrite != nil && p.PageLinkLatest != nil, "latest List pagination owners")
		rewrite, e := p.Rewrite()
		if e != nil {
			return nil, e
		}
		rewriteOn := textEqual(rewrite, "1")
		pagerTotal := total
		var htmlURL legacy.Text
		if rewriteOn {
			wapLinkNeed(p.NativeHTMLURL != nil, "latest List native HTML page URL")
			htmlURL, e = p.NativeHTMLURL(url)
			if e != nil {
				return nil, e
			}
		} else if mode != "class" {
			wapLinkNeed(q.ConvertInt32 != nil, "latest List pager Convert.ToInt32")
			n, e := q.ConvertInt32(total)
			if e != nil {
				return nil, e
			}
			pagerTotal = int64(n)
		}
		wapLinkNeed(q.ArrayPart != nil, "latest List slot8")
		style, e := q.ArrayPart(s.Class.SmallImg, '|', 8)
		if e != nil {
			return nil, e
		}
		s.Display.PagerStyle = style
		return p.PageLinkLatest(WAPLayoutPaginationInput{Version: s.Ver, Language: s.Lang, Total: pagerTotal, PageSize: size, CurrentPage: page, URL: url, HTMLURL: htmlURL, Style: style, Rewrite: rewriteOn})
	})
	wapLinkPageStore(b, q, "linkURL", links, func() { s.LinkURL = links })
	models := wapLinkPageOp(q, "list-vo", []any{owner, size, page, s.Condition, order, total}, func() ([]*WAPLinkModel, error) {
		if wapNullModelReference(owner) {
			return nil, legacy.ErrCLRNullString
		}
		wapLinkNeed(q.ListVo != nil, "latest List ListVo")
		return q.ListVo(owner, size, page, s.Condition, x("*"), x(order), total, 1)
	})
	wapLinkPageStore(b, q, "listVo", models, func() { s.Models = models })
	adOwner := wapLinkPageOp(q, "new-ad", []any{s.InstanceName}, func() (any, error) { wapLinkNeed(q.NewAd != nil, "latest List AdBLL"); return q.NewAd(s.InstanceName) })
	where := c(x(" and systype='link' and siteid="), s.SiteID)
	ad := wapLinkPageOp(q, "ad-model", []any{adOwner, where}, func() (*WAPAdShowModel, error) {
		if wapNullModelReference(adOwner) {
			return nil, legacy.ErrCLRNullString
		}
		wapLinkNeed(q.AdModel != nil, "latest List AdModel")
		return q.AdModel(adOwner, where)
	})
	wapLinkPageStore(b, q, "adVo", ad, func() { s.Ad = ad })
	return nil
}
