package config

import (
	"os"
	"strings"
	"testing"
)

func TestOriginalBookReplyDailyLimitConfiguration(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	// Original Web.config:45; absence must not become unlimited replies.
	limit := cfg.Legacy.AppSettings["KL_CheckBBSreCount"]
	if limit == nil || *limit != "300" {
		t.Fatal("original daily reply limit missing or changed")
	}
	// The reply constructor reads AppSettings, not Legacy.CheckIPTime.
	interval := cfg.Legacy.AppSettings["KL_CheckIPTime"]
	if interval == nil || *interval != "0" {
		t.Fatal("original reply interval setting missing or changed")
	}
}
