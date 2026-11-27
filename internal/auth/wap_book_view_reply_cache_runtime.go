package auth

import "kelin-go/internal/legacy"

// Bind only the three reached cache leaves. Binding never initializes WapTool
// or supplies the still-unported reply constructor and face continuation.
func (r *WAPCacheRuntime) BindBookViewReplyCache(p WAPBookViewReplyCacheSteps) WAPBookViewReplyCacheSteps {
	if p.OpenCache == nil {
		p.OpenCache = func() (legacy.Text, error) { return r.Text("enabled") }
	}
	if p.CacheDictionary == nil {
		p.CacheDictionary = func() (any, error) {
			if err := r.Ensure(); err != nil {
				return nil, err
			}
			return r.BBSRe.Load(), nil
		}
	}
	if p.TryGetValue == nil {
		p.TryGetValue = func(saved any, key legacy.Text) (WAPBookViewReplyCacheLookup, error) {
			dictionary, ok := saved.(*WAPDictionary[any])
			if !ok {
				if wapNullModelReference(saved) {
					return WAPBookViewReplyCacheLookup{}, legacy.ErrCLRNullString
				}
				return WAPBookViewReplyCacheLookup{}, wapBookViewPending("reply cache captured Dictionary receiver")
			}
			value, found, err := dictionary.TryGet(key)
			return WAPBookViewReplyCacheLookup{Found: found, List: value}, err
		}
	}
	return p
}
