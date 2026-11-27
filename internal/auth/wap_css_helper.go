package auth

import "kelin-go/internal/legacy"

type WAPCSSDAL interface {
	GetSiteCSS(site, css legacy.Text) (*WAPCSSBuffer, error)
}

// Both original helpers read the same WapTool field, construct an independent
// DAL, then call it. CSS.Trim belongs to that DAL, after its constructor.
func (r *WAPCacheRuntime) LookupCSS(site, css legacy.Text, newDAL func(legacy.Text) (WAPCSSDAL, error)) (*WAPCSSBuffer, error) {
	instance, err := r.InstanceName()
	if err != nil {
		return nil, err
	}
	if newDAL == nil {
		return nil, wapLoadBodyPending("CSS DAL constructor")
	}
	dal, err := newDAL(instance)
	if err != nil {
		return nil, err
	}
	if wapNullModelReference(dal) {
		return nil, legacy.ErrCLRNullString
	}
	return dal.GetSiteCSS(site, css)
}
