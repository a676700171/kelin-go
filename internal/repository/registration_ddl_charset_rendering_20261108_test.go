package repository

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRegistrationDDLCharsetRendering20261108(t *testing.T) {
	read := func(name, pin string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != pin {
			t.Fatalf("exact fixture bytes differ: %s (%v)", name, err)
		}
		return string(raw)
	}
	original := strings.TrimSuffix(read("online_visit_user_20261107.sql", "97D1F1AA1E68727E07C8289C0CAC91A0CA8B5A74C4C2F3D15421024B1E48F524"), "\n")
	// Exact XML InnerText decoded to UTF-8, not an assertion about packet bytes.
	actual := read("registration_native_user_show_create_20261108.sql", "332F8DF1F8141756BA2433F9BF185624D13FB098A2CFA973BA0D6F48C1349396")
	if strings.HasPrefix(actual, "\xef\xbb\xbf") || strings.HasSuffix(actual, "\n") {
		t.Fatal("actual SHOW CREATE fixture must have no BOM or trailing LF")
	}
	columns := []struct{ name, typeName string }{
		{"username", "varchar(50)"}, {"nickname", "varchar(16)"}, {"password", "varchar(20)"},
		{"managerlvl", "varchar(2)"}, {"shenggao", "varchar(20)"}, {"tizhong", "varchar(20)"},
		{"xingzuo", "varchar(20)"}, {"aihao", "varchar(100)"}, {"fenfuo", "varchar(10)"},
		{"zhiye", "varchar(30)"}, {"city", "varchar(50)"}, {"mobile", "varchar(15)"},
		{"email", "varchar(50)"}, {"moneyname", "longtext"}, {"moneyregular", "longtext"},
		{"LastLoginIP", "varchar(20)"}, {"headimg", "varchar(100)"}, {"remark", "varchar(50)"},
		{"sitename", "varchar(50)"}, {"siteimg", "varchar(100)"}, {"siteuptip", "longtext"},
		{"sitedowntip", "longtext"}, {"siteposition", "varchar(10)"}, {"siterowremark", "longtext"},
		{"SaveUpFilesPath", "varchar(20)"}, {"UpFileType", "longtext"}, {"CharFilter", "longtext"},
		{"UAFilter", "longtext"}, {"MailServer", "longtext"}, {"MailServerUserName", "varchar(15)"},
		{"MailServerPassWord", "varchar(10)"}, {"sitemoneyname", "varchar(10)"}, {"SidTimeOut", "varchar(16)"},
		{"lvlNumer", "longtext"}, {"lvlTimeImg", "longtext"}, {"lvlRegular", "longtext"},
		{"chuiNiu", "varchar(1)"}, {"version", "longtext"}, {"siteVIP", "varchar(1)"},
		{"actionState", "varchar(1)"},
	}
	lines := strings.Split(actual, "\n")
	originalLines := strings.Split(original, "\n")
	indices := map[string]int{}
	for i, line := range lines {
		if strings.HasPrefix(line, "  `") {
			name, _, ok := strings.Cut(line[3:], "` ")
			if !ok {
				t.Fatalf("malformed actual column line %d", i)
			}
			if _, duplicate := indices[name]; duplicate {
				t.Fatalf("duplicate actual column %s", name)
			}
			indices[name] = i
		}
	}
	if len(columns) != 40 || len(indices) != 71 || len(lines) != len(originalLines) || strings.Count(actual, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin") != 40 {
		t.Fatal("exact 40 rendered declarations and complete 71-column shape required")
	}
	replace := func(line, from, to, label string) string {
		t.Helper()
		if from == to || strings.Count(line, from) != 1 {
			t.Fatalf("mutation %s must change exactly one matching component", label)
		}
		return strings.Replace(line, from, to, 1)
	}
	reject := func(index int, changed, label string) {
		t.Helper()
		if changed == lines[index] {
			t.Fatalf("mutation %s did not change its line", label)
		}
		copyLines := append([]string(nil), lines...)
		copyLines[index] = changed
		if registrationInsertDDLProven("user", strings.Join(copyLines, "\n")) {
			t.Fatalf("full DDL accepted mutation %s", label)
		}
	}
	normalized := append([]string(nil), lines...)
	mixed := append([]string(nil), lines...)
	seen := map[string]bool{}
	mutationCount := 0
	for ordinal, column := range columns {
		i, exists := indices[column.name]
		prefix := "  `" + column.name + "` " + column.typeName
		if !exists || seen[column.name] || !strings.HasPrefix(lines[i], prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin") {
			t.Fatalf("exact name/type rendering differs: %s %s", column.name, column.typeName)
		}
		seen[column.name] = true
		normalized[i] = replace(lines[i], " CHARACTER SET utf8mb4", "", column.name+"/rendering")
		if normalized[i] != originalLines[i] || registrationUserDDLCharsetLine(lines[i]) != originalLines[i] {
			t.Fatalf("only redundant charset may change: %s", column.name)
		}
		if ordinal%2 == 0 {
			mixed[i] = normalized[i]
		}
		changedType := "text"
		if strings.HasPrefix(column.typeName, "varchar(") {
			width, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(column.typeName, "varchar("), ")"))
			if err != nil {
				t.Fatal(err)
			}
			changedType = fmt.Sprintf("varchar(%d)", width+1)
		}
		defaultLine := lines[i]
		if _, tail, hasDefault := strings.Cut(defaultLine, " DEFAULT "); hasDefault {
			defaultLine = replace(defaultLine, " DEFAULT "+strings.TrimSuffix(tail, ","), " DEFAULT 'x'", column.name+"/default")
		} else {
			clause := " DEFAULT 'x'"
			if column.typeName == "longtext" {
				clause = " DEFAULT ('x')"
			}
			defaultLine = replace(defaultLine, ",", clause+",", column.name+"/default")
		}
		// Keep DEFAULT text intact: these are guard-string mutations, not SQL.
		nullLine := lines[i]
		if strings.Contains(nullLine, " NOT NULL") {
			nullLine = replace(nullLine, " NOT NULL", " NULL", column.name+"/nullability")
		} else {
			nullLine = replace(nullLine, " COLLATE utf8mb4_bin", " COLLATE utf8mb4_bin NOT NULL", column.name+"/nullability")
		}
		for _, change := range []struct{ label, line string }{
			{"charset", replace(lines[i], "CHARACTER SET utf8mb4", "CHARACTER SET latin1", column.name+"/charset")},
			{"collation", replace(lines[i], "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", column.name+"/collation")},
			{"type-width", replace(lines[i], prefix, "  `"+column.name+"` "+changedType, column.name+"/type-width")},
			{"default", defaultLine}, {"nullability", nullLine},
		} {
			reject(i, change.line, column.name+"/"+change.label)
			mutationCount++
		}
	}
	if mutationCount != 200 || strings.Join(normalized, "\n") != original {
		t.Fatal("40 times five one-component mutations or complete independent normalization differs")
	}
	last := len(normalized) - 1
	normalized[last] = replace(normalized[last], "AUTO_INCREMENT=1077", "AUTO_INCREMENT=0", "allocator fingerprint")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(normalized, "\n")))) != "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D" {
		t.Fatal("complete independent user fingerprint differs")
	}
	for _, ddl := range []string{original, actual, strings.Join(mixed, "\n")} {
		if !registrationInsertDDLProven("user", ddl) {
			t.Fatal("original, actual or mixed rendering rejected")
		}
	}
	for _, change := range []struct{ from, to string }{
		{"PRIMARY KEY (`userid`)", "PRIMARY KEY (`siteid`)"},
		{"UNIQUE KEY `PK_username`", "UNIQUE KEY `PK_username_changed`"},
		{"KEY `PK_lvl` (`managerlvl`)", "KEY `PK_lvl` (`nickname`)"},
		{"ENGINE=InnoDB", "ENGINE=MyISAM"}, {"DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=latin1"},
		{"COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"}, {"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"CREATE TABLE `user`", "CREATE TABLE `unknown`"},
		{"`username` varchar(50)", "`unknown_column` varchar(50)"},
	} {
		if registrationInsertDDLProven("user", replace(actual, change.from, change.to, change.from)) {
			t.Fatalf("index/body/unknown-column mutation accepted: %s", change.from)
		}
	}
	for _, line := range []string{
		"  `unknown_column` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,",
		"  `username_extra` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,",
		"  `username` varchar(51) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,",
		"  `username` varchar(50) COLLATE utf8mb4_bin DEFAULT 'CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',",
	} {
		if registrationUserDDLCharsetLine(line) != line {
			t.Fatalf("unknown prefix or default literal was rewritten: %s", line)
		}
	}
	valueLine := "  `username` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT 'CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',"
	if registrationUserDDLCharsetLine(valueLine) != strings.Replace(valueLine, " CHARACTER SET utf8mb4", "", 1) {
		t.Fatal("explicit declaration normalization changed its default literal")
	}
	reject(indices["username"], valueLine, "username/default-charset-literal")
	for _, table := range []string{"wap_message", "wap_friends"} {
		ddl := registrationProfileDDL20261108(t, table)
		if !registrationInsertDDLProven(table, ddl) {
			t.Fatalf("unchanged other-table profile rejected: %s", table)
		}
		prefix := map[string]string{"wap_message": "  `nickname` varchar(50)", "wap_friends": "  `friendusername` varchar(50)"}[table]
		changed := replace(ddl, prefix+" COLLATE utf8mb4_bin", prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", table+"/rendering")
		if !registrationInsertDDLProven(table, changed) {
			t.Fatalf("proven continuation rendering rejected: %s", table)
		}
		line := prefix + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,"
		if registrationUserDDLCharsetLine(line) != line {
			t.Fatalf("user-only rendering helper widened another table: %s", table)
		}
	}
	if !onlineVisitDDLProven("user", original) || onlineVisitDDLProven("user", actual) || userVisitWriteDDLProven(actual) || registrationInsertDDLProven("unknown", actual) {
		t.Fatal("shared/unknown table admission was widened")
	}
}
