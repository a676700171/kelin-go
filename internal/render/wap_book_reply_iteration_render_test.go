package render

import (
	"fmt"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestOrdinaryReplyOriginalFormAndSuccessReturn(t *testing.T) {
	for _, version := range []string{"1", "2", "3"} {
		t.Run("form_"+version, func(t *testing.T) {
			s, p, output := bookReplyRenderFixture(t)
			s.INFO, s.Ver = legacy.TextFromString(""), legacy.TextFromString(version)
			s.HTTPStart, s.SID, s.R = legacy.TextFromString("/"), legacy.TextFromString("fixture-sid"), legacy.TextFromString("77")
			s.Reply = legacy.TextFromString("0")
			s.Class = &auth.WAPClassModel{SmallImg: legacy.TextFromString("0|0|0|0"), Position: legacy.TextFromString("left")}
			if _, err := RenderWAPBookReply(s, p); err != nil {
				t.Fatal(err)
			}
			body := output.String()
			prefix := `<input type="hidden"`
			if version == "1" {
				prefix = `<postfield`
				if !strings.Contains(body, `<go href="/bbs/book_re.aspx" method="post" accept-charset="utf-8">`) ||
					!strings.Contains(body, `<postfield name="content" value="$(con77tent)"/>`) {
					t.Fatal("original WML POST/content binding changed")
				}
			} else if !strings.Contains(body, `<form name="f" action="/bbs/book_re.aspx" method="get">`) ||
				!strings.Contains(body, `<textarea name="content"`) {
				t.Fatal("original HTML GET/content form changed")
			}
			for key, want := range map[string]string{"action": "add", "id": "41", "siteid": "1000", "classid": "7", "lpage": "2", "reply": "0", "sid": "fixture-sid"} {
				if !strings.Contains(body, fmt.Sprintf(`%s name="%s" value="%s"/>`, prefix, key, want)) {
					t.Fatal("original parent/navigation form field changed", key)
				}
			}
		})
	}
	for _, flag := range []string{"0", "1"} {
		t.Run("success_return_"+flag, func(t *testing.T) {
			s, p, _ := bookReplyRenderFixture(t)
			s.INFO = legacy.TextFromString("OK")
			s.Class = &auth.WAPClassModel{SmallImg: legacy.TextFromString("0|" + flag + "|0|0")}
			if _, err := RenderWAPBookReply(s, p); err != nil {
				t.Fatal(err)
			}
			path := "bbs/book_re.aspx"
			if flag == "1" {
				path = "bbs/book_view.aspx"
			}
			want := path + "?siteid=1000&amp;classid=7&amp;id=41&amp;lpage=2"
			if s.WML.Timer.String() != "3" || s.WML.URL.String() != want || s.ID.String() != "41" {
				t.Fatal("success introduced reply-ID redirect or changed original timer", s.WML.Timer, s.WML.URL, s.ID)
			}
		})
	}
}
