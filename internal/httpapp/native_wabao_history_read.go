package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Return the real partially initialized window with the error. The original
// showclass catches after each assignment; it does not reset the whole page.
func nativeWaBaoHistoryWindow(p NativeWaBaoRequest, count func() (int64, error)) (auth.NativeWaBaoListWindow, error) {
	w := auth.NativeWaBaoListWindow{Size: p.PageSize, Page: 1}
	total, err := p.Value("getTotal")
	if err != nil {
		return w, err
	}
	if total != "" && total != "0" {
		parsed, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(total))
		if e == nil && (parsed < -2147483648 || parsed > 2147483647) {
			e = legacy.ErrCLROverflow
		}
		if e != nil {
			return w, e
		}
		w.Total = parsed
	} else {
		parsed, e := count()
		if e != nil {
			return w, e
		}
		w.Total = parsed
	}
	if err != nil {
		return w, err
	}
	page, err := p.Value("page")
	if err != nil {
		return w, err
	}
	if page != "" {
		parsed, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page))
		if e != nil {
			return w, e
		}
		w.Page = parsed
	}
	parsed, err := auth.WAPCheckCurrentPage(w.Total, w.Size, w.Page)
	if err == nil {
		w.Page = parsed
	}
	return w, err
}

func (s NativeWaBaoService) historyRead(ctx context.Context, p NativeWaBaoRequest, v *frontend.WaBaoView, filter auth.NativeWaBaoFilter, year, period, lpage string, query url.Values) (err error) {
	data := &frontend.WaBaoHistoryData{Year: year, Period: period, LPage: lpage, GameID: "waBao", ListNull: true,
		Form: s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoHistory), nil, "")}
	v.History, v.Title = data, "\u5386\u53f2\u5f00\u5956"
	defer func() {
		if err == nil {
			return
		}
		// A migration gap is not the original ex.ToString catch. In particular
		// missing source/formatting must not become a successful empty list.
		if errors.Is(err, auth.ErrNativeWaBaoDependency) || errors.Is(err, ErrNativeHomepagePending) || errors.Is(err, auth.ErrWAPToWMLPending) {
			return
		}
		if s.WholeBody != nil {
			if displayErr := nativeWaBaoOriginalError(ctx, p, err); displayErr != nil {
				err = errors.Join(err, displayErr)
				return
			}
			v.Error = nativeWaBaoOriginalLiteral(p.originalBody.ErrorSource)
			err = nil
			return
		}
		originalError, displayErr := s.Presentation.WaBaoError(ctx, p, err)
		if displayErr != nil {
			err = errors.Join(err, displayErr)
			return
		}
		if originalError == nil {
			err = errors.Join(err, auth.ErrNativeWaBaoDependency)
			return
		}
		v.Error = originalError
		err = nil
	}()
	window, err := nativeWaBaoHistoryWindow(p, func() (int64, error) { return s.Business.Store.CountRounds(ctx, filter) })
	if err != nil {
		return err
	}
	// Original GetPageLink is assigned BEFORE the DAL GetListVo call. Keep
	// that pagination and the initial null list if the subsequent read fails.
	query.Set("getTotal", nativeWaBaoNumber(window.Total))
	v.Pagination = s.pagination(p, *v, window, query)
	rows, err := s.Business.Store.Rounds(ctx, filter, window)
	if err != nil {
		return err
	}
	data.ListNull, data.Rows = rows == nil, s.draws(*v, rows)
	return nil
}
