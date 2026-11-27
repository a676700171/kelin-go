package httpapp

import "testing"

func TestHomepageFullOwnedClassTipWriteShapes(t *testing.T) {
	for _, column := range []string{"introduce", "sitedowntip"} {
		query := "UPDATE `class` SET `" + column + "`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
		if got := homepageFullOwnedWriteTable(query); got != "class" {
			t.Fatalf("original class tip UPDATE rejected: %q", got)
		}
	}
	for _, query := range []string{
		"UPDATE `class` SET `introduce`=?",
		"UPDATE `class` SET `sitedowntip`=? WHERE `userid`=?",
		"UPDATE `class` SET `introduce`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `classid`=CAST(? AS DECIMAL(38,0))",
		"UPDATE `class` SET `classname`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))",
		"UPDATE `class` SET `introduce`=?,`rank`=? WHERE `classid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))",
		"DELETE FROM `class` WHERE `classid`=?",
	} {
		if got := homepageFullOwnedWriteTable(query); got != "" {
			t.Fatalf("unproven class DML admitted: %q", query)
		}
	}
}
