package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Exercise the real converter with controlled dependencies, not live HTTP or SQL.
func TestWAPLayoutPreviewRawTextNewlinesStayInLayoutOnly(t *testing.T) {
	for _, version := range []string{"2", "5"} {
		t.Run("ver"+version, func(t *testing.T) {
			f := runtimeWAPRender(t)
			x := legacy.TextFromString
			w := wapUBBVIPContext20261108()
			w.Ver = x(version)
			beforeVer, beforeUser, beforeSID, beforeCSS := w.Ver.String(), w.UserID.String(), w.SID.String(), w.CSS.String()
			plain := f.wapRendering(context.Background())
			layout := plain.ForLayout()
			source := "<style type=\"text/css\">\r\n.x{color:red}\r\n</style><script>\r\nvar n=1;\r\n</script><p>first\r\nsecond</p>[br][logins][ui]0[/ui][/logins]"
			input := x(source)
			got, err := layout.Convert(input, w)
			want := strings.ReplaceAll(source, "[br]", "<br/>")
			want = strings.ReplaceAll(want, "[logins][ui]0[/ui][/logins]", "7")
			if err != nil || got.String() != want {
				t.Fatal("layout CRLF or extension conversion changed", got.String(), err, want)
			}
			for _, broken := range []string{"<script><br/>", "<style type=\"text/css\"><br/>", "[ui]", "[logins]"} {
				if strings.Contains(got.String(), broken) {
					t.Fatal("layout leaked a release-gate marker", broken)
				}
			}
			post, err := plain.Convert(x("first\r\nsecond[br]tail"), w)
			if err != nil || post.String() != "first<br/>second<br/>tail" {
				t.Fatal("default post converter stopped converting CRLF", post.String(), err)
			}
			if plain.Extend.PreserveLayoutNewlines || plain.LayoutChrome || input.String() != source ||
				w.Ver.String() != beforeVer || w.UserID.String() != beforeUser || w.SID.String() != beforeSID || w.CSS.String() != beforeCSS {
				t.Fatal("layout preview mutated the default converter, input or request")
			}
		})
	}
}

func TestWAPLayoutPreviewWAP1KeepsOriginalNewlineConversion(t *testing.T) {
	f := runtimeWAPRender(t)
	x := legacy.TextFromString
	w := wapUBBVIPContext20261108()
	w.Ver = x("1")
	plain := f.wapRendering(context.Background())
	source := "first\r\nsecond[br]tail"
	for _, layout := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "layout"}[layout], func(t *testing.T) {
			p := plain
			if layout {
				p = p.ForLayout()
			}
			got, err := p.Convert(x(source), w)
			if err != nil || got.String() != "first<br/>second<br/>tail" || w.Ver.String() != "1" {
				t.Fatal("WAP1 conversion or version changed", got.String(), err)
			}
		})
	}
}
