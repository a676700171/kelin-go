package main

import (
	"strings"
	"testing"
)

const testConfig = `server:
  listen: "127.0.0.1:8080"
  read_header_timeout: 5s
  read_timeout: 30s
  write_timeout: 30s
  idle_timeout: 60s
  shutdown_timeout: 10s
mysql:
  host: "127.0.0.1"
  port: 13306
  database: "fixture"
  username: "fixture"
  password_env: "FIXTURE_SECRET"
  charset: "utf8mb4"
  collation: "utf8mb4_bin"
  tls: "false"
  connect_timeout: 3s
  read_timeout: 5s
  write_timeout: 5s
  query_timeout: 5s
  max_open_connections: 10
  max_idle_connections: 5
  connection_max_lifetime: 3m
legacy:
  app_settings: {}
  culture_resource: "E:/kelin-go/.tools/nls-source/SortDefault.nls"
`

func TestParityConfigOnlyCultureScalarChanged(t *testing.T) {
	path := "D:/kelin-go-runtime/original-parity-rollback-bundle-" + strings.Repeat("1", 32) + "/readonly/culture.bin"
	for _, prefix := range []string{"", "\xef\xbb\xbf"} {
		for _, newline := range []string{"\n", "\r\n"} {
			original := prefix + strings.ReplaceAll(testConfig, "\n", newline)
			derived := strings.Replace(original, originalCulture, path, 1)
			proof, err := verifyDerivedConfig([]byte(derived), configSHA([]byte(original)), path)
			if err != nil || !proof.ReversibleBytes || !proof.SingleFieldEqual || proof.RuntimeVerified || proof.DerivedSHA256 != configSHA([]byte(derived)) {
				t.Fatal("culture-only proof missing", err)
			}
		}
	}
}

func TestParityConfigRejectsAnyOtherMutation(t *testing.T) {
	path := "D:/kelin-go-runtime/original-parity-rollback-bundle-" + strings.Repeat("2", 32) + "/readonly/culture.bin"
	derived := strings.Replace(testConfig, originalCulture, path, 1)
	for _, bad := range []string{
		strings.Replace(derived, "FIXTURE_SECRET", "CHANGED", 1),
		strings.Replace(derived, "13306", "13307", 1),
		derived + "\n# changed bytes\n",
		derived + "legacy:\n  culture_resource: \"" + path + "\"\n",
		strings.Replace(derived, `culture_resource: "`+path+`"`, `culture_resource: '`+path+`'`, 1),
	} {
		if _, err := verifyDerivedConfig([]byte(bad), configSHA([]byte(testConfig)), path); err == nil {
			t.Fatal("non-approved config accepted")
		}
	}
}

func TestParityConfigStrictParsedValidationAndScope(t *testing.T) {
	path := "D:/kelin-go-runtime/original-parity-rollback-bundle-" + strings.Repeat("3", 32) + "/readonly/culture.bin"
	for _, original := range []string{testConfig + "unknown: 1\n", testConfig + "---\n{}\n", strings.Replace(testConfig, "max_open_connections: 10", "max_open_connections: 0", 1)} {
		if _, err := verifyDerivedConfig([]byte(strings.Replace(original, originalCulture, path, 1)), configSHA([]byte(original)), path); err == nil {
			t.Fatal("invalid parsed config accepted")
		}
	}
	for _, badPath := range []string{"D:/other/culture.bin", strings.Replace(path, "readonly/", "../", 1), strings.Replace(path, "D:/", "E:/", 1)} {
		if _, err := verifyDerivedConfig([]byte(strings.Replace(testConfig, originalCulture, badPath, 1)), configSHA([]byte(testConfig)), badPath); err == nil {
			t.Fatal("unapproved culture path accepted")
		}
	}
}
