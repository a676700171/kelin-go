package repository

import "strings"

// The actual remote wap_action capture spells out the table's already inherited
// utf8mb4 charset on exactly these two complete binary-collated text columns.
// Keep this proof action-specific; the shared user_lock matcher is unchanged.
func nativeRelationsActionDDLMatches(observed string) bool {
	lines := strings.Split(strings.ReplaceAll(observed, "\r\n", "\n"), "\n")
	for i, line := range lines {
		switch line {
		case "  `actionName` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,":
			lines[i] = "  `actionName` varchar(50) COLLATE utf8mb4_bin NOT NULL,"
		case "  `actionPath` varchar(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,":
			lines[i] = "  `actionPath` varchar(200) COLLATE utf8mb4_bin NOT NULL,"
		}
	}
	// Both the supplied witness and live observation independently pass this
	// complete trusted schema comparison, including the existing allocator rule.
	return nativeRelationsExactDDLMatches(nativeRelationsActionDDL, strings.Join(lines, "\n"))
}
