package httpapp

import (
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeWAPLinkHomepageURL(siteID, classID legacy.Text) (legacy.Text, error) {
	site, err := strconv.ParseInt(siteID.String(), 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != siteID.String() {
		return nil, auth.ErrWAPLinkPending
	}
	class, err := strconv.ParseInt(classID.String(), 10, 64)
	if err != nil || class < 0 || strconv.FormatInt(class, 10) != classID.String() {
		return nil, auth.ErrWAPLinkPending
	}
	query := url.Values{"siteid": {siteID.String()}, "classid": {classID.String()}}
	return legacy.TextFromString(frontend.HomepagePath + "?" + strings.ReplaceAll(query.Encode(), "&", "&amp;")), nil
}
