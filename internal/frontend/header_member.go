package frontend

import (
	"errors"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// UI0 and UI2 are backend-formatted original user ID and sex, not rank or balances.
type NativeHeaderMemberPresentation struct {
	Avatar             *MyFileDisplayImage
	Nickname, UI0, UI2 *MyFileDisplayContent
	NicknameColor      string
	QuickLinks         []MyFileLink
}

func CloneNativeHeaderMemberPresentation(value *NativeHeaderMemberPresentation) *NativeHeaderMemberPresentation {
	if value == nil {
		return nil
	}
	copy := *value
	if value.Avatar != nil {
		image := *value.Avatar
		copy.Avatar = &image
	}
	copy.Nickname = CloneMyFileDisplayContent(value.Nickname)
	copy.UI0 = CloneMyFileDisplayContent(value.UI0)
	copy.UI2 = CloneMyFileDisplayContent(value.UI2)
	copy.QuickLinks = append([]MyFileLink(nil), value.QuickLinks...)
	return &copy
}

func nativeHeaderMemberText(value string) bool {
	return len(value) <= 8192 && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r")
}

func validateNativeHeaderMemberImage(image *MyFileDisplayImage) error {
	if image == nil || !nativeHeaderMemberText(image.Alt) || len(image.URL) > 8192 ||
		validateMyFileDisplayImage("", image) != nil {
		return errors.New("native member sidebar image is missing or invalid")
	}
	u, err := url.Parse(image.URL)
	if err != nil || path.Clean(u.Path) != u.Path && path.Clean(u.Path)+"/" != u.Path {
		return errors.New("native member sidebar image path is invalid")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name := range query {
		switch strings.ToLower(name) {
		case "sid", "token", "csrf", "csrftoken", "password", "passwd", "logpass", "session", "sessionid", "backurl", "return":
			return errors.New("native member sidebar image carries private navigation")
		}
	}
	return nil
}

func validateNativeHeaderMemberContent(content *MyFileDisplayContent) error {
	if content == nil || len(content.Parts) > 128 || validateMyFileDisplayContent("", nil, content) != nil {
		return errors.New("native member sidebar ordered display is missing or invalid")
	}
	for _, part := range content.Parts {
		if !nativeHeaderMemberText(part.Text) {
			return errors.New("native member sidebar text exceeds display limits")
		}
		if part.Image != nil {
			if err := validateNativeHeaderMemberImage(part.Image); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateNativeHeaderMemberTarget(value string, page *PageContext) error {
	u, err := accountNavigationURL(value)
	if err != nil || u.Fragment != "" || len(value) > 8192 || !nativeHeaderMemberText(value) || layoutURLHasLegacyTarget(value) {
		return errors.New("native member sidebar target must be a local native page")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	var siteIDs, sids, returns []string
	for name, values := range query {
		switch strings.ToLower(name) {
		case "siteid":
			siteIDs = append(siteIDs, values...)
		case "sid":
			sids = append(sids, values...)
		case "token", "csrf", "csrftoken", "password", "passwd", "logpass", "session", "sessionid":
			return errors.New("native member sidebar target carries private credentials")
		case "backurl", "return":
			if len(values) != 1 {
				return errors.New("native member sidebar return target is ambiguous")
			}
			returns = append(returns, values[0])
		}
	}
	if len(siteIDs) != 1 || siteIDs[0] == "" || len(sids) > 1 {
		return errors.New("native member sidebar site or SID is ambiguous")
	}
	if page != nil && (siteIDs[0] != page.SiteID || len(sids) == 1 && sids[0] != "" && sids[0] != page.SID) {
		return errors.New("native member sidebar target changed the admitted site or member")
	}
	for _, target := range returns {
		if target != "" {
			if err := validatePublicHeaderURL(target, siteIDs[0], 0); err != nil {
				return err
			}
		}
	}
	return nil
}

func ValidateNativeHeaderMemberPresentation(value *NativeHeaderMemberPresentation) error {
	if value == nil {
		return nil
	}
	// Original nickname color applies to text, never to its preceding VIP image.
	if value.NicknameColor != "" {
		if len(value.NicknameColor) != 3 && len(value.NicknameColor) != 6 {
			return errors.New("native member nickname color must be three or six hex digits")
		}
		for _, digit := range value.NicknameColor {
			if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f' || digit >= 'A' && digit <= 'F') {
				return errors.New("native member nickname color is invalid")
			}
		}
	}
	if value.Avatar != nil {
		if err := validateNativeHeaderMemberImage(value.Avatar); err != nil {
			return err
		}
	}
	for _, content := range []*MyFileDisplayContent{value.Nickname, value.UI0, value.UI2} {
		if err := validateNativeHeaderMemberContent(content); err != nil {
			return err
		}
	}
	keys := []string{"space", "posts", "weibo", "album", "mail"}
	if len(value.QuickLinks) != len(keys) {
		return errors.New("native member sidebar must preserve all five original shortcuts")
	}
	for i, link := range value.QuickLinks {
		if link.Key != keys[i] || !nativeHeaderMemberText(link.Label) || !nativeHeaderMemberText(link.PendingReason) ||
			validateMyFileLink(link) != nil {
			return errors.New("native member sidebar shortcut identity/order is incomplete")
		}
		if link.URL != "" {
			if err := validateNativeHeaderMemberTarget(link.URL, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePageHeaderMember(page PageContext) error {
	if page.Header == nil || page.Header.Member == nil {
		return nil
	}
	if page.Navigation == nil || page.Navigation.State != NativeAccountMember {
		return errors.New("native member sidebar requires confirmed account navigation")
	}
	for _, link := range page.Header.Member.QuickLinks {
		if link.URL != "" {
			if err := validateNativeHeaderMemberTarget(link.URL, &page); err != nil {
				return err
			}
		}
	}
	return nil
}
