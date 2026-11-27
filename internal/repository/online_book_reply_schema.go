package repository

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Full restored table fingerprints, not selected-column checks. Reply Add
// supplies redate; its notification plan supplies the original small clock.
// Neither command evaluates the missing migrated GETDATE default.
func onlineBookReplyInsertDDLProven(table, ddl string) bool {
	var expected string
	switch table {
	case "wap_bbsre":
		expected = "FB484F8E3D9757C1B6BFBC990795052685C67D3B619EA5C9D5C498C528E29C7F"
		// SHOW CREATE may repeat the table charset on these three exact columns.
		for _, column := range []struct{ name, typ string }{
			{"devid", "varchar(255)"}, {"nickname", "varchar(100)"}, {"content", "longtext"},
		} {
			prefix := "\n  `" + column.name + "` " + column.typ
			from := prefix + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
			if strings.Count(ddl, from) == 1 {
				ddl = strings.Replace(ddl, from, prefix+" COLLATE utf8mb4_bin", 1)
			}
		}
	case "wap_message":
		expected = "6FC3FB8FDD6BD4E8789BE9F3E980A9B610C33376E988CFD73A30DC4A73252674"
	default:
		return false
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == expected
}

func bookReplyAddDDLProven(ddl string) bool {
	return replyAddDDLProven(ddl) || onlineBookReplyInsertDDLProven("wap_bbsre", ddl)
}

func bookReplyMessageDDLProven(ddl string) bool {
	return wapBookReplyMessageDDLProven(ddl) || onlineBookReplyInsertDDLProven("wap_message", ddl)
}

// These predicates belong only to the existing bounded reply continuation
// UPDATEs and their admission checks. Shared bank/payment guards stay closed.
func bookReplyPostDDLProven(ddl string) bool {
	return wapBBSXiNuHanDDLProven(ddl) || onlineBBSViewDDLProven(ddl)
}

func bookReplyRewardDDLProven(ddl string) bool {
	return userVisitWriteDDLProven(ddl) || onlineVisitDDLProven("user", ddl)
}
