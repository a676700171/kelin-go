package render

import (
	"strconv"

	"kelin-go/internal/branding"
)

type NativeAdminAssignedMenuItem struct {
	Label, URL, Image string
	Pending           bool
}

type NativeAdminAssignedMenuGroup struct {
	Label string
	Items []NativeAdminAssignedMenuItem
}

func NativeAdminAssignedLeft(input []NativeAdminAssignedMenuGroup, domain string) string {
	groups := make([]nativeAdminMenuGroup, 0, len(input))
	for i, group := range input {
		result := nativeAdminMenuGroup{ID: "assigned-menu-" + strconv.Itoa(i), Label: group.Label, Open: true}
		for _, item := range group.Items {
			result.Items = append(result.Items, nativeAdminMenuItem{Label: item.Label, URL: item.URL, Target: "main", Image: nativeAdminLogoURL(item.Image), Pending: item.Pending})
		}
		groups = append(groups, result)
	}
	return executeNativeAdminShell("left", nativeAdminLeftPage{CSS: nativeAdminCompactCSS, OfficialDomain: branding.Domain(domain), Groups: groups, Assigned: true})
}
