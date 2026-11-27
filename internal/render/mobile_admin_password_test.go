package render

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestOriginalMobileAdminPasswordBody(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_mobile_admin_password_page.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Pages []struct{ Ver, Lang, Tip, Back, Result, Body string }
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Pages) != 108 {
		t.Fatal("original password page oracle incomplete")
	}
	for i, c := range oracle.Pages {
		p := MobileAdminPasswordPage{Ver: c.Ver, Lang: c.Lang, Tip: c.Tip, BackURL: c.Back, HTTPStart: "http://wap.example.test/", SiteID: "1000", SID: "token-5-0-0-0-390", SID1: "token", SID2: "-5-0-0-0-390", Top: "[TOP:" + MobileAdminPasswordTitle(c.Lang) + "]", Down: "[DOWN]"}
		got, err := MobileAdminPasswordBody(p)
		if err != nil || c.Result != "ended" || got != c.Body {
			t.Fatalf("page %d: err=%v\ngot %q\nwant %q", i, err, got, c.Body)
		}
	}
}

func TestMobileAdminPasswordQueryBoundary(t *testing.T) {
	if _, err := MobileAdminPasswordBody(MobileAdminPasswordPage{Ver: "5", BackURL: "no-query"}); !errors.Is(err, ErrMobilePasswordBackURL) {
		t.Fatal(err)
	}
	wml, err := MobileAdminPasswordBody(MobileAdminPasswordPage{Ver: "1", BackURL: "no-query", Top: "TOP", Down: "DOWN"})
	if err != nil || !strings.HasPrefix(wml, "TOP<p>") || !strings.HasSuffix(wml, "</p>DOWN") {
		t.Fatal(wml, err)
	}
}
