package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopFTBBasicIncrementSteps(trace *[]string, path *legacy.Text, modes []int32) LinkDesktopFreeTextBoxBasicSteps {
	modeAt := 0
	add := func(value string) {
		if trace != nil {
			*trace = append(*trace, value)
		}
	}
	return LinkDesktopFreeTextBoxBasicSteps{
		TextProperty: func(name string) (legacy.Text, error) {
			add(name)
			switch name {
			case "ButtonPath":
				return *path, nil
			case "ID":
				return legacy.TextFromString("FreeTextBox1"), nil
			case "FormClientID":
				return legacy.TextFromString("form1"), nil
			case "BackColorHtml":
				return legacy.TextFromString("#D4D0C8"), nil
			case "Text":
				return legacy.Text{'<', '&', 161, 0xd800}, nil
			case "ButtonFileExtention":
				return legacy.TextFromString("gif"), nil
			default:
				return nil, errors.New("unknown original text getter " + name)
			}
		},
		SetButtonPath: func(value legacy.Text) error { add("set-path"); *path = append(legacy.Text{}, value...); return nil },
		StartMode: func() (int32, error) {
			add("mode")
			if modeAt >= len(modes) {
				return 0, errors.New("extra StartMode read")
			}
			value := modes[modeAt]
			modeAt++
			return value, nil
		},
		UnitProperty: func(name string) (LinkDesktopFreeTextBoxUnit, error) {
			add(name)
			if name == "Width" {
				return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 610}, nil
			}
			return LinkDesktopFreeTextBoxUnit{Type: 1, Value: 300}, nil
		},
		UnitToString: func(unit LinkDesktopFreeTextBoxUnit) (legacy.Text, error) {
			add("unit-string")
			return legacy.TextFromString(strconv.FormatFloat(unit.Value, 'f', -1, 64) + "px"), nil
		},
		DoubleToString: func(value float64) (legacy.Text, error) {
			add("double-string")
			return legacy.TextFromString(strconv.FormatFloat(value, 'f', -1, 64)), nil
		},
	}
}

func TestLinkDesktopFreeTextBoxBasicRenderIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2} {
		t.Run(strconv.Itoa(int(mode)), func(t *testing.T) {
			path := legacy.TextFromString("../images/ftb/office2003/")
			got, err := RenderLinkDesktopFreeTextBoxBasic(desktopFTBBasicIncrementSteps(nil, &path, []int32{mode, mode}))
			if err != nil {
				t.Fatal(err)
			}
			text := got.String()
			if !strings.HasPrefix(text, `<TABLE STYLE="background-color:#D4D0C8;width:610px;height:300px;" BORDER=0 cellpadding=2 cellspacing=0>`) {
				t.Fatal("original header")
			}
			designDisplay, htmlDisplay, htmlMode := "none", "block", "true"
			if mode == 1 {
				designDisplay, htmlDisplay, htmlMode = "block", "none", "false"
			}
			for _, marker := range []string{
				`_DesignModeDiv" style="display:` + designDisplay + `;width:604;height:284;`,
				`_HtmlModeDiv" style="display:` + htmlDisplay + `;width:604;height:284;`,
				`FreeTextBox1_HtmlMode = ` + htmlMode + `;`,
				`FTB_CopyHtmlToDesign('FTB_FreeTextBox1_DesignModeDiv','FTB_FreeTextBox1_HtmlModeDiv',document.form1.FreeTextBox1,FreeTextBox1_HtmlMode);`,
				`<img src="../images/ftb/office2003/mode.design.gif"`,
				`<img src="../images/ftb/office2003/mode.html.gif"`,
			} {
				if !strings.Contains(text, marker) {
					t.Fatal(marker)
				}
			}
			if !desktopAddUserIncrementContains(got, legacy.Text{'<', '&', 161, 0xd800}) {
				t.Fatal("processed getter UTF16 must be inserted without another encoding")
			}
			if strings.Contains(text, "FTB_CopyHtmlToHidden") || strings.Contains(text, "__VIEWSTATE") {
				t.Fatal("do not add MSHTML sync/Page state to basic")
			}
		})
	}
}

func TestLinkDesktopFreeTextBoxBasicGettersIncrement(t *testing.T) {
	path := legacy.Text{}
	var trace []string
	got, err := RenderLinkDesktopFreeTextBoxBasic(desktopFTBBasicIncrementSteps(&trace, &path, []int32{1, 0}))
	if err != nil {
		t.Fatal(err)
	}
	if path.String() != "/images/ftb/officeXP/" || trace[0] != "ButtonPath" || trace[1] != "set-path" {
		t.Fatal(path, trace)
	}
	if !strings.Contains(got.String(), `_DesignModeDiv" style="display:block;`) || !strings.Contains(got.String(), "FreeTextBox1_HtmlMode = true;") {
		t.Fatal("StartMode must be read separately in both original branches")
	}
	counts := map[string]int{}
	for _, stage := range trace {
		counts[stage]++
	}
	if counts["mode"] != 2 || counts["Width"] != 4 || counts["Height"] != 4 || counts["unit-string"] != 2 || counts["double-string"] != 6 || counts["ID"] != 22 || counts["FormClientID"] != 3 || counts["Text"] != 1 || counts["ButtonPath"] != 3 || counts["ButtonFileExtention"] != 2 {
		t.Fatal(counts)
	}
	path = nil
	trace = nil
	_, err = RenderLinkDesktopFreeTextBoxBasic(desktopFTBBasicIncrementSteps(&trace, &path, []int32{0, 0}))
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range trace {
		if stage == "set-path" {
			t.Fatal("CLR null != empty, don't replace a null getter result with default path")
		}
	}
}

func TestLinkDesktopFreeTextBoxBasicFailureIncrement(t *testing.T) {
	path := legacy.TextFromString("../images/ftb/office2003/")
	var trace []string
	p := desktopFTBBasicIncrementSteps(&trace, &path, []int32{1, 1})
	get := p.TextProperty
	failure := errors.New("native get_Text outer control failure")
	p.TextProperty = func(name string) (legacy.Text, error) {
		if name == "Text" {
			trace = append(trace, "failed-text")
			return nil, failure
		}
		return get(name)
	}
	got, err := RenderLinkDesktopFreeTextBoxBasic(p)
	if got != nil || !errors.Is(err, failure) || trace[len(trace)-1] != "failed-text" {
		t.Fatal(got, err, trace)
	}
	if _, err := RenderLinkDesktopFreeTextBoxBasic(LinkDesktopFreeTextBoxBasicSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxBasicTableSourceIncrement(t *testing.T) {
	counts := []int{len(linkDesktopFreeTextBoxBasicHeader), len(linkDesktopFreeTextBoxBasicDesign), len(linkDesktopFreeTextBoxBasicHTML), len(linkDesktopFreeTextBoxBasicTextarea), len(linkDesktopFreeTextBoxBasicFooter)}
	if !reflect.DeepEqual(counts, []int{7, 13, 13, 11, 47}) {
		t.Fatal(counts)
	}
	for i, a := range linkDesktopFreeTextBoxBasicDesign {
		b := linkDesktopFreeTextBoxBasicHTML[i]
		if a.field != b.field || a.unit != b.unit || a.subtract != b.subtract || a.formatUnit != b.formatUnit {
			t.Fatal("branch getter sequences differ", i)
		}
	}
}

func TestLinkDesktopFreeTextBoxBasicScriptIncrement(t *testing.T) {
	for _, tc := range []struct {
		name       string
		capable    bool
		mode       int32
		registered bool
		want       []string
	}{
		{"not_capable", false, 0, false, []string{"capable"}},
		{"downlevel", true, 3, false, []string{"capable", "mode"}},
		{"already_registered", true, 0, true, []string{"capable", "mode", "set0", "registered"}},
		{"first_register", true, 0, false, []string{"capable", "mode", "set0", "registered", "resource", "register"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var trace []string
			err := RegisterLinkDesktopFreeTextBoxBasicClientScript(LinkDesktopFreeTextBoxBasicScriptSteps{
				IsBasicEditorCapable: func() (bool, error) { trace = append(trace, "capable"); return tc.capable, nil },
				DownlevelMode:        func() (int32, error) { trace = append(trace, "mode"); return tc.mode, nil },
				SetStartMode:         func(value int32) error { trace = append(trace, "set"+strconv.Itoa(int(value))); return nil },
				IsRegistered: func(key legacy.Text) (bool, error) {
					trace = append(trace, "registered")
					if key.String() != "FreeTextBoxBasicEditorBase" {
						t.Fatal(key)
					}
					return tc.registered, nil
				},
				GetResourceString: func(key legacy.Text) (legacy.Text, error) {
					trace = append(trace, "resource")
					text, ok := LinkDesktopFreeTextBoxNeutralResource(key.String())
					if !ok {
						t.Fatal(key)
					}
					return text, nil
				},
				RegisterBlock: func(key, script legacy.Text) error {
					trace = append(trace, "register")
					if len(script) != 931 {
						t.Fatal("original resource length", len(script))
					}
					return nil
				},
			})
			if err != nil || !reflect.DeepEqual(trace, tc.want) {
				t.Fatal(err, trace)
			}
		})
	}
}

func TestLinkDesktopFreeTextBoxResourceSourceIncrement(t *testing.T) {
	for _, tc := range []struct {
		key  string
		size int
	}{{"FreeTextBoxMshtmlBaseScript", 5231}, {"FreeTextBoxMshtmlStyles", 206}, {"FreeTextBoxBasicEditorBase", 931}} {
		t.Run(tc.key, func(t *testing.T) {
			value, ok := LinkDesktopFreeTextBoxNeutralResource(tc.key)
			if !ok || len(value) != tc.size {
				t.Fatal(ok, len(value))
			}
		})
	}
	mshtml, _ := LinkDesktopFreeTextBoxNeutralResource("FreeTextBoxMshtmlBaseScript")
	if strings.Count(mshtml.String(), "function FTB_CharBefore(") != 2 || !strings.Contains(mshtml.String(), "hiddenHtml.value == '<P>&nbsp;</P>'") {
		t.Fatal("do not deduplicate or correct original JS")
	}
	basic, _ := LinkDesktopFreeTextBoxNeutralResource("FreeTextBoxBasicEditorBase")
	if strings.Contains(basic.String(), "FTB_CopyHtmlToHidden") || strings.Contains(basic.String(), "<P>&nbsp;</P>") {
		t.Fatal("basic is not MSHTML sync")
	}
	if value, ok := LinkDesktopFreeTextBoxNeutralResource("missing"); ok || value != nil {
		t.Fatal(value, ok)
	}
	info := LinkDesktopFreeTextBoxInfoScriptBlock(legacy.TextFromString("1.6.3.26073"))
	if !strings.Contains(info.String(), "FreeTextBox 1.6.3.26073\r\n * by John Dyer") {
		t.Fatal(info.String())
	}
}
