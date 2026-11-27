package repository

import "strings"

// The current four VIP records were read from this complete 500-character,
// DYNAMIC-row table. The prior 200-character witness remains independently valid.
const nativeSmallTypeCurrentDDL = "CREATE TABLE `wap2_smalltype` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `subclassName` varchar(500) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `maker` bigint NOT NULL,\n" +
	"  `rank` bigint NOT NULL DEFAULT '0',\n" +
	"  `systype` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `addtime` datetime(3) DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func nativeSmallTypeCurrentDDLProven(observed string) bool {
	lines := strings.Split(strings.ReplaceAll(observed, "\r\n", "\n"), "\n")
	for i, line := range lines {
		switch line {
		case "  `subclassName` varchar(500) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,":
			lines[i] = "  `subclassName` varchar(500) COLLATE utf8mb4_bin NOT NULL,"
		case "  `systype` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,":
			lines[i] = "  `systype` varchar(50) COLLATE utf8mb4_bin NOT NULL,"
		}
	}
	return nativeRelationsExactDDLMatches(nativeSmallTypeCurrentDDL, strings.Join(lines, "\n"))
}
