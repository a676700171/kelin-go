package render

import (
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func renderStyleList01Fixture(t *testing.T, version string, flags ...int64) string {
	t.Helper()
	s, err := auth.NewWAPStyleList01State(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Ver, s.Lang = legacy.TextFromString(version), legacy.TextFromString("0")
	s.SiteID, s.ClassID, s.SID = legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("private-test-session")
	s.HTTPStart = legacy.TextFromString("https://example.invalid/")
	for i, flag := range flags {
		s.Styles = append(s.Styles, &auth.WAP2StyleModel{ID: int64(266 + i), StyleType: flag, StyleName: legacy.TextFromString("skin<&\"")})
	}
	var out strings.Builder
	p := WAPMobileAdminRenderSteps{WAPBookLockRenderSteps: WAPBookLockRenderSteps{
		Top:   func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("TOP"), nil },
		Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.TextFromString("DOWN"), nil },
		Write: func(value legacy.Text) error { out.WriteString(value.String()); return nil },
	}, VS: func(*auth.WAPWMLContext) (legacy.Text, error) { return legacy.Text{}, nil }}
	if _, err := RenderWAPStyleList01(s, p); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestWAPCSSDefaultNewOnlyDefaultChecked(t *testing.T) {
	out := renderStyleList01Fixture(t, "2", 0, 0)
	if strings.Count(out, `checked="checked"`) != 1 || !strings.Contains(out, `value="0" checked="checked"`) ||
		!strings.Contains(out, `method="post"`) || !strings.Contains(out, `name="action" value="setdefault"`) {
		t.Fatal("default form did not have exactly one stored selection")
	}
	if strings.Contains(out, "<style") || strings.Contains(out, `rel="stylesheet"`) || !strings.Contains(out, "skin&lt;&amp;&#34;") {
		t.Fatal("renderer introduced styling or unescaped style names")
	}
}

func TestWAPCSSDefaultNewExistingSelectionIsNotSilentlyChanged(t *testing.T) {
	out := renderStyleList01Fixture(t, "2", 1, 0)
	if strings.Count(out, `checked="checked"`) != 1 || !strings.Contains(out, `value="266" checked="checked"`) || strings.Contains(out, `value="0" checked`) {
		t.Fatal("renderer silently changed the stored style before save")
	}
}

func TestWAPCSSDefaultNewInconsistentFlagsNotInvented(t *testing.T) {
	out := renderStyleList01Fixture(t, "2", 1, 1)
	if strings.Contains(out, `checked="checked"`) || !strings.Contains(out, "\u591a\u4e2a\u9ed8\u8ba4") {
		t.Fatal("inconsistent rows were presented as a unique current default")
	}
}

func TestWAPCSSDefaultNewWMLUsesOriginalAction(t *testing.T) {
	out := renderStyleList01Fixture(t, "1", 0)
	if strings.Contains(out, "<form") || !strings.Contains(out, "&amp;action=setdefault&amp;id=0") || !strings.Contains(out, "[\u5f53\u524d]") {
		t.Fatal("WML default does not use the original setdefault action")
	}
}
