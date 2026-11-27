package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPSigninPageShell(t *testing.T) {
	x := legacy.TextFromString
	for _, item := range []struct {
		name, version, mod, level string
		title                     string
		manager                   bool
	}{
		{"raw-new-manager00", "1", "New", "00", "\u6700\u65b0\u7b7e\u5230", true},
		{"raw-feng-ordinary", "1", "FengYun", "02", "\u7b7e\u5230\u98ce\u4e91\u699c", false},
		{"modern-new-manager01", "11", "New", "01", "\u6700\u65b0\u7b7e\u5230", true},
		{"modern-feng-ordinary", "2", "FengYun", "02", "\u7b7e\u5230\u98ce\u4e91\u699c", false},
	} {
		t.Run(item.name, func(t *testing.T) {
			var writes, events []string
			w1, w2 := &auth.WAPWMLContext{}, &auth.WAPWMLContext{}
			wmlCalls := 0
			p := WAPSigninPageShellSteps{
				Version: func() (legacy.Text, error) { events = append(events, "version"); return x(item.version), nil },
				Response: func() (func(legacy.Text) error, error) {
					events = append(events, "response")
					return func(v legacy.Text) error {
						writes = append(writes, v.String())
						events = append(events, "write")
						return nil
					}, nil
				},
				ManagerLevel: func() (legacy.Text, error) { events = append(events, "manager"); return x(item.level), nil },
				StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
					events = append(events, "concat")
					var result legacy.Text
					for _, part := range parts {
						result = append(result, part...)
					}
					return result, nil
				},
				WML: func() (*auth.WAPWMLContext, error) {
					wmlCalls++
					events = append(events, "wml")
					if wmlCalls == 1 {
						return w1, nil
					}
					return w2, nil
				},
				GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
					if w != w1 {
						t.Fatal("GetVS did not read fresh WML")
					}
					events = append(events, "vs")
					return x("vs-body"), nil
				},
				Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
					if w != w2 {
						t.Fatal("Down reused GetVS WML")
					}
					events = append(events, "down")
					return x("down-body"), nil
				},
			}
			prefix := &auth.WAPSigninPrefixState{SiteID: x("1000"), SID: x("s&raw"), Action: x("Page"), Mod: x(item.mod)}
			if err := RenderWAPSigninPageShell(prefix, &auth.WAPSigninRenderState{Rows: x("rows<raw>"), Pager: x("pager&raw")}, p); err != nil {
				t.Fatal(err)
			}
			title := item.title + ".[<a href=\"Signin.aspx?Action=index&amp;siteid=1000&amp;sid=s&raw\">\u8fd4\u56de\u4e0a\u7ea7</a>]"
			var expected, order []string
			if item.version == "1" {
				expected = []string{title + "<br />----------<br />", "rows<raw>", "pager&raw"}
				order = []string{"version", "response", "concat", "write", "response", "write", "response", "write"}
			} else {
				expected = []string{"<div class=\"title\">" + title + "</div>", "<div class=\"content\">rows<raw></div>", "<div class=\"content\">pager&raw</div>"}
				order = []string{"version", "response", "concat", "write", "response", "concat", "write", "response", "concat", "write"}
			}
			order = append(order, "manager")
			if item.level != "00" {
				order = append(order, "manager")
			}
			if item.manager {
				link := "\u3010<a href=\"Signin.aspx?Action=Admin&amp;Mod=index&amp;siteid=1000&amp;sid=s&raw\">\u7b7e\u5230\u540e\u53f0\u7ba1\u7406</a>\u3011"
				if item.version == "1" {
					expected = append(expected, "<br />"+link)
				} else {
					expected = append(expected, "<div class=\"content\">"+link+"</div>")
				}
				order = append(order, "response", "concat", "write")
			}
			if item.version != "1" {
				expected = append(expected, "<div class=\"mylink\">")
				order = append(order, "response", "write")
			}
			expected = append(expected, "vs-body")
			order = append(order, "response", "wml", "vs", "write")
			if item.version != "1" {
				expected = append(expected, "</div>")
				order = append(order, "response", "write")
			}
			expected = append(expected, "down-body")
			order = append(order, "response", "wml", "down", "write")
			if !reflect.DeepEqual(writes, expected) || !reflect.DeepEqual(events, order) || wmlCalls != 2 {
				t.Fatal("original separate writes/receiver/getter order changed", writes, events)
			}
		})
	}
	t.Run("late-vs-failure-preserves-prefix", func(t *testing.T) {
		stop := errors.New("vs-failure")
		var output strings.Builder
		down := false
		p := WAPSigninPageShellSteps{
			Version: func() (legacy.Text, error) { return x("2"), nil },
			Response: func() (func(legacy.Text) error, error) {
				return func(v legacy.Text) error { output.WriteString(v.String()); return nil }, nil
			},
			StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
				var out legacy.Text
				for _, part := range parts {
					out = append(out, part...)
				}
				return out, nil
			},
			ManagerLevel: func() (legacy.Text, error) { return x("02"), nil },
			WML:          func() (*auth.WAPWMLContext, error) { return &auth.WAPWMLContext{}, nil },
			GetVS:        func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, stop },
			Down:         func(*auth.WAPWMLContext) (legacy.Text, error) { down = true; return x("down"), nil },
		}
		err := RenderWAPSigninPageShell(&auth.WAPSigninPrefixState{Action: x("Page"), Mod: x("New")}, &auth.WAPSigninRenderState{Rows: x("row")}, p)
		if err != stop || down || !strings.HasSuffix(output.String(), "<div class=\"mylink\">") || !strings.Contains(output.String(), "row</div>") {
			t.Fatal("late error rolled back output or continued footer", err, output.String())
		}
	})
	t.Run("response-before-title-concat", func(t *testing.T) {
		stop := errors.New("title-concat")
		var events []string
		p := WAPSigninPageShellSteps{
			Version: func() (legacy.Text, error) { return x("1"), nil },
			Response: func() (func(legacy.Text) error, error) {
				events = append(events, "response")
				return func(legacy.Text) error { t.Fatal("failed argument written"); return nil }, nil
			},
			StringConcat: func([]legacy.Text) (legacy.Text, error) { events = append(events, "concat"); return nil, stop },
		}
		err := RenderWAPSigninPageShell(&auth.WAPSigninPrefixState{Action: x("Page"), Mod: x("FengYun")}, &auth.WAPSigninRenderState{}, p)
		if err != stop || !reflect.DeepEqual(events, []string{"response", "concat"}) {
			t.Fatal("receiver/argument evaluation changed", err, events)
		}
		events = nil
		p.Response = func() (func(legacy.Text) error, error) {
			events = append(events, "response")
			return nil, nil
		}
		err = RenderWAPSigninPageShell(&auth.WAPSigninPrefixState{Action: x("Page"), Mod: x("FengYun")}, &auth.WAPSigninRenderState{}, p)
		if err != stop || !reflect.DeepEqual(events, []string{"response", "concat"}) {
			t.Fatal("null receiver suppressed argument failure", err, events)
		}
		p.StringConcat = func([]legacy.Text) (legacy.Text, error) {
			events = append(events, "concat-ok")
			return x("title"), nil
		}
		events = nil
		err = RenderWAPSigninPageShell(&auth.WAPSigninPrefixState{Action: x("Page"), Mod: x("FengYun")}, &auth.WAPSigninRenderState{}, p)
		if err != legacy.ErrCLRNullString || !reflect.DeepEqual(events, []string{"response", "concat-ok"}) {
			t.Fatal("null receiver invocation timing changed", err, events)
		}
	})
}
