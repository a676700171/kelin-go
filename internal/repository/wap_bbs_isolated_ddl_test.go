package repository

import (
	"strings"
	"testing"
)

func TestBBSIsolatedDDLOnlyNormalizesRedundantColumnCharset(t *testing.T) {
	const source = "CREATE TABLE `class` (\n  `classname` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n  `smallimg` longtext COLLATE utf8mb4_bin,\n  `position` varchar(50) COLLATE utf8mb4_bin DEFAULT ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',\n  KEY `pk_userid` (`userid`)\n) ENGINE=InnoDB AUTO_INCREMENT=183 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	expanded := strings.Replace(source, "varchar(50) COLLATE", "varchar(50) CHARACTER SET utf8mb4 COLLATE", 2)
	expanded = strings.Replace(expanded, "longtext COLLATE", "longtext CHARACTER SET utf8mb4 COLLATE", 1)
	if got := bbsIsolatedDDLShape(expanded); got != source {
		t.Fatal("redundant charset expansion did not preserve literal/default/DDL bytes", got)
	}
	for _, changed := range []string{
		strings.Replace(expanded, "varchar(50)", "varchar(51)", 1),
		strings.Replace(expanded, "COLLATE utf8mb4_bin NOT NULL", "COLLATE utf8mb4_0900_ai_ci NOT NULL", 1),
		strings.Replace(expanded, "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb3", 1),
		strings.Replace(expanded, "NOT NULL", "DEFAULT NULL", 1),
		strings.Replace(expanded, "AUTO_INCREMENT=183", "AUTO_INCREMENT=184", 1),
		strings.Replace(expanded, "KEY `pk_userid`", "UNIQUE KEY `pk_userid`", 1),
		strings.Replace(expanded, "DEFAULT ' CHARACTER", "DEFAULT 'CHANGED CHARACTER", 1),
	} {
		if bbsIsolatedDDLShape(changed) == source {
			t.Fatal("column/index/default/allocator drift was normalized away", changed)
		}
	}
}
