package auth

import "kelin-go/internal/legacy"

func referenceBookViewPagingRecover(err *error) {
	if caught := recover(); caught != nil {
		if f, ok := caught.(wapBookViewFailure); ok {
			*err = f.err
		} else {
			panic(caught)
		}
	}
}

// The reference page stores the canonical ID before applying its empty fallback.
// Its caller owns the single lpage request read at the original assignment.
func SetWAPReferenceBookViewListPage(s *WAPBookViewState, raw legacy.Text, p WAPBookViewPageSteps) (err error) {
	defer referenceBookViewPagingRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	value := wapBookViewOp(p, "positive-id-text", "", []any{raw}, func() (legacy.Text, error) {
		return wapReferencePositiveID(raw), nil
	})
	wapBookViewSet(p, "lpage", &s.LPage, value)
	if textEqual(wapBookViewRead(p, "lpage", &s.LPage), "") {
		wapBookViewSet(p, "lpage", &s.LPage, legacy.TextFromString("1"))
	}
	return nil
}

// Book_View uses Int32.TryParse, unlike Book_Re's independent Int64 page field.
// Keep the raw parser: String.Trim would admit extra Unicode whitespace here.
func referenceBookViewSafePage(raw legacy.Text) int64 {
	n, err := legacy.ParseCLRInt64ZhCN(raw)
	if err != nil || n < 1 || n > 2147483647 {
		return 1
	}
	if n > 1000 {
		return 1000
	}
	return n
}

// Prepare only the reference page's size and page assignments. The existing
// lifecycle still performs CheckFunction afterward, outside the business catch.
func PrepareWAPReferenceBookViewPagination(s *WAPBookViewState, p WAPBookViewPageSteps) (err error) {
	defer referenceBookViewPagingRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	size := func(name string, model any) int64 {
		if wapNullModelReference(model) {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		value := wapBookViewOp(p, "model-get", "MaxPerPage_Content", []any{model}, func() (int64, error) {
			if p.Model.UserNumber == nil {
				return 0, wapBookViewPending("reference " + name + " getter MaxPerPage_Content")
			}
			return p.Model.UserNumber(model, "MaxPerPage_Content")
		})
		return wapBookViewOp(p, "normalize-content-page-size", "", []any{value}, func() (int64, error) {
			if value < 100 {
				return 100, nil
			}
			if value > 10000 {
				return 10000, nil
			}
			return value, nil
		})
	}
	wapBookViewSet(p, "pageSize", &s.PageSize, size("user", wapBookViewRead(p, "userVo", &s.User)))
	if wapBookViewRead(p, "pageSize", &s.PageSize) < 100 {
		wapBookViewSet(p, "pageSize", &s.PageSize, size("site", wapBookViewRead(p, "siteVo", &s.Site)))
	}
	raw := wapBookViewOp(p, "request", "vpage", nil, func() (legacy.Text, error) {
		if p.RequestValue == nil {
			return nil, wapBookViewPending("reference GetSafeViewPage GetRequestValue")
		}
		return p.RequestValue(legacy.TextFromString("vpage"))
	})
	page := wapBookViewOp(p, "safe-view-page", "", []any{raw}, func() (int64, error) {
		return referenceBookViewSafePage(raw), nil
	})
	wapBookViewSet(p, "CurrentPage", &s.CurrentPage, page)
	return nil
}
