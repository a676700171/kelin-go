package auth

import "kelin-go/internal/legacy"

// Each field read captures the current dictionary, not a later replacement.
func (r *WAPCacheRuntime) BookListTotalCache() (*WAPBookListTotalCache, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	d := r.Temp.Load()
	if d == nil {
		return nil, nil
	}
	return &WAPBookListTotalCache{Owner: d, Get: func(key legacy.Text, out *legacy.Text) error {
		value, _, err := d.TryGet(key)
		if err != nil {
			return err
		}
		if out == nil {
			return legacy.ErrCLRNullString
		}
		*out = value
		return nil
	}, Add: d.Add}, nil
}

func (r *WAPCacheRuntime) BookListCache() (*WAPBookListCache, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	d := r.BBS.Load()
	if d == nil {
		return nil, nil
	}
	return &WAPBookListCache{Owner: d, Get: func(key legacy.Text, out **WAPBBSList) error {
		value, _, err := d.TryGet(key)
		if err != nil {
			return err
		}
		var list *WAPBBSList
		if value != nil {
			var ok bool
			list, ok = value.(*WAPBBSList)
			if !ok {
				return wapBookListPending("DataBBSArray list value adapter")
			}
		}
		if out == nil {
			return legacy.ErrCLRNullString
		}
		*out = list
		return nil
	}, Add: func(key legacy.Text, value *WAPBBSList) error { return d.Add(key, value) }}, nil
}
