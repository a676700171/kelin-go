package frontend

import (
	"bytes"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const accountTransparentSurfaceMarker = "/* Account surfaces reveal the existing background, not transparent controls. */"

func accountTransparentCSS(t *testing.T) (string, string) {
	t.Helper()
	data, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	full := string(data)
	parts := strings.Split(full, accountTransparentSurfaceMarker)
	if len(parts) != 2 {
		t.Fatal("account-only surface rules must be appended exactly once")
	}
	added := parts[1]
	const nextScope = "/* MyFile pending output links keep readable text above the original white row. */"
	if strings.Count(added, nextScope) > 1 {
		t.Fatal("independent MyFile scope marker must be unique")
	}
	if end := strings.Index(added, nextScope); end >= 0 {
		added = added[:end]
	}
	return full, added
}

func TestAccountTransparencyOnlyTargetsAccountContainers(t *testing.T) {
	_, added := accountTransparentCSS(t)
	added = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(added, "")
	rules := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(added, -1)
	if len(rules) != 7 {
		t.Fatal("unexpected account CSS scope or nested/global rule", len(rules))
	}
	var got []string
	for _, selector := range strings.Split(rules[0][1], ",") {
		got = append(got, strings.TrimSpace(selector))
	}
	want := []string{
		".kl-native #main.kl-native-login-page",
		".kl-native #login-form",
		".kl-native #login-form .content",
		".kl-native #login-form form",
		".kl-native #login-form .btBox",
		".kl-native #main.kl-native-registration-page",
		".kl-native #main.kl-native-registration-page .kl-registration",
		".kl-native #main.kl-native-registration-page .content",
		".kl-native #main.kl-native-registration-page .kl-registration-form",
		".kl-native #main.kl-native-registration-page .subtitle",
		".kl-native #main.kl-native-registration-page .btBox",
		".kl-native #main.kl-native-registration-page .bt2",
		".kl-native #main.kl-recovery-page",
		".kl-native #main.kl-recovery-page .kl-recovery",
		".kl-native #main.kl-recovery-page .content",
		".kl-native #main.kl-recovery-page .kl-recovery-form",
		".kl-native #main.kl-recovery-page .subtitle",
		".kl-native #main.kl-recovery-page .kl-recovery-return",
		".kl-native #main.kl-recovery-page .kl-recovery-return .bt2",
	}
	if !reflect.DeepEqual(got, want) || strings.TrimSpace(rules[0][2]) != "background: transparent !important;" {
		t.Fatal("container transparency touched controls, geometry, whole-form opacity/filter or non-account pages", got, rules[0][2])
	}
	for _, forbidden := range []string{"filter:", "backdrop-filter:", "transform:", "font-size:", "background-image:", "height:", "width:", "padding:"} {
		if regexp.MustCompile(`(?:^|[;{])\s*` + regexp.QuoteMeta(forbidden)).MatchString(added) {
			t.Fatal("account surface overlay altered unrelated geometry, imagery or whole-form compositing", forbidden)
		}
	}
	if strings.Count(added, "opacity:") != 1 || strings.TrimSpace(rules[2][1]) != `.kl-native #main.kl-recovery-page--main .lz-box input[type="text"]::placeholder` || !strings.Contains(rules[2][2], "opacity: 1;") {
		t.Fatal("only explicit readable placeholder opacity=1 is allowed; forms/controls must not be faded")
	}
}

func TestMainRecoveryInputsStayOpaqueReadableAndCompact(t *testing.T) {
	_, added := accountTransparentCSS(t)
	for _, marker := range []string{
		`.kl-native #main.kl-recovery-page--main .lz-box input[type="text"] { background-color: #fff !important; color: #1f2937 !important; border: 1px solid #cfd9e6 !important; padding-left: 30px !important; line-height: 22px; text-shadow: none; }`,
		`.kl-native #main.kl-recovery-page--main .lz-box input[type="text"]::placeholder { color: #64748b; opacity: 1; text-shadow: none; }`,
		`text-shadow: 0 1px 2px #000;`,
	} {
		if !strings.Contains(added, marker) {
			t.Fatal("MAIN recovery lacks its independent readable field/text surface", marker)
		}
	}
	data, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, marker := range []string{
		"min-height: 32px;",
		"height: 32px;",
		"font: inherit;",
		"padding: 4px 5px 4px 30px;",
		"url('/Template/lz_kelink_2015_06_07/png/03.jpg')",
		"#toname { background-image: url('/img/name.png'); background-repeat: no-repeat; background-position: left center; background-size: 20px 20px; }",
		"#toemail { background-image: url('/img/pass.png'); background-repeat: no-repeat; background-position: left center; background-size: 20px 20px; }",
		".lz-login-btn:hover { background: #4CAF50; }",
	} {
		if !strings.Contains(css, marker) {
			t.Fatal("MAIN recovery changed control dimensions, font, original image/icons or button", marker)
		}
	}
}

func TestAccountTransparencyKeepsClearLoginAndRegistrationControls(t *testing.T) {
	full, added := accountTransparentCSS(t)
	for _, marker := range []string{
		"background: #f5f7fb url('/Template/unified/kelin-login-background.jpg') no-repeat center / cover !important;",
		"border: 1px solid #cfd9e6; border-radius: 10px; background-color: #fff; color: #1f2937; font: inherit; line-height: 22px;",
		".kl-native #login-form.lz-form .lz-login-btn { width: 100%; height: 32px; min-height: 32px;",
		"background: #2f6fb2; color: #fff; line-height: 32px; font-weight: 700;",
	} {
		if !strings.Contains(full, marker) {
			t.Fatal("transparent outer container changed clear login inputs/buttons or original background", marker)
		}
	}
	if strings.Contains(added, "#logname") || strings.Contains(added, "#logpass") || strings.Contains(added, "input[type=\"submit\"]") || strings.Contains(added, ".kl-registration input") {
		t.Fatal("account overlay must not alter the existing clear login/registration control surfaces")
	}
	registration, err := registrationAssets.ReadFile("assets/registration.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"min-height: 32px;", "height: 32px;", "font: inherit;", "background: linear-gradient(#f2f2f2, #d1d1d1); color: #555;"} {
		if !strings.Contains(string(registration), marker) {
			t.Fatal("registration control styling was changed", marker)
		}
	}
}

func TestAccountTransparentVersionRendersAndFindIDPendingRemainsReal(t *testing.T) {
	if StylesheetVersion != "20261118-native-v16-icon-padding" || CompactStylesheet != "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3" {
		t.Fatal("account surface change must refresh only the frontend stylesheet version")
	}
	wantCSS := StylesheetPath + "?v=" + StylesheetVersion
	var login bytes.Buffer
	view := fixtureLoginView()
	view.Presentation = LoginMainSite
	if err := RenderLogin(&login, view); err != nil {
		t.Fatal(err)
	}
	registration := renderRegistrationTemplateFixture(t, registrationTemplateFixture())
	for _, body := range []string{login.String(), registration} {
		if !strings.Contains(body, wantCSS) || !strings.Contains(body, `method="post"`) || !strings.Contains(body, `name="siteid"`) {
			t.Fatal("transparent-surface version was not emitted or original form contract was lost")
		}
	}
	for _, variant := range []PasswordRecoveryVariant{PasswordRecoveryMain, PasswordRecoveryGeneral} {
		recovery := passwordRecoveryTemplateFixture(variant)
		recovery.FindID.URL, recovery.FindID.PendingReason = "", "Actual native ID query pending"
		body := renderPasswordRecoveryTemplateFixture(t, recovery)
		for _, marker := range []string{wantCSS, `data-recovery-slot="form"`, `name="toname"`, `name="toemail"`, `name="csrf"`, `method="post"`} {
			if !strings.Contains(body, marker) {
				t.Fatal("transparent recovery lost stylesheet version or original real form contract", variant, marker)
			}
		}
		if variant == PasswordRecoveryMain && (!strings.Contains(body, `data-recovery-slot="find-id"`) || !strings.Contains(body, `data-recovery-link="find-id" aria-disabled="true"`) || !strings.Contains(body, "Actual native ID query pending")) {
			t.Fatal("MAIN recovery hid or fabricated the real FindID pending capability")
		}
	}
}

func TestMainRecoveryIconPaddingOverridesCompactWithoutChangingOtherControls(t *testing.T) {
	_, added := accountTransparentCSS(t)
	const selector = `.kl-native #main.kl-recovery-page--main .lz-box input[type="text"]`
	rules := regexp.MustCompile(regexp.QuoteMeta(selector)+`\s*\{([^{}]*)\}`).FindAllStringSubmatch(added, -1)
	if len(rules) != 1 || strings.Count(added, "padding-left:") != 1 ||
		!strings.Contains(rules[0][1], "padding-left: 30px !important;") {
		t.Fatal("MAIN recovery must reserve the original icon area on its exact text inputs only")
	}
	compact, err := os.ReadFile("../staticassets/files/Template/unified/kelin-compat.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(compact)
	start := strings.Index(css, `html[data-kelin-unified="1"] input:not([type="hidden"])`)
	if start < 0 {
		t.Fatal("missing actual compact text-control rule")
	}
	open := strings.Index(css[start:], "{")
	close := strings.Index(css[start:], "}")
	if open < 0 || close <= open {
		t.Fatal("actual compact text-control rule is malformed")
	}
	if strings.Contains(css[start:start+open], "#") ||
		!strings.Contains(css[start+open:start+close], "padding: 4px 8px !important;") ||
		!strings.Contains(css[start+open:start+close], "height: 32px !important;") {
		t.Fatal("MAIN input ID specificity must beat the real important compact padding without changing compact height")
	}
	data, err := passwordRecoveryAssets.ReadFile("assets/password-recovery.css")
	if err != nil {
		t.Fatal(err)
	}
	recovery := string(data)
	for _, marker := range []string{
		"height: 32px;", "padding: 4px 5px 4px 30px;",
		"#toname { background-image: url('/img/name.png'); background-repeat: no-repeat; background-position: left center; background-size: 20px 20px; }",
		"#toemail { background-image: url('/img/pass.png'); background-repeat: no-repeat; background-position: left center; background-size: 20px 20px; }",
	} {
		if !strings.Contains(recovery, marker) {
			t.Fatal("MAIN recovery changed its original twenty-pixel icons or thirty-two-pixel control", marker)
		}
	}
}
