package render

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAdminLeftAgainstOriginalASPX(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_admin_left_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			UserID string `json:"user_id"`
			SiteID string `json:"site_id"`
			SID    string `json:"sid"`
			HTML   string `json:"html"`
		} `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 2 {
		t.Fatalf("oracle cases=%d", len(oracle.Cases))
	}
	for _, c := range oracle.Cases {
		if got := AdminLeft(c.UserID, c.SiteID, c.SID); got != c.HTML {
			t.Fatalf("user=%q got_len=%d want_len=%d", c.UserID, len(got), len(c.HTML))
		}
	}
}
