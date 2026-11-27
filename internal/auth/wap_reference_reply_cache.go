package auth

import "kelin-go/internal/legacy"

// Retain the old key as a substring so existing reply/admin invalidations and
// the cache timer clear both profiles. Old pages never consume the new entry.
func wapReferenceReplyCacheKey(key legacy.Text) legacy.Text {
	if key == nil {
		return nil
	}
	return append(legacy.TextFromString("reference-book-view-v1:"), key...)
}

func validateWAPReferenceReplyCache(value any) error {
	list, err := wapBookViewReplyListReference(value)
	if err != nil || list == nil {
		return err
	}
	for _, row := range list.Rows {
		if row == nil || row.Reference == nil {
			return wapBookViewPending("reference reply cache metadata missing")
		}
	}
	return nil
}

func (r *WAPCacheRuntime) BindReferenceBookViewReplyCache(p WAPBookViewReplyCacheSteps) WAPBookViewReplyCacheSteps {
	p = r.BindBookViewReplyCache(p)
	get := p.TryGetValue
	p.TryGetValue = func(owner any, key legacy.Text) (WAPBookViewReplyCacheLookup, error) {
		result, err := get(owner, wapReferenceReplyCacheKey(key))
		if err == nil {
			err = validateWAPReferenceReplyCache(result.List)
		}
		return result, err
	}
	return p
}

func (r *WAPCacheRuntime) BindReferenceBookViewReplyList(p WAPBookViewReplyListSteps) WAPBookViewReplyListSteps {
	p = r.BindBookViewReplyList(p)
	add := p.CacheAdd
	p.CacheAdd = func(owner any, key legacy.Text, value any) error {
		if err := validateWAPReferenceReplyCache(value); err != nil {
			return err
		}
		return add(owner, wapReferenceReplyCacheKey(key), value)
	}
	return p
}
