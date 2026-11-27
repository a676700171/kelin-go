package auth

import "kelin-go/internal/legacy"

type WAPLinkGoState struct {
	*WAPLoadBodyState
	URL  legacy.Text
	HTML *WAPTextBuffer
}
type WAPLinkGoSteps struct {
	QueryString    func() (legacy.Text, error)
	IndexOf        WAPCultureIndexOf
	Trim, URLtoWAP func(legacy.Text) (legacy.Text, error)
}
type WAPLinkGoRangeError struct{}

func (*WAPLinkGoRangeError) Error() string   { return "System.ArgumentOutOfRangeException" }
func (*WAPLinkGoRangeError) CLRType() string { return "System.ArgumentOutOfRangeException" }

func NewWAPLinkGoState() *WAPLinkGoState {
	return &WAPLinkGoState{
		WAPLoadBodyState: newWAPBaseState(), URL: legacy.Text{},
		HTML: &WAPTextBuffer{Text: legacy.Text{}},
	}
}
func LoadWAPLinkGo(s *WAPLinkGoState, base WAPHomepageSteps, p WAPLinkGoSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkGoPage(s, p)
}

// g uses the raw ServerVariables string and UTF-16 Substring, not the url
// query parameter. Substring and Trim finish before the URL field is assigned.
func LoadWAPLinkGoPage(s *WAPLinkGoState, p WAPLinkGoSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.QueryString != nil, "g raw QUERY_STRING")
	s.URL = wapBookActionMust(p.QueryString())
	if s.URL == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.IndexOf != nil, "g IndexOf")
	start := wapBookActionMust(p.IndexOf(s.URL, legacy.TextFromString("&"))) + 5
	if start < 0 || start > len(s.URL) {
		return &WAPLinkGoRangeError{}
	}
	wapLinkNeed(p.Trim != nil, "g Trim")
	s.URL = wapBookActionMust(p.Trim(s.URL[start:]))
	wapLinkNeed(p.URLtoWAP != nil, "g URLtoWAP")
	s.URL = wapBookActionMust(p.URLtoWAP(s.URL))
	return nil
}
