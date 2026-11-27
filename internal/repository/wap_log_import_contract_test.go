package repository

import (
	"os"
	"strings"
	"testing"
)

// The import template must not recreate the known lossy log mapping. This
// test does not run the importer or repair an existing development table.
func TestWAPLogRegistrationImportKeepsOriginalMappedDDL(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/import-registration-support.ps1")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(raw), "\r\n", "\n")
	const prefix = "CREATE TABLE IF NOT EXISTS `wap_log` ("
	if strings.Count(script, prefix) != 1 {
		t.Fatal("log import must have one exact table declaration")
	}
	start := strings.Index(script, prefix)
	end := strings.Index(script[start:], ";")
	if end < 0 {
		t.Fatal("log import declaration is incomplete")
	}
	ddl := strings.Replace(script[start:start+end], "CREATE TABLE IF NOT EXISTS", "CREATE TABLE", 1)
	if !wapLogVisitWriteDDLProven(ddl) {
		t.Fatal("log import changed original logical indexes, columns, defaults or datetime mapping")
	}
}
