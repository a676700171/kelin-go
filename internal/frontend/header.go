package frontend

import (
	"errors"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// Selected-site presentation is supplied by the backend, not inferred from SID.
type NativeHeaderPresentation struct {
	LogoURL, LogoAlt   string
	Menu               []NativeHeaderLink
	Search             *NativeHeaderSearch
	GuestAccountLabels *NativeHeaderGuestAccountLabels
	ThirdParty         []NativeHeaderThirdParty
	Member             *NativeHeaderMemberPresentation
}

type NativeHeaderLink struct {
	Label, URL, PendingReason string
}

func CloneNativeHeaderPresentation(header *NativeHeaderPresentation) *NativeHeaderPresentation {
	if header == nil {
		return nil
	}
	copy := *header
	copy.Menu = append([]NativeHeaderLink(nil), header.Menu...)
	copy.ThirdParty = append([]NativeHeaderThirdParty(nil), header.ThirdParty...)
	copy.Member = CloneNativeHeaderMemberPresentation(header.Member)
	if header.Search != nil {
		search := *header.Search
		copy.Search = &search
	}
	if header.GuestAccountLabels != nil {
		labels := *header.GuestAccountLabels
		copy.GuestAccountLabels = &labels
	}
	return &copy
}

func ValidateNativeHeaderPresentation(header *NativeHeaderPresentation) error {
	if header == nil {
		return nil
	}
	if err := validateNativeHeaderInteractions(header); err != nil {
		return err
	}
	if err := ValidateNativeHeaderMemberPresentation(header.Member); err != nil {
		return err
	}
	logo, err := url.Parse(header.LogoURL)
	if err != nil || len(header.LogoURL) > 8192 || !utf8.ValidString(header.LogoURL) ||
		strings.ContainsAny(header.LogoURL, "\x00\r\n\\") || logo.Scheme != "" || logo.Host != "" ||
		!strings.HasPrefix(logo.Path, "/") || strings.HasPrefix(logo.Path, "//") ||
		path.Clean(logo.Path) != logo.Path || logo.Fragment != "" || logo.RawQuery != "" {
		return errors.New("native header logo must be a local image asset")
	}
	switch strings.ToLower(path.Ext(logo.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
	default:
		return errors.New("native header logo image type is unsupported")
	}
	if strings.TrimSpace(header.LogoAlt) == "" || len(header.LogoAlt) > 1024 || !utf8.ValidString(header.LogoAlt) || len(header.Menu) > 128 {
		return errors.New("native header presentation is incomplete or too large")
	}
	for _, item := range header.Menu {
		if strings.TrimSpace(item.Label) == "" || len(item.Label) > 1024 || !utf8.ValidString(item.Label) ||
			len(item.PendingReason) > 8192 || !utf8.ValidString(item.PendingReason) {
			return errors.New("native header menu text is missing or invalid")
		}
		if item.URL == "" {
			if strings.TrimSpace(item.PendingReason) == "" {
				return errors.New("native header menu requires a real target or pending reason")
			}
			continue
		}
		if item.PendingReason != "" || validatePublicHeaderURL(item.URL, "", 0) != nil {
			return errors.New("native header public menu target is private or nonnative")
		}
	}
	return nil
}

func validatePageHeader(page PageContext) error {
	if err := ValidateNativeHeaderPresentation(page.Header); err != nil || page.Header == nil {
		return err
	}
	if err := validatePageHeaderMember(page); err != nil {
		return err
	}
	for _, item := range page.Header.Menu {
		if item.URL == "" {
			continue
		}
		if err := validatePublicHeaderURL(item.URL, page.SiteID, 0); err != nil {
			return errors.New("native header menu does not match the selected site")
		}
	}
	for _, item := range page.Header.ThirdParty {
		if item.URL != "" {
			if err := validatePublicHeaderURL(item.URL, page.SiteID, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePublicHeaderURL(value, siteID string, depth int) error {
	if depth > 4 || len(value) > 8192 {
		return errors.New("native header menu target is too large or nested")
	}
	target, err := accountNavigationURL(value)
	if err != nil {
		return err
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return err
	}
	var siteIDs []string
	for name, values := range query {
		switch strings.ToLower(name) {
		case "sid", "token", "csrf", "csrftoken", "password", "passwd", "logpass", "session", "sessionid":
			return errors.New("native header public target carries private query data")
		case "siteid":
			siteIDs = append(siteIDs, values...)
		case "backurl", "return":
			if len(values) != 1 {
				return errors.New("native header return target is ambiguous")
			}
			if values[0] != "" {
				if err := validatePublicHeaderURL(values[0], siteID, depth+1); err != nil {
					return err
				}
			}
		}
	}
	// Root/global tools may omit siteid; site-scoped targets are canonicalized by the provider.
	if len(siteIDs) > 1 || len(siteIDs) == 1 && (siteIDs[0] == "" || siteID != "" && siteIDs[0] != siteID) {
		return errors.New("native header menu site identity is invalid")
	}
	return nil
}

func headerMenuLabel(lang string) string {
	switch lang {
	case "1":
		return "\u9078\u55ae"
	case "2":
		return "Menu"
	default:
		return "\u83dc\u5355"
	}
}
