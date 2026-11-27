package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPReferencePageModePending = errors.New("reference PageWap page-mode dependency is pending")

type WAPReferencePageModeState struct {
	SiteID, ClassID   legacy.Text
	Top, Down, Center legacy.Text
	WML               *WAPWMLContext
}

type WAPReferencePageModeSteps struct {
	Models       func(legacy.Text) ([]*WAPReferencePageModel, error)
	RequestValue func(legacy.Text) (legacy.Text, error)
	ServerURL    func() (legacy.Text, error)
	RequestType  func() (legacy.Text, error)
	AllKeys      func(collection string) ([]legacy.Text, error)
	Value        func(collection string, key legacy.Text) (legacy.Text, error)
	URLEncode    func(legacy.Text) (legacy.Text, error)
	Transfer     func(legacy.Text) error
	Lower        func(legacy.Text) (legacy.Text, error)
	Culture      WAPCultureSteps
	CountStars   func(legacy.Text) (int32, error)
	Ancestors    func(site legacy.Text, count int32, class, parent legacy.Text) (legacy.Text, error)
	Include      func(source, ver, site legacy.Text, typeID int64, w *WAPWMLContext) (legacy.Text, error)
	ModelText    func(*WAPReferencePageModel, string) (legacy.Text, error)
	BeforeStore  func(field string, value legacy.Text) error
}

type referencePageModeFailure struct{ err error }

func referencePageModeNeed(ok bool, name string) {
	if !ok {
		panic(referencePageModeFailure{fmt.Errorf("%w: %s", ErrWAPReferencePageModePending, name)})
	}
}

func referencePageModeMust[T any](v T, err error) T {
	if err != nil {
		panic(referencePageModeFailure{err})
	}
	return v
}

func referencePageModeRecover(err *error) {
	if caught := recover(); caught != nil {
		if failure, ok := caught.(referencePageModeFailure); ok {
			*err = failure.err
		} else {
			panic(caught)
		}
	}
}

func referencePageModeModelText(m *WAPReferencePageModel, name string) (legacy.Text, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "ver":
		return m.Ver, nil
	case "HTMLCode":
		return m.HTMLCode, nil
	case "pageName":
		return m.PageName, nil
	case "part":
		return m.Part, nil
	case "keyclassid":
		return m.KeyClassID, nil
	case "keyfunction":
		return m.KeyFunction, nil
	}
	return nil, fmt.Errorf("%w: PageModel.%s", ErrWAPReferencePageModePending, name)
}

// This is GetTopDownCenter itself, not a render-time fallback. Its caller must
// place it after class/WML preparation and before the later PageWap lifecycle.
// A returning Server.Transfer still returns from this method immediately.
func GetWAPReferenceTopDownCenter(s *WAPReferencePageModeState, function, class, parent, ver legacy.Text, p WAPReferencePageModeSteps) (err error) {
	defer referencePageModeRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	referencePageModeNeed(p.Models != nil, "PM models")
	models := referencePageModeMust(p.Models(s.SiteID))
	if models == nil {
		return nil
	}
	if textEqual(class, "0") {
		parent = x("-1")
	}
	starts := func(a, b legacy.Text) bool {
		if a == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(p.Culture.StartsWith != nil, "StartsWith")
		return referencePageModeMust(p.Culture.StartsWith(a, b))
	}
	lower := func(v legacy.Text) legacy.Text {
		if v == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		if p.Lower != nil {
			return referencePageModeMust(p.Lower(v))
		}
		return referencePageModeMust(legacy.CLRLowerZhCN(v))
	}
	index := func(a, b legacy.Text) int {
		if a == nil {
			panic(referencePageModeFailure{legacy.ErrCLRNullString})
		}
		referencePageModeNeed(p.Culture.IndexOf != nil, "IndexOf")
		return referencePageModeMust(p.Culture.IndexOf(a, b))
	}
	if starts(function, x("wapindex")) {
		function = x("wapindex")
	}
	function = lower(function)
	topFallback, downFallback := x(""), x("")
	store := func(field string, value legacy.Text) {
		if p.BeforeStore != nil {
			referencePageModeMust(true, p.BeforeStore(field, value))
		}
		switch field {
		case "top":
			s.Top = value
		case "down":
			s.Down = value
		case "center":
			s.Center = value
		}
	}
	for _, model := range models {
		mt := func(name string) legacy.Text {
			if model == nil {
				panic(referencePageModeFailure{legacy.ErrCLRNullString})
			}
			if p.ModelText != nil {
				return referencePageModeMust(p.ModelText(model, name))
			}
			return referencePageModeMust(referencePageModeModelText(model, name))
		}
		versionMatches := func() bool { return wapBookViewChargeEqual(mt("ver"), ver) || textEqual(mt("ver"), "0") }
		url := func() legacy.Text {
			referencePageModeNeed(p.ServerURL != nil, "Request.ServerVariables.URL")
			return referencePageModeMust(p.ServerURL())
		}
		include := func() legacy.Text {
			html := mt("HTMLCode")
			if model == nil {
				panic(referencePageModeFailure{legacy.ErrCLRNullString})
			}
			referencePageModeNeed(p.Include != nil, "GetIncludeStr")
			return referencePageModeMust(p.Include(html, ver, s.SiteID, model.TypeID, s.WML))
		}
		referencePageModeNeed(p.RequestValue != nil, "GetRequestValue(KL_route)")
		route := referencePageModeMust(p.RequestValue(x("KL_route")))
		if !textEqual(route, "1") && versionMatches() &&
			((!wapBookViewChargeEqual(lower(mt("HTMLCode")), lower(url())) && wapBookViewChargeEqual(lower(mt("pageName")), lower(url()))) ||
				(textEqual(s.ClassID, "0") && textEqual(lower(mt("pageName")), "/default.aspx") && textEqual(lower(url()), "/wapindex.aspx"))) {
			referencePageModeNeed(p.RequestType != nil, "Request.RequestType")
			method := referencePageModeMust(p.RequestType())
			hasRoute := false
			extra := x("")
			collect := func(collection string) {
				referencePageModeNeed(p.AllKeys != nil, collection+".AllKeys")
				keys := referencePageModeMust(p.AllKeys(collection))
				for _, key := range keys {
					if key == nil {
						continue
					}
					referencePageModeNeed(p.Value != nil, collection+".Get")
					if textEqual(referencePageModeMust(p.Value(collection, key)), "") {
						continue
					}
					if textEqual(key, "KL_route") {
						hasRoute = true
					}
					extra = concatWAPGateText(extra, x("&"), key, x("="))
					value := referencePageModeMust(p.Value(collection, key))
					if p.URLEncode != nil {
						value = referencePageModeMust(p.URLEncode(value))
					} else {
						value = x(legacy.URLEncode(value))
					}
					extra = concatWAPGateText(extra, value)
				}
			}
			if textEqual(lower(method), "get") {
				collect("QueryString")
			}
			if textEqual(lower(method), "post") {
				collect("Form")
			}
			if !hasRoute {
				target := concatWAPGateText(mt("HTMLCode"), x("?KL_route=1"), extra)
				referencePageModeNeed(p.Transfer != nil, "Server.Transfer")
				return p.Transfer(target)
			}
		}
		keys := func() []legacy.Text {
			v := mt("keyclassid")
			if v == nil {
				panic(referencePageModeFailure{legacy.ErrCLRNullString})
			}
			return splitUnits(v, ',')
		}
		keyFunction := func() bool { return index(lower(mt("keyfunction")), concatWAPGateText(function, x(";"))) >= 0 }
		wildcard := func(key legacy.Text) (bool, legacy.Text) {
			referencePageModeNeed(p.Culture.EndsWith != nil, "EndsWith")
			if !referencePageModeMust(p.Culture.EndsWith(key, x("*"))) {
				return false, nil
			}
			var count int32
			if p.CountStars != nil {
				count = referencePageModeMust(p.CountStars(key))
			} else {
				count = referencePageModeMust(CheckWAPStrCount(key, x("*"), p.Culture.IndexOfFrom))
			}
			referencePageModeNeed(p.Ancestors != nil, "GetShowClassidFromStart")
			return true, referencePageModeMust(p.Ancestors(s.SiteID, count, class, parent))
		}
		ancestorMatches := func(chain, key legacy.Text) bool {
			return index(chain, concatWAPGateText(splitUnits(key, '*')[0], x(";"))) >= 0
		}
		matchGeneral := func(field string, fallback *legacy.Text, allowFunction bool) {
			for _, key := range keys() {
				star, chain := wildcard(key)
				matches := false
				if star {
					matches = ancestorMatches(chain, key) && textEqual(function, "wapindex")
				} else {
					matches = wapBookViewChargeEqual(key, class) && textEqual(function, "wapindex")
				}
				if matches || allowFunction && keyFunction() {
					store(field, include())
					break
				}
				if fallback != nil && textEqual(key, "") && textEqual(mt("keyfunction"), "") {
					*fallback = include()
					break
				}
			}
		}
		if textEqual(mt("part"), "1") && versionMatches() {
			matchGeneral("top", &topFallback, true)
		} else if textEqual(mt("part"), "3") && versionMatches() {
			matchGeneral("down", &downFallback, true)
		} else if textEqual(mt("part"), "2") && versionMatches() {
			matchGeneral("center", nil, false)
		}
		// Parts4/5/6 require the column AND optional function. Part4's direct
		// column/empty-function branch intentionally lacks the other breaks.
		matchSpecific := func(field string, keepScanning bool) {
			for _, key := range keys() {
				star, chain := wildcard(key)
				classMatches := func() bool {
					if star {
						return ancestorMatches(chain, key)
					}
					return wapBookViewChargeEqual(key, class)
				}
				if classMatches() && textEqual(mt("keyfunction"), "") {
					store(field, include())
					if star || !keepScanning {
						break
					}
					continue
				}
				if classMatches() && keyFunction() {
					store(field, include())
					break
				}
			}
		}
		if textEqual(mt("part"), "4") && versionMatches() {
			matchSpecific("top", true)
		} else if textEqual(mt("part"), "6") && versionMatches() {
			matchSpecific("down", false)
		} else if textEqual(mt("part"), "5") && versionMatches() {
			matchSpecific("center", false)
		}
	}
	if textEqual(s.Top, "") {
		store("top", topFallback)
	}
	if textEqual(s.Down, "") {
		store("down", downFallback)
	}
	return nil
}
