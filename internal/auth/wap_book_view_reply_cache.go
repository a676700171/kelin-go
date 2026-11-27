package auth

import "kelin-go/internal/legacy"

type WAPBookViewReplyCacheLookup struct {
	Found bool
	List  any
}

type WAPBookViewReplyCacheSteps struct {
	OpenCache               func() (legacy.Text, error)
	CacheDictionary         func() (any, error)
	TryGetValue             func(any, legacy.Text) (WAPBookViewReplyCacheLookup, error)
	ReplyConstructor        func(*WAPBookViewState, any, any, any, legacy.Text) error
	FaceGetter              func(*WAPBookViewState, any, any, any, *WAPClassModel) error
	Observe, AfterOperation func(*WAPBookViewEvent) error
	AfterStore              func(*WAPBookViewState, string, any, int) error
}

// The caller already owns the original GetPreNextTitle result and saved BBS.
// Assign the same builder reference before the first cache-policy read.
func LoadWAPBookViewReplyCacheAfterPreNext(s *WAPBookViewState, user, ad, bbs any, title *legacy.Text, p WAPBookViewReplyCacheSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	s.PreNextTitle = title
	if p.AfterStore != nil {
		if err := p.AfterStore(s, "preNextTitle", title, 0x546a); err != nil {
			return err
		}
	}
	return LoadWAPBookViewReplyCache(s, user, ad, bbs, p)
}

// This is the IL_0d96 entry: a disabled cache never clears an existing list.
// The TryGetValue Boolean is discarded; its out value owns the field update.
func LoadWAPBookViewReplyCache(s *WAPBookViewState, user, ad, bbs any, p WAPBookViewReplyCacheSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapBookViewFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	observe := WAPBookViewChargeSteps{Observe: p.Observe, AfterOperation: p.AfterOperation}
	policy := wapBookViewChargeOp(observe, "open-cache", "", nil, func() (legacy.Text, error) {
		if p.OpenCache == nil {
			return nil, wapBookViewPending("reply cache KL_OpenCache")
		}
		return p.OpenCache()
	})
	if textEqual(policy, "1") {
		dictionary := wapBookViewChargeOp(observe, "cache-dictionary", "", nil, func() (any, error) {
			if p.CacheDictionary == nil {
				return nil, wapBookViewPending("reply cache DataBBSReArray")
			}
			return p.CacheDictionary()
		})
		key := concatWAPGateText(legacy.TextFromString("bbsRe"), s.SiteID, s.ID)
		wapBookViewChargeOp(observe, "cache-try-get", "", []any{dictionary, key}, func() (WAPBookViewReplyCacheLookup, error) {
			if wapNullModelReference(dictionary) {
				return WAPBookViewReplyCacheLookup{}, legacy.ErrCLRNullString
			}
			if p.TryGetValue == nil {
				return WAPBookViewReplyCacheLookup{}, wapBookViewPending("reply cache TryGetValue")
			}
			lookup, err := p.TryGetValue(dictionary, key)
			if err != nil {
				return WAPBookViewReplyCacheLookup{}, err
			}
			s.ReplyList = lookup.List
			if p.AfterStore != nil {
				if err := p.AfterStore(s, "relistVo", lookup.List, 0x3e8f); err != nil {
					return WAPBookViewReplyCacheLookup{}, err
				}
			}
			return lookup, nil
		})
	}
	if wapNullModelReference(s.ReplyList) {
		instance := s.InstanceName
		wapBookViewChargeOp(observe, "reply-constructor", "", []any{instance, bbs}, func() (bool, error) {
			if p.ReplyConstructor == nil {
				return false, wapBookViewPending("reply cache bbsre constructor/query continuation")
			}
			return true, p.ReplyConstructor(s, user, ad, bbs, instance)
		})
		return nil
	}
	column := s.Class
	wapBookViewChargeOp(observe, "face-getter", "", []any{column, bbs}, func() (bool, error) {
		if p.FaceGetter == nil {
			return false, wapBookViewPending("reply cache bbsFace/list rendering continuation")
		}
		return true, p.FaceGetter(s, user, ad, bbs, column)
	})
	return nil
}
