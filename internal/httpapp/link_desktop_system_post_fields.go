package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

// StringSet inherits ObjectSet's CaseInsensitive=false. The Page cctor adds
// exactly these13 keys; numbered ViewState fields are not prefix matches.
func linkDesktopSystemPostField(key legacy.Text) (bool, error) {
	if key == nil {
		return false, linkDesktopStateFailure("ArgumentNullException", "system-post dictionary key")
	}
	for _, name := range [...]string{
		"__EVENTTARGET", "__EVENTARGUMENT", "__VIEWSTATEFIELDCOUNT",
		"__VIEWSTATEGENERATOR", "__VIEWSTATE", "__VIEWSTATEENCRYPTED",
		"__PREVIOUSPAGE", "__CALLBACKID", "__CALLBACKPARAM", "__LASTFOCUS",
		"__ufps", "__redir", "__EVENTVALIDATION",
	} {
		if slices.Equal(key, legacy.TextFromString(name)) {
			return true, nil
		}
	}
	return false, nil
}

func bindLinkDesktopDispatchSystemFields(p *linkDesktopPageDispatch) error {
	if p == nil || p.Owner == nil || p.Event == nil || p.Owner.Pages[p.Event] != p || p.IsSystemPostField != nil {
		return linkDesktopStateObjectPending("system-post same-Page static service binding")
	}
	p.IsSystemPostField = linkDesktopSystemPostField
	return nil
}
