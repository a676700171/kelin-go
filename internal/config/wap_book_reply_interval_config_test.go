package config

import (
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestOriginalReplyConstructorUsesAppSettingsInterval(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, omitted := range []bool{false, true} {
		t.Run(map[bool]string{false: "original_zero", true: "omitted_is_not_zero"}[omitted], func(t *testing.T) {
			cfg, err := Decode(strings.NewReader(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			// Formal Main passes only this map to NewAppSettings. The separate
			// flow interval must not be mistaken for Book_Re constructor input.
			cfg.Legacy.CheckIPTime = 97
			if omitted {
				delete(cfg.Legacy.AppSettings, "KL_CheckIPTime")
			}
			settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
			if err != nil {
				t.Fatal(err)
			}
			state, err := auth.NewWAPBookReplyState(settings.GetAppString)
			if err != nil {
				t.Fatal(err)
			}
			want := "0"
			if omitted {
				want = ""
			}
			if state.CheckIPTime == nil || state.CheckIPTime.String() != want || state.CheckBBSReCount.String() != "300" {
				t.Fatal("formal constructor interval/count source changed", state.CheckIPTime, state.CheckBBSReCount)
			}
		})
	}
}
