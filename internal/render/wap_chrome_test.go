package render

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestOriginalWAPChrome(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_chrome.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Shells []struct{ Ver, CSS, Top, Down string }
		Links  []struct {
			Ver, Lang, ShowLink, Level, Result string
			After                              string `json:"showlink_after"`
		}
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Shells) != 12 || len(oracle.Links) != 540 {
		t.Fatal("original WAP chrome oracle incomplete")
	}
	for i, c := range oracle.Shells {
		p := WAPChrome{Ver: c.Ver, CSS: c.CSS, SiteID: "1000", SiteOwnerID: 1000, SiteNickname: "管理员<＆", SiteName: "站点<&", ClassName: "栏目首页<&", Title: "新增栏目<&", HTTPStart: "http://wap.example.test/"}
		top, err := PlainWAPTop("新增栏目<&", p)
		if err != nil || top != c.Top {
			t.Fatalf("shell %d top differs: %v", i, err)
		}
		down, err := PlainWAPDown(p)
		if err != nil || down != c.Down {
			t.Fatalf("shell %d down differs: %v", i, err)
		}
	}
	for i, c := range oracle.Links {
		p := WAPChrome{Ver: c.Ver, Lang: c.Lang, ShowLink: c.ShowLink, ManagerLevel: c.Level, SiteID: "1000", HTTPStart: "http://wap.example.test/", URL: "admin/addclasswap.aspx?siteid=1000&classid=0", SID: "token-" + c.Ver + "-0-" + c.Lang + "-0-390", SID1: "token", CS: "0", MyUA: "0", Width: "390"}
		got, err := WAPVersionLinks(&p)
		want := strings.NewReplacer("wapstyle/skin.aspx", "wapstyle/skin.html", "wapstyle/lang.aspx", "wapstyle/lang.html").Replace(c.Result)
		if err != nil || got != want || p.ShowLink != c.After {
			t.Fatalf("GetVS case %d (ver=%s lang=%s show=%s lvl=%s) differs: %v", i, c.Ver, c.Lang, c.ShowLink, c.Level, err)
		}
	}
}

func TestWAPChromePendingBoundariesAreExplicit(t *testing.T) {
	for _, p := range []WAPChrome{{CSS: "a[sid]"}, {GlobalTop: "header"}, {Timer: "2"}} {
		if _, err := PlainWAPTop("title", p); !errors.Is(err, ErrWAPChromePending) {
			t.Fatal("unsupported template or timer silently ignored")
		}
	}
	if _, err := PlainWAPDown(WAPChrome{GlobalDown: "footer"}); !errors.Is(err, ErrWAPChromePending) {
		t.Fatal("unsupported footer silently ignored")
	}
	if _, err := WAPVersionLinks(&WAPChrome{ManagerLevel: "\u00ad00"}); !errors.Is(err, ErrWAPChromePending) {
		t.Fatal("unverified manager culture search silently used")
	}
}

func TestWAPChromeOwnerAndIgnoredWMLCSS(t *testing.T) {
	top, err := PlainWAPTop("title", WAPChrome{Ver: "5", SiteID: "001000", SiteOwnerID: 1000})
	if err != nil || !strings.Contains(top, `name="author" content="1000,,"`) {
		t.Fatal("author must use the model's numeric owner ID, not the URL spelling")
	}
	wml, err := PlainWAPTop("title", WAPChrome{Ver: "1", CSS: "a[sid]"})
	if err != nil || strings.Contains(wml, "a[sid]") {
		t.Fatal("original WML chrome ignores CSS without invoking its template parser")
	}
}
