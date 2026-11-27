package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeMemberStartupSchemaActualFixtures(t *testing.T) map[string]string {
	t.Helper()
	fixtures := map[string]struct {
		original string
		columns  int
		hash     string
	}{
		"wap2_mobile_ua": {nativeMemberProfileViewUADDL, 8, "C5E36F94146E713786BE312EA26C9EFE7EF6B19E3526C4EEF96A4C856C39DD18"},
		"wap_card":       {nativeMemberProfileCardDDL, 13, "FBE3280B96CF988C43E252290321559EDED4C9C94BB40AFC34312A7BE172F10F"},
		"user_info":      {nativeMemberProfileFriendsDDL, 32, "61743B4EB4EF795F51E69649A198C5649D94719643C40A5A5B4FA3311A5B1B90"},
	}
	actual := make(map[string]string, len(fixtures))
	for table, fixture := range fixtures {
		if strings.Count(fixture.original, " COLLATE utf8mb4_bin") != fixture.columns {
			t.Fatal("original captured string-column count changed", table)
		}
		ddl := strings.ReplaceAll(fixture.original, " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
		if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != fixture.hash {
			t.Fatal("reconstructed full DDL differs from the actual private capture", table)
		}
		actual[table] = ddl
	}
	return actual
}

func nativeMemberStartupSchemaMatches(table, ddl string) bool {
	switch table {
	case "wap2_mobile_ua":
		return nativeMemberCapturedTableDDLMatches(table, ddl)
	case "wap_card":
		return nativeMemberProfileAuxiliaryDDLMatches("card", ddl)
	case "user_info":
		return nativeMemberProfileAuxiliaryDDLMatches("friends", ddl)
	default:
		return false
	}
}

func TestNativeMemberStartupSchemaActualCaptures(t *testing.T) {
	for table, actual := range nativeMemberStartupSchemaActualFixtures(t) {
		for _, ddl := range []string{actual, strings.ReplaceAll(actual, " CHARACTER SET utf8mb4", ""), strings.Replace(actual, " CHARACTER SET utf8mb4", "", 1), strings.ReplaceAll(actual, "\n", "\r\n")} {
			if !nativeMemberStartupSchemaMatches(table, ddl) {
				t.Fatal("complete observed or equivalent inherited spelling rejected", table)
			}
		}
	}
	ua := nativeMemberStartupSchemaActualFixtures(t)["wap2_mobile_ua"]
	if !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", strings.Replace(ua, "AUTO_INCREMENT=2168", "AUTO_INCREMENT=9000", 1)) {
		t.Fatal("existing allocator-only normalization changed")
	}
	if nativeMemberProfileAuxiliaryDDLMatches("unknown", nativeMemberProfileCardDDL) || nativeMemberProfileAuxiliaryDDLMatches("card", "") {
		t.Fatal("unknown or empty constructor witness admitted")
	}
}

func TestNativeMemberStartupSchemaSemanticDriftRejected(t *testing.T) {
	for table, actual := range nativeMemberStartupSchemaActualFixtures(t) {
		key := "PRIMARY KEY"
		if table == "user_info" {
			key = "UNIQUE KEY"
		}
		changes := map[string]string{
			"table":       strings.Replace(actual, "CREATE TABLE `"+table+"`", "CREATE TABLE `other`", 1),
			"charset":     strings.Replace(actual, "CHARACTER SET utf8mb4", "CHARACTER SET utf8", 1),
			"collation":   strings.Replace(actual, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_unicode_ci", 1),
			"width":       strings.Replace(actual, "varchar(", "char(", 1),
			"signedness":  strings.Replace(actual, "bigint NOT NULL", "bigint unsigned NOT NULL", 1),
			"nullability": strings.Replace(actual, "NOT NULL", "DEFAULT NULL", 1),
			"default":     strings.Replace(actual, "DEFAULT NULL", "DEFAULT 'unproven'", 1),
			"key":         strings.Replace(actual, key, "KEY", 1),
			"row-format":  strings.Replace(actual, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
			"engine":      strings.Replace(actual, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
			"duplicate":   strings.Replace(actual, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1),
			"extra":       strings.Replace(actual, "\n) ENGINE=", "\n  `unproven` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin\n) ENGINE=", 1),
			"trailer":     actual + "\n",
		}
		lines := strings.Split(actual, "\n")
		lines[2], lines[3] = lines[3], lines[2]
		changes["order"] = strings.Join(lines, "\n")
		for name, changed := range changes {
			if changed == actual || nativeMemberStartupSchemaMatches(table, changed) {
				t.Fatal("semantic/full witness drift admitted or mutation ineffective", table, name)
			}
		}
	}
	actual := nativeMemberStartupSchemaActualFixtures(t)
	// The shared captured-table matcher is widened only for the observed UA table.
	if nativeMemberCapturedTableDDLMatches("user_info", actual["user_info"]) || nativeMemberCapturedTableDDLMatches("wap_card", actual["wap_card"]) {
		t.Fatal("unrelated shared captured-table matcher was widened")
	}
	for _, line := range []string{"  `other` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "  `nameCN` varchar(51) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"} {
		if nativeMemberProfileUADDLCharsetLine(line) != line {
			t.Fatal("unknown column/type spelling was normalized")
		}
	}
}

func TestNativeMemberStartupSchemaRawAuxiliaryWitnessRetained(t *testing.T) {
	actual := nativeMemberStartupSchemaActualFixtures(t)
	owner := &NativeMemberProfileRepository{}
	schema := NativeMemberProfileAuxiliarySchema{CardDDL: actual["wap_card"], FriendsDDL: actual["user_info"]}
	r, err := NewNativeMemberProfileAuxiliaryRepository(owner, schema)
	if err != nil || r == nil || r.owner != owner || r.schema != schema {
		t.Fatal("constructor did not retain the exact raw capture", err)
	}
	if _, err := NewNativeMemberProfileAuxiliaryRepository(nil, schema); err == nil {
		t.Fatal("actual schema bypassed the owner dependency")
	}
	for _, kind := range []string{"card", "friends"} {
		t.Run(kind, func(t *testing.T) {
			owner, mock, conn, _ := nativeMemberProfileCommandFixture(t)
			r, err := NewNativeMemberProfileAuxiliaryRepository(owner, schema)
			if err != nil {
				t.Fatal(err)
			}
			nativeMemberProfileAuxiliaryGuardExpectation(mock, owner, schema, kind)
			if err := r.guard(context.Background(), conn, kind, 8192); err != nil {
				t.Fatal("exact raw DDL reread rejected", err)
			}
			nativeBulkRepositoryGuard(mock, owner.schema.UserDDL)
			table, _, _ := nativeMemberProfileAuxiliaryLayout(kind)
			equivalentButNotCaptured := strings.ReplaceAll(actual[table], " CHARACTER SET utf8mb4", "")
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, equivalentButNotCaptured))
			if err := r.guard(context.Background(), conn, kind, 8192); err == nil {
				t.Fatal("runtime guard silently recaptured a different raw spelling")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeMemberStartupSchemaUnchangedUserSigninProfiles(t *testing.T) {
	user, err := nativeUserInfoSchema("user")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(user.DDL, "\n")
	lines[len(lines)-1] = nativeRelationsAllocator.ReplaceAllString(lines[len(lines)-1], " AUTO_INCREMENT=1077")
	actualUser := strings.Join(lines, "\n")
	if fmt.Sprintf("%X", sha256.Sum256([]byte(actualUser))) != "FD901532F31B99709B0755831077F72654A6162A58989CB2CD300BBA2D21E454" || !adminSiteSettingsDDLProven(actualUser) || !registrationInsertDDLProven("user", actualUser) {
		t.Fatal("actual user full capture no longer matches the unchanged profiles")
	}
	for _, fixture := range []struct {
		table, allocator, hash string
	}{
		{"wap_qiandao", "25", "D3ED80220DCB6F119C0241A76CD0BB39BA0F60F30AB5309AFF1290321BC36A0E"},
		{"wap_qiandao_total", "3", "6DC008979D1B74490639001D6FEB7469B7320DDE4E7D3445A50D9310A0D25ACC"},
		{"wap_qiandao_config", "8", "8F4707120B1B0953D91A59528B2BB903E4A90CED3C608F9B9644313451B4CD59"},
	} {
		ddl := strings.ReplaceAll(signinWriteDDL[fixture.table], " COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
		ddl = strings.Replace(ddl, ") ENGINE=InnoDB DEFAULT", ") ENGINE=InnoDB AUTO_INCREMENT="+fixture.allocator+" DEFAULT", 1)
		if fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) != fixture.hash || !signinMainDDLProven(fixture.table, ddl) {
			t.Fatal("actual signin full capture no longer matches the unchanged profile", fixture.table)
		}
	}
}
