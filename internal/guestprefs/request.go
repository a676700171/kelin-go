package guestprefs

import (
	"errors"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrGuestPreferenceRequest = errors.New("invalid guest preference request")

// LanguageBackURL applies ParseRequestValues' first decode and the additional
// HttpUtility.UrlDecode performed by the original Lang.aspx page.
func LanguageBackURL(query legacy.Values) (string, error) {
	_, decoded, err := PreferenceBackURLs(query)
	return decoded, err
}

// PreferenceBackURLs retains both stages used by preference pages: the base
// PageWap query decode and the page's additional HttpUtility.UrlDecode.
func PreferenceBackURLs(query legacy.Values) (string, string, error) {
	first, decoded, found, err := OptionalPreferenceBackURLs(query)
	if err != nil || !found || first == "" {
		return "", "", ErrGuestPreferenceRequest
	}
	return first, decoded, nil
}

func OptionalPreferenceBackURLs(query legacy.Values) (string, string, bool, error) {
	var selected legacy.Text
	count := 0
	for _, parameter := range query {
		if parameter.Name != nil && strings.EqualFold(parameter.Name.String(), "backurl") {
			selected = parameter.Value
			count++
		}
	}
	if count > 1 {
		return "", "", false, ErrGuestPreferenceRequest
	}
	if count == 0 {
		return "", "", false, nil
	}
	if selected == nil || len(selected) == 0 {
		return "", "", true, nil
	}
	decoded, err := legacy.ReferenceURLDecode(selected)
	if err != nil || decoded == nil {
		return "", "", false, errors.Join(ErrGuestPreferenceRequest, err)
	}
	return selected.String(), decoded.String(), true, nil
}
