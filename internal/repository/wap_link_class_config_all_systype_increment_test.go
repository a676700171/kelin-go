package repository

import (
	"strings"
	"testing"
)

func TestWAPLinkClassConfigAllCurrentSystypeIncrement(t *testing.T) {
	ddl := linkClassConfigAllFixtureDDL(t, "testdata/wap_link_configall_current_systype_ddl.txt")
	t.Run("current-complete-witness-is-also-qualified-for-joined-reads", func(t *testing.T) {
		if !linkClassConfigAllSystypeDDLProven(ddl) || !toGroupViewSystypeDDLProven(ddl) {
			t.Fatal("current witness must be admitted by the Config and joined-read guards")
		}
	})
	t.Run("clone-effective-charset-and-allocator-spelling", func(t *testing.T) {
		clone := strings.ReplaceAll(ddl, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
		// The table COLLATE has no leading column-space prefix and is unchanged.
		clone = strings.Replace(clone, "DEFAULT CHARSET=utf8mb4 CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "DEFAULT CHARSET=utf8mb4 COLLATE utf8mb4_bin", 1)
		clone = strings.Replace(clone, "AUTO_INCREMENT=145", "AUTO_INCREMENT=1", 1)
		if !linkClassConfigAllSystypeDDLProven(clone) {
			t.Fatal("CREATE TABLE LIKE effective charset spelling")
		}
	})
	t.Run("reject-nonunique-typeid", func(t *testing.T) {
		if linkClassConfigAllSystypeDDLProven(strings.Replace(ddl, "PRIMARY KEY (`typeid`)", "KEY (`typeid`)", 1)) {
			t.Fatal("unordered TOP1 source needs its witnessed unique typeid")
		}
	})
	t.Run("reject-null-typepath", func(t *testing.T) {
		if linkClassConfigAllSystypeDDLProven(strings.Replace(ddl, "`typepath` varchar(1000) COLLATE utf8mb4_bin NOT NULL", "`typepath` varchar(1000) COLLATE utf8mb4_bin DEFAULT NULL", 1)) {
			t.Fatal("unwitnessed typepath nullability")
		}
	})
	t.Run("reject-shorter-path-and-other-row-format", func(t *testing.T) {
		if linkClassConfigAllSystypeDDLProven(strings.Replace(ddl, "`typepath` varchar(1000)", "`typepath` varchar(999)", 1)) || linkClassConfigAllSystypeDDLProven(strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1)) {
			t.Fatal("complete current DDL must stay pinned")
		}
	})
}
