package config

import (
	"os"
	"strings"
	"testing"
)

func TestExampleAndStrictValidation(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(strings.NewReader(string(data))); err != nil {
		t.Fatal(err)
	}
	withResource := strings.ReplaceAll(string(data), `culture_resource: ""`, `culture_resource: "../private-sort/resource.nls"`)
	c, err := Decode(strings.NewReader(withResource))
	if err != nil || c.Legacy.CultureResource != "../private-sort/resource.nls" {
		t.Fatal("explicit culture resource lost", err)
	}
	for name, broken := range map[string]string{
		"unknown key":            string(data) + "\ninvented: true\n",
		"two documents":          string(data) + "\n---\n{}\n",
		"public diagnostics":     strings.ReplaceAll(string(data), "127.0.0.1:8081", "0.0.0.0:8081"),
		"negative timeout":       strings.ReplaceAll(string(data), "query_timeout: 5s", "query_timeout: -1s"),
		"invalid pool":           strings.ReplaceAll(string(data), "max_open_connections: 10", "max_open_connections: 0"),
		"official URL not host":  strings.ReplaceAll(string(data), `official_domain: "site.example.invalid"`, `official_domain: "https://site.example.invalid"`),
		"official HTML rejected": strings.ReplaceAll(string(data), `official_domain: "site.example.invalid"`, `official_domain: '<script>alert(1)</script>'`),
		"retired vendor field":   strings.ReplaceAll(string(data), "legacy:", "legacy:\n  license_code: old"),
		"duplicate app setting":  strings.ReplaceAll(string(data), `InstanceName: "kelinkWAP_Check"`, "InstanceName: \"kelinkWAP_Check\"\n    instancename: \"other\""),
		"unknown key comparer":   strings.ReplaceAll(string(data), "InstanceName:", "\u0130nstanceName:"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(broken)); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestUnverifiedLocalBookAddConfiguration(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, listen, mysqlHost, setting string
		want, invalid                    bool
	}{
		{"default_public", "0.0.0.0:8080", "127.0.0.1", "false", false, false},
		{"omitted", "0.0.0.0:8080", "127.0.0.1", "", false, false},
		{"ipv4_local", "127.0.0.1:8080", "127.0.0.1", "true", true, false},
		{"ipv6_local", "[::1]:8080", "::1", "true", true, false},
		{"public_enabled", "0.0.0.0:8080", "127.0.0.1", "true", false, true},
		{"private_enabled", "192.168.1.2:8080", "127.0.0.1", "true", false, true},
		{"hostname_enabled", "localhost:8080", "127.0.0.1", "true", false, true},
		{"wildcard_enabled", ":8080", "127.0.0.1", "true", false, true},
		{"remote_database", "127.0.0.1:8080", "192.168.1.2", "true", false, true},
		{"database_hostname", "127.0.0.1:8080", "localhost", "true", false, true},
		{"invalid_boolean", "127.0.0.1:8080", "127.0.0.1", "not-a-bool", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := strings.ReplaceAll(string(data), `listen: "0.0.0.0:8080"`, `listen: "`+c.listen+`"`)
			raw = strings.ReplaceAll(raw, `host: "127.0.0.1"`, `host: "`+c.mysqlHost+`"`)
			if c.setting == "" {
				raw = strings.ReplaceAll(raw, "  allow_unverified_local_book_add: false", "")
			} else {
				raw = strings.ReplaceAll(raw, "allow_unverified_local_book_add: false", "allow_unverified_local_book_add: "+c.setting)
			}
			cfg, err := Decode(strings.NewReader(raw))
			if c.invalid {
				if err == nil {
					t.Fatal("nonlocal or invalid development override accepted")
				}
				return
			}
			if err != nil || cfg.Server.AllowUnverifiedLocalBookAdd != c.want {
				t.Fatal("explicit development setting changed", cfg.Server.AllowUnverifiedLocalBookAdd, err)
			}
		})
	}
}

func TestOriginalBookAddDailyLimitConfiguration(t *testing.T) {
	data, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	// Original Web.config limits daily posts to 100; an omitted key is not zero.
	limit := cfg.Legacy.AppSettings["KL_CheckBBSCount"]
	if limit == nil || *limit != "100" {
		t.Fatal("original daily publication limit missing or changed")
	}
}
