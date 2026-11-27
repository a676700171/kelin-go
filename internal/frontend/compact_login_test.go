package frontend

import (
	"strings"
	"testing"
)

func TestMainLoginOverridesCompactWithoutChangingControlHeight(t *testing.T) {
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		".kl-native #login-form.lz-form .kl-native-field input { padding-left: 30px !important; }",
		".kl-native #login-form.lz-form input[type=submit] { width: 100% !important; }",
		".kl-native #login-form.lz-form .lz-box input:not([type=hidden]):not([type=submit]) { width: 100%; height: 32px; min-height: 32px;",
		".kl-native #login-form.lz-form .lz-login-btn { width: 100%; height: 32px; min-height: 32px;",
		".kl-native--main-login .lz-qt > a, .kl-native--main-login .lz-qt > span { display: inline-flex; width: 100px; max-width: 100%; min-height: 32px; height: 32px;",
	} {
		if !strings.Contains(string(css), rule) {
			t.Fatalf("main card compact override missing: %s", rule)
		}
	}
	if CompactStylesheet != "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3" {
		t.Fatal("shared compact stylesheet changed")
	}
}

func TestNativeInfoMessagesOverrideBaseAlertColors(t *testing.T) {
	css, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".kl-native-message.kl-native-message--info { border-color: var(--kl-native-border); background: #f5f7fb; color: var(--kl-native-text); }") {
		t.Fatal("ordinary information must outrank the later base alert colors")
	}
}
