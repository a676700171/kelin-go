package render

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAdminTopAgainstOriginalASPX(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_admin_top_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Logo          string `json:"logo"`
			LoginUserName string `json:"login_user_name"`
			SiteVIP       string `json:"site_vip"`
			IDName        string `json:"id_name"`
			IsCheck       string `json:"is_check"`
			LoginUserID   string `json:"login_user_id"`
			LinkURL       string `json:"link_url"`
			MessageTitle  string `json:"message_title"`
			SiteID        string `json:"site_id"`
			SID           string `json:"sid"`
			HTML          string `json:"html"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 2 {
		t.Fatalf("oracle cases=%d", len(oracle.Cases))
	}
	for _, c := range oracle.Cases {
		got := AdminTop(AdminTopPage{Logo: c.Logo, LoginUserName: c.LoginUserName, SiteVIP: c.SiteVIP,
			IDName: c.IDName, IsCheck: c.IsCheck, LoginUserID: c.LoginUserID, LinkURL: c.LinkURL,
			MessageTitle: c.MessageTitle, SiteID: c.SiteID, SID: c.SID})
		if got != c.HTML {
			at := 0
			for at < len(got) && at < len(c.HTML) && got[at] == c.HTML[at] {
				at++
			}
			t.Fatalf("user=%q got_len=%d want_len=%d first_diff=%d got_tail=%q want_tail=%q", c.LoginUserName, len(got), len(c.HTML), at, got[at:], c.HTML[at:])
		}
	}
}
