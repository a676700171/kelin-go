package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

// GetWMLContentLatestTemplate is the actual latest two-argument overload.
// Unlike the four-argument owner it reloads when a cached list lacks this ID,
// skips null entries and coalesces a matching null Content2 to empty text.
func (r *WAPCacheRuntime) GetWMLContentLatestTemplate(id, site legacy.Text, p WAPWMLContentSteps) (out legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	out = legacy.Text{}
	wmlContentNeed(p.IsNumeric != nil, "latest template IsNumeric")
	if !linkLayoutMust(p.IsNumeric(id)) || len(site) == 0 {
		return out, nil
	}
	find := func(list *WAPWMLContentList) (legacy.Text, bool) {
		if list != nil {
			for _, item := range list.Values {
				if item != nil && textEqual(id, strconv.FormatInt(item.ID, 10)) {
					if item.Content2 == nil {
						return legacy.Text{}, true
					}
					return item.Content2, true
				}
			}
		}
		return nil, false
	}
	var value *WAPWMLContentList
	if dictionary := r.WML.Load(); dictionary != nil {
		var e error
		value, _, e = dictionary.TryGet(site)
		if e != nil {
			return nil, e
		}
	}
	if found, ok := find(value); ok {
		return found, nil
	}
	instance := linkLayoutMust(r.InstanceName())
	wmlContentNeed(p.NewBLL != nil, "latest template WML BLL")
	owner := linkLayoutMust(p.NewBLL(instance))
	if wapNullModelReference(owner) {
		return nil, legacy.ErrCLRNullString
	}
	wmlContentNeed(p.List != nil, "latest template WML list")
	value = linkLayoutMust(p.List(owner, concatWAPGateText(legacy.TextFromString(" ischeck=0 and (userid=1000 or userid="), site, legacy.TextFromString(")"))))
	if e := r.ClearWMLContent(site); e != nil {
		return nil, e
	}
	if dictionary := r.WML.Load(); value != nil && dictionary != nil {
		_, exists, e := dictionary.TryGet(site)
		if e != nil {
			return nil, e
		}
		if !exists {
			if e := dictionary.Add(site, value); e != nil {
				return nil, e
			}
		}
	}
	if found, ok := find(value); ok {
		return found, nil
	}
	return out, nil
}
