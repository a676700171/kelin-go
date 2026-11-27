package render

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAdminIndexAgainstOriginalASPX(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_admin_index_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Title, Manager, HTML string
		} `json:"cases"`
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 8 {
		t.Fatalf("oracle cases=%d", len(oracle.Cases))
	}
	for _, c := range oracle.Cases {
		if got := AdminIndex(c.Title, c.Manager); got != c.HTML {
			t.Fatalf("title=%q manager=%q got_len=%d want_len=%d", c.Title, c.Manager, len(got), len(c.HTML))
		}
	}
}
