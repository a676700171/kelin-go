package main

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestConfiguredLoginLimitUsesSharedSetting(t *testing.T) {
	for _, test := range []struct {
		value string
		want  int
	}{{"0", 0}, {"6", 6}, {"100", 100}, {" -1 ", -1}, {"2147483647", 2147483647}} {
		value := test.value
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &value})
		if err != nil {
			t.Fatal(err)
		}
		got, err := configuredLoginLimit(settings)
		if err != nil || got != test.want {
			t.Fatalf("login policy did not read configuration %s: %d %v", value, got, err)
		}
	}
	for _, value := range []string{"not-an-integer", "2147483648", "-2147483649"} {
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_LoginTime": &value})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := configuredLoginLimit(settings); err == nil {
			t.Fatal("invalid login policy silently restored a hardcoded limit")
		}
	}
}
