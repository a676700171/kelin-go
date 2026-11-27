package repository

import (
	"slices"
	"strings"
)

// This is a full column extraction only after the existing full-DDL proof.
// Defaults' owner projection is not a general parser and never admits class.
func nativeBookViewAddSchemaColumns(table, ddl string) []string {
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	switch table {
	case "user":
		if !adminSiteSettingsDDLProven(ddl) {
			return nil
		}
	case "class":
		if !linkReturnClassDDLProven(ddl) {
			return nil
		}
	default:
		return nil
	}
	if !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (\n") {
		return nil
	}
	var columns []string
	for _, line := range strings.Split(ddl, "\n") {
		if !strings.HasPrefix(line, "  `") {
			continue
		}
		name, _, ok := strings.Cut(line[3:], "` ")
		if !ok || name == "" || slices.Contains(columns, name) {
			return nil
		}
		columns = append(columns, name)
	}
	return columns
}

// Preserve exact captured declarations and column order. Only the existing
// SHOW CREATE table-options allocator normalization is allowed to change.
func nativeBookViewAddDDLMatches(table, witness, observed string) bool {
	witness = strings.ReplaceAll(witness, "\r\n", "\n")
	observed = strings.ReplaceAll(observed, "\r\n", "\n")
	columns := nativeBookViewAddSchemaColumns(table, witness)
	if len(columns) < 2 || !slices.Equal(columns, nativeBookViewAddSchemaColumns(table, observed)) {
		return false
	}
	expected, actual := strings.Split(witness, "\n"), strings.Split(observed, "\n")
	if len(expected) != len(actual) {
		return false
	}
	last := len(expected) - 1
	for i := range expected {
		if i == last {
			if visitWriteDDLIdentityLine(expected[i]) != visitWriteDDLIdentityLine(actual[i]) {
				return false
			}
		} else if expected[i] != actual[i] {
			return false
		}
	}
	return true
}
