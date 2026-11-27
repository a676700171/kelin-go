package auth

import (
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLayoutChromeOnlyUnwrapsGeneratedOuterShell(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct{ ver, input, want string }{
		{"5", "[div=sysad]<main>[/div]", "<main>"},
		{"4", "[div=sysad7654]</main>[/div]", "</main>"},
		{"3", "[div=sysad][div=card]x[/div][/div]", "[div=card]x[/div]"},
		{"2", "[div=sysad]<main>[/div]", "[div=sysad]<main>[/div]"},
		{"1", "[div=sysad]<main>[/div]", "[div=sysad]<main>[/div]"},
		{"5", "[div=sysad-custom]x[/div]", "[div=sysad-custom]x[/div]"},
		{"5", "[div=sysad]x", "[div=sysad]x"},
		{"5", "[div=sysad]x[/div][div=sysad]y[/div]", "[div=sysad]x[/div][div=sysad]y[/div]"},
		{"5", "[div=sysad]A[/div][div=card]B[/div]", "[div=sysad]A[/div][div=card]B[/div]"},
		{"5", "[div=sysad]A[/div]tail[/div]", "[div=sysad]A[/div]tail[/div]"},
		{"5", "[div=sysad][div=card]x[/div]", "[div=sysad][div=card]x[/div]"},
	} {
		if got := unwrapWAPLayoutChrome(text(tc.input), &WAPWMLContext{Ver: text(tc.ver)}); got.String() != tc.want {
			t.Fatal(tc, got.String())
		}
	}
}

func TestWAPLayoutChromeKeepsUnwrappedFooterWhitespace(t *testing.T) {
	text := legacy.TextFromString
	for _, ver := range []string{"1", "2", "3", "4", "5"} {
		original := text(" \r\nfooter\r\n ")
		w := &WAPWMLContext{Ver: text(ver), GlobalDown: original}
		_, err := ShowWAPDown(w, WAPChromeSteps{UnwrapLayoutChrome: true, ToWML: func(source legacy.Text, actual *WAPWMLContext) (legacy.Text, error) {
			if !slices.Equal(source, original) || actual != w {
				t.Fatal("layout flag trimmed ordinary footer input", ver, source)
			}
			return source, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
}
