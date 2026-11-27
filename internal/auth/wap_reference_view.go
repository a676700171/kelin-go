package auth

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceViewPending = errors.New("reference bbs/view.aspx boundary is pending")

type WAPReferenceViewSteps struct {
	Collection     func() (legacy.Values, error)
	IsNumeric      func(legacy.Text) (bool, error)
	NewBook        func() (any, error)
	GetBook        func(any, int64) (*WAPBBSModel, error)
	ApplicationGet func(legacy.Text) (any, error)
	ApplicationSet func(legacy.Text, any) error
	NewPageModels  func() (any, error)
	GetPageModels  func(any, int64) ([]*WAPReferencePageModel, error)
	AutoVersion    func() (legacy.Text, error)
}

// This wrapper is Page, not PageWap. It resolves the transfer before the target
// acquires its session or runs base loading, charging, and rendering.
func ResolveWAPReferenceView(method string, p WAPReferenceViewSteps) (target, body legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapBookViewFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	x := legacy.TextFromString
	need := func(ok bool, name string) {
		if !ok {
			panic(wapBookViewFailure{fmt.Errorf("%w: %s", ErrWAPReferenceViewPending, name)})
		}
	}
	id, site, class := x(""), x(""), x("")
	need(p.IsNumeric != nil, "IsNumeric")
	if !wapBookViewMust(p.IsNumeric(id)) {
		id = x("0")
	}
	var extra legacy.Text
	if strings.EqualFold(method, "GET") || strings.EqualFold(method, "POST") {
		need(p.Collection != nil, "Request collection")
		collection := wapBookViewMust(p.Collection())
		seen := map[string]bool{}
		for _, field := range collection {
			if field.Name == nil {
				continue
			}
			// The existing request collection comparer is qualified for ASCII.
			for _, unit := range field.Name {
				need(unit <= 127, "non-ASCII AllKeys comparer")
			}
			name := strings.ToLower(field.Name.String())
			if seen[name] {
				continue
			}
			seen[name] = true
			value := collection.Get(field.Name.String())
			switch name {
			case "id":
				id = value
			case "siteid":
				site = value
			case "classid":
				class = value
			default:
				if value == nil || len(value) != 0 {
					extra = append(extra, '&')
					extra = append(extra, field.Name...)
					extra = append(extra, '=')
					extra = append(extra, x(legacy.URLEncode(value))...)
				}
			}
		}
	}
	if textEqual(site, "") || textEqual(class, "") {
		need(p.NewBook != nil, "new wap_bbs_BLL")
		owner := wapBookViewMust(p.NewBook())
		number := wapBookViewMust(legacy.ParseCLRInt64ZhCN(id))
		need(p.GetBook != nil, "wap_bbs.GetModel")
		book := wapBookViewMust(p.GetBook(owner, number))
		if book == nil {
			return nil, concatWAPGateText(x("<html><title>\u63d0\u793a</title><body>\u62b1\u6b49\uff0c\u627e\u4e0d\u5230ID="), id, x("\u6b64\u8bb0\u5f55\uff01<br/><br/><a href=\"javascript:;\" onClick=\"javascript:history.back(-1);\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"/\">\u8fd4\u56de\u9996\u9875</a></body></html>")), nil
		}
		site, class = x(strconv.FormatInt(book.UserID, 10)), x(strconv.FormatInt(book.BookClassID, 10))
	}
	if !wapBookViewMust(p.IsNumeric(site)) {
		site = x("0")
	}
	key := concatWAPGateText(x("PM"), site)
	need(p.ApplicationGet != nil, "Application.Get")
	cached := wapBookViewMust(p.ApplicationGet(key))
	var models []*WAPReferencePageModel
	if wapNullModelReference(cached) {
		need(p.NewPageModels != nil, "new wap_PageModel_BLL")
		owner := wapBookViewMust(p.NewPageModels())
		number := wapBookViewMust(legacy.ParseCLRInt64ZhCN(site))
		need(p.GetPageModels != nil, "wap_PageModel.GetListVo")
		models = wapBookViewMust(p.GetPageModels(owner, number))
		need(p.ApplicationSet != nil, "Application.Set")
		var value any
		if models != nil {
			value = models
		}
		wapBookViewMust(true, p.ApplicationSet(key, value))
	} else {
		// Source performs a second Get on a hit; do not cache that first read.
		cached = wapBookViewMust(p.ApplicationGet(key))
		if !wapNullModelReference(cached) {
			var ok bool
			models, ok = cached.([]*WAPReferencePageModel)
			need(ok, "Application PageModel list cast")
		}
	}
	need(p.AutoVersion != nil, "GetVersionAuto")
	version := wapBookViewMust(p.AutoVersion())
	args := concatWAPGateText(x("siteid="), site, x("&classid="), class, x("&id="), id, extra)
	for _, model := range models {
		if model == nil {
			return nil, nil, legacy.ErrCLRNullString
		}
		name := wapBookViewMust(legacy.CLRLowerZhCN(model.PageName))
		if textEqual(name, "/bbs/book_view.aspx") && wapBookViewChargeEqual(model.Ver, version) {
			return concatWAPGateText(model.HTMLCode, x("?route=1&"), args), nil, nil
		}
	}
	return concatWAPGateText(x("/bbs/book_view.aspx?"), args), nil, nil
}
