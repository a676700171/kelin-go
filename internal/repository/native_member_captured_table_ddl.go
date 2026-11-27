package repository

import "strings"

// This member-only comparator is qualified by the embedded full table capture.
// It never admits arbitrary caller witnesses or widens the user-layout guards.
func nativeMemberCapturedTableDDLMatches(table, observed string) bool {
	witness, err := nativeUserInfoSchema(table)
	if err != nil || witness.Type != "BASE TABLE" || witness.DDL == "" || observed == "" {
		return false
	}
	expected := strings.Split(witness.DDL, "\n")
	actual := strings.Split(strings.ReplaceAll(observed, "\r\n", "\n"), "\n")
	if len(expected) < 3 || len(expected) != len(actual) || expected[0] != "CREATE TABLE `"+table+"` (" {
		return false
	}
	last := len(expected) - 1
	if !strings.HasPrefix(expected[last], ") ENGINE=InnoDB ") {
		return false
	}
	for i := range expected {
		if i == last {
			// Reuse only the existing table-options allocator normalization.
			if visitWriteDDLIdentityLine(expected[i]) != visitWriteDDLIdentityLine(actual[i]) {
				return false
			}
		} else {
			if table == "wap2_mobile_ua" {
				actual[i] = nativeMemberProfileUADDLCharsetLine(actual[i])
			}
			if expected[i] != actual[i] {
				return false
			}
		}
	}
	return true
}

// The actual full UA capture spells out these inherited charsets only.
func nativeMemberProfileUADDLCharsetLine(line string) string {
	prefix, suffix, ok := strings.Cut(line, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
	if !ok {
		return line
	}
	switch prefix {
	case "  `nameCN` varchar(50)", "  `nameEN` varchar(50)", "  `Mode` varchar(50)",
		"  `Series` varchar(20)", "  `OSystem` varchar(50)", "  `version` varchar(50)",
		"  `ismodify` varchar(500)", "  `Remark` varchar(200)":
		return prefix + " COLLATE utf8mb4_bin" + suffix
	default:
		return line
	}
}
