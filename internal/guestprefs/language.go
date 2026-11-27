package guestprefs

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

var ErrGuestPreferenceURL = errors.New("invalid guest preference return URL")

// DisplaySID is the tokenless PageWap suffix used by the original public
// preference pages. It is not an authenticated SID payload.
type DisplaySID struct {
	Version, CSS, Language, UserAgent, Width string
}

func ParseDisplaySID(raw string) (DisplaySID, error) {
	parts := strings.Split(raw, "-")
	if len(parts) != 6 || parts[0] != "" {
		return DisplaySID{}, errors.New("guest display SID must contain exactly five segments")
	}
	for _, part := range parts[1:] {
		if part == "" || strings.IndexFunc(part, unicode.IsControl) >= 0 {
			return DisplaySID{}, errors.New("guest display SID contains an empty segment")
		}
	}
	return DisplaySID{Version: parts[1], CSS: parts[2], Language: parts[3], UserAgent: parts[4], Width: parts[5]}, nil
}

func (s DisplaySID) WithLanguage(language string) (string, error) {
	if language != "0" && language != "1" && language != "2" {
		return "", errors.New("unsupported guest language")
	}
	for _, part := range []string{s.Version, s.CSS, s.UserAgent, s.Width} {
		if part == "" || strings.ContainsRune(part, '-') || strings.IndexFunc(part, unicode.IsControl) >= 0 {
			return "", errors.New("guest display SID is incomplete")
		}
	}
	return "-" + strings.Join([]string{s.Version, s.CSS, language, s.UserAgent, s.Width}, "-"), nil
}

// ReturnWithDisplaySID accepts only a relative same-site URL and replaces at
// most one existing SID parameter. Other raw query pairs retain their order
// and spelling so original paging/filter context is not normalized away.
func ReturnWithDisplaySID(raw, siteID, displaySID string) (string, error) {
	return ReturnWithSID(raw, siteID, "", displaySID)
}

// ReturnWithSID preserves an authenticated identity only when the caller
// supplies the SID1 obtained from a verified member context. Empty SID1 is the
// guest path and accepts tokenless display SIDs only.
func ReturnWithSID(raw, siteID, verifiedSID1, sid string) (string, error) {
	if raw == "" || siteID == "" || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || r == '\\' || r == '#' }) >= 0 || strings.HasPrefix(raw, "//") {
		return "", ErrGuestPreferenceURL
	}
	if _, err := sidDisplaySuffix(sid, verifiedSID1); err != nil {
		return "", ErrGuestPreferenceURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Opaque != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.ForceQuery || u.Path == "" {
		return "", ErrGuestPreferenceURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", ErrGuestPreferenceURL
	}
	var siteValues, sidValues []string
	for key, values := range query {
		switch {
		case strings.EqualFold(key, "siteid"):
			siteValues = append(siteValues, values...)
		case strings.EqualFold(key, "sid"):
			sidValues = append(sidValues, values...)
		}
	}
	if len(siteValues) > 1 || len(siteValues) == 1 && siteValues[0] != siteID || len(sidValues) > 1 {
		return "", ErrGuestPreferenceURL
	}
	if len(sidValues) == 1 {
		if _, err := sidDisplaySuffix(sidValues[0], verifiedSID1); err != nil {
			return "", ErrGuestPreferenceURL
		}
	}
	var kept []string
	if u.RawQuery != "" {
		for _, pair := range strings.Split(u.RawQuery, "&") {
			key := pair
			if at := strings.IndexByte(key, '='); at >= 0 {
				key = key[:at]
			}
			decodedKey, decodeErr := url.QueryUnescape(key)
			if decodeErr != nil {
				return "", ErrGuestPreferenceURL
			}
			if !strings.EqualFold(decodedKey, "sid") {
				kept = append(kept, pair)
			}
		}
	}
	kept = append(kept, "sid="+url.QueryEscape(sid))
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
		if u.RawPath != "" {
			u.RawPath = "/" + u.RawPath
		}
	}
	if strings.EqualFold(u.Path, "/wapindex.aspx") {
		u.Path = "/wapindex.html"
		u.RawPath = ""
	}
	u.RawQuery = strings.Join(kept, "&")
	return u.String(), nil
}

func sidDisplaySuffix(value, verifiedSID1 string) (DisplaySID, error) {
	if verifiedSID1 == "" {
		return ParseDisplaySID(value)
	}
	if strings.ContainsAny(verifiedSID1, "-\r\n") || !strings.HasPrefix(value, verifiedSID1+"-") {
		return DisplaySID{}, errors.New("member SID does not match verified identity")
	}
	return ParseDisplaySID(value[len(verifiedSID1):])
}
