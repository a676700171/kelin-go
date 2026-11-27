package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopFTBIncrementEqual(t *testing.T, got, want legacy.Text) {
	t.Helper()
	if (got == nil) != (want == nil) || !slices.Equal(got, want) {
		t.Fatalf("UTF-16 differs: got %04X want %04X", got, want)
	}
}

func TestLinkDesktopFreeTextBoxTextStateIncrement(t *testing.T) {
	c := NewLinkDesktopFreeTextBoxControl(legacy.TextFromString("FreeTextBox1"))
	if !c.RemoveServerNameFromUrls || !c.RemoveScriptNameFromBookmarks || !c.ConvertHtmlSymbolsToHtmlCodes {
		t.Fatal("original flags must default true")
	}
	state, err := c.TextState()
	if err != nil || state.Assigned || state.Value != nil {
		t.Fatalf("initial state: %+v %v", state, err)
	}
	for _, tc := range []struct {
		name  string
		value legacy.Text
	}{
		{"null", nil}, {"empty", legacy.Text{}}, {"utf16", legacy.Text{'A', 0xd800, 0xdc00, 0xdfff}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := cloneLinkDesktopAddUserSaveText(tc.value)
			if err := c.SetText(input); err != nil {
				t.Fatal(err)
			}
			if len(input) > 0 {
				input[0] = '!'
			}
			state, err := c.TextState()
			if err != nil || !state.Assigned {
				t.Fatal(state, err)
			}
			desktopFTBIncrementEqual(t, state.Value, tc.value)
			copy := NewLinkDesktopFreeTextBoxControl(nil)
			if err := copy.RestoreTextState(state); err != nil {
				t.Fatal(err)
			}
			if len(state.Value) > 0 {
				state.Value[0] = '?'
			}
			got, err := copy.ViewStateText()
			if err != nil {
				t.Fatal(err)
			}
			want := tc.value
			if want == nil {
				want = legacy.Text{}
			}
			desktopFTBIncrementEqual(t, got, want)
		})
	}
	if err := c.RestoreTextState(LinkDesktopFreeTextBoxTextState{Value: legacy.TextFromString("ignored")}); err != nil {
		t.Fatal(err)
	}
	got, err := c.ViewStateText()
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, legacy.Text{})
}

func TestLinkDesktopFreeTextBoxPostDataIncrement(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		before, posted, want legacy.Text
		changed              bool
	}{
		{"same", legacy.TextFromString("A"), legacy.TextFromString("A"), legacy.TextFromString("A"), false},
		{"empty_present", nil, legacy.Text{}, legacy.Text{}, false},
		{"empty_missing", nil, nil, legacy.Text{}, true},
		{"missing_clears", legacy.TextFromString("A"), nil, legacy.Text{}, true},
		{"raw_not_processed", legacy.Text{161}, legacy.TextFromString("&#161;"), legacy.TextFromString("&#161;"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := NewLinkDesktopFreeTextBoxControl(legacy.TextFromString("FreeTextBox1"))
			if err := c.SetText(tc.before); err != nil {
				t.Fatal(err)
			}
			changed, err := c.LoadPostData(legacy.TextFromString("different$uniqueid"), func(key legacy.Text) (legacy.Text, error) {
				desktopFTBIncrementEqual(t, key, legacy.TextFromString("FreeTextBox1"))
				return tc.posted, nil
			})
			if err != nil || changed != tc.changed {
				t.Fatal(changed, err)
			}
			if err := c.RaisePostDataChangedEvent(); err != nil {
				t.Fatal(err)
			}
			got, err := c.ViewStateText()
			if err != nil {
				t.Fatal(err)
			}
			desktopFTBIncrementEqual(t, got, tc.want)
		})
	}
}

func TestLinkDesktopFreeTextBoxSymbolsIncrement(t *testing.T) {
	units := linkDesktopFreeTextBoxSymbolUnits()
	if len(units) != 121 || units[94] != 8226 || units[97] != 216 || units[98] != 732 || units[106] != 732 {
		t.Fatal("original mapping order/duplicates differ")
	}
	for i, unit := range units {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			got, err := LinkDesktopFreeTextBoxHtmlSymbolsToHtmlCodes(legacy.Text{unit})
			if err != nil {
				t.Fatal(err)
			}
			desktopFTBIncrementEqual(t, got, legacy.TextFromString("&#"+strconv.Itoa(int(unit))+";"))
		})
	}
	unchanged := legacy.Text{0x00a0, 0x00ad, '&', '<', '>', '"', '\'', 0x4e2d, 0xd800, 0xdc00, 0xdfff}
	got, err := LinkDesktopFreeTextBoxHtmlSymbolsToHtmlCodes(unchanged)
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, unchanged)
	if _, err := LinkDesktopFreeTextBoxHtmlSymbolsToHtmlCodes(nil); !linkDesktopFreeTextBoxCaught(err) {
		t.Fatal("null input must be original failure", err)
	}
}

func TestLinkDesktopFreeTextBoxBookmarkIncrement(t *testing.T) {
	traces := []string{}
	processor := NewLinkDesktopFreeTextBoxPostProcessor(LinkDesktopFreeTextBoxPostProcessorSteps{TraceWrite: func(category, message legacy.Text) error {
		traces = append(traces, category.String()+":"+message.String())
		return nil
	}})
	input := legacy.TextFromString(`<a href="http://host/link/addUser.aspx?x=1&y=2#A"><a href=http://host/link/addUser.aspx?x=1&y=2#B><a HREF="http://host/link/addUser.aspx?x=1&y=2#C"><a href="https://host/link/addUser.aspx?x=1&y=2#D">`)
	got, err := processor.RemoveBookmarks(input, legacy.TextFromString("host"), legacy.TextFromString("/link/addUser.aspx"), legacy.TextFromString("x=1&y=2"))
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, legacy.TextFromString(`<a href="#A"><a href=#B><a HREF="http://host/link/addUser.aspx?x=1&y=2#C"><a href="https://host/link/addUser.aspx?x=1&y=2#D">`))
	if !reflect.DeepEqual(traces, []string{"Bookmark:host/link/addUser.aspx?x=1&y=2"}) {
		t.Fatal(traces)
	}
}

func TestLinkDesktopFreeTextBoxRegexBoundaryIncrement(t *testing.T) {
	var calls []string
	processor := NewLinkDesktopFreeTextBoxPostProcessor(LinkDesktopFreeTextBoxPostProcessorSteps{
		TraceWrite: func(category, message legacy.Text) error {
			calls = append(calls, category.String()+":"+message.String())
			return nil
		},
		RegexReplace: func(input, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
			if options != 1 {
				t.Fatal(options)
			}
			calls = append(calls, pattern.String()+" -> "+replacement.String())
			return input, nil
		},
	})
	_, err := processor.RemoveServer(legacy.TextFromString("input"), legacy.TextFromString("a.b["))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ServerName:a.b[", "HREF=http://a.b[ -> HREF=", "HREF=\"http://a.b[ -> HREF=\"", "src=http://a.b[ -> src=", "src=\"http://a.b[ -> src=\""}
	if !reflect.DeepEqual(calls, want) {
		t.Fatal(calls)
	}
}

func TestLinkDesktopFreeTextBoxGetterOrderIncrement(t *testing.T) {
	c := NewLinkDesktopFreeTextBoxControl(legacy.TextFromString("FreeTextBox1"))
	if err := c.SetText(legacy.TextFromString("R")); err != nil {
		t.Fatal(err)
	}
	var calls []string
	p := LinkDesktopFreeTextBoxGetTextSteps{
		ServerVariable:      func(key legacy.Text) (legacy.Text, error) { calls = append(calls, key.String()); return key, nil },
		QueryStringToString: func() (legacy.Text, error) { calls = append(calls, "query"); return legacy.TextFromString("a&b"), nil },
		NewPostProcessor: func() (*LinkDesktopFreeTextBoxPostProcessor, error) {
			calls = append(calls, "new")
			return &LinkDesktopFreeTextBoxPostProcessor{
				RemoveBookmarks: func(value, host, script, query legacy.Text) (legacy.Text, error) {
					calls = append(calls, "bookmark:"+query.String())
					return append(value, 'B'), nil
				},
				RemoveServer: func(value, host legacy.Text) (legacy.Text, error) {
					calls = append(calls, "server")
					return append(value, 'S'), nil
				},
				ConvertSymbols: func(value legacy.Text) (legacy.Text, error) {
					calls = append(calls, "symbols")
					return append(value, 'C'), nil
				},
			}, nil
		},
	}
	got, err := c.GetText(p)
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, legacy.TextFromString("RBBSC"))
	want := []string{"new", "HTTP_HOST", "SCRIPT_NAME", "query", "bookmark:a&b", "bookmark:a&amp;b", "HTTP_HOST", "server", "symbols"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatal(calls)
	}
	raw, _ := c.ViewStateText()
	desktopFTBIncrementEqual(t, raw, legacy.TextFromString("R"))
	c.RemoveScriptNameFromBookmarks = false
	c.RemoveServerNameFromUrls = false
	c.ConvertHtmlSymbolsToHtmlCodes = false
	got, err = c.GetText(LinkDesktopFreeTextBoxGetTextSteps{})
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, legacy.TextFromString("R"))
}

func TestLinkDesktopFreeTextBoxGetterCatchIncrement(t *testing.T) {
	for _, stage := range []string{"new", "first", "second", "server", "symbols"} {
		t.Run(stage, func(t *testing.T) {
			c := NewLinkDesktopFreeTextBoxControl(legacy.TextFromString("FreeTextBox1"))
			if err := c.SetText(legacy.TextFromString("R")); err != nil {
				t.Fatal(err)
			}
			failure := linkDesktopAddUserSaveNull(stage)
			bookCalls := 0
			p := LinkDesktopFreeTextBoxGetTextSteps{
				ServerVariable:      func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
				QueryStringToString: func() (legacy.Text, error) { return legacy.TextFromString("a&b"), nil },
				NewPostProcessor: func() (*LinkDesktopFreeTextBoxPostProcessor, error) {
					if stage == "new" {
						return nil, failure
					}
					return &LinkDesktopFreeTextBoxPostProcessor{
						RemoveBookmarks: func(value, host, script, query legacy.Text) (legacy.Text, error) {
							bookCalls++
							if (stage == "first" && bookCalls == 1) || (stage == "second" && bookCalls == 2) {
								return append(value, '!'), failure
							}
							return append(value, 'B'), nil
						},
						RemoveServer: func(value, host legacy.Text) (legacy.Text, error) {
							if stage == "server" {
								return append(value, '!'), failure
							}
							return append(value, 'S'), nil
						},
						ConvertSymbols: func(value legacy.Text) (legacy.Text, error) {
							if stage == "symbols" {
								return append(value, '!'), failure
							}
							return append(value, 'C'), nil
						},
					}, nil
				},
			}
			got, err := c.GetText(p)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"new": "R", "first": "R", "second": "RB", "server": "RBB", "symbols": "RBBS"}[stage]
			desktopFTBIncrementEqual(t, got, legacy.TextFromString(want))
		})
	}
	for _, failure := range []error{linkDesktopFreeTextBoxPending("missing"), errors.New("tool failure")} {
		c := NewLinkDesktopFreeTextBoxControl(nil)
		_, err := c.GetText(LinkDesktopFreeTextBoxGetTextSteps{NewPostProcessor: func() (*LinkDesktopFreeTextBoxPostProcessor, error) { return nil, failure }})
		if !errors.Is(err, failure) {
			t.Fatal("must not disguise incomplete adapter as native catch", err)
		}
	}
}

func TestLinkDesktopFreeTextBoxProcessorPartialIncrement(t *testing.T) {
	c := NewLinkDesktopFreeTextBoxControl(legacy.TextFromString("FreeTextBox1"))
	c.RemoveScriptNameFromBookmarks = false
	if err := c.SetText(legacy.TextFromString("R")); err != nil {
		t.Fatal(err)
	}
	var calls []string
	regexCalls := 0
	got, err := c.GetText(LinkDesktopFreeTextBoxGetTextSteps{
		ServerVariable: func(key legacy.Text) (legacy.Text, error) {
			calls = append(calls, key.String())
			return legacy.TextFromString("host"), nil
		},
		DefaultProcessor: LinkDesktopFreeTextBoxPostProcessorSteps{
			TraceWrite: func(category, message legacy.Text) error { calls = append(calls, category.String()); return nil },
			RegexReplace: func(input, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
				regexCalls++
				calls = append(calls, "regex:"+strconv.Itoa(regexCalls))
				if regexCalls == 2 {
					return nil, linkDesktopAddUserSaveNull("second Regex.Replace")
				}
				return append(input, '!'), nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	desktopFTBIncrementEqual(t, got, legacy.TextFromString("R"))
	if !reflect.DeepEqual(calls, []string{"HTTP_HOST", "ServerName", "regex:1", "regex:2"}) {
		t.Fatal(calls)
	}
}
