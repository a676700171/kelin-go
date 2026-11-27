package render

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopAddUserIncrementSteps(trace *[]string) LinkDesktopAddUserRenderSteps {
	add := func(stage string) {
		if trace != nil {
			*trace = append(*trace, stage)
		}
	}
	wrapper := func(name string) func(func() (legacy.Text, error)) (legacy.Text, error) {
		return func(children func() (legacy.Text, error)) (legacy.Text, error) {
			add(name + ":begin")
			body, err := children()
			if err != nil {
				return nil, err
			}
			add(name + ":end")
			out := append(legacy.TextFromString("<"+name+">"), body...)
			return append(out, legacy.TextFromString("</"+name+">")...), nil
		}
	}
	control := func(name string) func() (legacy.Text, error) {
		return func() (legacy.Text, error) { add(name); return legacy.TextFromString("[" + name + "]"), nil }
	}
	return LinkDesktopAddUserRenderSteps{
		Head: wrapper("head"), HtmlForm: wrapper("form"),
		Title: control("title"), URL: control("url"), Category: control("category"),
		Editor: control("editor"), Save: control("save"), Back: control("back"), LoadPageTime: control("timer"),
	}
}

func TestLinkDesktopAddUserTemplateIncrement(t *testing.T) {
	parts, err := loadLinkDesktopAddUserTemplate(linkDesktopAddUserASPX)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts.body.literals) != 8 || !bytes.HasPrefix(linkDesktopAddUserASPX, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("original UTF8-BOM/control count")
	}
	source := string(linkDesktopAddUserASPX[3:])
	if !strings.Contains(parts.headBody.String(), "document.getElementById(\"tb_source\").length > 4") || !strings.Contains(parts.headBody.String(), "document.getElementById(\"tb_sendmoney\").length > 4") {
		t.Fatal("must retain even inconsistent original client code")
	}
	if !strings.Contains(source, `OnClientClick="CheckSave()"`) || strings.Contains(source, `OnClientClick="return CheckSave()"`) {
		t.Fatal("must not silently correct CheckSave return behavior")
	}
	mutated := bytes.Replace(linkDesktopAddUserASPX, []byte("185px"), []byte("186px"), 1)
	if _, err := loadLinkDesktopAddUserTemplate(mutated); !errors.Is(err, ErrLinkDesktopAddUserTemplate) {
		t.Fatal("asset pin must reject silent markup changes", err)
	}
}

func TestLinkDesktopAddUserRenderOrderIncrement(t *testing.T) {
	var trace []string
	steps := desktopAddUserIncrementSteps(&trace)
	out, err := RenderLinkDesktopAddUser(LinkDesktopAddUserPage{}, steps)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"head:begin", "head:end", "form:begin", "title", "url", "category", "editor", "save", "back", "timer", "form:end"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatal(trace)
	}
	text := out.String()
	if strings.Contains(text, "<asp:") || strings.Contains(text, "<FTB:") || strings.Contains(text, "<%") || strings.Contains(text, "runat=\"server\"") {
		t.Fatal("unexpanded server marker")
	}
	for _, value := range []string{"[title]", "[url]", "[category]", "[editor]", "[save]", "[back]", "[timer]"} {
		if strings.Count(text, value) != 1 {
			t.Fatal(value)
		}
	}
	if strings.Contains(text, "__VIEWSTATE") || strings.Contains(text, "__EVENTVALIDATION") {
		t.Fatal("must not synthesize WebForms state")
	}
}

func TestLinkDesktopAddUserRawIncrement(t *testing.T) {
	steps := desktopAddUserIncrementSteps(nil)
	raw := legacy.Text{'<', '&', 0x00a1, 0xd800, 0xdfff}
	steps.Editor = func() (legacy.Text, error) { return raw, nil }
	steps.LoadPageTime = nil
	page := LinkDesktopAddUserPage{LoadPageTime: legacy.Text{'T', 0xd801}}
	out, err := RenderLinkDesktopAddUser(page, steps)
	if err != nil {
		t.Fatal(err)
	}
	if !desktopAddUserIncrementContains(out, raw) || !desktopAddUserIncrementContains(out, page.LoadPageTime) {
		t.Fatal("do not re-encode or normalize control output/inline expression")
	}
	if raw[0] != '<' || page.LoadPageTime[0] != 'T' {
		t.Fatal("must not mutate inputs")
	}
}

func desktopAddUserIncrementContains(haystack, needle legacy.Text) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if slices.Equal(haystack[i:i+len(needle)], needle) {
			return true
		}
	}
	return false
}

func TestLinkDesktopAddUserWrapperIncrement(t *testing.T) {
	for _, name := range []string{"head", "form"} {
		for _, kind := range []string{"nil", "skip", "repeat", "empty", "swallowed_child"} {
			if name == "head" && kind == "swallowed_child" {
				continue
			}
			t.Run(name+"_"+kind, func(t *testing.T) {
				steps := desktopAddUserIncrementSteps(nil)
				var bad func(func() (legacy.Text, error)) (legacy.Text, error)
				switch kind {
				case "skip":
					bad = func(func() (legacy.Text, error)) (legacy.Text, error) { return legacy.TextFromString("skip"), nil }
				case "repeat":
					bad = func(child func() (legacy.Text, error)) (legacy.Text, error) {
						_, _ = child()
						_, _ = child()
						return legacy.TextFromString("repeat"), nil
					}
				case "empty":
					bad = func(child func() (legacy.Text, error)) (legacy.Text, error) {
						_, _ = child()
						return legacy.Text{}, nil
					}
				case "swallowed_child":
					steps.Editor = nil
					bad = func(child func() (legacy.Text, error)) (legacy.Text, error) {
						_, _ = child()
						return legacy.TextFromString("swallowed"), nil
					}
				}
				if name == "head" {
					steps.Head = bad
				} else {
					steps.HtmlForm = bad
				}
				out, err := RenderLinkDesktopAddUser(LinkDesktopAddUserPage{}, steps)
				if out != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
					t.Fatal(out, err)
				}
			})
		}
	}
}

func TestLinkDesktopAddUserControlFailureIncrement(t *testing.T) {
	for _, name := range []string{"title", "url", "category", "editor", "save", "back", "timer"} {
		t.Run(name, func(t *testing.T) {
			var trace []string
			steps := desktopAddUserIncrementSteps(&trace)
			failure := errors.New("specific renderer failure")
			bad := func() (legacy.Text, error) { trace = append(trace, "failed:"+name); return nil, failure }
			switch name {
			case "title":
				steps.Title = bad
			case "url":
				steps.URL = bad
			case "category":
				steps.Category = bad
			case "editor":
				steps.Editor = bad
			case "save":
				steps.Save = bad
			case "back":
				steps.Back = bad
			case "timer":
				steps.LoadPageTime = bad
			}
			out, err := RenderLinkDesktopAddUser(LinkDesktopAddUserPage{}, steps)
			if out != nil || !errors.Is(err, failure) {
				t.Fatal(out, err)
			}
			if trace[len(trace)-1] != "failed:"+name {
				t.Fatal("must not render later controls or finalize form after failure", trace)
			}
		})
	}
}

func TestLinkDesktopAddUserParserIncrement(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"no_bom", func(b []byte) []byte { return b[3:] }},
		{"bad_utf8", func(b []byte) []byte { return append(b, 0xff) }},
		{"wrong_title", func(b []byte) []byte { return bytes.Replace(b, []byte(`ID="tb_title"`), []byte(`ID="tb_other"`), 1) }},
		{"duplicate_form", func(b []byte) []byte { return append(b, []byte(`</form>`)...) }},
		{"unknown_expression", func(b []byte) []byte { return bytes.Replace(b, []byte(`</body>`), []byte(`<%=other %></body>`), 1) }},
		{"extra_control", func(b []byte) []byte {
			return bytes.Replace(b, []byte(`</body>`), []byte(`<asp:Button ID="extra" /></body>`), 1)
		}},
		{"swapped_order", func(b []byte) []byte {
			first := `<asp:TextBox ID="tb_title" runat="server" Width="185px"></asp:TextBox>`
			second := `<asp:TextBox ID="tb_pub" runat="server" Width="294px"></asp:TextBox>`
			b = bytes.Replace(b, []byte(first), []byte("TEMP_SWAP"), 1)
			b = bytes.Replace(b, []byte(second), []byte(first), 1)
			return bytes.Replace(b, []byte("TEMP_SWAP"), []byte(second), 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := append([]byte{}, linkDesktopAddUserASPX...)
			if _, err := parseLinkDesktopAddUserTemplate(tc.mutate(copy)); !errors.Is(err, ErrLinkDesktopAddUserTemplate) {
				t.Fatal(err)
			}
		})
	}
}

func TestLinkDesktopFreeTextBoxDownlevelModeIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 3, 4, -1} {
		t.Run(strconv.Itoa(int(mode)), func(t *testing.T) {
			var trace []string
			p := LinkDesktopFreeTextBoxDownlevelSteps{
				Mode:          func() (int32, error) { trace = append(trace, "mode"); return mode, nil },
				ID:            func() (legacy.Text, error) { trace = append(trace, "id"); return legacy.TextFromString("FTB"), nil },
				ViewStateText: func() (legacy.Text, error) { trace = append(trace, "raw"); return legacy.TextFromString(`"&<a>!`), nil },
				Message: func() (legacy.Text, error) {
					trace = append(trace, "message")
					return legacy.TextFromString("MSG"), nil
				},
				IntProperty: func(name string) (int32, error) { trace = append(trace, name); return 0, nil },
				UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
					trace = append(trace, name)
					return LinkDesktopFreeTextBoxUnit{Type: 9, Value: 75}, nil
				},
			}
			got, err := RenderLinkDesktopFreeTextBoxDownlevel(p)
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			wantTrace := []string{"mode"}
			switch mode {
			case 1:
				want = `"&<a>!<input type="hidden" name="FTB" id="FTB" value="&quot;&<a>!">`
				wantTrace = append(wantTrace, "raw", "id", "id", "raw")
			case 2:
				want = `MSG<input type="hidden" name="FTB" id="FTB" value="&quot;&<a>!">`
				wantTrace = append(wantTrace, "message", "id", "id", "raw")
			case 3:
				want = `<textarea id="FTB" name="FTB" COLS=40 ROWS=7>"&<a>!</TEXTAREA>`
				wantTrace = append(wantTrace, "id", "id", "DownlevelColumns", "Width", "DownlevelRows", "Height", "raw")
			}
			if !slices.Equal(got, legacy.TextFromString(want)) || !reflect.DeepEqual(trace, wantTrace) {
				t.Fatal(got.String(), trace)
			}
		})
	}
}

func TestLinkDesktopFreeTextBoxDownlevelDimensionsIncrement(t *testing.T) {
	for _, pixel := range []bool{false, true} {
		t.Run(strconv.FormatBool(pixel), func(t *testing.T) {
			var trace []string
			p := LinkDesktopFreeTextBoxDownlevelSteps{
				Mode:          func() (int32, error) { return 3, nil },
				ID:            func() (legacy.Text, error) { return legacy.TextFromString("FTB"), nil },
				ViewStateText: func() (legacy.Text, error) { return legacy.Text{0xd800, 0x00a1}, nil },
				IntProperty: func(name string) (int32, error) {
					trace = append(trace, name)
					if pixel {
						return 0, nil
					}
					return 17, nil
				},
				UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
					trace = append(trace, name)
					if name == "Width" {
						return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 159}, nil
					}
					return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 141}, nil
				},
				DoubleToString: func(value float64) (legacy.Text, error) {
					trace = append(trace, "double")
					return legacy.TextFromString(strconv.FormatFloat(value, 'f', -1, 64)), nil
				},
				Int32Parse: func(value legacy.Text) (int32, error) {
					trace = append(trace, "parse")
					n, err := strconv.ParseInt(value.String(), 10, 32)
					return int32(n), err
				},
				Int32ToString: func(value int32) (legacy.Text, error) {
					trace = append(trace, "int")
					return legacy.TextFromString(strconv.FormatInt(int64(value), 10)), nil
				},
			}
			got, err := RenderLinkDesktopFreeTextBoxDownlevel(p)
			if err != nil {
				t.Fatal(err)
			}
			prefix := `<textarea id="FTB" name="FTB" COLS=17 ROWS=17>`
			wantTrace := []string{"DownlevelColumns", "DownlevelColumns", "int", "DownlevelRows", "DownlevelRows", "int"}
			if pixel {
				prefix = `<textarea id="FTB" name="FTB" COLS=15 ROWS=7>`
				wantTrace = []string{"DownlevelColumns", "Width", "Width", "double", "parse", "int", "DownlevelRows", "Height", "Height", "double", "parse", "int"}
			}
			want := append(legacy.TextFromString(prefix), 0xd800, 0x00a1)
			want = append(want, legacy.TextFromString("</TEXTAREA>")...)
			if !slices.Equal(got, want) || !reflect.DeepEqual(trace, wantTrace) {
				t.Fatal(got, trace)
			}
		})
	}
	failed := errors.New("original System.FormatException at pixel Double.ToString -> Int32.Parse")
	var trace []string
	_, err := RenderLinkDesktopFreeTextBoxDownlevel(LinkDesktopFreeTextBoxDownlevelSteps{
		Mode: func() (int32, error) { return 3, nil }, ID: func() (legacy.Text, error) { return legacy.Text{}, nil },
		IntProperty: func(name string) (int32, error) { trace = append(trace, name); return 0, nil },
		UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
			trace = append(trace, name)
			return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 12.5}, nil
		},
		DoubleToString: func(float64) (legacy.Text, error) {
			trace = append(trace, "double")
			return legacy.TextFromString("12,5"), nil
		},
		Int32Parse: func(legacy.Text) (int32, error) { trace = append(trace, "parse"); return 0, failed },
	})
	if !errors.Is(err, failed) || !reflect.DeepEqual(trace, []string{"DownlevelColumns", "Width", "Width", "double", "parse"}) {
		t.Fatal(err, trace)
	}
}
