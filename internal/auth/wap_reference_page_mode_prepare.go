package auth

import "kelin-go/internal/legacy"

type WAPReferencePageModePrepareSteps struct {
	Page               WAPReferencePageModeSteps
	URL                func() (legacy.Text, error)
	Parent             func(*WAPClassModel) (int64, error)
	Int64Text          func(int64) (legacy.Text, error)
	LookupCSS          func(site, cs legacy.Text) (*WAPCSSBuffer, error)
	ObserveWML         func(*WAPWMLContext, string, any) error
	BeforeVersionStore func(index int, value legacy.Text) error
}

// Source PageWap584-611: prepare the real WML models, select the page mode,
// then either load default CSS or replace version slots10/11. This interval
// must run before authorization/tail, not after Page_Load in the renderer.
func PrepareWAPReferencePageMode(s *WAPLoadBodyState, mode *WAPReferencePageModeState, p WAPReferencePageModePrepareSteps) (err error) {
	defer referencePageModeRecover(&err)
	if s == nil || s.SIDReadState == nil || mode == nil {
		return legacy.ErrCLRNullString
	}
	for _, field := range []string{"siteVo", "classVo", "userVo"} {
		w := s.WML
		var value any
		switch field {
		case "siteVo":
			value = s.Site
		case "classVo":
			value = s.Class
		case "userVo":
			value = s.User
		}
		if w == nil {
			return legacy.ErrCLRNullString
		}
		if p.ObserveWML != nil {
			referencePageModeMust(true, p.ObserveWML(w, field, value))
		}
		switch field {
		case "siteVo":
			w.Site = value
		case "classVo":
			w.Class = value
		case "userVo":
			w.User = value
		}
	}
	referencePageModeNeed(p.URL != nil, "GetUrlQueryString")
	url := referencePageModeMust(p.URL())
	if url == nil {
		return legacy.ErrCLRNullString
	}
	function := splitUnits(url, '/')[0]
	class := s.ClassID
	model := s.Class
	if model == nil {
		return legacy.ErrCLRNullString
	}
	parent := model.ParentID
	if p.Parent != nil {
		parent = referencePageModeMust(p.Parent(model))
	}
	formatter := p.Int64Text
	if formatter == nil {
		formatter = legacy.FormatCLRMembershipInt64ZhCN
	}
	parentText := referencePageModeMust(formatter(parent))
	version := s.Ver
	mode.SiteID, mode.ClassID, mode.WML = s.SiteID, s.ClassID, s.WML
	if err := GetWAPReferenceTopDownCenter(mode, function, class, parentText, version, p.Page); err != nil {
		return err
	}
	storeVersion := func(index int, value legacy.Text) {
		values := s.VersionValues
		if p.BeforeVersionStore != nil {
			referencePageModeMust(true, p.BeforeVersionStore(index, value))
		}
		if values == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		if index >= len(values) {
			panic(referencePageModeFailure{ErrWAPLoadTailRange})
		}
		values[index] = value
	}
	if textEqual(mode.Top, "") {
		if !textEqual(s.Ver, "1") {
			referencePageModeNeed(p.LookupCSS != nil, "getSiteCSS")
			s.CSS = referencePageModeMust(p.LookupCSS(s.SiteID, s.CS))
			width := s.Width
			if textEqual(width, "0") {
				width = legacy.TextFromString("100%")
			}
			if s.CSS == nil {
				return ErrWAPCSSNull
			}
			s.CSS.Text = replaceCSSWidth(s.CSS.Text, width)
		}
	} else {
		storeVersion(10, mode.Top)
	}
	if !textEqual(mode.Down, "") {
		storeVersion(11, mode.Down)
	}
	return nil
}
