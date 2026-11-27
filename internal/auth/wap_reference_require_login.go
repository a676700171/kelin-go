package auth

import "kelin-go/internal/legacy"

type WAPReferenceBackURLSteps struct {
	URLDecode, HTMLDecode, LowerInvariant func(legacy.Text) (legacy.Text, error)
	StartsWith                            WAPCultureStartsWith
}

type WAPReferenceRequireLoginSteps struct {
	WAPRequireLoginSteps
	Normalize WAPReferenceBackURLSteps
}

// The second-package return normalizer is local to reference pages. Retained
// first-package account pages continue to use RequireWAPLogin unchanged.
func NormalizeWAPReferenceBackURL(site, value legacy.Text, p WAPReferenceBackURLSteps) (legacy.Text, error) {
	t := legacy.TextFromString
	fallback := concatWAPGateText(t("wapindex.aspx?siteid="), site)
	if value == nil {
		value = t("")
	}
	decode := p.URLDecode
	if decode == nil {
		decode = legacy.ReferenceURLDecode
	}
	html := p.HTMLDecode
	if html == nil {
		html = legacy.ReferenceHTMLDecode
	}
	value, err := decode(value)
	if err == nil {
		value, err = html(value)
	}
	if err != nil || value == nil {
		value = t("")
	}
	value = value.Replace("&amp;", "&").Trim()
	lower := p.LowerInvariant
	if lower == nil {
		lower = legacy.CLRLowerInvariant
	}
	lowered, err := lower(value)
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		return fallback, nil
	}
	// The source uses IndexOf(char), not a culture-sensitive string search.
	for _, unit := range value {
		if unit == '\r' || unit == '\n' || unit == '"' || unit == '\'' || unit == '<' || unit == '>' {
			return fallback, nil
		}
	}
	if p.StartsWith == nil {
		return nil, referenceActivityNeed("NormalizeLocalBackUrl StartsWith")
	}
	for _, prefix := range []string{"http://", "https://", "javascript:", "data:", "//", "\\"} {
		source := lowered
		if prefix == "//" || prefix == "\\" {
			source = value
		}
		matched, err := p.StartsWith(source, t(prefix))
		if err != nil {
			return nil, err
		}
		if matched {
			return fallback, nil
		}
	}
	for {
		matched, err := p.StartsWith(value, t("/"))
		if err != nil {
			return nil, err
		}
		if !matched {
			break
		}
		if len(value) == 0 {
			return nil, referenceActivityNeed("NormalizeLocalBackUrl Substring range")
		}
		value = value[1:]
	}
	if len(value) == 0 {
		return fallback, nil
	}
	return value, nil
}

func RequireWAPReferenceLogin(s *WAPLoadBodyState, user, back legacy.Text, p WAPReferenceRequireLoginSteps) error {
	if !textEqual(user, "0") {
		return nil
	}
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	back, err := NormalizeWAPReferenceBackURL(s.SiteID, back, p.Normalize)
	if err != nil {
		return err
	}
	if p.Response == nil {
		return referenceActivityNeed("IsLogin Response")
	}
	response, err := p.Response()
	if err != nil {
		return err
	}
	t := legacy.TextFromString
	prefix := concatWAPGateText(s.HTTPStart, t("waplogin.aspx?siteid="), s.SiteID,
		t("&classid="), s.ClassID, t("&backurl="))
	if p.URLEncode == nil {
		return referenceActivityNeed("IsLogin UrlEncode")
	}
	encoded, err := p.URLEncode(back)
	if err != nil {
		return err
	}
	if response == nil {
		return legacy.ErrCLRNullString
	}
	if response.Redirect == nil {
		return referenceActivityNeed("IsLogin Redirect")
	}
	return response.Redirect(concatWAPGateText(prefix, encoded))
}
