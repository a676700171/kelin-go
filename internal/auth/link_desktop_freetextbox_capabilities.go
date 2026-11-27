package auth

import "kelin-go/internal/legacy"

// Only explicitly modeled original thrown objects enter the CLR catch.
// Generic adapter errors and pending dependencies remain visible.
type LinkDesktopFreeTextBoxCapabilitySteps struct {
	Control             any
	Page                func(control any) (any, error)
	Request             func(page any) (any, error)
	BrowserCapabilities func(request any) (any, error)
	BrowserName         func(browser any) (legacy.Text, error)
	MajorVersion        func(browser any) (int32, error)
	Platform            func(browser any) (legacy.Text, error)
	// Both string operations use the original current-culture CLR overloads.
	ToUpper     func(legacy.Text) (legacy.Text, error)
	IndexOf     func(value, search legacy.Text) (int32, error)
	StringEqual func(left, right legacy.Text) (bool, error)
}

func (p LinkDesktopFreeTextBoxCapabilitySteps) browser() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopFreeTextBoxPending("capability Control.get_Page")
	}
	page, err := p.Page(p.Control)
	if err != nil {
		return nil, err
	}
	if p.Request == nil {
		return nil, linkDesktopFreeTextBoxPending("capability Page.get_Request")
	}
	request, err := p.Request(page)
	if err != nil {
		return nil, err
	}
	if p.BrowserCapabilities == nil {
		return nil, linkDesktopFreeTextBoxPending("capability HttpRequest.get_Browser")
	}
	return p.BrowserCapabilities(request)
}

func (p LinkDesktopFreeTextBoxCapabilitySteps) browserContains(browser any, literal string) (bool, error) {
	if p.BrowserName == nil {
		return false, linkDesktopFreeTextBoxPending("capability HttpBrowserCapabilities.get_Browser")
	}
	name, err := p.BrowserName(browser)
	if err != nil {
		return false, err
	}
	if p.ToUpper == nil {
		return false, linkDesktopFreeTextBoxPending("capability String.ToUpper current culture")
	}
	upper, err := p.ToUpper(name)
	if err != nil {
		return false, err
	}
	if p.IndexOf == nil {
		return false, linkDesktopFreeTextBoxPending("capability String.IndexOf current culture")
	}
	index, err := p.IndexOf(upper, legacy.TextFromString(literal))
	return index > -1, err
}

func (p LinkDesktopFreeTextBoxCapabilitySteps) majorVersion(browser any) (int32, error) {
	if p.MajorVersion == nil {
		return 0, linkDesktopFreeTextBoxPending("capability HttpBrowserCapabilities.get_MajorVersion")
	}
	return p.MajorVersion(browser)
}

func linkDesktopFreeTextBoxCapabilityCatch(result bool, err error) (bool, error) {
	if err == nil {
		return result, nil
	}
	if !linkDesktopFreeTextBoxCaught(err) {
		return false, err
	}
	// Both original getters have catch System.Object, returning false.
	return false, nil
}

func LinkDesktopFreeTextBoxIsBasicEditorCapable(p LinkDesktopFreeTextBoxCapabilitySteps) (bool, error) {
	result, err := p.basicEditorCapable()
	return linkDesktopFreeTextBoxCapabilityCatch(result, err)
}

func (p LinkDesktopFreeTextBoxCapabilitySteps) basicEditorCapable() (bool, error) {
	browser, err := p.browser()
	if err != nil {
		return false, err
	}
	found, err := p.browserContains(browser, "NETSCAPE")
	if err != nil || !found {
		return false, err
	}
	// The original Basic getter repeats the entire Page/Request/Browser chain,
	// rather than reusing its first HttpBrowserCapabilities instance.
	browser, err = p.browser()
	if err != nil {
		return false, err
	}
	version, err := p.majorVersion(browser)
	return version >= 5, err
}

func LinkDesktopFreeTextBoxIsMshtmlEditorCapable(p LinkDesktopFreeTextBoxCapabilitySteps) (bool, error) {
	result, err := p.mshtmlEditorCapable()
	return linkDesktopFreeTextBoxCapabilityCatch(result, err)
}

func (p LinkDesktopFreeTextBoxCapabilitySteps) mshtmlEditorCapable() (bool, error) {
	browser, err := p.browser()
	if err != nil {
		return false, err
	}
	found, err := p.browserContains(browser, "IE")
	if err != nil || !found {
		return false, err
	}
	version, err := p.majorVersion(browser)
	if err != nil || version < 5 {
		return false, err
	}
	for _, literal := range [...]string{"Win95", "Win98", "WinNT", "WinXP", "Win2000"} {
		if p.Platform == nil {
			return false, linkDesktopFreeTextBoxPending("capability HttpBrowserCapabilities.get_Platform")
		}
		platform, err := p.Platform(browser)
		if err != nil {
			return false, err
		}
		equal, err := (LinkDesktopFreeTextBoxConfigurationSteps{StringEqual: p.StringEqual}).equal(platform, legacy.TextFromString(literal))
		if err != nil {
			return false, err
		}
		if equal {
			return true, nil
		}
	}
	return false, nil
}
