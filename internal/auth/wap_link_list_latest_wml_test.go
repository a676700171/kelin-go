package auth

import (
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestWMLTemplateCacheReloadAndNulls(t *testing.T) {
	x := legacy.TextFromString
	f := newWMLContentFixture(t)
	if e := f.r.WML.Load().Add(x("1000"), &WAPWMLContentList{Values: []*WAPWMLContentModel{nil, {ID: 1, Content2: x("wrong")}}}); e != nil {
		t.Fatal(e)
	}
	out, err := f.r.GetWMLContentLatestTemplate(x("305"), x("1000"), f.p)
	if err != nil || out.String() != "HTML" {
		t.Fatal(out, err)
	}
	trace := strings.Join(f.trace, "|")
	if !strings.Contains(trace, "list: ischeck=0 and (userid=1000 or userid=1000)") {
		t.Fatal(trace)
	}
	f.trace = nil
	f.rows.Values[0].Content2 = nil
	out, err = f.r.GetWMLContentLatestTemplate(x("305"), x("1000"), f.p)
	if err != nil || out == nil || len(out) != 0 || len(f.trace) != 1 {
		t.Fatal(out, err, f.trace)
	}
	for _, site := range []legacy.Text{nil, x("")} {
		out, err = f.r.GetWMLContentLatestTemplate(x("305"), site, f.p)
		if err != nil || out == nil || len(out) != 0 {
			t.Fatal(out, err)
		}
	}
}
