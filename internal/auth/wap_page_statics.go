package auth

import "kelin-go/internal/legacy"

// These are shared PageWap static fields, not per-request defaults. Detached
// oracle frames retain their explicit inputs when no process owner is bound.
type WAPPageStaticValues struct {
	DelOnlineTime, PageTop, PageDown, NotVIPTop, NotVIPDown legacy.Text
	CheckCode, InOpen, OpenWeb, CloseTip, OpenRedirect      legacy.Text
	CSSDivSysAdName, GetIPFromCDN, AdminNeedPassword        legacy.Text
	SiteNeedPassword, VisitCountDetail, MustLoginInfo       legacy.Text
	CloseLogInfo, VisitCountClose, VisitCountLightSeconds   legacy.Text
	OnlineUpdateLightSeconds, ClassCountLightSeconds        legacy.Text
	Reg, Fun, AllDomainList, TopDomain, URLInfo             legacy.Text
	UP                                                      bool
	DomainCache                                             *WAPPageDomainCache
}

func wapPageStaticField(s *WAPLoadBodyState, name string) *legacy.Text {
	p := s.PageStatics
	switch name {
	case "KL_PAGE_TOP":
		if p != nil {
			return &p.PageTop
		}
		return &s.GlobalTop
	case "KL_PAGE_DOWN":
		if p != nil {
			return &p.PageDown
		}
		return &s.GlobalDown
	case "KL_PAGE_NOTVIP_TOP":
		if p != nil {
			return &p.NotVIPTop
		}
		return &s.NonVIPTop
	case "KL_PAGE_NOTVIP_DOWN":
		if p != nil {
			return &p.NotVIPDown
		}
		return &s.NonVIPDown
	case "KL_In_Open":
		if p != nil {
			return &p.InOpen
		}
		return &s.InOpen
	case "KL_DelOnlineTime":
		if p != nil {
			return &p.DelOnlineTime
		}
		return &s.DeleteOnlineInterval
	case "KL_Open_Redirect":
		if p != nil {
			return &p.OpenRedirect
		}
		return &s.OpenRedirect
	default:
		panic("unknown original PageWap static field")
	}
}
