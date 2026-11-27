package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// Capture the original dictionary at its reached read; Add never reinitializes
// WapTool or replaces an existing key. Missing adapters escape the business catch.
func (r *WAPCacheRuntime) BindBookViewReplyList(p WAPBookViewReplyListSteps) WAPBookViewReplyListSteps {
	if p.OpenCache == nil {
		p.OpenCache = func() (legacy.Text, error) { return r.Text("enabled") }
	}
	if p.CacheDictionary == nil {
		p.CacheDictionary = func() (any, error) {
			if err := r.Ensure(); err != nil {
				if errors.Is(err, ErrWAPLoadInputPending) || errors.Is(err, ErrWAPBootstrapPending) {
					return nil, fmt.Errorf("%w: %w", ErrWAPBookViewPending, err)
				}
				return nil, err
			}
			return r.BBSRe.Load(), nil
		}
	}
	if p.CacheAdd == nil {
		p.CacheAdd = func(saved any, key legacy.Text, value any) error {
			dictionary, ok := saved.(*WAPDictionary[any])
			if !ok {
				if wapNullModelReference(saved) {
					return legacy.ErrCLRNullString
				}
				return wapBookViewPending("reply list captured Dictionary receiver")
			}
			return dictionary.Add(key, value)
		}
	}
	return p
}
