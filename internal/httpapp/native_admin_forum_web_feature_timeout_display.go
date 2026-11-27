package httpapp

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"strings"
)

var ErrNativeAdminForumWebFeatureTimeoutDisplay = errors.New("original WEB feature timeout source/type/path is not qualified")

//go:embed assets/native-admin-forum-web-feature-timeout.html
var nativeAdminForumWebFeatureTimeoutTemplate string

type nativeAdminForumWebFeatureTimeoutData struct {
	Title, ErrorAlt, Message, PurchaseURL, PurchaseLabel string
	OpenBracket, BackLabel, CloseBracket                 string
}

// The native/main owner MUST bind its verified original KL_Admin_Path template.
// No default, request-path inference, configuration read or old Page execution.
func NewNativeAdminForumWebFeatureTimeoutDisplayPresenter(adminPath string) (NativeAdminForumWebFeatureTimeoutPresenter, error) {
	var purchaseURL, purchaseLabel string
	for i := range adminPath {
		if adminPath[i] >= 128 {
			return nil, ErrNativeAdminForumWebFeatureTimeoutDisplay
		}
	}
	// Original Windows directory lookup folds ASCII case, but never trims or
	// substitutes a missing/unknown path. Empty fallback belongs to the owner.
	switch strings.ToLower(adminPath) {
	case "admin":
		purchaseURL, purchaseLabel = "http://aikelink.com", "aikelink.com"
	case "hjw":
		purchaseURL, purchaseLabel = "http://kelink.com", "kelink.com"
	default:
		return nil, ErrNativeAdminForumWebFeatureTimeoutDisplay
	}
	t, err := template.New("original-web-feature-timeout").Option("missingkey=error").Parse(nativeAdminForumWebFeatureTimeoutTemplate)
	if err != nil {
		return nil, err
	}
	return func(p NativeAdminForumWebFeatureTimeoutPresentation) (string, error) {
		if p.OriginalPath != NativeAdminGlobalForumWebContentPath && p.OriginalPath != NativeAdminScopedForumWebContentPath {
			return "", ErrNativeAdminForumWebFeatureTimeoutDisplay
		}
		d := nativeAdminForumWebFeatureTimeoutData{
			Title: "\u63d0\u793a", ErrorAlt: "\u51fa\u9519\u5566",
			OpenBracket: "\u3010", BackLabel: "\u8fd4\u56de", CloseBracket: "\u3011",
		}
		switch p.Type {
		case -1:
			d.Message = "\u62b1\u6b49\uff0c\u6682\u65f6\u4e0d\u80fd\u4f7f\u7528\u6b64\u529f\u80fd\uff0c\u539f\u56e0\u8fd8\u6ca1\u6709\u5b89\u88c5\u548c\u5f00\u542f\u6b64\u63d2\u4ef6\u3002"
		case -2:
			d.Message = "\u8bf7\u8054\u7cfb\u67ef\u6797\u5b98\u65b9\u7f51\u8d2d\u4e70\u6b63\u7248\u8f6f\u4ef6\uff1a"
			d.PurchaseURL, d.PurchaseLabel = purchaseURL, purchaseLabel
		default:
			return "", ErrNativeAdminForumWebFeatureTimeoutDisplay
		}
		var out bytes.Buffer
		if err := t.Execute(&out, d); err != nil {
			return "", err
		}
		return out.String(), nil
	}, nil
}
