package auth

import (
	"errors"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceListPending = errors.New("reference bbs/list.aspx boundary is pending")

type WAPReferenceListSteps struct {
	Collection     func() (legacy.Values, error)
	Host           func() (legacy.Text, error)
	ClassSite      func(int64, legacy.Text) (legacy.Text, error)
	IsNumeric      func(legacy.Text) (bool, error)
	ApplicationGet func(legacy.Text) (any, error)
	ApplicationSet func(legacy.Text, any) error
	NewPageModels  func() (any, error)
	GetPageModels  func(any, int64) ([]*WAPReferencePageModel, error)
	AutoVersion    func() (legacy.Text, error)
}

// The source wrapper is Page, not PageWap. Resolve its transfer without opening
// a session or running the target's loading, permissions, charging or rendering.
func ResolveWAPReferenceList(method string, p WAPReferenceListSteps) (target legacy.Text, err error) {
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
			panic(wapBookViewFailure{fmt.Errorf("%w: %s", ErrWAPReferenceListPending, name)})
		}
	}
	site, class, key := x(""), x(""), x("")
	var extra legacy.Text
	if strings.EqualFold(method, "GET") || strings.EqualFold(method, "POST") {
		need(p.Collection != nil, "Request collection")
		collection := wapBookViewMust(p.Collection())
		seen := map[string]bool{}
		for _, field := range collection {
			if field.Name == nil {
				continue
			}
			// Match the qualified view-wrapper collection domain, not a new
			// Unicode NameValueCollection comparer.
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
			case "siteid":
				site = value
			case "classid":
				class = value
			case "key":
				key = value
			default:
				if !textEqual(value, "") {
					extra = concatWAPGateText(extra, x("&"), field.Name, x("="), value)
				}
			}
		}
	}
	if textEqual(site, "") {
		need(p.Host != nil, "HTTP_HOST")
		host := wapBookViewMust(p.Host())
		if host == nil {
			return nil, legacy.ErrCLRNullString
		}
		number := wapBookViewMust(legacy.ParseCLRInt64ZhCN(class))
		need(p.ClassSite != nil, "GetClassToSiteid")
		site = wapBookViewMust(p.ClassSite(number, host))
	}
	need(p.IsNumeric != nil, "IsNumeric")
	if !wapBookViewMust(p.IsNumeric(site)) {
		site = x("0")
	}
	cacheKey := concatWAPGateText(x("PM"), site)
	need(p.ApplicationGet != nil, "Application.Get")
	cached := wapBookViewMust(p.ApplicationGet(cacheKey))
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
		wapBookViewMust(true, p.ApplicationSet(cacheKey, value))
	} else {
		// A cache hit performs a second Get before the source list cast.
		cached = wapBookViewMust(p.ApplicationGet(cacheKey))
		if !wapNullModelReference(cached) {
			var ok bool
			models, ok = cached.([]*WAPReferencePageModel)
			need(ok, "Application PageModel list cast")
		}
	}
	need(p.AutoVersion != nil, "GetVersionAuto")
	version := wapBookViewMust(p.AutoVersion())
	args := concatWAPGateText(x("siteid="), site, x("&classid="), class, x("&key="), key, extra)
	for _, model := range models {
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		name := wapBookViewMust(legacy.CLRLowerZhCN(model.PageName))
		if textEqual(name, "/bbs/book_list.aspx") && wapBookViewChargeEqual(model.Ver, version) {
			return concatWAPGateText(model.HTMLCode, x("?route=1&"), args), nil
		}
	}
	return concatWAPGateText(x("/bbs/book_list.aspx?"), args), nil
}
