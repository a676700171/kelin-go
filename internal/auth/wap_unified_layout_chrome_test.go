package auth

import (
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPUnifiedLayoutChromeUsesOriginalShellValidation(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2", "3", "4", "5"} {
		w := &WAPWMLContext{Ver: x(ver), SID: x("original"), GlobalDown: x("[div=sysad]</main>[/div]")}
		got, err := ShowWAPDown(w, WAPChromeSteps{UnwrapLayoutChrome: true, UnwrapAllHTMLLayout: true, ToWML: func(source legacy.Text, actual *WAPWMLContext) (legacy.Text, error) {
			want := "</main>"
			if ver == "1" {
				want = "[div=sysad]</main>[/div]"
			}
			if !slices.Equal(source, x(want)) || actual != w || w.Ver.String() != ver || w.SID.String() != "original" {
				t.Fatal("unified shell changed live context or WML")
			}
			return source, nil
		}})
		if err != nil || got == nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{"[div=sysad-custom]x[/div]", "[div=sysad]x", "[div=sysad]A[/div]tail[/div]", "[div=sysad][div=card]x[/div]"} {
		if got := unwrapWAPPageLayoutChrome(x(source), &WAPWMLContext{Ver: x("2")}, true); !slices.Equal(got, x(source)) {
			t.Fatal("unified shell bypassed original validation", source)
		}
	}
	p := WAPRenderSteps{}
	unified := p.ForUnifiedPageLayout()
	if p.AllHTMLLayoutChrome || p.LayoutChrome || !unified.AllHTMLLayoutChrome || !unified.LayoutChrome || p.ForLayout().AllHTMLLayoutChrome {
		t.Fatal("unified profile mutated old flags")
	}
}
