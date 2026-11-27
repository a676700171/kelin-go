package render

import "strings"

// Only the rich-page classes from WapReg.aspx are selected here. Registration
// rules, controls, transport values and status rendering remain in the old flow.
func registrationTouchOpen(b *strings.Builder, p RegistrationPage) {
	if p.Touch {
		b.WriteString(`<div class="kl-modern-login">`)
	}
}

func registrationTouchClose(b *strings.Builder, p RegistrationPage) {
	if p.Touch {
		b.WriteString(`</div>`)
	}
}

func registrationTouchTitleClass(p RegistrationPage) string {
	if p.Touch {
		return "subtitle"
	}
	return "title"
}

func registrationTouchFieldAttrs(p RegistrationPage, wml bool) string {
	if p.Touch && !wml {
		return ` class="txt"`
	}
	return ""
}

func registrationTouchSubmitAttrs(p RegistrationPage) string {
	if p.Touch {
		return ` class="btn"`
	}
	return ""
}

func registrationTouchAssets(b *strings.Builder, p RegistrationPage) {
	if p.Touch {
		b.WriteString(WAPTouchAssets().String())
	}
}

func registrationTouchScript(b *strings.Builder, p RegistrationPage) {
	if p.Touch {
		b.WriteString(WAPTouchScript().String())
	}
}

func registrationTouchHTMLLinks(b *strings.Builder, p RegistrationPage) {
	if p.Touch {
		b.WriteString(`<div class="btBox"><div class="bt2 bt1">`)
		registrationLinks(b, p)
		b.WriteString(`</div></div>`)
		return
	}
	b.WriteString(`<div class="mylink">`)
	registrationLinks(b, p)
	b.WriteString(`</div>`)
}
