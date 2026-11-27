package render

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdminLoginProfiles(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_admin_login_render.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			PD                  bool   `json:"pd"`
			HTML                string `json:"html"`
			Buffer              bool   `json:"buffer"`
			Expires             int    `json:"expires"`
			ExpiresAbsolutePast bool   `json:"expires_absolute_past"`
			CacheControl        string `json:"cache_control"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 2 {
		t.Fatalf("got %d admin profiles, want 2", len(fixture.Cases))
	}
	for _, c := range fixture.Cases {
		got := AdminLogin(c.PD)
		if got != c.HTML {
			at := firstStringDifference(got, c.HTML)
			t.Fatalf("admin login pd=%t differs from original ASPX at byte %d: got len=%d sha=%X, want len=%d sha=%X",
				c.PD, at, len(got), sha256.Sum256([]byte(got)), len(c.HTML), sha256.Sum256([]byte(c.HTML)))
		}
		if !c.Buffer || c.Expires != 0 || !c.ExpiresAbsolutePast || c.CacheControl != "no-cache" {
			t.Fatal("original admin cache profile changed")
		}
	}
	if root, child := AdminLogin(false), AdminLogin(true); !strings.Contains(root, `<input type="hidden"name="ActionStatus" value="login" />`) ||
		!strings.Contains(root, `<a href="/index.aspx">返回总站首页</a> `) || strings.Contains(child, `返回总站首页`) {
		t.Fatal("admin login source quirks changed")
	}
}

func firstStringDifference(a, b string) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return limit
}
