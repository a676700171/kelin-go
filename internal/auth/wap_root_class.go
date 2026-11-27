package auth

import "errors"

var ErrWAPRootClassNull = errors.New("legacy root class context was null")

type WAPClassContext struct {
	Class                    *ClassInfo
	ClassID, SID1, SID2, SID string
}

// ApplyWAPRootClass is original PageWap states 201/114, before the non-root
// lookup. It mutates the existing model; it does not turn missing columns into
// a root or authorize access to a site.
func ApplyWAPRootClass(s *WAPClassContext, site *SiteInfo) error {
	if s == nil {
		return ErrWAPRootClassNull
	}
	s.SID = s.SID1 + s.SID2
	if s.ClassID != "0" {
		return nil
	}
	if s.Class == nil {
		return ErrWAPRootClassNull
	}
	c := s.Class
	c.ClassID = 0
	c.ParentID = 0
	c.IsModel = 0
	c.NeedMoney = ""
	c.Password = ""
	c.AllowUser = ""
	c.Admin = ""
	if site == nil {
		return ErrWAPRootClassNull
	}
	c.Name = site.SiteName
	c.Position = site.SitePosition
	c.SiteImg = site.SiteImg
	c.Introduce = site.SiteUpTip
	c.DownTip = site.SiteDownTip
	c.RowRemark = site.SiteRowRemark
	c.SiteList = site.SiteListFlag
	return nil
}
