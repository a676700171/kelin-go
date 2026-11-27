package config

import (
	"os"
	"strings"
	"testing"
)

func TestLayoutTitleTiesRequireExplicitLocalConfig(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	base := string(data)
	cfg, err := Decode(strings.NewReader(base))
	if err != nil || cfg.Server.AllowLocalTitleTieOrder {
		t.Fatal(cfg.Server, err)
	}
	for _, tc := range []struct {
		listen, host string
		ok           bool
	}{
		{"127.0.0.1:8080", "127.0.0.1", true}, {"[::1]:8080", "::1", true},
		{"0.0.0.0:8080", "127.0.0.1", false}, {"127.0.0.1:8080", "192.0.2.1", false},
	} {
		raw := strings.Replace(base, "server:", "server:\n  allow_local_title_tie_order: true", 1)
		raw = strings.ReplaceAll(raw, `listen: "0.0.0.0:8080"`, `listen: "`+tc.listen+`"`)
		raw = strings.ReplaceAll(raw, `host: "127.0.0.1"`, `host: "`+tc.host+`"`)
		got, err := Decode(strings.NewReader(raw))
		if tc.ok {
			if err != nil || !got.Server.AllowLocalTitleTieOrder {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("nonlocal mode accepted", tc)
		}
	}
}
