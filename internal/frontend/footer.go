package frontend

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// These are selected-site display values, not pre-rendered HTML or business rules.
type NativeBreadcrumbItem struct {
	Label, URL string
}

type NativePublicDisplayLink struct {
	Label, URL, PendingReason string
	Target                    string
	External                  bool
}

type NativeFooterPart struct {
	Text string
	Link *NativePublicDisplayLink
}

type NativeFooterPresentation struct {
	PartnerTitle, PartnerIcon string
	PartnerTools, Partners    []NativePublicDisplayLink
	Links                     []NativePublicDisplayLink
	Copyright                 []NativeFooterPart
}

func CloneNativeBreadcrumbs(items []NativeBreadcrumbItem) []NativeBreadcrumbItem {
	return append([]NativeBreadcrumbItem(nil), items...)
}

func CloneNativeFooterPresentation(value *NativeFooterPresentation) *NativeFooterPresentation {
	if value == nil {
		return nil
	}
	copy := *value
	copy.PartnerTools = append([]NativePublicDisplayLink(nil), value.PartnerTools...)
	copy.Partners = append([]NativePublicDisplayLink(nil), value.Partners...)
	copy.Links = append([]NativePublicDisplayLink(nil), value.Links...)
	copy.Copyright = append([]NativeFooterPart(nil), value.Copyright...)
	for i := range copy.Copyright {
		if copy.Copyright[i].Link != nil {
			link := *copy.Copyright[i].Link
			copy.Copyright[i].Link = &link
		}
	}
	return &copy
}

func nativePublicDisplayText(value string, required bool) bool {
	return len(value) <= 8192 && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r") &&
		(!required || strings.TrimSpace(value) != "")
}

func validateNativePublicDisplayLink(link NativePublicDisplayLink, siteID string) error {
	if !nativePublicDisplayText(link.Label, true) || !nativePublicDisplayText(link.PendingReason, false) {
		return errors.New("native public display link text is invalid")
	}
	if len(link.Target) > 64 {
		return errors.New("native public display link target is invalid")
	}
	for _, r := range link.Target {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return errors.New("native public display link target is invalid")
		}
	}
	if link.URL == "" {
		if strings.TrimSpace(link.PendingReason) == "" || link.External || link.Target != "" {
			return errors.New("native public display link is neither real nor pending")
		}
		return nil
	}
	if link.PendingReason != "" {
		return errors.New("native public display link mixes target and pending state")
	}
	if !link.External {
		return validatePublicHeaderURL(link.URL, siteID, 0)
	}
	if len(link.URL) > 8192 || !utf8.ValidString(link.URL) || strings.ContainsAny(link.URL, "\\\x00\r\n\t") {
		return errors.New("native external display URL is invalid")
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.User != nil || u.Opaque != "" || u.Hostname() == "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("native external display URL must be a public HTTP link")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for key := range query {
		switch strings.ToLower(key) {
		case "sid", "token", "csrf", "csrftoken", "password", "passwd", "logpass", "session", "sessionid", "backurl", "return":
			return errors.New("native external display URL carries private or nested navigation")
		}
	}
	return nil
}

func ValidateNativeBreadcrumbs(items []NativeBreadcrumbItem, siteID string) error {
	if len(items) > 64 {
		return errors.New("native breadcrumbs exceed display limit")
	}
	for i, item := range items {
		if !nativePublicDisplayText(item.Label, true) || item.URL == "" && i != len(items)-1 {
			return errors.New("native breadcrumbs contain an invalid label or nonterminal current item")
		}
		if item.URL != "" {
			if err := validatePublicHeaderURL(item.URL, siteID, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func ValidateNativeFooterPresentation(value *NativeFooterPresentation, siteID string) error {
	if value == nil {
		return nil
	}
	if !nativePublicDisplayText(value.PartnerTitle, len(value.Partners)+len(value.PartnerTools) != 0) ||
		!nativePublicDisplayText(value.PartnerIcon, false) || len(value.PartnerIcon) > 16 ||
		len(value.Partners) > 256 || len(value.PartnerTools) > 64 || len(value.Links) > 64 || len(value.Copyright) > 128 {
		return errors.New("native footer exceeds display limit or lacks partner heading")
	}
	for _, group := range [][]NativePublicDisplayLink{value.PartnerTools, value.Partners, value.Links} {
		for _, link := range group {
			if err := validateNativePublicDisplayLink(link, siteID); err != nil {
				return err
			}
		}
	}
	for _, part := range value.Copyright {
		if part.Link == nil {
			if !nativePublicDisplayText(part.Text, true) {
				return errors.New("native footer copyright text is invalid")
			}
		} else {
			if part.Text != "" {
				return errors.New("native footer copyright part mixes text and link")
			}
			if err := validateNativePublicDisplayLink(*part.Link, siteID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Only preflighted links inside the byte-compared protected footer may be external.
func validatedNativeExternalFooterLinks(value *NativeFooterPresentation, siteID string) (map[string]bool, error) {
	if err := ValidateNativeFooterPresentation(value, siteID); err != nil {
		return nil, err
	}
	links := make(map[string]bool)
	if value == nil {
		return links, nil
	}
	for _, group := range [][]NativePublicDisplayLink{value.PartnerTools, value.Partners, value.Links} {
		for _, link := range group {
			if link.External {
				links[link.URL] = true
			}
		}
	}
	for _, part := range value.Copyright {
		if part.Link != nil && part.Link.External {
			links[part.Link.URL] = true
		}
	}
	return links, nil
}

func nativeNodeWithinFooter(n *html.Node) bool {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if nodeAttr(parent, "data-native-slot") == "footer" {
			return true
		}
	}
	return false
}
