package repository

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// The online backup has 37 columns and omits the original GETDATE defaults.
// Only the first-page numeric increment is admitted here: it evaluates no
// default, touches no new column, and keeps the original signed BIGINT domain.
func onlineBBSViewDDLProven(ddl string) bool {
	// The runtime SHOW CREATE spells out the same charset on these seven
	// witnessed text declarations. Preserve types, collations and all defaults.
	for name, kind := range map[string]string{
		"book_title": "varchar(200)", "book_author": "varchar(50)", "book_pub": "varchar(50)",
		"book_content": "longtext", "whylock": "longtext", "freeRule": "longtext", "book_img": "varchar(200)",
	} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "F0A1B89827CB7B6B5D41040EFC02F5DD3439FFE5C44C2C4DB25969608D69CE24"
}

func wapBBSXiNuHanCommandDDLProven(command wapBBSXiNuHanCommand) func(string) bool {
	if command.Column != "book_click" || command.Operator != "+" {
		return wapBBSXiNuHanDDLProven
	}
	return func(ddl string) bool {
		return wapBBSXiNuHanDDLProven(ddl) || onlineBBSViewDDLProven(ddl)
	}
}
