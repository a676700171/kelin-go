package render

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoginAgainstOriginalASPXAndDLL(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_login_render.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			LoginPage
			HTML string `json:"html"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 344 {
		t.Fatalf("oracle case count = %d, want 344", len(fixture.Cases))
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprintf("%03d/ver%s/lang%s/%s/pd%t", i, c.Ver, c.Lang, c.Info, c.PD), func(t *testing.T) {
			got := BlankSiteLogin(c.LoginPage)
			if got != c.HTML {
				at := 0
				for at < len(got) && at < len(c.HTML) && got[at] == c.HTML[at] {
					at++
				}
				t.Fatalf("render differs at byte %d\ngot:  %q\nwant: %q", at, got, c.HTML)
			}
		})
	}
}
