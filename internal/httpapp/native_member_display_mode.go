package httpapp

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativePublicDisplayMode = errors.New("native public display preference is invalid or ambiguous")

var nativePublicDisplayNames = [...]string{"display_ver", "display_cs", "display_lang", "display_myua", "display_width"}

// This new public format admits only known display values. It does not alter
// the original SID parser or its existing request/cookie acceptance rules.
func nativePublicDisplayValue(index int, value string) bool {
	if index == 0 {
		switch value {
		case "0", "1", "2", "3", "4", "5":
			return true
		default:
			return false
		}
	}
	if index == 2 {
		return value == "0" || value == "1" || value == "2"
	}
	number, err := strconv.ParseInt(value, 10, 64)
	return err == nil && number >= 0 && strconv.FormatInt(number, 10) == value
}

// A source footer suffix has exactly five preferences and an EMPTY identity
// field. An encoded member SID, comma tail or partial suffix is never public.
func nativePublicDisplaySuffix(source string) (legacy.Text, error) {
	parts := strings.Split(source, "-")
	if len(parts) != 6 || parts[0] != "" {
		return nil, ErrNativePublicDisplayMode
	}
	for i, value := range parts[1:] {
		if !nativePublicDisplayValue(i, value) {
			return nil, ErrNativePublicDisplayMode
		}
	}
	return legacy.TextFromString(source), nil
}

// NativePublicDisplayModeURL converts only the original footer's local guest
// switch. Its URL has no SID/token/password field and fits the public Footer DTO.
func NativePublicDisplayModeURL(source, selectedSiteID string) (string, error) {
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(selectedSiteID))
	if err != nil || site <= 0 || len(source) > 8192 || strings.ContainsAny(source, "\x00\r\n\\") {
		return "", ErrNativePublicDisplayMode
	}
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" {
		return "", ErrNativePublicDisplayMode
	}
	switch u.Path {
	case "/wapindex.aspx", "/wapindex.html", "/":
	default:
		return "", ErrNativePublicDisplayMode
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 3 {
		return "", ErrNativePublicDisplayMode
	}
	for _, name := range []string{"siteid", "classid", "sid"} {
		if len(query[name]) != 1 {
			return "", ErrNativePublicDisplayMode
		}
	}
	sourceSite, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(query.Get("siteid")))
	if err != nil || sourceSite != site {
		return "", ErrNativePublicDisplayMode
	}
	class := query.Get("classid")
	classID, err := strconv.ParseInt(class, 10, 64)
	if err != nil || classID < 0 || strconv.FormatInt(classID, 10) != class {
		return "", ErrNativePublicDisplayMode
	}
	suffix, err := nativePublicDisplaySuffix(query.Get("sid"))
	if err != nil {
		return "", err
	}
	result := url.Values{"siteid": {selectedSiteID}, "classid": {class}}
	for i, value := range strings.Split(suffix.String(), "-")[1:] {
		result.Set(nativePublicDisplayNames[i], value)
	}
	return "/wapindex.html?" + result.Encode(), nil
}

// requestedSID is the existing resolver's filtered SID value; cookieSID is the
// same resolver's ToHtm-converted Cookie value. Neither boundary moves here.
func nativePublicDisplayMerge(values legacy.RequestValues, requestedSID, cookieSID legacy.Text) (auth.NativeMemberSIDMerge, error) {
	var supplied [5]string
	var seen [5]bool
	count := 0
	sidPresent := false
	for collection, parameters := range []legacy.Values{values.Query, values.Form} {
		for _, parameter := range parameters {
			if parameter.Name == nil {
				continue
			}
			name := parameter.Name.String()
			lower := strings.ToLower(name)
			if lower == "sid" {
				sidPresent = true
			}
			if !strings.HasPrefix(lower, "display_") {
				continue
			}
			index := -1
			for i, known := range nativePublicDisplayNames {
				if name == known {
					index = i
					break
				}
			}
			if index < 0 || collection != 0 || seen[index] || !nativePublicDisplayValue(index, parameter.Value.String()) {
				return auth.NativeMemberSIDMerge{}, ErrNativePublicDisplayMode
			}
			supplied[index], seen[index] = parameter.Value.String(), true
			count++
		}
	}
	if count == 0 {
		return auth.MergeNativeMemberSID(requestedSID, cookieSID)
	}
	if count != len(nativePublicDisplayNames) || sidPresent || requestedSID == nil || len(requestedSID) != 0 {
		return auth.NativeMemberSIDMerge{}, ErrNativePublicDisplayMode
	}
	preferences, err := nativePublicDisplaySuffix("-" + strings.Join(supplied[:], "-"))
	if err != nil {
		return auth.NativeMemberSIDMerge{}, err
	}
	// The preference request has no SID1. Original Merge retains Cookie SID1,
	// replaces only its display suffix and produces the unchanged cookie plan.
	return auth.MergeNativeMemberSID(preferences, cookieSID)
}
