package frontend

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const accountBackdropStart = "/* Transparent account sections must not blur the original background. */"
const accountBackdropEnd = "/* End account background-only backdrop override. */"

func accountBackdropCSS(t *testing.T) (string, string) {
	t.Helper()
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	full := string(data)
	if strings.Count(full, accountBackdropStart) != 1 || strings.Count(full, accountBackdropEnd) != 1 {
		t.Fatal("account backdrop override must have unique scope boundaries")
	}
	start, end := strings.Index(full, accountBackdropStart), strings.Index(full, accountBackdropEnd)
	if end <= start {
		t.Fatal("account backdrop scope boundaries are reversed")
	}
	return full, full[start+len(accountBackdropStart) : end]
}

func TestAccountBackdropOnlyTargetsThreeAccountSections(t *testing.T) {
	_, added := accountBackdropCSS(t)
	rules := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(added, -1)
	if len(rules) != 1 || strings.Count(added, "{") != 1 || strings.Count(added, "}") != 1 {
		t.Fatal("account backdrop override must be a single non-nested rule")
	}
	var selectors []string
	for _, selector := range strings.Split(rules[0][1], ",") {
		selectors = append(selectors, strings.TrimSpace(selector))
	}
	want := []string{
		".kl-native #main.kl-native-login-page #login-form",
		".kl-native #main.kl-native-registration-page .kl-registration",
		".kl-native #main.kl-recovery-page .kl-recovery",
	}
	if !reflect.DeepEqual(selectors, want) {
		t.Fatal("backdrop cleanup escaped explicit account sections", selectors)
	}
	declarations := strings.Split(strings.TrimSpace(rules[0][2]), ";")
	for i := range declarations {
		declarations[i] = strings.TrimSpace(declarations[i])
	}
	if !reflect.DeepEqual(declarations, []string{
		"backdrop-filter: none !important",
		"-webkit-backdrop-filter: none !important",
		"",
	}) {
		t.Fatal("backdrop cleanup changed background, controls, text, opacity, geometry or imagery", declarations)
	}
	if strings.TrimSpace(added) != strings.TrimSpace(rules[0][0]) {
		t.Fatal("account backdrop scope contains unexpected additional CSS")
	}
}

func TestAccountBackdropKeepsOldTransparencyScopeIndependent(t *testing.T) {
	full, _ := accountBackdropCSS(t)
	const myFile = "/* MyFile pending output links keep readable text above the original white row. */"
	if strings.Count(full, myFile) != 1 || strings.Index(full, myFile) >= strings.Index(full, accountBackdropStart) {
		t.Fatal("backdrop override must follow the existing independent MyFile scope")
	}
	_, old := accountTransparentCSS(t)
	if strings.Contains(old, accountBackdropStart) || strings.Contains(old, "backdrop-filter:") ||
		!strings.Contains(old, "background: transparent !important;") {
		t.Fatal("existing background-only transparency scope was replaced or weakened")
	}
	for _, fixture := range []struct{ path, section string }{
		{"templates/login.html", `<section class="kl-native-login{{if .MainSite}} lz-form{{end}}" id="login-form"`},
		{"templates/registration.html", `<section class="kl-registration"`},
		{"templates/password-recovery.html", `<section class="kl-recovery lz-form"`},
	} {
		data, err := files.ReadFile(fixture.path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), fixture.section) {
			t.Fatal("account backdrop selector no longer targets the actual account section", fixture.path)
		}
	}
}

func TestAccountBackdropOverridesBothExistingVendorFilters(t *testing.T) {
	full, added := accountBackdropCSS(t)
	base := full[:strings.Index(full, accountBackdropStart)]
	recovery, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range []string{"backdrop-filter: blur(8px);", "-webkit-backdrop-filter: blur(8px);"} {
		if !strings.Contains(base, declaration) {
			t.Fatal("shared legacy lz-form rules were globally altered instead of scoped", declaration)
		}
	}
	for _, declaration := range []string{"backdrop-filter: blur(1.5px);", "-webkit-backdrop-filter: blur(1.5px);"} {
		if !strings.Contains(string(recovery), declaration) {
			t.Fatal("independent legacy recovery stylesheet was altered", declaration)
		}
	}
	for _, declaration := range []string{"backdrop-filter: none !important;", "-webkit-backdrop-filter: none !important;"} {
		if !strings.Contains(added, declaration) {
			t.Fatal("transparent sections still have a supported vendor backdrop blur", declaration)
		}
	}
}
