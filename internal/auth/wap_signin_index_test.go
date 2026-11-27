package auth

import (
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninIndexRoutes(t *testing.T) {
	cases := []struct{ action, want string }{
		{"webAdmin", "userlist.aspx?classid=891"}, {"webAdmin00", "admin_userlist.aspx?classid=891"},
		{"wapAdmin", "http://fixture:8080/Signin/admin_userlistWAP.aspx?siteid=1000&classid=891&sid=S"},
		{"wapAdmin00", "http://fixture:8080/Signin/admin_userlistWAP00.aspx?siteid=1000&classid=891&sid=S"},
		{"fallback", "http://fixture:8080/Signin/Signin.aspx?action=index&siteid=1000&classid=891&sid=S"},
	}
	for _, c := range cases {
		t.Run(c.action, func(t *testing.T) {
			got := PlanWAPSigninIndexRedirect(WAPSigninIndexInput{Action: legacy.TextFromString(c.action), HTTPHost: legacy.TextFromString("fixture:8080"), SiteID: legacy.TextFromString("1000"), ClassID: legacy.TextFromString("891"), SID: legacy.TextFromString("S")})
			if !got.EndResponse || !slices.Equal(got.Location, legacy.TextFromString(c.want)) {
				t.Fatal("original redirect argument differs", got.Location.String())
			}
		})
	}
}

func TestWAPSigninIndexFallback(t *testing.T) {
	cases := []struct {
		name   string
		action legacy.Text
	}{{"nil", nil}, {"empty", legacy.Text{}}, {"other", legacy.TextFromString("Page")},
		{"webadmin", legacy.TextFromString("webadmin")}, {"webadmin00", legacy.TextFromString("webadmin00")}, {"wapadmin", legacy.TextFromString("wapadmin")},
		{"wapadmin00", legacy.TextFromString("wapadmin00")}, {"leading-space", legacy.TextFromString(" webAdmin")}, {"trailing-space", legacy.TextFromString("wapAdmin00 ")}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := PlanWAPSigninIndexRedirect(WAPSigninIndexInput{Action: c.action})
			if !got.EndResponse || !slices.Equal(got.Location, legacy.TextFromString("http:///Signin/Signin.aspx?action=index&siteid=&classid=&sid=")) {
				t.Fatal("unknown action gained defaults/normalization")
			}
		})
	}
}

func TestWAPSigninIndexRawParts(t *testing.T) {
	for _, route := range []string{"webAdmin", "webAdmin00", "wapAdmin", "wapAdmin00", "fallback"} {
		for _, profile := range []string{"all-null", "all-empty", "raw-no-encoding", "utf16"} {
			t.Run(route+"-"+profile, func(t *testing.T) {
				input := WAPSigninIndexInput{Action: legacy.TextFromString(route)}
				switch profile {
				case "all-empty":
					input.HTTPHost, input.SiteID, input.ClassID, input.SID = legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}
				case "raw-no-encoding":
					input.HTTPHost, input.SiteID, input.ClassID, input.SID = legacy.TextFromString("HTTPS://MiXeD:080"), legacy.TextFromString("00 &#+%"), legacy.TextFromString("891?x=1&x=2"), legacy.TextFromString("A+B%20#&")
				case "utf16":
					input.HTTPHost, input.SiteID, input.ClassID, input.SID = legacy.Text{0xd800}, legacy.Text{0xdfff, 0}, legacy.Text{0x4e2d, 0xd800}, legacy.Text{0xd83d, 0xde00, 0xdc00}
				}
				original := WAPSigninIndexInput{Action: slices.Clone(input.Action), HTTPHost: slices.Clone(input.HTTPHost), SiteID: slices.Clone(input.SiteID), ClassID: slices.Clone(input.ClassID), SID: slices.Clone(input.SID)}
				var want legacy.Text
				if route == "webAdmin" || route == "webAdmin00" {
					prefix := "userlist.aspx?classid="
					if route == "webAdmin00" {
						prefix = "admin_userlist.aspx?classid="
					}
					want = append(legacy.TextFromString(prefix), input.ClassID...)
				} else {
					path := "/Signin/Signin.aspx?action=index&siteid="
					if route == "wapAdmin" {
						path = "/Signin/admin_userlistWAP.aspx?siteid="
					}
					if route == "wapAdmin00" {
						path = "/Signin/admin_userlistWAP00.aspx?siteid="
					}
					want = append(legacy.TextFromString("http://"), input.HTTPHost...)
					want = append(want, legacy.TextFromString(path)...)
					want = append(want, input.SiteID...)
					want = append(want, legacy.TextFromString("&classid=")...)
					want = append(want, input.ClassID...)
					want = append(want, legacy.TextFromString("&sid=")...)
					want = append(want, input.SID...)
				}
				got := PlanWAPSigninIndexRedirect(input)
				if !got.EndResponse || got.Location == nil || !slices.Equal(got.Location, want) {
					t.Fatal("raw UTF16/null argument changed")
				}
				if !slices.Equal(input.Action, original.Action) || !slices.Equal(input.HTTPHost, original.HTTPHost) || !slices.Equal(input.SiteID, original.SiteID) || !slices.Equal(input.ClassID, original.ClassID) || !slices.Equal(input.SID, original.SID) {
					t.Fatal("input mutated")
				}
				for i := range got.Location {
					got.Location[i] = 0x21
				}
				if !slices.Equal(input.HTTPHost, original.HTTPHost) || !slices.Equal(input.SiteID, original.SiteID) || !slices.Equal(input.ClassID, original.ClassID) || !slices.Equal(input.SID, original.SID) {
					t.Fatal("redirect argument aliases input")
				}
			})
		}
	}
}
