package config

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func layoutPreviewExample(t *testing.T) Config {
	t.Helper()
	raw, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestWAPLayoutPreviewConfigurationAcceptsOnlyOriginalPreviewChoices(t *testing.T) {
	for _, version := range []string{"", "2", "5"} {
		cfg := layoutPreviewExample(t)
		cfg.Server.LayoutVersion = version
		if err := cfg.Validate(); err != nil {
			t.Fatal("valid display choice rejected", version, err)
		}
		raw, err := yaml.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(strings.NewReader(string(raw)))
		if err != nil || got.Server.LayoutVersion != version || !reflect.DeepEqual(cfg, got) {
			t.Fatal("display field roundtrip changed other configuration", version, got, err)
		}
	}
	for _, version := range []string{"0", "1", "3", "4", "6", "02", "WAP2", " 2", "2 ", "2\n", "-2", "2.0", "5.0"} {
		cfg := layoutPreviewExample(t)
		cfg.Server.LayoutVersion = version
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "server.layout_version") {
			t.Fatal("unknown display version was normalized or accepted", version, err)
		}
		raw, err := yaml.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(strings.NewReader(string(raw))); err == nil {
			t.Fatal("YAML decoder bypassed display validation", version)
		}
	}
}

func TestWAPLayoutPreviewConfigurationOmissionKeepsExistingDefaults(t *testing.T) {
	cfg := layoutPreviewExample(t)
	cfg.Server.LayoutVersion = ""
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	kept := lines[:0]
	removed := 0
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "layout_version:") {
			removed++
			continue
		}
		kept = append(kept, line)
	}
	got, err := Decode(strings.NewReader(strings.Join(kept, "\n")))
	if removed != 1 || err != nil || got.Server.LayoutVersion != "" || !reflect.DeepEqual(cfg, got) {
		t.Fatal("omitted preview changed existing defaults", removed, got, err)
	}
}
