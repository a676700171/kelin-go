package auth

import "kelin-go/internal/legacy"

func referenceBookListCacheKey(key legacy.Text) legacy.Text {
	if key == nil {
		return nil
	}
	return append(legacy.TextFromString("reference-book-list-v1:"), key...)
}

// Keep the original key intact for existing substring-based invalidation and
// keep the captured dictionary owner and reset timer. WML uses its old keys.
func (r *WAPCacheRuntime) ReferenceBookListCache() (*WAPBookListCache, error) {
	p, err := r.BookListCache()
	if err != nil || p == nil {
		return p, err
	}
	get, add := p.Get, p.Add
	p.Get = func(key legacy.Text, out **WAPBBSList) error {
		if err := get(referenceBookListCacheKey(key), out); err != nil {
			return err
		}
		return validateReferenceBookListCache(*out)
	}
	p.Add = func(key legacy.Text, list *WAPBBSList) error {
		if err := validateReferenceBookListCache(list); err != nil {
			return err
		}
		return add(referenceBookListCacheKey(key), list)
	}
	return p, nil
}

func validateReferenceBookListCache(list *WAPBBSList) error {
	if list == nil {
		return nil
	}
	for _, row := range list.Rows {
		if _, err := ReadWAPReferenceBookListData(list, row); err != nil {
			return err
		}
	}
	return nil
}
