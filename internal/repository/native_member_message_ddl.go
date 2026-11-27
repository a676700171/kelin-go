package repository

import "strings"

// Complete parent-captured runtime DDL; only its changing identity is normalized.
const nativeMessageCapturedMappedDDL = "CREATE TABLE `wap_message` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint DEFAULT '0',\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `nickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `title` longtext COLLATE utf8mb4_bin,\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `touserid` bigint DEFAULT '0',\n" +
	"  `tonickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `isnew` smallint DEFAULT '1',\n" +
	"  `issystem` smallint DEFAULT '0',\n" +
	"  `addtime` datetime DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_touserid` (`touserid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

// The two message-family callsites also retain their actual DDL recapture and
// full captured-schema equality checks. This does not change the shared guard.
func nativeMessageDDLProven(ddl string) bool {
	if wapBookReplyMessageDDLProven(ddl) {
		return true
	}
	lines := strings.Split(ddl, "\n")
	// Only the four complete column spellings in the pinned live capture are
	// synonymous with the unchanged table-level utf8mb4/bin witness.
	for i, line := range lines {
		switch line {
		case "  `nickname` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,":
			lines[i] = "  `nickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,"
		case "  `title` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,":
			lines[i] = "  `title` longtext COLLATE utf8mb4_bin,"
		case "  `content` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin,":
			lines[i] = "  `content` longtext COLLATE utf8mb4_bin,"
		case "  `tonickname` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,":
			lines[i] = "  `tonickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,"
		}
	}
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return strings.Join(lines, "\n") == nativeMessageCapturedMappedDDL
}
