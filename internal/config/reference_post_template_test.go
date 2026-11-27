package config

import (
	"os"
	"strings"
	"testing"
)

func TestWAPReferencePostTemplateConfigurationIsOptIn(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Decode(strings.NewReader(string(data)))
	if err != nil || c.Server.ReferencePostTemplate {
		t.Fatal("old configuration changed", err)
	}
	for _, value := range []string{"true", "false", "wrong"} {
		raw := strings.Replace(string(data), "server:", "server:\n  reference_post_template: "+value, 1)
		c, err := Decode(strings.NewReader(raw))
		if value == "wrong" {
			if err == nil {
				t.Fatal("invalid bool accepted")
			}
			continue
		}
		if err != nil || c.Server.ReferencePostTemplate != (value == "true") {
			t.Fatal(value, err, c.Server.ReferencePostTemplate)
		}
	}
}
