package auth

import "kelin-go/internal/legacy"

type WAPReferenceTailPrefixSteps struct {
	RequestValue    func(legacy.Text) (legacy.Text, error)
	Session         func() (*WAPLoadTailSession, error)
	Response        func() (*WAPIndexRedirect, error)
	WMLModel        func(*WAPWMLContext, string) (any, error)
	SiteText        func(any, string) (legacy.Text, error)
	SetSiteText     func(any, string, legacy.Text) error
	SetPageModeFlag func(any, string, int64) error
}

// ApplyWAPReferenceTailPrefix is PageWap783-823. It precedes the WML field
// initialization and later access check, unlike the retained Load tail. Flags
// are stored by the reference adapter, not in members' real sex/age fields.
func ApplyWAPReferenceTailPrefix(s *WAPLoadBodyState, mode *WAPReferencePageModeState, p WAPReferenceTailPrefixSteps) (err error) {
	defer referencePageModeRecover(&err)
	if s == nil || mode == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	request := func(name string) legacy.Text {
		referencePageModeNeed(p.RequestValue != nil, "GetRequestValue("+name+")")
		return referencePageModeMust(p.RequestValue(x(name)))
	}
	session := func() *WAPLoadTailSession {
		referencePageModeNeed(p.Session != nil, "Session")
		return referencePageModeMust(p.Session())
	}
	setSession := func(owner *WAPLoadTailSession, name string, value legacy.Text) {
		if owner == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(owner.Set != nil, "Session.Set")
		referencePageModeMust(true, owner.Set(x(name), value))
	}
	getSession := func(name string) *WAPLoadTailObject {
		owner := session()
		if owner == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(owner.Get != nil, "Session.Get")
		return referencePageModeMust(owner.Get(x(name)))
	}
	objectText := func(owner *WAPLoadTailObject) legacy.Text {
		if owner == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(owner.ToString != nil, "Session object.ToString")
		return referencePageModeMust(owner.ToString())
	}
	wmlSite := func() any {
		w := s.WML
		if w == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		if p.WMLModel != nil {
			return referencePageModeMust(p.WMLModel(w, "siteVo"))
		}
		return w.Site
	}
	setName := func(owner any, value legacy.Text) {
		if wapNullModelReference(owner) {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(p.SetSiteText != nil, "site.sitename setter")
		referencePageModeMust(true, p.SetSiteText(owner, "sitename", value))
	}
	readName := func() legacy.Text {
		owner := wmlSite()
		if wapNullModelReference(owner) {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(p.SiteText != nil, "site.sitename getter")
		return referencePageModeMust(p.SiteText(owner, "sitename"))
	}
	request("m") // Source tests != empty but both branches do nothing.
	if !textEqual(request("siteurl"), "") {
		owner := session()
		value := request("siteurl")
		setSession(owner, "siteurl", value)
	}
	if textEqual(s.ClassID, "0") && getSession("siteurl") != nil {
		value := objectText(getSession("siteurl"))
		if value == nil {
			return legacy.ErrCLRNullString
		}
		if !textEqual(value.Trim(), "") {
			value = replaceWAPMessageText(value, "&amp;", x("&"))
			referencePageModeNeed(p.Response != nil, "Response")
			response := referencePageModeMust(p.Response())
			if response == nil {
				return legacy.ErrCLRNullString
			}
			referencePageModeNeed(response.Redirect != nil, "Response.Redirect")
			referencePageModeMust(true, response.Redirect(value))
			// A returning Redirect continues through sitename and both flags.
		}
	}
	if !textEqual(request("sitename"), "") {
		owner := wmlSite()
		value := request("sitename")
		setName(owner, value)
		store := session()
		name := readName()
		setSession(store, "sitename", name)
	} else if getSession("sitename") != nil {
		owner := wmlSite()
		name := objectText(getSession("sitename"))
		setName(owner, name)
	}
	for _, flag := range []string{"sex", "age"} {
		owner := s.Site
		value := int64(0)
		pageMode := mode.Top
		if flag == "age" {
			pageMode = mode.Down
		}
		if !textEqual(pageMode, "") {
			value = 1
		}
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		referencePageModeNeed(p.SetPageModeFlag != nil, "reference site."+flag+" page-mode flag")
		referencePageModeMust(true, p.SetPageModeFlag(owner, flag, value))
	}
	return nil
}
