package auth

import "kelin-go/internal/legacy"

type WAPReferenceTailChromeSteps struct {
	GlobalText     func(string) (legacy.Text, error)
	CSSName        func() (legacy.Text, error)
	VersionValue   func(int) (legacy.Text, error)
	UserText       func(any, string) (legacy.Text, error)
	SiteText       func(any, string) (legacy.Text, error)
	ObserveContext func(*WAPWMLContext, string, any) error
}

// ComposeWAPReferenceTailChrome is PageWap883-940 only. The caller supplies
// the suffix already produced by the Load Random; conversion and business
// gates remain in their own stages. This does not initialize WML models.
func ComposeWAPReferenceTailChrome(s *WAPLoadBodyState, suffix legacy.Text, p WAPReferenceTailChromeSteps) (err error) {
	defer referencePageModeRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	global := func(name string) legacy.Text {
		if name == "KL_CSS_DIV_SYSAD_Name" && p.CSSName != nil {
			return referencePageModeMust(p.CSSName())
		}
		if p.GlobalText != nil {
			return referencePageModeMust(p.GlobalText(name))
		}
		switch name {
		case "KL_PAGE_TOP", "KL_PAGE_DOWN", "KL_PAGE_NOTVIP_TOP", "KL_PAGE_NOTVIP_DOWN":
			return *wapPageStaticField(s, name)
		default:
			referencePageModeNeed(false, name)
			return nil
		}
	}
	version := func(index int) legacy.Text {
		if p.VersionValue != nil {
			return referencePageModeMust(p.VersionValue(index))
		}
		values := s.VersionValues
		if values == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		if index >= len(values) {
			panic(referencePageModeFailure{ErrWAPLoadTailRange})
		}
		return values[index]
	}
	trim := func(value legacy.Text) legacy.Text {
		if value == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		return value.Trim()
	}
	read := func(w *WAPWMLContext, name string) legacy.Text {
		if w == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		return *wapLoadTailTextField(w, name)
	}
	store := func(w *WAPWMLContext, name string, value legacy.Text) {
		if w == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		if p.ObserveContext != nil {
			referencePageModeMust(true, p.ObserveContext(w, name, value))
		}
		*wapLoadTailTextField(w, name) = value
	}
	set := func(name string, value func() legacy.Text) {
		w := s.WML // CLR captures the setter receiver before evaluating RHS.
		store(w, name, value())
	}
	wrap := func(name, raw string, appendExisting bool) {
		custom := !textEqual(global("KL_CSS_DIV_SYSAD_Name"), "")
		set(name, func() legacy.Text {
			var parts []legacy.Text
			if appendExisting {
				parts = append(parts, read(s.WML, name))
			}
			if custom {
				parts = append(parts, x("[div="), global("KL_CSS_DIV_SYSAD_Name"), x("]"))
			} else {
				parts = append(parts, x("[div=sysad"), suffix, x("]"))
			}
			parts = append(parts, global(raw), x(" [/div]"))
			return concatWAPGateText(parts...)
		})
	}
	for _, field := range []struct {
		name    string
		version int
	}{
		{"KL_PAGE_TOP", 10},
		{"KL_PAGE_DOWN", 11},
	} {
		set(field.name, func() legacy.Text { return x("") })
		if !textEqual(trim(global(field.name)), "") {
			wrap(field.name, field.name, false)
		}
		if !textEqual(trim(version(field.version)), "") {
			if field.version == 10 {
				// += reads from the same captured receiver before the version.
				w := s.WML
				before := read(w, field.name)
				value := trim(version(10).Replace("\uff5c", "|"))
				store(w, field.name, concatWAPGateText(before, value))
			} else {
				set(field.name, func() legacy.Text {
					value := trim(version(11).Replace("\uff5c", "|"))
					return concatWAPGateText(value, read(s.WML, field.name))
				})
			}
		}
	}
	set("managerlvl", func() legacy.Text {
		user := s.User
		if wapNullModelReference(user) {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(p.UserText != nil, "user.managerlvl")
		return referencePageModeMust(p.UserText(user, "managerlvl"))
	})
	site := s.Site
	if wapNullModelReference(site) {
		return legacy.ErrCLRNullString
	}
	referencePageModeNeed(p.SiteText != nil, "site.siteVIP")
	if textEqual(referencePageModeMust(p.SiteText(site, "siteVIP")), "0") {
		for _, field := range []struct{ name, raw string }{
			{"KL_PAGE_TOP", "KL_PAGE_NOTVIP_TOP"},
			{"KL_PAGE_DOWN", "KL_PAGE_NOTVIP_DOWN"},
		} {
			if !textEqual(global(field.raw), "") {
				wrap(field.name, field.raw, true)
			}
		}
	}
	return nil
}
