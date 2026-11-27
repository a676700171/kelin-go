package httpapp

import "kelin-go/internal/auth"

// Store this pointer on the deployment's LegacyFlow. All upload requests share
// its S cache and chrome fields; unrelated flows keep their original owners.
type WAPAlbumUploadReferenceOwner struct {
	cache  *auth.WAPAlbumUploadReferenceCache
	chrome *wapReferenceChromeStaticOwner
}

func NewWAPAlbumUploadReferenceOwner(p auth.WAPAlbumUploadReferenceCacheSteps) *WAPAlbumUploadReferenceOwner {
	cache := auth.NewWAPAlbumUploadReferenceCache(p)
	return &WAPAlbumUploadReferenceOwner{cache: cache, chrome: &wapReferenceChromeStaticOwner{albumUpload: cache}}
}

func (f LegacyFlow) albumUploadReferenceFlow() (LegacyFlow, error) {
	if !f.ReferencePostTemplate {
		return f, nil
	}
	owner := f.WAPAlbumUploadReference
	if owner != nil {
		if owner.cache == nil || owner.cache.Common() == nil || owner.chrome == nil || owner.chrome.albumUpload != owner.cache {
			return f, auth.ErrWAPAlbumUploadPending
		}
		// LegacyFlow contains owner pointers, not their sync.Once/atomic state.
		f.WAPCache, f.WAPReferenceChrome = owner.cache.Common(), owner.chrome
	}
	if f.WAPAlbumUploadPageReference != nil {
		if f.WAPAlbumUploadPageReference.Common() == nil {
			return f, auth.ErrWAPAlbumUploadPending
		}
		f.WAPStatics = f.WAPAlbumUploadPageReference.Common()
	}
	return f, nil
}
