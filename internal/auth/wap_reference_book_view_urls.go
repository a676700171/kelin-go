package auth

import "kelin-go/internal/legacy"

func referenceBookURLRecover(err *error) {
	if caught := recover(); caught != nil {
		if failure, ok := caught.(wapBookViewFailure); ok {
			*err = failure.err
		} else {
			panic(caught)
		}
	}
}

func PrepareWAPReferenceBookViewURL(s *WAPBookViewState, p WAPBookViewTitleAuthorSteps, rewrite func() (legacy.Text, error)) (err error) {
	defer referenceBookURLRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	q, t := WAPBookViewPageSteps{Observe: p.Observe}, legacy.TextFromString
	store := func(value legacy.Text) error {
		wapBookViewSet(q, "http_start_url", &s.HTTPStartURL, value)
		if p.AfterStore != nil {
			return p.AfterStore(s, "http_start_url", value)
		}
		return nil
	}
	url := concatWAPGateText(wapBookViewRead(q, "http_start", &s.HTTPStart), t("bbs/book_view.aspx?siteid="),
		wapBookViewRead(q, "siteid", &s.SiteID), t("&amp;classid="), wapBookViewRead(q, "classid", &s.ClassID),
		t("&amp;lpage="), wapBookViewRead(q, "lpage", &s.LPage), wapBookViewRead(q, "stypelink", &s.STypeLink))
	if err := store(url); err != nil {
		return err
	}
	if rewrite == nil {
		return wapBookViewPending("reference URL rewrite setting")
	}
	flag, err := rewrite()
	if err != nil {
		return err
	}
	if textEqual(flag, "1") {
		url = concatWAPGateText(wapBookViewRead(q, "http_start", &s.HTTPStart), t("bbs-[id].html?lpage="),
			wapBookViewRead(q, "lpage", &s.LPage), wapBookViewRead(q, "stypelink", &s.STypeLink))
		return store(url)
	}
	return nil
}

func BuildWAPReferenceBookViewPageLink(s *WAPBookViewState, p WAPBookViewContentSteps, rewrite func() (legacy.Text, error)) (result legacy.Text, err error) {
	defer referenceBookURLRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	if rewrite == nil {
		return nil, wapBookViewPending("reference content URL rewrite setting")
	}
	flag, err := rewrite()
	if err != nil {
		return nil, err
	}
	q := WAPBookViewPageSteps{Observe: p.Observe}
	ver, lang := wapBookViewRead(q, "ver", &s.Ver), wapBookViewRead(q, "lang", &s.Lang)
	number := func(name string, value *int64) int64 {
		n := wapBookViewRead(q, name, value)
		if n < -2147483648 || n > 2147483647 {
			panic(wapBookViewFailure{wapBookViewPending("reference content Int32 field: " + name)})
		}
		return n
	}
	total, size, current := number("totalPage", &s.TotalPage), number("pageSize", &s.PageSize), number("CurrentPage", &s.CurrentPage)
	url := wapBookViewRead(q, "http_start_url", &s.HTTPStartURL)
	id := wapBookViewRead(q, "id", &s.ID)
	if textEqual(flag, "1") {
		if url == nil {
			return nil, legacy.ErrCLRNullString
		}
		url = replaceWAPMessageText(url, "[id]", id)
	} else {
		url = concatWAPGateText(url, legacy.TextFromString("&amp;id="), id)
	}
	return wapBookViewContentOp(p, "page-link", "", []any{ver, lang, total, size, current, url}, func() (legacy.Text, error) {
		if p.PageLink != nil {
			return p.PageLink(ver, lang, total, size, current, url)
		}
		return WAPGetPageContentLink(ver, lang, total, size, current, url)
	}), nil
}
