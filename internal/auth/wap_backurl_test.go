package auth_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestWAPBackURLMatchesOriginalPageLoadAndRender(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "csharp_login_backurl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Query, Body, Charset, Ver, SiteID, HTML string
			ExpectedUTF16                           string `json:"expected_utf16"`
			Exception                               *string
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 776 {
		t.Fatalf("got %d original cases, want 776", len(fixture.Cases))
	}
	for i, c := range fixture.Cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if c.Exception != nil {
				t.Fatalf("unhandled original exception: %s", *c.Exception)
			}
			values, err := legacy.ParseRequestValues(c.Query, []byte(c.Body), c.Charset)
			if err != nil {
				t.Fatal(err)
			}
			got, err := auth.PrepareWAPBackURL(values, legacy.TextFromString(c.SiteID))
			if err != nil {
				t.Fatal(err)
			}
			var hex strings.Builder
			for _, unit := range got {
				fmt.Fprintf(&hex, "%04X", unit)
			}
			if hex.String() != c.ExpectedUTF16 {
				t.Fatalf("backurl differs: got %s, want %s", hex.String(), c.ExpectedUTF16)
			}
			page := render.LoginPage{Ver: c.Ver, Lang: "0", SiteID: c.SiteID, ClassID: "0",
				HTTPStart: "http://wap.example.test/", SID: "-" + c.Ver + "-0-0-0-240", BackURL: got.String()}
			if render.BlankSiteLogin(page) != c.HTML {
				t.Fatal("prepared backurl render differs from original Page_Load + ASPX")
			}
		})
	}
}

func TestWAPBackURLMissingIsNotEmptyForm(t *testing.T) {
	for _, c := range []struct{ query, body, want string }{
		{"", "", ""},
		{"backurl=", "", ""},
		{"", "backurl=", "wapindex.aspx?siteid=1000"},
		{"backurl=query", "backurl=form", "query"},
		{"backurl=", "backurl=form", "form"},
		{"backurl=&BACKURL=", "backurl=form", ","},
		{"backurl=a%2Bb%252Bc", "", "a b+c"},
		{"backurl=%EF%BC%BE%26amp%3B", "", "&amp;&amp;"},
	} {
		values, err := legacy.ParseRequestValues(c.query, []byte(c.body), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		got, err := auth.PrepareWAPBackURL(values, legacy.TextFromString("1000"))
		if err != nil || got.String() != c.want {
			t.Fatalf("query=%q body=%q: got %q, %v; want %q", c.query, c.body, got.String(), err, c.want)
		}
	}
}
