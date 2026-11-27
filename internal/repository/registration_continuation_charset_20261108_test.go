package repository

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestRegistrationContinuationCharset20261108(t *testing.T) {
	read := func(name, pin string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != pin {
			t.Fatalf("exact fixture bytes differ: %s (%v)", name, err)
		}
		if strings.HasPrefix(string(raw), "\xef\xbb\xbf") || !strings.HasSuffix(string(raw), "\n") || strings.HasSuffix(string(raw), "\n\n") {
			t.Fatalf("fixture requires UTF-8 without BOM and exactly one final LF: %s", name)
		}
		return strings.TrimSuffix(string(raw), "\n")
	}
	replace := func(value, from, to string) string {
		t.Helper()
		if from == to || strings.Count(value, from) != 1 {
			t.Fatalf("mutation requires exactly one changed component: %q", from)
		}
		return strings.Replace(value, from, to, 1)
	}
	identity := func(ddl string) string {
		t.Helper()
		lines := strings.Split(ddl, "\n")
		last := len(lines) - 1
		if !regexp.MustCompile(`^\) ENGINE=InnoDB(?: AUTO_INCREMENT=[0-9]+)? DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC$`).MatchString(lines[last]) {
			t.Fatal("independent full DDL fingerprint requires exact final options")
		}
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
		return strings.Join(lines, "\n")
	}
	type column struct{ name, kind string }
	profiles := []struct {
		table, fixture, pin, original, fingerprint string
		columns                                    int
		declared                                   []column
	}{
		{"wap_message", "registration_continuation_message_show_create_20261108.sql", "4D2975B06121CFF80158E4D8D99772C0FE1B48980EBFD800DF3C3C6577CDC1B1",
			read("online_reply_wap_message_20261108.sql", "E9F7712D482075783D7D79E6DDEFB97AE568A05294312A441D76457B3384B553"),
			"6FC3FB8FDD6BD4E8789BE9F3E980A9B610C33376E988CFD73A30DC4A73252674", 12,
			[]column{{"nickname", "varchar(50)"}, {"title", "longtext"}, {"content", "longtext"}, {"tonickname", "varchar(50)"}}},
		{"wap_friends", "registration_continuation_friends_show_create_20261108.sql", "C64EE7FF738101FB98572744D06D0DF43F0EF2B74D0BBEC8B3549D1C45F08228",
			registrationProfileFriendsDDL20261108, "35F07E42DB12C0B8897444AD2AA6C7BBE2722187D7D64C6F16040182993DFB02", 10,
			[]column{{"friendusername", "varchar(50)"}, {"friendnickname", "varchar(50)"}}},
		{"user_regcode", "registration_continuation_invite_show_create_20261108.sql", "792F50D3DA56B9F0B7FA8C6082338A7C417F7E01A79BAA031F383F66D9047A3C",
			read("registration_invite_show_create_20261108.sql", "E015AB9E2FD8162328F092487ADD14F1E701930E69A2D9DBAA2D28E3F59796AB"),
			"722D223CC86737AE354E6A28B3F38873C75950245AF4555CD2E18E578F9DA0AF", 5, []column{{"regcode", "varchar(8)"}}},
	}
	declaredCount, rejectedCount := 0, 0
	for _, profile := range profiles {
		// These captured UTF-8 bytes are XML InnerText plus LF, not wire packets.
		actual := read(profile.fixture, profile.pin)
		prove := func(ddl string) bool {
			if profile.table == "user_regcode" {
				return registrationInviteDDLProven(ddl)
			}
			return registrationInsertDDLProven(profile.table, ddl)
		}
		lines := strings.Split(actual, "\n")
		normalized, mixed := append([]string(nil), lines...), append([]string(nil), lines...)
		indices := map[string]int{}
		for i, line := range lines {
			if strings.HasPrefix(line, "  `") {
				name, _, ok := strings.Cut(line[3:], "` ")
				if !ok {
					t.Fatal("malformed captured column")
				}
				if _, exists := indices[name]; exists {
					t.Fatal("duplicate captured column")
				}
				indices[name] = i
			}
		}
		if len(indices) != profile.columns || strings.Count(actual, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin") != len(profile.declared) {
			t.Fatalf("complete column/declaration count differs: %s", profile.table)
		}
		reject := func(changed string, label string) {
			t.Helper()
			if changed == actual || prove(changed) {
				t.Fatalf("full DDL accepted one-component mutation: %s/%s", profile.table, label)
			}
			rejectedCount++
		}
		for ordinal, c := range profile.declared {
			i, exists := indices[c.name]
			prefix := "  `" + c.name + "` " + c.kind
			if !exists || !strings.HasPrefix(lines[i], prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin") {
				t.Fatalf("exact column name/type/width differs: %s/%s", profile.table, c.name)
			}
			line := lines[i]
			normalized[i] = replace(line, " CHARACTER SET utf8mb4", "")
			if registrationContinuationDDLCharsetLine(profile.table, line) != normalized[i] {
				t.Fatal("exact declaration did not normalize independently")
			}
			if ordinal%2 == 0 {
				mixed[i] = normalized[i]
			}
			changedKind := "text"
			if strings.HasPrefix(c.kind, "varchar(") {
				width, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(c.kind, "varchar("), ")"))
				if err != nil {
					t.Fatal(err)
				}
				changedKind = fmt.Sprintf("varchar(%d)", width+1)
			}
			for _, changed := range []string{
				replace(line, "`"+c.name+"`", "`"+c.name+"_extra`"),
				replace(line, c.kind, changedKind),
				replace(line, "CHARACTER SET utf8mb4", "CHARACTER SET latin1"),
				replace(line, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"),
				replace(line, "  `", " `"),
			} {
				if registrationContinuationDDLCharsetLine(profile.table, changed) != changed {
					t.Fatal("helper rewrote an unknown name/type/width/charset/collation/prefix")
				}
				mutated := append([]string(nil), lines...)
				mutated[i] = changed
				reject(strings.Join(mutated, "\n"), c.name+"/prefix-component")
			}
			nullLine := line
			if strings.Contains(line, " NOT NULL") {
				nullLine = replace(line, " NOT NULL", " NULL")
			} else {
				nullLine = replace(line, " COLLATE utf8mb4_bin", " COLLATE utf8mb4_bin NOT NULL")
			}
			defaultLine := line
			if strings.Contains(line, " DEFAULT NULL") {
				defaultLine = replace(line, " DEFAULT NULL", " DEFAULT 'x'")
			} else {
				defaultLine = replace(line, ",", " DEFAULT ('x'),")
			}
			for _, changed := range []string{nullLine, defaultLine} {
				mutated := append([]string(nil), lines...)
				mutated[i] = changed
				reject(strings.Join(mutated, "\n"), c.name+"/suffix-semantics")
			}
			literal := prefix + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT 'CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',"
			if registrationContinuationDDLCharsetLine(profile.table, literal) != strings.Replace(literal, " CHARACTER SET utf8mb4", "", 1) {
				t.Fatal("normalization changed a default literal")
			}
			literalOnly := prefix + " COLLATE utf8mb4_bin DEFAULT 'CHARACTER SET utf8mb4 COLLATE utf8mb4_bin',"
			if registrationContinuationDDLCharsetLine(profile.table, literalOnly) != literalOnly {
				t.Fatal("helper rewrote charset-like bytes inside a default literal")
			}
			for _, other := range []string{"unknown", "user", "wap_message", "wap_friends", "user_regcode", strings.ToUpper(profile.table)} {
				if other == profile.table {
					continue
				}
				if registrationContinuationDDLCharsetLine(other, line) != line {
					t.Fatal("continuation helper widened an unknown or user table")
				}
			}
			declaredCount++
		}
		independent := identity(strings.Join(normalized, "\n"))
		if independent != identity(profile.original) || fmt.Sprintf("%X", sha256.Sum256([]byte(independent))) != profile.fingerprint {
			t.Fatalf("complete original/captured DDL fingerprint differs: %s", profile.table)
		}
		for _, ddl := range []string{profile.original, actual, strings.Join(mixed, "\n"), strings.Join(normalized, "\n")} {
			if !prove(ddl) {
				t.Fatalf("original/actual/mixed/normalized full DDL rejected: %s", profile.table)
			}
		}
		for _, mutation := range []struct{ from, to string }{
			{"CREATE TABLE `" + profile.table + "`", "CREATE TABLE `unknown`"},
			{"ENGINE=InnoDB", "ENGINE=MyISAM"},
			{"DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=latin1"},
			{"COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
			{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
			{"`id` bigint NOT NULL", "`id` int NOT NULL"},
		} {
			reject(replace(actual, mutation.from, mutation.to), "full-table-options")
		}
		key := "PRIMARY KEY (`id`)"
		if profile.table == "wap_friends" {
			key = "UNIQUE KEY `PK_wap_friends` (`id`)"
		}
		reject(replace(actual, key, strings.Replace(key, "(`id`)", "(`siteid`)", 1)), "index-column")
		reject(replace(actual, key, key+",\n  KEY `unexpected_index` (`siteid`)"), "added-index")
		reject(actual+"\n", "extra-line")
		reject(strings.Replace(actual, "\n", "\r\n", 1), "changed-line-ending")
	}
	if declaredCount != 7 || rejectedCount != 79 {
		t.Fatalf("exact seven columns/79 one-component full-DDL rejections required: %d/%d", declaredCount, rejectedCount)
	}
	user := read("online_visit_user_20261107.sql", "97D1F1AA1E68727E07C8289C0CAC91A0CA8B5A74C4C2F3D15421024B1E48F524")
	if !registrationInsertDDLProven("user", user) || !onlineVisitDDLProven("user", user) || registrationInsertDDLProven("unknown", profiles[0].original) {
		t.Fatal("original user or unknown-table guard behavior changed")
	}
}
