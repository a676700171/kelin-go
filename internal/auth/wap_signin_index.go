package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

type WAPSigninIndexInput struct {
	Action, SiteID, ClassID, SID, HTTPHost legacy.Text
}

type WAPSigninIndexRedirect struct {
	Location    legacy.Text
	EndResponse bool
}

// The original Redirect(string) overload ends the response. This constructs
// its raw UTF-16 argument, not the host's redirect encoding/termination.
func PlanWAPSigninIndexRedirect(input WAPSigninIndexInput) WAPSigninIndexRedirect {
	var parts []legacy.Text
	if slices.Equal(input.Action, legacy.TextFromString("webAdmin")) {
		parts = []legacy.Text{legacy.TextFromString("userlist.aspx?classid="), input.ClassID}
	} else if slices.Equal(input.Action, legacy.TextFromString("webAdmin00")) {
		parts = []legacy.Text{legacy.TextFromString("admin_userlist.aspx?classid="), input.ClassID}
	} else {
		path := "Signin.aspx?action=index&siteid="
		if slices.Equal(input.Action, legacy.TextFromString("wapAdmin")) {
			path = "admin_userlistWAP.aspx?siteid="
		} else if slices.Equal(input.Action, legacy.TextFromString("wapAdmin00")) {
			path = "admin_userlistWAP00.aspx?siteid="
		}
		parts = []legacy.Text{legacy.TextFromString("http://"), input.HTTPHost, legacy.TextFromString("/Signin/" + path), input.SiteID,
			legacy.TextFromString("&classid="), input.ClassID, legacy.TextFromString("&sid="), input.SID}
	}
	location := legacy.Text{}
	for _, part := range parts {
		location = append(location, part...)
	}
	return WAPSigninIndexRedirect{Location: location, EndResponse: true}
}
