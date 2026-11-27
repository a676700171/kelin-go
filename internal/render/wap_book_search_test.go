package render

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookSearchOriginalProfiles20261111(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, mode := range []string{"wml", "html", "web"} {
			t.Run(fmt.Sprintf("reference_%t_%s", reference, mode), func(t *testing.T) {
				s := auth.NewWAPBookSearchState()
				s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("1000"), legacy.TextFromString("876"), legacy.TextFromString("original-sid"), legacy.TextFromString("http://local/")
				s.Ver = legacy.TextFromString("5")
				if mode == "wml" {
					s.Ver = legacy.TextFromString("1")
				}
				var events []string
				output := ""
				vsCalls, ended := 0, 0
				p := WAPBookSearchRenderSteps{ReferenceTemplate: reference}
				p.GetLang = func(v legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString(strings.Split(v.String(), "|")[0]), nil
				}
				p.Top = func(title legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
					events = append(events, "top:"+title.String())
					return legacy.TextFromString("TOP"), nil
				}
				p.Write = func(v legacy.Text) error { output += v.String(); events = append(events, "write"); return nil }
				p.WEB = func(column legacy.Text) (legacy.Text, error) {
					if column.String() != "876" {
						t.Fatal("wrong source class")
					}
					events = append(events, "web")
					if mode == "web" {
						return legacy.TextFromString("[view]|[view]"), nil
					}
					return legacy.Text{}, nil
				}
				p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { vsCalls++; return legacy.TextFromString("VS"), nil }
				p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
					events = append(events, "down")
					return legacy.TextFromString("DOWN"), nil
				}
				p.Clear = func() error { output = ""; events = append(events, "clear"); return nil }
				p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
					events = append(events, "convert")
					return legacy.TextFromString("CONVERTED:" + v.String()), nil
				}
				p.End = func() error { ended++; events = append(events, "end"); return nil }
				end, err := RenderWAPBookSearch(s, p)
				if err != nil || end != (mode == "web") || ended != boolToSearchInt(mode == "web") {
					t.Fatal("render result", end, ended, err)
				}
				post := "\u8d34\u5b50"
				if reference {
					post = "\u5e16\u5b50"
				}
				if events[0] != "top:"+post+"\u641c\u7d22" {
					t.Fatal("wrong original profile title", events)
				}
				for _, part := range []string{"http://local/bbs/book_list.aspx", "name=\"action\" value=\"search\"", "name=\"siteid\" value=\"1000\"", "name=\"classid\" value=\"876\"", "name=\"sid\" value=\"original-sid\"", "<option value=\"title\">" + post + "\u6807\u9898</option>", "<option value=\"author\">" + post + "\u4f5c\u8005</option>", "<option value=\"pub\">\u4f1a\u5458ID</option>", "<option value=\"days\">"} {
					if !strings.Contains(output, part) {
						t.Fatal("original form field missing", part, output)
					}
				}
				wantVS := mode == "wml" || !reference && mode == "html"
				if vsCalls != boolToSearchInt(wantVS) {
					t.Fatal("VS evaluated in wrong original branch", vsCalls)
				}
				if mode == "wml" {
					if !strings.Contains(output, "value=\"$(key)\"") || strings.Contains(output, "<form") {
						t.Fatal("WML form changed", output)
					}
				} else {
					if !strings.Contains(output, "name=\"key\" value=\"\"") || strings.Contains(output, "$(key)") {
						t.Fatal("HTML keyword no longer original empty field", output)
					}
					if reference != strings.Contains(output, "<div class=\"subtitle\">") || reference != strings.Contains(output, "class=\"btn\"") || reference != strings.Contains(output, "<div class=\"btBox\"><div class=\"bt2\">") {
						t.Fatal("HTML profile classes mixed", output)
					}
				}
				if reference && strings.Contains(output, "&amp;sid=original-sid") || !reference && !strings.Contains(output, "&amp;sid=original-sid") {
					t.Fatal("navigation SID profile changed", output)
				}
				if mode == "web" {
					if !reflect.DeepEqual(events[len(events)-4:], []string{"clear", "convert", "write", "end"}) || strings.Count(output, "<form") != 2 || !strings.HasPrefix(output, "CONVERTED:") || strings.Contains(output, "DOWN") {
						t.Fatal("Clear/convert/replace/End order changed", events, output)
					}
				} else if !strings.HasPrefix(output, "TOP") || !strings.HasSuffix(output, "DOWN") {
					t.Fatal("normal chrome missing", output)
				}
			})
		}
	}
}

func boolToSearchInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func TestWAPBookSearchRenderMissingDependency20261111(t *testing.T) {
	if _, err := RenderWAPBookSearch(auth.NewWAPBookSearchState(), WAPBookSearchRenderSteps{}); !errors.Is(err, auth.ErrWAPBookSearchPending) {
		t.Fatal("missing source dependency not Pending", err)
	}
}
