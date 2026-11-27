package config

import (
	"os"
	"strings"
	"testing"
)

func TestUnifiedPageStyleConfigurationIsIndependentOptIn(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	base, err := Decode(strings.NewReader(string(data)))
	if err != nil || base.Server.UnifiedPageStyle {
		t.Fatal("old configuration enables new styles", err)
	}
	for _, value := range []string{"true", "false", "wrong"} {
		raw := strings.Replace(string(data), "server:", "server:\n  unified_page_style: "+value, 1)
		got, err := Decode(strings.NewReader(raw))
		if value == "wrong" {
			if err == nil {
				t.Fatal("invalid style flag accepted")
			}
			continue
		}
		if err != nil || got.Server.UnifiedPageStyle != (value == "true") || got.Server.ReferencePostTemplate != base.Server.ReferencePostTemplate {
			t.Fatal("style flag changed another profile", value, err)
		}
	}
}
