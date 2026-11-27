package auth

// Capture dictionary identity at each original read. These are shared leaves,
// not an invocation of Book_View's cache/list state machine.
func (r *WAPCacheRuntime) BindBookReplyShowClass(p WAPBookReplyShowClassSteps) WAPBookReplyShowClassSteps {
	cache := r.BindBookViewReplyCache(WAPBookViewReplyCacheSteps{
		OpenCache: p.OpenCache, CacheDictionary: p.CacheDictionary, TryGetValue: p.CacheGet,
	})
	list := r.BindBookViewReplyList(WAPBookViewReplyListSteps{CacheAdd: p.CacheAdd})
	p.OpenCache, p.CacheDictionary, p.CacheGet, p.CacheAdd = cache.OpenCache, cache.CacheDictionary, cache.TryGetValue, list.CacheAdd
	return p
}
